//go:build integration && freebsd

package integration

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

func TestConnect(t *testing.T) {
	c := openClient(t)
	if c.Capabilities().ABIProfile != relay.DefaultABIProfile {
		t.Fatal("capabilities")
	}
}

func TestMissingSocket(t *testing.T) {
	_, err := relay.Open(context.Background(), relay.WithSocket("/var/run/relayd-nope.sock"))
	if !errors.Is(err, relay.ErrDisconnected) {
		t.Fatalf("err = %v, want ErrDisconnected", err)
	}
}

// TestUnauthorizedSocket re-executes this test binary as nobody, which is
// not in the socket's group (relayd creates it root:wheel 0660).
func TestUnauthorizedSocket(t *testing.T) {
	bin := filepath.Join(tmpDir, "helper.test")
	data, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run=^TestHelperOpenAsNobody$", "-test.v")
	cmd.Env = append(os.Environ(), "RELAY_TEST_HELPER=1")
	cmd.Dir = tmpDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "RESULT: permission-denied") {
		t.Fatalf("helper output:\n%s", out)
	}
}

func TestHelperOpenAsNobody(t *testing.T) {
	if os.Getenv("RELAY_TEST_HELPER") != "1" {
		t.Skip("helper for TestUnauthorizedSocket")
	}
	_, err := relay.Open(context.Background())
	switch {
	case errors.Is(err, relay.ErrPermissionDenied):
		t.Log("RESULT: permission-denied")
	default:
		t.Logf("RESULT: other: %v", err)
	}
}

func TestSummaryStructure(t *testing.T) {
	c := openClient(t)
	s := summary(t, c)
	for name, port := range map[string]uint16{"r1": 18080, "r2": 18090, "r3": 18100} {
		r := relayByName(s, name)
		if r == nil {
			t.Fatalf("relay %s missing: %+v", name, s.Relays)
		}
		if r.Listener != netip.AddrPortFrom(netip.MustParseAddr(listenIP), port) || r.Disabled {
			t.Errorf("relay %s = %+v", name, r)
		}
		if len(r.TableIDs) != 1 {
			t.Errorf("relay %s tables = %v", name, r.TableIDs)
		}
	}
	for _, name := range []string{"t1", "t2", "tdead"} {
		tb := mustTable(t, s, name)
		if tb.Name != name+":18081" {
			t.Errorf("table name = %q, want relayd's %q", tb.Name, name+":18081")
		}
		if tb.Port != 18081 || tb.Check != relay.CheckTCP || !tb.HostsKnown {
			t.Errorf("table %s = %+v", name, tb)
		}
	}
	if len(mustTable(t, s, "t1").Hosts) != 2 || len(s.Hosts) != 4 {
		t.Fatalf("hosts: t1=%d total=%d", len(mustTable(t, s, "t1").Hosts), len(s.Hosts))
	}
	h := hostIn(t, s, "t1", "10.250.0.3")
	if h.Address != netip.MustParseAddr("10.250.0.3") {
		t.Fatalf("host = %+v", h)
	}
	waitFor(t, 10*time.Second, "health checks", func() bool {
		s = summary(t, c)
		up := hostIn(t, s, "t1", "10.250.0.2").State == relay.HostUp && hostIn(t, s, "t1", "10.250.0.3").State == relay.HostUp
		down := hostIn(t, s, "tdead", "10.250.0.4").State == relay.HostDown
		return up && down
	})
	dead := hostIn(t, s, "tdead", "10.250.0.4")
	if e := dead.Health.Error.String(); e != "tcp connect failed" && e != "tcp connect timeout" {
		t.Errorf("dead host error = %q", e)
	}
	if dead.Health.CheckCount == 0 {
		t.Error("dead host has no checks")
	}
	if n := mustTable(t, s, "t1").HostsUp; n != 2 {
		t.Errorf("t1 HostsUp = %d", n)
	}
}

func TestHostToggle(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	if err := c.DisableHost(ctx, relay.HostRef{Name: "10.250.0.3"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.EnableHost(ctx, relay.HostRef{Name: "10.250.0.3"}) })
	if h := hostIn(t, summary(t, c), "t1", "10.250.0.3"); !h.Disabled {
		t.Fatalf("after disable: %+v", h)
	}
	// Disabling again is accepted (relayd is idempotent).
	if err := c.DisableHost(ctx, relay.HostRef{Name: "10.250.0.3"}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnableHost(ctx, relay.HostRef{Name: "10.250.0.3"}); err != nil {
		t.Fatal(err)
	}
	if h := hostIn(t, summary(t, c), "t1", "10.250.0.3"); h.Disabled {
		t.Fatalf("after enable: %+v", h)
	}
}

func TestHostByIDRejectedWhenUnknown(t *testing.T) {
	c := openClient(t)
	id := uint32(999999)
	if err := c.DisableHost(context.Background(), relay.HostRef{ID: &id}); !errors.Is(err, relay.ErrRejected) {
		t.Fatalf("err = %v, want ErrRejected", err)
	}
}

func TestHostAmbiguous(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	if err := c.DisableHost(ctx, relay.HostRef{Name: "10.250.0.2"}); !errors.Is(err, relay.ErrAmbiguousReference) {
		t.Fatalf("err = %v, want ErrAmbiguousReference", err)
	}
	ref := relay.HostRef{Name: "10.250.0.2", Table: "t2"}
	if err := c.DisableHost(ctx, ref); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.EnableHost(ctx, ref) })
	s := summary(t, c)
	if !hostIn(t, s, "t2", "10.250.0.2").Disabled || hostIn(t, s, "t1", "10.250.0.2").Disabled {
		t.Fatal("wrong host disabled")
	}
	if err := c.EnableHost(ctx, ref); err != nil {
		t.Fatal(err)
	}
}

func TestTableToggle(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	if err := c.DisableTable(ctx, relay.TableRef{Name: "t1"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.EnableTable(ctx, relay.TableRef{Name: "t1"}) })
	tb := mustTable(t, summary(t, c), "t1")
	if !tb.Disabled || tb.HostsKnown || len(tb.Hosts) != 0 {
		t.Fatalf("after disable: %+v", tb)
	}
	if _, ok := tb.HostsDown(); ok {
		t.Fatal("HostsDown must be unknown for a disabled table")
	}
	if err := c.EnableTable(ctx, relay.TableRef{Name: "t1"}); err != nil {
		t.Fatal(err)
	}
	tb = mustTable(t, summary(t, c), "t1")
	if tb.Disabled || !tb.HostsKnown || len(tb.Hosts) != 2 {
		t.Fatalf("after enable: %+v", tb)
	}
}

func TestBackendFailure(t *testing.T) {
	c := openClient(t)
	b := backends["10.250.0.3"]
	b.Close()
	t.Cleanup(func() { _ = b.listen() })
	waitFor(t, 10*time.Second, "10.250.0.3 down", func() bool {
		return hostIn(t, summary(t, c), "t1", "10.250.0.3").State == relay.HostDown
	})
	if err := b.listen(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "10.250.0.3 up again", func() bool {
		return hostIn(t, summary(t, c), "t1", "10.250.0.3").State == relay.HostUp
	})
}

func TestPollAndLogVerbose(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	if err := c.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLogVerbose(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLogVerbose(ctx, false); err != nil {
		t.Fatal(err)
	}
	summary(t, c) // still usable
}

func TestRoutersUnsupported(t *testing.T) {
	if _, err := openClient(t).Routers(context.Background()); !errors.Is(err, relay.ErrUnsupportedOperation) {
		t.Fatalf("err = %v", err)
	}
}

func TestReloadAndLoad(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	if err := c.Load(ctx, filepath.Join(fixtures, "relayd-extra.conf")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Reload(ctx)
		waitFor(t, 15*time.Second, "basic config restored", func() bool {
			s, err := c.Summary(ctx)
			return err == nil && tableByName(s, "t3") == nil && len(s.Relays) == 3
		})
	})
	waitFor(t, 15*time.Second, "t3 after load", func() bool {
		s, err := c.Summary(ctx)
		return err == nil && tableByName(s, "t3") != nil && relayByName(s, "r4") != nil
	})
	if err := c.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 15*time.Second, "t3 gone after reload", func() bool {
		s, err := c.Summary(ctx)
		return err == nil && tableByName(s, "t3") == nil && relayByName(s, "r4") == nil && len(s.Relays) == 3
	})
}

func TestContextCancellation(t *testing.T) {
	c := openClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if _, err := c.Summary(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if err := c.DisableHost(ctx2, relay.HostRef{Name: "10.250.0.3"}); !errors.Is(err, context.Canceled) || errors.Is(err, relay.ErrOutcomeUnknown) {
		t.Fatalf("err = %v", err)
	}
	summary(t, c)
}
