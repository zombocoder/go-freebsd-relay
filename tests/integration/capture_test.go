//go:build integration && freebsd && capture

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/native"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// TestCapture records relayd's raw replies as protocol fixtures:
//
//	doas env RELAY_TEST_ENABLE_PF=1 go test -tags integration,capture -run TestCapture
//
// Addresses are the harness's test-only 10.250.0.0/24, so the captures
// contain nothing environment-specific.
func TestCapture(t *testing.T) {
	ctx := context.Background()
	c := openClient(t)
	waitFor(t, 10*time.Second, "health checks settled", func() bool {
		s := summary(t, c)
		return hostIn(t, s, "t1", "10.250.0.3").State == relay.HostUp &&
			hostIn(t, s, "tdead", "10.250.0.4").State == relay.HostDown
	})
	conns := dialRelay(t, 18080, 2)
	for _, cn := range conns {
		_, _ = cn.Write([]byte("x"))
	}
	waitFor(t, 5*time.Second, "2 sessions", func() bool {
		ss, _ := c.Sessions(ctx)
		return len(ss) >= 2
	})

	capture(t, "summary", wire.CtlShowSum, nil, wire.CtlEnd)
	capture(t, "sessions", wire.CtlSession, nil, wire.CtlEnd)
	capture(t, "poll-ok", wire.CtlPoll, nil, wire.CtlOK)
	capture(t, "host-disable-fail", wire.CtlHostDisable, native.New().EncodeCtlID(999999), wire.CtlFail)
}

func capture(t *testing.T, name string, req uint32, payload []byte, last uint32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tr, err := transport.Dial(ctx, sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if err := tr.Send(ctx, imsg.Message{Header: imsg.Header{Type: req}, Data: payload}); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	n := 0
	for {
		m, err := tr.Receive(ctx)
		if err != nil {
			t.Fatal(err)
		}
		b, err := imsg.Compose(m.Type, m.PeerID, m.PID, m.Data)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, b...)
		n++
		if m.Type == last {
			break
		}
	}
	dir := filepath.Join(fixtures, "captures")
	if err := os.WriteFile(filepath.Join(dir, name+".bin"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{
		"relayd":    "7.4.2024.01.15-p3",
		"freebsd":   "15.1-RELEASE",
		"arch":      "amd64",
		"profile":   relay.DefaultABIProfile,
		"operation": name,
		"request":   req,
		"messages":  n,
		"config":    "tests/fixtures/relayd-basic.conf",
		"captured":  time.Now().UTC().Format(time.RFC3339),
	}
	j, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, name+".json"), append(j, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d messages, %d bytes", name, n, len(raw))
}
