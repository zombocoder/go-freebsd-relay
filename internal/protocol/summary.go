package protocol

import (
	"context"

	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// RdrEntry is a redirect and its statistics (nil when relayd sent none,
// which it does for disabled redirects).
type RdrEntry struct {
	Rdr   wire.Rdr
	Stats *wire.Stats
}

// RelayEntry is a relay, its per-process statistics and the IDs of the
// tables relayd listed under it.
type RelayEntry struct {
	Relay    wire.Relay
	Stats    []wire.Stats
	TableIDs []uint32
}

// RawSummary is the decoded answer to IMSG_CTL_SHOW_SUM. Tables and Hosts
// are deduplicated by ID, keeping arrival order.
type RawSummary struct {
	Rdrs   []RdrEntry
	Relays []RelayEntry
	Tables []wire.Table
	Hosts  []wire.Host
}

// Summary requests relayd's summary.
//
// relayd (pfe.c show()) sends, per redirect: RDR, RDR_STATS (only if
// enabled), TABLE and HOSTs of the main and backup table; then per relay:
// RELAY, RELAY_STATS, and TABLE + HOSTs for each of its tables; then END.
// A TABLE following a RELAY belongs to that relay.
func (c *Conn) Summary(ctx context.Context) (RawSummary, error) {
	var s RawSummary
	if err := c.send(ctx, wire.CtlShowSum, nil); err != nil {
		return s, err
	}
	seenTable := map[uint32]bool{}
	seenHost := map[uint32]bool{}
	var curRdr, curRelay = -1, -1
	for {
		m, err := c.recvReply(ctx)
		if err != nil {
			return RawSummary{}, err
		}
		switch m.Type {
		case wire.CtlEnd:
			return s, nil
		case wire.CtlRdr:
			r, err := c.d.Rdr(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			s.Rdrs = append(s.Rdrs, RdrEntry{Rdr: r})
			curRdr, curRelay = len(s.Rdrs)-1, -1
		case wire.CtlRdrStats:
			if curRdr < 0 || s.Rdrs[curRdr].Stats != nil {
				return RawSummary{}, c.unexpected(m, "summary")
			}
			st, err := c.d.Stats(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			s.Rdrs[curRdr].Stats = &st
		case wire.CtlRelay:
			r, err := c.d.Relay(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			s.Relays = append(s.Relays, RelayEntry{Relay: r})
			curRelay, curRdr = len(s.Relays)-1, -1
		case wire.CtlRelayStats:
			if curRelay < 0 || s.Relays[curRelay].Stats != nil {
				return RawSummary{}, c.unexpected(m, "summary")
			}
			st, err := c.d.RelayStats(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			if st == nil {
				st = []wire.Stats{}
			}
			s.Relays[curRelay].Stats = st
		case wire.CtlTable:
			t, err := c.d.Table(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			if curRelay >= 0 {
				s.Relays[curRelay].TableIDs = append(s.Relays[curRelay].TableIDs, t.ID)
			}
			if !seenTable[t.ID] {
				seenTable[t.ID] = true
				s.Tables = append(s.Tables, t)
			}
		case wire.CtlHost:
			h, err := c.d.Host(m.Data)
			if err != nil {
				return RawSummary{}, c.decodeFailed(err)
			}
			if !seenHost[h.ID] {
				seenHost[h.ID] = true
				s.Hosts = append(s.Hosts, h)
			}
		default:
			return RawSummary{}, c.unexpected(m, "summary")
		}
	}
}
