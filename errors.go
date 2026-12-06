package relay

import (
	"errors"
	"strings"
)

// Sentinel errors. Every error returned by this package is an *OpError
// wrapping one of these or a context error; test with errors.Is. The one
// exception is an error returned by a WalkSessions callback, which is
// returned unchanged.
var (
	// ErrClosed is returned by operations on a closed Client.
	ErrClosed = errors.New("relay client is closed")

	// ErrUnsupportedPlatform is returned on platforms without the native
	// implementation (anything but FreeBSD with cgo).
	ErrUnsupportedPlatform = errors.New("unsupported platform")

	// ErrUnsupportedOperation is returned for operations the supported
	// relayd release does not provide (for example routers on FreeBSD).
	ErrUnsupportedOperation = errors.New("unsupported operation")

	// ErrIncompatibleABI is returned when an ABI profile other than the one
	// compiled into this library is requested.
	ErrIncompatibleABI = errors.New("incompatible relayd ABI")

	// ErrInvalidArgument is returned for an invalid option or argument.
	// Nothing is sent to relayd.
	ErrInvalidArgument = errors.New("invalid argument")

	// ErrNotFound is returned when a name reference matches no object.
	ErrNotFound = errors.New("object not found")

	// ErrAmbiguousReference is returned when a name reference matches more
	// than one object. Pass an ID (or a table name for hosts) instead.
	ErrAmbiguousReference = errors.New("ambiguous object reference")

	// ErrPermissionDenied is returned when the control socket cannot be
	// opened because of its permissions.
	ErrPermissionDenied = errors.New("permission denied")

	// ErrProtocol is returned when relayd sends a message that is malformed,
	// has an unexpected size or type, or carries file descriptors. The
	// connection is discarded.
	ErrProtocol = errors.New("invalid protocol message")

	// ErrDisconnected is returned when relayd is not running, the socket is
	// missing, or the connection was closed during an exchange.
	ErrDisconnected = errors.New("daemon disconnected")

	// ErrConfigurationConflict is reserved for configuration deployment.
	ErrConfigurationConflict = errors.New("configuration revision conflict")

	// ErrEventOverflow is reserved for event monitoring.
	ErrEventOverflow = errors.New("event buffer overflow")

	// ErrOutcomeUnknown is returned when a mutating request was sent but its
	// reply was lost (disconnect, cancellation, timeout). The change may or
	// may not have been applied; inspect the state with Summary.
	ErrOutcomeUnknown = errors.New("operation outcome unknown")

	// ErrRejected is returned when relayd answers a request with failure:
	// the object does not exist in the daemon or cannot be changed (for
	// example a host that is a child of a parent host).
	ErrRejected = errors.New("request rejected by daemon")
)

// OpError describes a failed operation.
type OpError struct {
	// Operation is the operation name, for example "disable-host".
	Operation string
	// Object identifies the target object, if any.
	Object string
	// Message adds human-readable context, if any.
	Message string
	// Err is the underlying error, usually one of the sentinels.
	Err error
}

// Error implements error.
func (e *OpError) Error() string {
	var b strings.Builder
	b.WriteString("relay: ")
	b.WriteString(e.Operation)
	if e.Object != "" {
		b.WriteString(" ")
		b.WriteString(e.Object)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

// Unwrap returns the underlying error.
func (e *OpError) Unwrap() error { return e.Err }
