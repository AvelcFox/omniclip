package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"omniclip/pkg/protocol"
	"omniclip/web"
)

const maxHistory = 1000
const historyFile = "omniclip_history.json"

type Server struct {
	mu        sync.RWMutex
	history   []*protocol.ClipItem
	listeners []chan *protocol.ClipItem
	token     string
}

func NewServer(token string) *Server {
	s := &Server{
		history: make([]*protocol.ClipItem, 0, maxHistory),
		token:   token,
	}
	s.loadHistory()
	return s
}

func (s *Server) loadHistory() {
	data, err := os.ReadFile(historyFile)
	if err == nil {
		_ = json.Unmarshal(data, &s.history)
		log.Printf("Loaded %d clips from disk", len(s.history))
	}
}

func (s *Server) saveHistory() {
	s.mu.RLock()
	data, err := json.MarshalIndent(s.history, "", "  ")
	s.mu.RUnlock()
	if err == nil {
		_ = os.WriteFile(historyFile, data, 0644)
	}
}

func (s *Server) authenticate(r *http.Request) bool {
	if s.token == "" {
		return true
	}
	auth := r.Header.Get("Authorization")
	return auth == "Bearer "+s.token
}

func (s *Server) handleClip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authenticate(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var clip protocol.ClipItem
	if err := json.NewDecoder(r.Body).Decode(&clip); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	if clip.Timestamp.IsZero() {
		clip.Timestamp = time.Now()
	}

	s.mu.Lock()
	if len(s.history) >= maxHistory {
		s.history = s.history[1:] // Evict oldest
	}
	s.history = append(s.history, &clip)

	// Notify all active long-poll listeners
	for _, ch := range s.listeners {
		select {
		case ch <- &clip:
		default:
		}
	}
	s.mu.Unlock()

	go s.saveHistory()

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authenticate(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 {
			limit = val
		}
	}

	s.mu.RLock()
	start := 0
	if len(s.history) > limit {
		start = len(s.history) - limit
	}
	subset := make([]*protocol.ClipItem, len(s.history[start:]))
	copy(subset, s.history[start:])
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(subset)
}

func (s *Server) handlePoll(w http.ResponseWriter, r *http.Request) {
	if !s.authenticate(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	sinceMillis, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	sinceTime := time.UnixMilli(sinceMillis)

	// Check if we already have newer items
	s.mu.RLock()
	var immediate []*protocol.ClipItem
	for _, item := range s.history {
		if item.Timestamp.After(sinceTime) {
			immediate = append(immediate, item)
		}
	}
	s.mu.RUnlock()

	if len(immediate) > 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(immediate)
		return
	}

	// Otherwise wait on channel up to 30 seconds
	ch := make(chan *protocol.ClipItem, 1)
	s.mu.Lock()
	s.listeners = append(s.listeners, ch)
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		for i, l := range s.listeners {
			if l == ch {
				s.listeners = append(s.listeners[:i], s.listeners[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
	}()

	select {
	case newClip := <-ch:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]*protocol.ClipItem{newClip})
	case <-time.After(25 * time.Second):
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}
}

func main() {
	port := flag.Int("port", 8080, "Port to listen on")
	token := flag.String("token", "", "Optional secret authorization token")
	flag.Parse()

	srv := NewServer(*token)
	mux := http.NewServeMux()

	// API endpoints with CORS
	withCORS := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("/api/ping", withCORS(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","server":"omniclip"}`))
	}))
	mux.HandleFunc("/api/clip", withCORS(srv.handleClip))
	mux.HandleFunc("/api/history", withCORS(srv.handleHistory))
	mux.HandleFunc("/api/poll", withCORS(srv.handlePoll))

	// Web UI static files from web.WebFS
	fileServer := http.FileServer(http.FS(web.WebFS))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			data, _ := web.WebFS.ReadFile("index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	addr := fmt.Sprintf("0.0.0.0:%d", *port)
	log.Printf("OmniClip Relay Hub listening on %s (Web UI available at http://localhost:%d)", addr, *port)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
