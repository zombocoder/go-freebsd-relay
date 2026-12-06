package protocol

import (
	"context"

	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// WalkSessions requests the active sessions and calls fn for each. If fn
// returns an error, the remaining sessions are read and discarded so the
// connection stays usable, and fn's error is returned. If fn panics, the
// Conn is broken (the reply is only partly read) and the panic continues.
func (c *Conn) WalkSessions(ctx context.Context, fn func(wire.Session) error) error {
	if err := c.send(ctx, wire.CtlSession, nil); err != nil {
		return err
	}
	var fnErr error
	done := false
	defer func() {
		if !done && !c.broken {
			_ = c.fail(nil) // fn panicked mid-stream
		}
	}()
	for {
		m, err := c.recv(ctx)
		if err != nil {
			return err
		}
		switch m.Type {
		case wire.CtlEnd:
			done = true
			return fnErr
		case wire.CtlSession:
			s, err := c.d.Session(m.Data)
			if err != nil {
				return c.decodeFailed(err)
			}
			if fnErr == nil {
				fnErr = fn(s)
			}
		default:
			return c.unexpected(m, "sessions")
		}
	}
}
