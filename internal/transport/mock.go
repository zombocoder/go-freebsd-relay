package transport

import (
	"context"
	"io"
	"sync"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
)

// Mock is the test-side handle of an in-memory Transport.
type Mock struct {
	mu      sync.Mutex
	sent    []imsg.Message
	replies chan imsg.Message
	closed  chan struct{}
	once    sync.Once
	// OnSend, if set, is called (without locks held) after every Send.
	OnSend func(imsg.Message)
	// OnReceive, if set, is called with every message Receive delivers.
	OnReceive func(imsg.Message)
}

// NewMock returns a mock and the Transport side of it.
func NewMock() (*Mock, Transport) {
	m := &Mock{replies: make(chan imsg.Message, 4096), closed: make(chan struct{})}
	return m, mockTransport{m}
}

// Reply queues messages for Receive.
func (m *Mock) Reply(msgs ...imsg.Message) {
	for _, msg := range msgs {
		msg.Len = uint16(imsg.HeaderSize + len(msg.Data))
		m.replies <- msg
	}
}

// CloseRemote simulates the peer closing the connection: queued replies
// are still delivered, then Receive returns io.EOF and Send fails.
func (m *Mock) CloseRemote() { m.once.Do(func() { close(m.closed) }) }

// Sent returns a copy of the messages sent so far.
func (m *Mock) Sent() []imsg.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]imsg.Message(nil), m.sent...)
}

type mockTransport struct{ m *Mock }

func (t mockTransport) Send(ctx context.Context, msg imsg.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-t.m.closed:
		return io.ErrClosedPipe
	default:
	}
	msg.Len = uint16(imsg.HeaderSize + len(msg.Data))
	msg.Data = append([]byte(nil), msg.Data...)
	t.m.mu.Lock()
	t.m.sent = append(t.m.sent, msg)
	t.m.mu.Unlock()
	if t.m.OnSend != nil {
		t.m.OnSend(msg)
	}
	return nil
}

func (t mockTransport) Receive(ctx context.Context) (imsg.Message, error) {
	select {
	case msg := <-t.m.replies:
		return t.m.delivered(msg), nil
	default:
	}
	select {
	case msg := <-t.m.replies:
		return t.m.delivered(msg), nil
	case <-t.m.closed:
		return imsg.Message{}, io.EOF
	case <-ctx.Done():
		return imsg.Message{}, ctx.Err()
	}
}

func (t mockTransport) Close() error {
	t.m.CloseRemote()
	return nil
}

func (m *Mock) delivered(msg imsg.Message) imsg.Message {
	if m.OnReceive != nil {
		m.OnReceive(msg)
	}
	return msg
}
