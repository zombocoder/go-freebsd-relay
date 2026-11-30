// Package imsg implements the framing of OpenBSD's imsg protocol as used by
// relayd's control socket: a 16-byte header in host byte order followed by
// at most MaxSize-HeaderSize bytes of payload.
package imsg

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// HeaderSize is sizeof(struct imsg_hdr).
	HeaderSize = 16
	// MaxSize is MAX_IMSGSIZE: the largest message including its header.
	MaxSize = 16384
)

// ErrMalformed reports a header whose length is out of range.
var ErrMalformed = errors.New("imsg: malformed message")

// Header is struct imsg_hdr.
type Header struct {
	Type   uint32
	Len    uint16 // header + payload
	Flags  uint16
	PeerID uint32
	PID    uint32
}

// Marshal writes h into b[:HeaderSize] in host byte order.
func (h Header) Marshal(b []byte) {
	_ = b[HeaderSize-1]
	binary.NativeEndian.PutUint32(b[0:], h.Type)
	binary.NativeEndian.PutUint16(b[4:], h.Len)
	binary.NativeEndian.PutUint16(b[6:], h.Flags)
	binary.NativeEndian.PutUint32(b[8:], h.PeerID)
	binary.NativeEndian.PutUint32(b[12:], h.PID)
}

// ParseHeader decodes and validates the header at the start of b.
func ParseHeader(b []byte) (Header, error) {
	if len(b) < HeaderSize {
		return Header{}, fmt.Errorf("%w: short header (%d bytes)", ErrMalformed, len(b))
	}
	h := Header{
		Type:   binary.NativeEndian.Uint32(b[0:]),
		Len:    binary.NativeEndian.Uint16(b[4:]),
		Flags:  binary.NativeEndian.Uint16(b[6:]),
		PeerID: binary.NativeEndian.Uint32(b[8:]),
		PID:    binary.NativeEndian.Uint32(b[12:]),
	}
	if h.Len < HeaderSize || int(h.Len) > MaxSize {
		return Header{}, fmt.Errorf("%w: length %d out of range", ErrMalformed, h.Len)
	}
	return h, nil
}

// Message is one framed imsg.
type Message struct {
	Header
	// Data is the payload; it is owned by the receiver.
	Data []byte
}

// Compose frames a message.
func Compose(typ, peerID, pid uint32, payload []byte) ([]byte, error) {
	n := HeaderSize + len(payload)
	if n > MaxSize {
		return nil, fmt.Errorf("imsg: message of %d bytes exceeds %d", n, MaxSize)
	}
	b := make([]byte, n)
	Header{Type: typ, Len: uint16(n), PeerID: peerID, PID: pid}.Marshal(b)
	copy(b[HeaderSize:], payload)
	return b, nil
}
