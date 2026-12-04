package relay

import (
	"fmt"
	"net/netip"
	"time"
)

// HostState is a host's health-check state. The values equal relayd's
// enum host_status.
type HostState int8

// Host states.
const (
	// HostDown means the last health checks failed.
	HostDown HostState = -1
	// HostUnknown means the host has not been checked yet, or is disabled.
	HostUnknown HostState = 0
	// HostUp means the host passes its health checks.
	HostUp HostState = 1
)

// String returns "up", "down" or "unknown".
func (s HostState) String() string {
	switch s {
	case HostUp:
		return "up"
	case HostDown:
		return "down"
	default:
		return "unknown"
	}
}

// HealthError is relayd's code for the result of the last health check
// (enum host_error, HCE_*).
type HealthError uint16

// healthErrorName maps a code to relayd's description. It is set by the
// native implementation; nil elsewhere.
var healthErrorName func(uint16) string

// String returns relayd's description of the code, for example
// "tcp connect failed".
func (e HealthError) String() string {
	if healthErrorName != nil {
		return healthErrorName(uint16(e))
	}
	return fmt.Sprintf("error %d", uint16(e))
}

// CheckType is a table's health-check method (relayd enum table_check).
type CheckType int

// Health-check methods.
const (
	CheckNone CheckType = iota
	CheckICMP
	CheckTCP
	CheckHTTPCode
	CheckHTTPDigest
	CheckBinSendExpect
	CheckSendExpect
	CheckScript
)

var checkTypeNames = [...]string{"none", "icmp", "tcp", "http code", "http digest", "send expect", "send expect", "script"}

// String returns the name relayd uses for the check method.
func (c CheckType) String() string {
	if c < 0 || int(c) >= len(checkTypeNames) {
		return "invalid"
	}
	return checkTypeNames[c]
}

// HealthStatus holds the health-check counters relayd keeps for a host.
// relayd does not record check times, latency or error text.
type HealthStatus struct {
	// CheckCount is the number of completed checks since the host was last
	// enabled or the configuration was loaded.
	CheckCount uint64
	// UpCount is how many of those checks succeeded.
	UpCount uint64
	// RetryCount is the current retry counter.
	RetryCount int
	// Error is the result code of the last check.
	Error HealthError
}

// Availability returns UpCount/CheckCount. ok is false when no check has
// completed yet.
func (h HealthStatus) Availability() (ratio float64, ok bool) {
	if h.CheckCount == 0 {
		return 0, false
	}
	return float64(h.UpCount) / float64(h.CheckCount), true
}

// Host is a backend host in a relayd table. IDs are assigned by relayd and
// change when the configuration is reloaded.
type Host struct {
	ID uint32
	// ParentID is non-zero for hosts that follow another host's state
	// ("parent" in relayd.conf); relayd refuses to toggle those.
	ParentID uint32
	TableID  uint32
	Name     string
	Address  netip.Addr
	State    HostState
	// Disabled is the administrative state, independent of State.
	Disabled bool
	Health   HealthStatus
}

// Table is a relayd table of hosts. Name is relayd's name for the table
// instance, "<name>:<port>" for tables relays and redirects forward to.
type Table struct {
	ID       uint32
	Name     string
	Port     uint16
	Check    CheckType
	Disabled bool
	// Hosts lists the table's hosts. relayd does not report the hosts of a
	// disabled table; then Hosts is empty and HostsKnown is false.
	Hosts []Host
	// HostsUp is relayd's count of hosts that are up.
	HostsUp    int
	HostsKnown bool
}

// HostsDown returns the number of hosts that are not up. ok is false when
// the hosts are unknown (the table is disabled).
func (t Table) HostsDown() (n int, ok bool) {
	if !t.HostsKnown {
		return 0, false
	}
	return len(t.Hosts) - t.HostsUp, true
}

// StatCounters are relayd's native statistics for a relay process or a
// redirect. Total is cumulative; Avg/Last cover the current statistics
// interval, AvgHour/LastHour and AvgDay/LastDay the current hour and day.
// relayd keeps no byte counters.
type StatCounters struct {
	Total    uint64
	Interval time.Duration
	Avg      uint32
	Last     uint32
	AvgHour  uint32
	LastHour uint32
	AvgDay   uint32
	LastDay  uint32
}

// RelayStats are a relay's statistics: one entry per relay process
// (relayd "prefork") and their sum.
type RelayStats struct {
	Total      StatCounters
	PerProcess []StatCounters
}

// Relay is a relayd relay (layer 7 proxy).
type Relay struct {
	ID       uint32
	Name     string
	Disabled bool
	// Listener is the relay's listen address and port.
	Listener netip.AddrPort
	// TableIDs are the tables the relay forwards to, in relayd's order.
	TableIDs []uint32
	Stats    RelayStats
}

// Redirect is a relayd redirection (pf-based, layer 3).
type Redirect struct {
	ID            uint32
	Name          string
	Disabled      bool
	Port          uint16
	TableID       uint32
	BackupTableID uint32
	// Stats is nil when the redirect is disabled (relayd omits them).
	Stats *StatCounters
}

// Router is a relayd router. Routers are not supported by relayd on
// FreeBSD; the type exists for API completeness.
type Router struct {
	ID   uint32
	Name string
}

// Session is an active relay connection.
type Session struct {
	ID      uint32
	RelayID uint32
	// Source is the client side, Destination the backend side, Local the
	// relay's local address of the client connection.
	Source      netip.AddrPort
	Destination netip.AddrPort
	Local       netip.AddrPort
	// Age is the time since the session started, Idle the time since its
	// last activity.
	Age  time.Duration
	Idle time.Duration
	// PID is the relay process serving the session.
	PID  int
	Done bool
}

// Summary is relayd's runtime state as reported by one summary request.
// It is consistent per object but is not an atomic daemon-wide snapshot.
type Summary struct {
	Hosts       []Host
	Tables      []Table
	Relays      []Relay
	Redirects   []Redirect
	CollectedAt time.Time
}

// Statistics are the relay and redirect statistics, keyed by ID.
type Statistics struct {
	CollectedAt time.Time
	Relays      map[uint32]RelayStats
	Redirects   map[uint32]StatCounters
}

// HostRef selects a host by ID, or by name optionally restricted to a
// table (matched like TableRef.Name). A host listed in a table used by
// several relays exists once per table copy, with different IDs.
type HostRef struct {
	ID    *uint32
	Name  string
	Table string
}

// TableRef selects a table by ID or name. relayd names the copy of a
// table used by a relay or redirect "<name>:<port>"; Name matches either
// that full name or just "<name>" (ambiguous if the table is used with
// several ports).
type TableRef struct {
	ID   *uint32
	Name string
}

// RedirectRef selects a redirect by ID or name.
type RedirectRef struct {
	ID   *uint32
	Name string
}
