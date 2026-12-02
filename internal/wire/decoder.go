package wire

import "time"

// Decoder converts raw relayd payloads. Every method fails with an error
// wrapping ErrSize unless the payload has exactly the C structure's size.
type Decoder interface {
	Host(b []byte) (Host, error)
	Table(b []byte) (Table, error)
	Rdr(b []byte) (Rdr, error)
	Relay(b []byte) (Relay, error)
	Stats(b []byte) (Stats, error)
	// RelayStats decodes a relay's per-process statistics array, stopping
	// at the first entry whose ID is EmptyID.
	RelayStats(b []byte) ([]Stats, error)
	Session(b []byte) (Session, error)
	// EncodeCtlID returns a struct ctl_id selecting id (name empty).
	EncodeCtlID(id uint32) []byte
	// MonoNow reads CLOCK_MONOTONIC, the clock of Session times.
	MonoNow() time.Duration
	// HealthErrorName returns relayd's text for a host_error code.
	HealthErrorName(code uint16) string
}
