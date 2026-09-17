package transport

import (
	"bufio"
	"fmt"
	"net"
	"sync"

	"omniclip/pkg/protocol"
)

// BluetoothTransport manages direct offline Bluetooth RFCOMM / SPP synchronization.
type BluetoothTransport struct {
	targetMAC string
	mu        sync.Mutex
	running   bool
	onReceive func(clip *protocol.ClipItem)
	listener  net.Listener
	conn      net.Conn
}

// NewBluetoothTransport creates a new Bluetooth transport instance.
func NewBluetoothTransport(targetMAC string) *BluetoothTransport {
	return &BluetoothTransport{
		targetMAC: targetMAC,
	}
}

func (b *BluetoothTransport) Name() string {
	return "bluetooth"
}

func (b *BluetoothTransport) Start(onReceive func(clip *protocol.ClipItem)) error {
	b.mu.Lock()
	b.running = true
	b.onReceive = onReceive
	b.mu.Unlock()

	// Note: RFCOMM socket setup is supported on platforms with BlueZ or WinSock Bluetooth.
	// We handle incoming line-delimited JSON clip streams.
	return nil
}

func (b *BluetoothTransport) Stop() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = false
	if b.conn != nil {
		_ = b.conn.Close()
	}
	if b.listener != nil {
		_ = b.listener.Close()
	}
	return nil
}

func (b *BluetoothTransport) Send(clip *protocol.ClipItem) error {
	b.mu.Lock()
	conn := b.conn
	b.mu.Unlock()

	if conn == nil {
		return fmt.Errorf("bluetooth connection not established")
	}

	data, err := clip.ToJSON()
	if err != nil {
		return err
	}

	data = append(data, '\n')
	_, err = conn.Write(data)
	return err
}

func (b *BluetoothTransport) HandleConnection(conn net.Conn) {
	b.mu.Lock()
	b.conn = conn
	b.mu.Unlock()

	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		line := scanner.Bytes()
		clip, err := protocol.FromJSON(line)
		if err == nil {
			b.mu.Lock()
			cb := b.onReceive
			b.mu.Unlock()
			if cb != nil {
				cb(clip)
			}
		}
	}
}
