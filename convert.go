package relay

import (
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/protocol"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

func convertHost(h wire.Host) Host {
	return Host{
		ID: h.ID, ParentID: h.ParentID, TableID: h.TableID,
		Name: h.Name, Address: h.Addr,
		State:    HostState(h.Up),
		Disabled: h.Flags&wire.FlagDisable != 0,
		Health: HealthStatus{
			CheckCount: h.CheckCnt, UpCount: h.UpCnt,
			RetryCount: int(h.RetryCnt), Error: HealthError(h.HE),
		},
	}
}

func convertStats(s wire.Stats) StatCounters {
	return StatCounters{
		Total: s.Cnt, Interval: s.Interval,
		Avg: s.Avg, Last: s.Last,
		AvgHour: s.AvgHour, LastHour: s.LastHour,
		AvgDay: s.AvgDay, LastDay: s.LastDay,
	}
}

func convertRelayStats(st []wire.Stats) RelayStats {
	rs := RelayStats{PerProcess: make([]StatCounters, 0, len(st))}
	for _, s := range st {
		c := convertStats(s)
		rs.PerProcess = append(rs.PerProcess, c)
		// A process that has not reported yet has interval 0.
		if c.Interval > rs.Total.Interval {
			rs.Total.Interval = c.Interval
		}
		rs.Total.Total += c.Total
		rs.Total.Avg += c.Avg
		rs.Total.Last += c.Last
		rs.Total.AvgHour += c.AvgHour
		rs.Total.LastHour += c.LastHour
		rs.Total.AvgDay += c.AvgDay
		rs.Total.LastDay += c.LastDay
	}
	return rs
}

func convertSummary(raw protocol.RawSummary) *Summary {
	// Empty results are empty slices, so they encode as [] rather than null.
	s := &Summary{CollectedAt: now(), Hosts: []Host{}, Tables: []Table{}, Relays: []Relay{}, Redirects: []Redirect{}}
	hostsByTable := map[uint32][]Host{}
	for _, wh := range raw.Hosts {
		h := convertHost(wh)
		s.Hosts = append(s.Hosts, h)
		hostsByTable[h.TableID] = append(hostsByTable[h.TableID], h)
	}
	for _, wt := range raw.Tables {
		disabled := wt.Flags&wire.FlagDisable != 0
		hosts := hostsByTable[wt.ID]
		if hosts == nil {
			hosts = []Host{}
		}
		s.Tables = append(s.Tables, Table{
			ID: wt.ID, Name: wt.Name, Port: wt.Port, Check: CheckType(wt.Check),
			Disabled: disabled, Hosts: hosts, HostsUp: int(wt.Up),
			HostsKnown: !disabled,
		})
	}
	for _, e := range raw.Relays {
		s.Relays = append(s.Relays, Relay{
			ID: e.Relay.ID, Name: e.Relay.Name,
			Disabled: e.Relay.Flags&wire.FlagDisable != 0,
			Listener: e.Relay.Addr, TableIDs: append([]uint32{}, e.TableIDs...),
			Stats: convertRelayStats(e.Stats),
		})
	}
	for _, e := range raw.Rdrs {
		r := Redirect{
			ID: e.Rdr.ID, Name: e.Rdr.Name, Disabled: e.Rdr.Flags&wire.FlagDisable != 0,
			Port: e.Rdr.Port, TableID: e.Rdr.TableID, BackupTableID: e.Rdr.BackupID,
		}
		if e.Stats != nil {
			st := convertStats(*e.Stats)
			r.Stats = &st
		}
		s.Redirects = append(s.Redirects, r)
	}
	return s
}

func convertSession(s wire.Session, mono time.Duration) Session {
	age, idle := mono-s.StartMono, mono-s.LastMono
	if age < 0 {
		age = 0
	}
	if idle < 0 {
		idle = 0
	}
	return Session{
		ID: s.ID, RelayID: s.RelayID,
		Source: s.In, Destination: s.Out, Local: s.Local,
		Age: age, Idle: idle, PID: int(s.PID), Done: s.Done,
	}
}
