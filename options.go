package relay

import (
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"
)

// DefaultSocket is relayd's control socket path. relayd has no option to
// change it, so one daemon serves each host or jail.
const DefaultSocket = "/var/run/relayd.sock"

// DefaultTimeout bounds an operation whose context has no deadline.
const DefaultTimeout = 10 * time.Second

// maxSocketPath is sizeof(sockaddr_un.sun_path) on FreeBSD, minus the NUL.
const maxSocketPath = 103

// Option configures a Client.
type Option func(*clientOptions) error

type clientOptions struct {
	socket  string
	timeout time.Duration
	logger  *slog.Logger
}

func defaultOptions() clientOptions {
	return clientOptions{
		socket:  DefaultSocket,
		timeout: DefaultTimeout,
		logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// WithSocket sets the control socket path. It must be absolute.
func WithSocket(path string) Option {
	return func(o *clientOptions) error {
		if path == "" || !filepath.IsAbs(path) {
			return fmt.Errorf("%w: socket path %q must be absolute", ErrInvalidArgument, path)
		}
		if len(path) > maxSocketPath {
			return fmt.Errorf("%w: socket path longer than %d bytes", ErrInvalidArgument, maxSocketPath)
		}
		o.socket = path
		return nil
	}
}

// WithTimeout sets the timeout applied to operations whose context has no
// deadline. The default is DefaultTimeout.
func WithTimeout(d time.Duration) Option {
	return func(o *clientOptions) error {
		if d <= 0 {
			return fmt.Errorf("%w: timeout must be positive", ErrInvalidArgument)
		}
		o.timeout = d
		return nil
	}
}

// WithLogger sets the logger. The library logs only at Debug level; by
// default nothing is logged.
func WithLogger(l *slog.Logger) Option {
	return func(o *clientOptions) error {
		if l == nil {
			return fmt.Errorf("%w: nil logger", ErrInvalidArgument)
		}
		o.logger = l
		return nil
	}
}

// WithABIProfile asserts the ABI profile the caller expects. Only
// DefaultABIProfile is accepted; anything else fails with
// ErrIncompatibleABI, so a deployment pinned to another relayd release
// fails fast instead of misreading structures.
func WithABIProfile(profile string) Option {
	return func(o *clientOptions) error {
		if profile != DefaultABIProfile {
			return fmt.Errorf("%w: profile %q (supported: %q)", ErrIncompatibleABI, profile, DefaultABIProfile)
		}
		return nil
	}
}

// applyOptions applies opts over the defaults. An invalid option is
// reported as an *OpError of operation "open".
func applyOptions(opts []Option) (clientOptions, error) {
	o := defaultOptions()
	for _, opt := range opts {
		if err := opt(&o); err != nil {
			return o, &OpError{Operation: "open", Err: err}
		}
	}
	return o, nil
}
