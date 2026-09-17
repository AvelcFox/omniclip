package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"omniclip/pkg/protocol"
)

const (
	DiscoveryPort = 45123
	TransferPort  = 45124
	MagicBeacon   = "OMNICLIP_P2P_BEACON_V1"
)

type peerInfo struct {
	IP       string
	Port     int
	LastSeen time.Time
}

// LanTransport handles P2P zero-config synchronization over local Wi-Fi.
type LanTransport struct {
	deviceID   string
	deviceName string
	mu         sync.Mutex
	running    bool
	peers      map[string]*peerInfo
	onReceive  func(clip *protocol.ClipItem)
	server     *http.Server
}

// NewLanTransport initializes the local P2P transport.
func NewLanTransport(deviceID, deviceName string) *LanTransport {
	return &LanTransport{
		deviceID:   deviceID,
		deviceName: deviceName,
		peers:      make(map[string]*peerInfo),
	}
}

func (l *LanTransport) Name() string {
	return "lan"
}

func (l *LanTransport) Start(onReceive func(clip *protocol.ClipItem)) error {
	l.mu.Lock()
	l.running = true
	l.onReceive = onReceive
	l.mu.Unlock()

	// 1. Start HTTP receiver for incoming clips
	go l.runReceiver()

	// 2. Start UDP beacon discovery
	go l.runBeaconSender()
	go l.runBeaconListener()

	return nil
}

func (l *LanTransport) Stop() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running = false
	if l.server != nil {
		_ = l.server.Close()
	}
	return nil
}

func (l *LanTransport) Send(clip *protocol.ClipItem) error {
	l.mu.Lock()
	var targets []string
	for _, peer := range l.peers {
		targets = append(targets, fmt.Sprintf("http://%s:%d/p2p/clip", peer.IP, peer.Port))
	}
	l.mu.Unlock()

	if len(targets) == 0 {
		return fmt.Errorf("no LAN peers currently discovered")
	}

	data, err := clip.ToJSON()
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 2 * time.Second}
	var lastErr error
	for _, target := range targets {
		req, err := http.NewRequest("POST", target, bytes.NewReader(data))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
			} else {
				lastErr = err
			}
		}
	}
	return lastErr
}

func (l *LanTransport) runReceiver() {
	mux := http.NewServeMux()
	mux.HandleFunc("/p2p/clip", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var clip protocol.ClipItem
		if err := json.NewDecoder(r.Body).Decode(&clip); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		if clip.DeviceID != l.deviceID {
			l.mu.Lock()
			cb := l.onReceive
			l.mu.Unlock()
			if cb != nil {
				cb(&clip)
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	l.server = &http.Server{
		Addr:    fmt.Sprintf(":%d", TransferPort),
		Handler: mux,
	}
	_ = l.server.ListenAndServe()
}

func (l *LanTransport) runBeaconSender() {
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{
		IP:   net.IPv4bcast,
		Port: DiscoveryPort,
	})
	if err != nil {
		return
	}
	defer conn.Close()

	payload, _ := json.Marshal(map[string]interface{}{
		"magic":       MagicBeacon,
		"device_id":   l.deviceID,
		"device_name": l.deviceName,
		"port":        TransferPort,
	})

	for {
		l.mu.Lock()
		running := l.running
		l.mu.Unlock()
		if !running {
			break
		}

		_, _ = conn.Write(payload)
		time.Sleep(5 * time.Second)
	}
}

func (l *LanTransport) runBeaconListener() {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{
		IP:   net.IPv4zero,
		Port: DiscoveryPort,
	})
	if err != nil {
		return
	}
	defer conn.Close()

	buf := make([]byte, 2048)
	for {
		l.mu.Lock()
		running := l.running
		l.mu.Unlock()
		if !running {
			break
		}

		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}

		var msg struct {
			Magic      string `json:"magic"`
			DeviceID   string `json:"device_id"`
			DeviceName string `json:"device_name"`
			Port       int    `json:"port"`
		}
		if err := json.Unmarshal(buf[:n], &msg); err == nil {
			if msg.Magic == MagicBeacon && msg.DeviceID != l.deviceID {
				l.mu.Lock()
				l.peers[msg.DeviceID] = &peerInfo{
					IP:       remoteAddr.IP.String(),
					Port:     msg.Port,
					LastSeen: time.Now(),
				}

				// Prune stale peers (idle > 20s)
				now := time.Now()
				for id, p := range l.peers {
					if now.Sub(p.LastSeen) > 20*time.Second {
						delete(l.peers, id)
					}
				}
				l.mu.Unlock()
			}
		}
	}
}
