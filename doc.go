// Package relay controls the FreeBSD relayd daemon through its control
// socket (/var/run/relayd.sock) using relayd's native imsg protocol.
//
// It does not run relayctl or parse its output. Every operation is a
// request/response exchange on a Unix domain socket; the raw C structures
// relayd sends are decoded by a small cgo shim compiled against the
// vendored headers of the exact relayd release this module supports (see
// DefaultABIProfile and docs/compatibility.md).
//
// The native implementation requires FreeBSD and cgo. On other platforms
// the package compiles, and Open returns ErrUnsupportedPlatform.
//
// A Client is safe for concurrent use. Requests on one client are
// serialized, because relayd's control protocol does not correlate
// requests and responses and closes connections that pipeline them.
package relay
