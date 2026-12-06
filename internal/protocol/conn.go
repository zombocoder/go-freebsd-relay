// Package protocol implements relayd's control-socket exchanges on top of
// a transport and a wire.Decoder.
package protocol

import (
	"context"
	"errors"
	"fmt"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// ErrUnexpected reports a message type that does not belong to the
// current exchange.
var ErrUnexpected = errors.New("protocol: unexpected message")

// SentError wraps an error that happened after the request was written:
// the daemon may have acted on the request.
type SentError struct{ Err error }

func (e *SentError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying error.
func (e *SentError) Unwrap() error { return e.Err }

// SendError wraps a failure to write the request: the daemon did not
// receive a complete request (relayd discards a partial imsg when the
// connection closes), so it cannot have acted on it.
type SendError struct{ Err error }

func (e *SendError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying error.
func (e *SendError) Unwrap() error { return e.Err }

// Conn runs one exchange at a time on a transport. It is not safe for
// concurrent use. After any error that may have left the stream out of
// sync, the Conn is broken: its transport is closed and it must be
// replaced.
type Conn struct {
	t      transport.Transport
	d      wire.Decoder
	broken bool
}

// NewConn returns a Conn using t and d.
func NewConn(t transport.Transport, d wire.Decoder) *Conn { return &Conn{t: t, d: d} }

// Broken reports whether the Conn can no longer be used.
func (c *Conn) Broken() bool { return c.broken }

// Abort closes the transport without touching the Conn's state, so it may
// be called concurrently with an exchange, which then fails. The Conn
// must still be closed by its user.
func (c *Conn) Abort() { _ = c.t.Close() }

// Close closes the transport.
func (c *Conn) Close() error {
	c.broken = true
	return c.t.Close()
}

func (c *Conn) fail(err error) error {
	if !c.broken {
		c.broken = true
		_ = c.t.Close()
	}
	return err
}

func (c *Conn) send(ctx context.Context, typ uint32, payload []byte) error {
	if c.broken {
		return errors.New("protocol: connection is broken")
	}
	err := c.t.Send(ctx, imsg.Message{Header: imsg.Header{Type: typ}, Data: payload})
	if err != nil {
		return c.fail(&SendError{Err: err})
	}
	return nil
}

// recvReply reads one message of a summary or command reply, skipping
// stray IMSG_CTL_SESSION messages: relayd routes late session replies by
// control fd number (pfe.c), so after an abandoned sessions request a new
// connection that reuses the fd may receive them. They never belong to
// these replies. (The late END is dropped by relayd while no request of
// the new connection is waiting.)
func (c *Conn) recvReply(ctx context.Context) (imsg.Message, error) {
	for {
		m, err := c.recv(ctx)
		if err != nil || m.Type != wire.CtlSession {
			return m, err
		}
	}
}

// recv reads one message; failures are SentErrors and break the Conn.
func (c *Conn) recv(ctx context.Context) (imsg.Message, error) {
	m, err := c.t.Receive(ctx)
	if err != nil {
		return m, c.fail(&SentError{Err: err})
	}
	return m, nil
}

// unexpected breaks the Conn for a message outside the exchange.
func (c *Conn) unexpected(m imsg.Message, exchange string) error {
	return c.fail(&SentError{Err: fmt.Errorf("%w: type %d in %s", ErrUnexpected, m.Type, exchange)})
}

// decodeFailed breaks the Conn for an undecodable payload.
func (c *Conn) decodeFailed(err error) error {
	return c.fail(&SentError{Err: err})
}
