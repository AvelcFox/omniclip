package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"omniclip/pkg/protocol"
)

// ServerTransport communicates with a centralized Relay Server.
type ServerTransport struct {
	serverURL string
	token     string
	mu        sync.Mutex
	running   bool
	onReceive func(clip *protocol.ClipItem)
	lastSeen  time.Time
}

// NewServerTransport creates a new instance for Mode 1.
func NewServerTransport(serverURL, token string) *ServerTransport {
	return &ServerTransport{
		serverURL: strings.TrimRight(serverURL, "/"),
		token:     token,
		lastSeen:  time.Now().Add(-24 * time.Hour), // Start looking 24h back for morning clips
	}
}

func (s *ServerTransport) Name() string {
	return "server"
}

func (s *ServerTransport) Start(onReceive func(clip *protocol.ClipItem)) error {
	s.mu.Lock()
	s.running = true
	s.onReceive = onReceive
	s.mu.Unlock()

	// Initial history catch-up
	go s.pullHistory()

	// Long-polling stream loop
	go s.pollLoop()

	return nil
}

func (s *ServerTransport) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
	return nil
}

func (s *ServerTransport) Send(clip *protocol.ClipItem) error {
	data, err := clip.ToJSON()
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", s.serverURL+"/api/clip", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status: %d", resp.StatusCode)
	}
	return nil
}

func (s *ServerTransport) pullHistory() {
	url := fmt.Sprintf("%s/api/history?limit=10", s.serverURL)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var items []*protocol.ClipItem
		if err := json.NewDecoder(resp.Body).Decode(&items); err == nil {
			for _, item := range items {
				if item.Timestamp.After(s.lastSeen) {
					s.lastSeen = item.Timestamp
					if s.onReceive != nil {
						s.onReceive(item)
					}
				}
			}
		}
	}
}

func (s *ServerTransport) pollLoop() {
	client := &http.Client{Timeout: 35 * time.Second}
	for {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if !running {
			break
		}

		sinceMillis := s.lastSeen.UnixMilli()
		url := fmt.Sprintf("%s/api/poll?since=%d", s.serverURL, sinceMillis)
		req, err := http.NewRequest("GET", url, nil)
		if err == nil {
			if s.token != "" {
				req.Header.Set("Authorization", "Bearer "+s.token)
			}
			resp, err := client.Do(req)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					var items []*protocol.ClipItem
					if err := json.NewDecoder(resp.Body).Decode(&items); err == nil {
						for _, item := range items {
							if item.Timestamp.After(s.lastSeen) {
								s.lastSeen = item.Timestamp
								if s.onReceive != nil {
									s.onReceive(item)
								}
							}
						}
					}
				}
				resp.Body.Close()
			} else {
				time.Sleep(3 * time.Second) // Backoff on network failure
			}
		} else {
			time.Sleep(3 * time.Second)
		}
	}
}
