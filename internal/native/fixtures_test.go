//go:build freebsd && cgo

package native

import (
	"bytes"
	"context"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/protocol"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// replay returns a protocol.Conn whose peer answers with a captured reply.
func replay(t *testing.T, name string) *protocol.Conn {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "captures", name+".bin"))
	if err != nil {
		t.Fatal(err)
	}
	m, tr := transport.NewMock()
	r := imsg.NewReader(bytes.NewReader(raw))
	for {
		msg, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		m.Reply(msg)
	}
	return protocol.NewConn(tr, New())
}

func TestFixtureSummary(t *testing.T) {
	s, err := replay(t, "summary").Summary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var relays []string
	for _, r := range s.Relays {
		relays = append(relays, r.Relay.Name)
		if len(r.Stats) != 2 || len(r.TableIDs) != 1 {
			t.Errorf("relay %s: stats=%d tables=%v", r.Relay.Name, len(r.Stats), r.TableIDs)
		}
	}
	if len(relays) != 3 || relays[0] != "r1" || relays[2] != "r3" {
		t.Fatalf("relays = %v", relays)
	}
	if s.Relays[0].Relay.Addr != netip.MustParseAddrPort("10.250.0.1:18080") {
		t.Errorf("r1 listener = %v", s.Relays[0].Relay.Addr)
	}
	names := map[string]wire.Table{}
	for _, tb := range s.Tables {
		names[tb.Name] = tb
	}
	for _, n := range []string{"t1:18081", "t2:18081", "tdead:18081"} {
		if tb, ok := names[n]; !ok || tb.Port != 18081 || tb.Check != 2 {
			t.Errorf("table %s = %+v (present %v)", n, tb, ok)
		}
	}
	if len(s.Hosts) != 4 {
		t.Fatalf("hosts = %d", len(s.Hosts))
	}
	for _, h := range s.Hosts {
		switch h.Name {
		case "10.250.0.4":
			if h.Up != -1 || h.CheckCnt == 0 {
				t.Errorf("dead host = %+v", h)
			}
		default:
			if h.Up != 1 || h.Addr.String() != h.Name {
				t.Errorf("host = %+v", h)
			}
		}
	}
}

func TestFixtureSessions(t *testing.T) {
	var got []wire.Session
	err := replay(t, "sessions").WalkSessions(context.Background(), func(s wire.Session) error {
		got = append(got, s)
		return nil
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %d", err, len(got))
	}
	for _, s := range got {
		if s.Out.Port() != 18081 || s.In.Addr() != netip.MustParseAddr("10.250.0.1") || s.PID <= 0 || s.StartMono <= 0 {
			t.Errorf("session = %+v", s)
		}
	}
}

func TestFixtureCommands(t *testing.T) {
	ctx := context.Background()
	if r, err := replay(t, "poll-ok").Command(ctx, wire.CtlPoll, nil); err != nil || r != protocol.ResultOK {
		t.Fatalf("poll: %v %v", r, err)
	}
	if r, err := replay(t, "host-disable-fail").Command(ctx, wire.CtlHostDisable, New().EncodeCtlID(999999)); err != nil || r != protocol.ResultFail {
		t.Fatalf("fail: %v %v", r, err)
	}
}
