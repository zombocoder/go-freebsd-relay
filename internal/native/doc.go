// Package native decodes the raw C structures relayd sends on its control
// socket. It is the only package that uses cgo; it is compiled against the
// vendored relayd headers in third_party/relayd and is available only on
// FreeBSD with cgo enabled.
package native
