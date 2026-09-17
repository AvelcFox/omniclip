package transport

import "omniclip/pkg/protocol"

// Transport defines the common interface for clipboard sync mechanisms.
type Transport interface {
	Name() string
	Start(onReceive func(clip *protocol.ClipItem)) error
	Stop() error
	Send(clip *protocol.ClipItem) error
}
