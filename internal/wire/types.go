package wire

import (
	"errors"
	"net/netip"
	"time"
)

// ErrSize is returned by decoders for a payload of the wrong length.
var ErrSize = errors.New("wire: payload size mismatch")

// Host is struct host, flattened.
type Host struct {
	ID, ParentID, TableID uint32
	Name                  string
	Addr                  netip.Addr
	Up                    int8
	Flags                 uint32
	CheckCnt, UpCnt       uint64
	RetryCnt              int32
	HE                    uint16
}

// Table is struct table, flattened.
type Table struct {
	ID    uint32
	Name  string
	Port  uint16
	Check int32
	Flags uint32
	Up    int32
}

// Rdr is struct rdr, flattened.
type Rdr struct {
	ID                uint32
	Name              string
	Port              uint16
	Flags             uint32
	TableID, BackupID uint32
}

// Relay is struct relay, flattened.
type Relay struct {
	ID    uint32
	Name  string
	Flags uint32
	Addr  netip.AddrPort
}

// Stats is struct ctl_stats.
type Stats struct {
	ID                uint32
	Proc              int32
	Interval          time.Duration
	Cnt               uint64
	Tick, Avg, Last   uint32
	AvgHour, LastHour uint32
	AvgDay, LastDay   uint32
}

// Session is struct rsession, flattened. StartMono and LastMono are
// CLOCK_MONOTONIC readings taken by relayd.
type Session struct {
	ID, RelayID         uint32
	In, Out, Local      netip.AddrPort
	StartMono, LastMono time.Duration
	PID                 int32
	Done                bool
}
