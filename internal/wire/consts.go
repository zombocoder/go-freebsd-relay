// Package wire holds relayd control-protocol constants and the decoded,
// platform-independent forms of relayd's control structures.
//
// The values here mirror the vendored relayd headers; internal/native
// checks every one of them against the C definitions at compile time.
package wire

// Message types (relayd enum imsg_type, FreeBSD build).
const (
	CtlOK           uint32 = 1
	CtlFail         uint32 = 2
	CtlVerbose      uint32 = 3
	CtlEnd          uint32 = 5
	CtlRdr          uint32 = 6
	CtlTable        uint32 = 7
	CtlHost         uint32 = 8
	CtlRelay        uint32 = 9
	CtlSession      uint32 = 10
	CtlShowSum      uint32 = 16
	CtlRdrEnable    uint32 = 17
	CtlRdrDisable   uint32 = 18
	CtlTableEnable  uint32 = 19
	CtlTableDisable uint32 = 20
	CtlHostEnable   uint32 = 21
	CtlHostDisable  uint32 = 22
	CtlReload       uint32 = 25
	CtlPoll         uint32 = 27
	CtlNotify       uint32 = 28
	CtlRdrStats     uint32 = 29
	CtlRelayStats   uint32 = 30
)

// Payload sizes (sizeof of the C structures, amd64).
const (
	SizeCtlID      = 68
	SizeHost       = 720
	SizeTable      = 1672
	SizeRdr        = 256
	SizeRelay      = 2968
	SizeStats      = 56
	ProcMax        = 32 // PROC_MAX_INSTANCES
	SizeRelayStats = SizeStats * (ProcMax + 1)
	SizeSession    = 1000
	SizeVerbose    = 4 // int
	MaxNameSize    = 64
)

// Flag and sentinel values.
const (
	FlagDisable uint32 = 0x1        // F_DISABLE
	EmptyID     uint32 = ^uint32(0) // EMPTY_ID
)
