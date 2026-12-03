//go:build freebsd && cgo

package relay

import (
	"context"

	"github.com/zombocoder/go-freebsd-relay/internal/native"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
)

func init() {
	healthErrorName = native.New().HealthErrorName
}

// Open connects to relayd's control socket. It fails if the socket is
// missing (ErrDisconnected) or not accessible (ErrPermissionDenied). Open
// does not change any daemon state.
func Open(ctx context.Context, opts ...Option) (*Client, error) {
	o := defaultOptions()
	for _, opt := range opts {
		if err := opt(&o); err != nil {
			return nil, err
		}
	}
	return newClient(ctx, o, transport.Dial, native.New())
}
