package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"omniclip/pkg/clipboard"
	"omniclip/pkg/crypto"
	"omniclip/pkg/protocol"
	"omniclip/pkg/transport"
)

type Config struct {
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name"`
	Mode           string `json:"mode"` // "lan", "server", "bluetooth"
	E2EEPassphrase string `json:"e2ee_passphrase"`
	ServerURL      string `json:"server_url"`
	ServerToken    string `json:"server_token"`
	BluetoothMAC   string `json:"bluetooth_mac"`
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		// Return default configuration
		hostname, _ := os.Hostname()
		return &Config{
			DeviceID:       fmt.Sprintf("pc_%d", time.Now().Unix()),
			DeviceName:     hostname,
			Mode:           "lan",
			E2EEPassphrase: "change_me_to_your_secure_password",
			ServerURL:      "http://localhost:8080",
		}, nil
	}
	var cfg Config
	err = json.Unmarshal(data, &cfg)
	return &cfg, err
}

func main() {
	configPath := flag.String("config", "config.json", "Path to config file")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	log.Printf("Starting OmniClip Desktop Client [%s] in mode: %s", cfg.DeviceName, cfg.Mode)

	// 1. Initialize E2EE Security
	e2ee := crypto.NewE2EESecurity(cfg.E2EEPassphrase)

	// 2. Initialize Native Clipboard with Win+V support and memory optimization
	clipMgr := clipboard.New()

	// 3. Initialize Selected Transport
	var activeTransport transport.Transport
	switch cfg.Mode {
	case "server":
		activeTransport = transport.NewServerTransport(cfg.ServerURL, cfg.ServerToken)
	case "bluetooth":
		activeTransport = transport.NewBluetoothTransport(cfg.BluetoothMAC)
	default:
		activeTransport = transport.NewLanTransport(cfg.DeviceID, cfg.DeviceName)
	}

	var lastProcessedHash string

	// 4. Handle incoming clips from other devices (Phone -> PC)
	err = activeTransport.Start(func(item *protocol.ClipItem) {
		if item.DeviceID == cfg.DeviceID {
			return // Ignore our own echoes
		}

		plainText, err := e2ee.Decrypt(item.EncryptedPayload)
		if err != nil {
			log.Printf("Failed to decrypt clip from %s: %v", item.DeviceName, err)
			return
		}

		currentHash := protocol.ComputeHash(plainText)
		if currentHash == lastProcessedHash {
			return // Suppress duplicates
		}
		lastProcessedHash = currentHash

		log.Printf("Received clip from [%s] (%s): %q", item.DeviceName, item.ContentType, plainText)

		// Set to clipboard (Automatically updates Windows 10/11 native Win+V history)
		if err := clipMgr.SetText(plainText); err != nil {
			log.Printf("Error writing to system clipboard: %v", err)
		}
	})
	if err != nil {
		log.Fatalf("Failed to start transport: %v", err)
	}

	// 5. Handle local clipboard changes (PC -> Phone)
	err = clipMgr.StartListener(func(copiedText string) {
		currentHash := protocol.ComputeHash(copiedText)
		if currentHash == lastProcessedHash {
			return
		}
		lastProcessedHash = currentHash

		encrypted, err := e2ee.Encrypt(copiedText)
		if err != nil {
			log.Printf("Failed to encrypt clipboard text: %v", err)
			return
		}

		item := protocol.ClipItem{
			ID:               fmt.Sprintf("%d", time.Now().UnixNano()),
			DeviceID:         cfg.DeviceID,
			DeviceName:       cfg.DeviceName,
			Timestamp:        time.Now(),
			EncryptedPayload: encrypted,
			ContentHash:      currentHash,
			ContentType:      protocol.DetectContentType(copiedText),
			Transport:        activeTransport.Name(),
		}

		log.Printf("Local copy detected -> broadcasting to %s...", activeTransport.Name())
		if err := activeTransport.Send(&item); err != nil {
			log.Printf("Warning: failed to send clip: %v", err)
		}
	})
	if err != nil {
		log.Fatalf("Failed to start clipboard listener: %v", err)
	}

	// Initial memory trim
	clipMgr.TrimMemory()

	log.Println("OmniClip is running. Press Win+V on Windows to view history. Terminate with Ctrl+C.")

	// Wait for OS termination signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down OmniClip gracefully...")
	clipMgr.StopListener()
	_ = activeTransport.Stop()
}
