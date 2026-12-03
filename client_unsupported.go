//go:build !freebsd || !cgo

package relay

import "context"

// Open returns ErrUnsupportedPlatform: the native implementation requires
// FreeBSD and cgo.
func Open(ctx context.Context, opts ...Option) (*Client, error) {
	return nil, &OpError{Operation: "open", Err: ErrUnsupportedPlatform}
}
