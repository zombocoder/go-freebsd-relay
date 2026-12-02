//go:build freebsd && cgo && relaytesthelpers

package native

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

func TestDecodeHostFromC(t *testing.T) {
	h, err := New().Host(testHostRaw(false))
	if err != nil {
		t.Fatal(err)
	}
	want := wire.Host{ID: 7, TableID: 3, Name: "web1", Addr: netip.MustParseAddr("10.250.0.1"),
		Up: -1, Flags: wire.FlagDisable, CheckCnt: 4, UpCnt: 3, RetryCnt: 2, HE: 9}
	if h != want {
		t.Fatalf("got  %+v\nwant %+v", h, want)
	}
	h6, err := New().Host(testHostRaw(true))
	if err != nil || h6.Addr != netip.MustParseAddr("fd00::1") {
		t.Fatalf("v6: %v %v", err, h6.Addr)
	}
}

func TestDecodeTableRdrRelay(t *testing.T) {
	d := New()
	tb, err := d.Table(testTableRaw())
	if err != nil || tb != (wire.Table{ID: 3, Name: "t1", Port: 18081, Check: 2, Up: 2}) {
		t.Fatalf("table: %v %+v", err, tb)
	}
	r, err := d.Rdr(testRdrRaw())
	if err != nil || r != (wire.Rdr{ID: 1, Name: "w", Port: 18200, Flags: 1, TableID: 3, BackupID: wire.EmptyID}) {
		t.Fatalf("rdr: %v %+v", err, r)
	}
	rl, err := d.Relay(testRelayRaw())
	if err != nil || rl != (wire.Relay{ID: 5, Name: "r1", Addr: netip.MustParseAddrPort("10.250.0.1:18080")}) {
		t.Fatalf("relay: %v %+v", err, rl)
	}
}

func TestDecodeRelayStats(t *testing.T) {
	st, err := New().RelayStats(testRelayStatsRaw(2))
	if err != nil || len(st) != 2 {
		t.Fatalf("%v %d", err, len(st))
	}
	want := wire.Stats{ID: 5, Proc: 1, Interval: 10 * time.Second, Cnt: 101, Tick: 7, Avg: 1, Last: 2, AvgHour: 3, LastHour: 4, AvgDay: 5, LastDay: 6}
	if st[1] != want {
		t.Fatalf("got %+v", st[1])
	}
	all, _ := New().RelayStats(testRelayStatsRaw(33))
	if len(all) != 33 {
		t.Fatalf("full array: %d", len(all))
	}
	one, err := New().Stats(testRelayStatsRaw(1)[:wire.SizeStats])
	if err != nil || one.Cnt != 100 {
		t.Fatalf("single: %v %+v", err, one)
	}
}

func TestDecodeSession(t *testing.T) {
	s, err := New().Session(testSessionRaw())
	if err != nil {
		t.Fatal(err)
	}
	want := wire.Session{ID: 42, RelayID: 5,
		In:        netip.MustParseAddrPort("10.250.0.9:40000"),
		Out:       netip.MustParseAddrPort("[fd00::2]:18081"),
		Local:     netip.MustParseAddrPort("10.250.0.1:18080"),
		StartMono: 100*time.Second + 500*time.Millisecond, LastMono: 105 * time.Second, PID: 1234}
	if s != want {
		t.Fatalf("got  %+v\nwant %+v", s, want)
	}
}

func TestDecodeWrongLength(t *testing.T) {
	d := New()
	raw := testHostRaw(false)
	for _, b := range [][]byte{raw[:len(raw)-1], append(raw, 0), nil} {
		if _, err := d.Host(b); !errors.Is(err, wire.ErrSize) {
			t.Fatalf("len %d: err = %v, want ErrSize", len(b), err)
		}
	}
	if _, err := d.Session(testSessionRaw()[:10]); !errors.Is(err, wire.ErrSize) {
		t.Fatalf("session: %v", err)
	}
	if _, err := d.RelayStats(nil); !errors.Is(err, wire.ErrSize) {
		t.Fatalf("relay stats: %v", err)
	}
}

func TestEncodeCtlIDAndMisc(t *testing.T) {
	d := New()
	b := d.EncodeCtlID(9)
	if len(b) != wire.SizeCtlID || b[0] != 9 || b[4] != 0 {
		t.Fatalf("ctl_id = %v", b)
	}
	if d.MonoNow() <= 0 {
		t.Fatal("MonoNow")
	}
	if got := d.HealthErrorName(9); got != "tcp connect failed" {
		t.Fatalf("HealthErrorName(9) = %q", got)
	}
}

func FuzzDecodeHost(f *testing.F) {
	f.Add(testHostRaw(false))
	f.Add(testHostRaw(true))
	d := New()
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > wire.SizeHost {
			b = b[:wire.SizeHost]
		}
		b = append(b, make([]byte, wire.SizeHost-len(b))...)
		h, err := d.Host(b)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Name) > 255 {
			t.Fatalf("name too long: %d", len(h.Name))
		}
	})
}
