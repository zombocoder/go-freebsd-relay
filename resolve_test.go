package relay

import (
	"errors"
	"testing"

	"github.com/zombocoder/go-freebsd-relay/internal/testutil"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

func TestResolveHostAmbiguous(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	if err := c.DisableHost(bg, HostRef{Name: "web1"}); !errors.Is(err, ErrAmbiguousReference) {
		t.Fatalf("err = %v", err)
	}
	if err := c.DisableHost(bg, HostRef{Name: "web1", Table: "t2"}); err != nil {
		t.Fatal(err)
	}
	s := d.sent()
	last := s[len(s)-1]
	if last.Type != wire.CtlHostDisable || testutil.CtlID(last.Data) != 12 {
		t.Fatalf("last = %+v", last)
	}
}

func TestResolveNotFound(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	if err := c.EnableHost(bg, HostRef{Name: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("host: %v", err)
	}
	if err := c.EnableTable(bg, TableRef{Name: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("table: %v", err)
	}
	if err := c.EnableRedirect(bg, RedirectRef{Name: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redirect: %v", err)
	}
	if err := c.EnableHost(bg, HostRef{}); err == nil {
		t.Fatal("empty ref: want error")
	}
}

func TestLookups(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	h, err := c.Host(bg, HostRef{Name: "web2"})
	if err != nil || h.ID != 11 {
		t.Fatalf("host: %v %+v", err, h)
	}
	id := uint32(12)
	if h, err := c.Host(bg, HostRef{ID: &id}); err != nil || h.TableID != 2 {
		t.Fatalf("host by id: %v %+v", err, h)
	}
	missing := uint32(999)
	if _, err := c.Host(bg, HostRef{ID: &missing}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing id: %v", err)
	}
	tb, err := c.Table(bg, TableRef{Name: "t2"})
	if err != nil || tb.ID != 2 || len(tb.Hosts) != 1 {
		t.Fatalf("table: %v %+v", err, tb)
	}
	r, err := c.Relay(bg, "r2")
	if err != nil || r.ID != 6 {
		t.Fatalf("relay: %v %+v", err, r)
	}
	if _, err := c.Relay(bg, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("relay nope: %v", err)
	}
	hs, _ := c.Hosts(bg)
	ts, _ := c.Tables(bg)
	rs, _ := c.Relays(bg)
	rd, _ := c.Redirects(bg)
	if len(hs) != 3 || len(ts) != 3 || len(rs) != 3 || len(rd) != 0 {
		t.Fatalf("%d %d %d %d", len(hs), len(ts), len(rs), len(rd))
	}
	st, err := c.Statistics(bg)
	if err != nil || st.Relays[5].Total.Total != 7 || len(st.Redirects) != 0 {
		t.Fatalf("stats: %v %+v", err, st)
	}
}

func TestDisabledTableHostNotFoundMessage(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	err := d.client(t).EnableHost(bg, HostRef{Name: "ghost"})
	var oe *OpError
	if !errors.As(err, &oe) || oe.Message == "" {
		t.Fatalf("err = %v", err)
	}
}

// relayd names the per-port copies of a table "<name>:<port>".
func TestTableBaseNameMatching(t *testing.T) {
	s := &Summary{
		Tables: []Table{{ID: 1, Name: "web:80"}, {ID: 2, Name: "web:443"}, {ID: 3, Name: "api:8080"}, {ID: 4, Name: "odd:name"}},
		Hosts:  []Host{{ID: 10, TableID: 3, Name: "h"}, {ID: 11, TableID: 1, Name: "h"}},
	}
	if tb, err := resolveTable(s, TableRef{Name: "api"}, "x"); err != nil || tb.ID != 3 {
		t.Fatalf("base name: %v %+v", err, tb)
	}
	if tb, err := resolveTable(s, TableRef{Name: "web:443"}, "x"); err != nil || tb.ID != 2 {
		t.Fatalf("exact name: %v %+v", err, tb)
	}
	if _, err := resolveTable(s, TableRef{Name: "web"}, "x"); !errors.Is(err, ErrAmbiguousReference) {
		t.Fatalf("two ports: %v", err)
	}
	if _, err := resolveTable(s, TableRef{Name: "odd"}, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-numeric suffix is not a port: %v", err)
	}
	colon := &Summary{Tables: []Table{{ID: 7, Name: "a:b:80"}}}
	if tb, err := resolveTable(colon, TableRef{Name: "a:b"}, "x"); err != nil || tb.ID != 7 {
		t.Fatalf("base name containing ':': %v %+v", err, tb)
	}
	if _, err := resolveTable(colon, TableRef{Name: "a"}, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("prefix before an inner ':' is not a base name: %v", err)
	}
	if h, err := resolveHost(s, HostRef{Name: "h", Table: "api"}, "x"); err != nil || h.ID != 10 {
		t.Fatalf("host in base-named table: %v %+v", err, h)
	}
}
