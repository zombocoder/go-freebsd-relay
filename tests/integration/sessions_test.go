//go:build integration && freebsd

package integration

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

func TestSessions(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	r1 := mustRelay(t, summary(t, c), "r1")
	conns := dialRelay(t, 18080, 3)
	for _, cn := range conns { // make sure each session is established
		if _, err := cn.Write([]byte("ping")); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 4)
		_ = cn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := cn.Read(buf); err != nil {
			t.Fatalf("echo through relay: %v", err)
		}
	}
	var mine []relay.Session
	waitFor(t, 5*time.Second, "3 sessions", func() bool {
		ss, err := c.Sessions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		mine = mine[:0]
		for _, s := range ss {
			if s.RelayID == r1.ID {
				mine = append(mine, s)
			}
		}
		return len(mine) >= 3
	})
	for _, s := range mine {
		if s.Source.Addr() != netip.MustParseAddr(listenIP) || s.Source.Port() == 0 {
			t.Errorf("source = %v", s.Source)
		}
		if s.Destination.Port() != 18081 {
			t.Errorf("destination = %v", s.Destination)
		}
		if s.Age <= 0 || s.Age > time.Minute || s.PID <= 0 {
			t.Errorf("session = %+v", s)
		}
	}
	stop := errors.New("stop")
	n := 0
	err := c.WalkSessions(ctx, func(relay.Session) error { n++; return stop })
	if !errors.Is(err, stop) || n != 1 {
		t.Fatalf("walk: %v n=%d", err, n)
	}
	summary(t, c) // connection still usable after an aborted walk
}

// relayd's relay processes report statistics to the parent every 60s
// (RELAY_STATINTERVAL), so the counters lag the traffic by up to a minute.
func TestStatistics(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	r1 := mustRelay(t, summary(t, c), "r1")
	conns := dialRelay(t, 18080, 3)
	for _, cn := range conns {
		_, _ = cn.Write([]byte("x"))
	}
	var st *relay.Statistics
	waitFor(t, 80*time.Second, "r1 connection counter", func() bool {
		var err error
		st, err = c.Statistics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return st.Relays[r1.ID].Total.Total >= 3
	})
	rs := st.Relays[r1.ID]
	if len(rs.PerProcess) != 2 {
		t.Errorf("per-process entries = %d, want 2 (prefork 2)", len(rs.PerProcess))
	}
	if rs.Total.Interval != 60*time.Second {
		t.Errorf("interval = %v", rs.Total.Interval)
	}
}
