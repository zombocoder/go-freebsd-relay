// Package transport carries imsg messages over relayd's control socket.
package transport

import (
	"context"
	"errors"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
)

// ErrFDPassed is returned when the peer sends file descriptors. They are
// closed; relayd's control protocol never passes descriptors to clients.
var ErrFDPassed = errors.New("transport: unexpected file descriptor")

// Transport sends and receives framed imsg messages. It is not safe for
// concurrent use.
type Transport interface {
	// Send writes one message. The header length is computed from Data.
	Send(ctx context.Context, m imsg.Message) error
	// Receive reads one message.
	Receive(ctx context.Context) (imsg.Message, error)
	// Close closes the connection.
	Close() error
}
