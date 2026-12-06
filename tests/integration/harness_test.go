//go:build integration && freebsd

// Package integration runs go-freebsd-relay against a real relayd.
//
// The harness needs root and a loaded pf(4): relayd on FreeBSD refuses to
// start unless PF is enabled. If PF is disabled and RELAY_TEST_ENABLE_PF=1
// is set, the harness enables it with a pass-all ruleset (only when the
// main ruleset is empty) and disables and flushes it afterwards; without
// that permission it refuses to run. It creates a loopback clone with addresses
// 192.0.2.1-4 (go-freebsd-ifc), starts TCP backends on 192.0.2.2 and
// 192.0.2.3 port 18081, and runs its own relayd in the foreground with
// tests/fixtures/relayd-basic.conf. It refuses to run if another relayd
// owns /var/run/relayd.sock, and it stops only what it started.
package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/zombocoder/go-freebsd-ifc/clone"
	ifc "github.com/zombocoder/go-freebsd-ifc/if"
	"github.com/zombocoder/go-freebsd-ifc/ip"
	"github.com/zombocoder/go-freebsd-pf/pf"
	relay "github.com/zombocoder/go-freebsd-relay"
)

const (
	sockPath   = "/var/run/relayd.sock"
	relaydPath = "/usr/local/sbin/relayd"
	listenIP   = "192.0.2.1"
)

var (
	fixtures   string // absolute path of tests/fixtures
	basicConf  string
	tmpDir     string
	iface      string
	backendsMu sync.Mutex
	backends   = map[string]*backend{}
	daemon     *exec.Cmd
	daemonDone chan struct{}
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	if os.Getenv("RELAY_TEST_HELPER") == "1" {
		return m.Run() // re-executed helper (see TestUnauthorizedSocket)
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "integration tests require root (doas make test-integration)")
		return 1
	}
	if _, err := os.Stat(stateFile); err == nil {
		fmt.Fprintln(os.Stderr, stateFile, "exists: an earlier run did not clean up. "+
			"Inspect it and run tests/integration/cleanup.sh (it only undoes changes it can still recognise as the tests' own) - refusing to run")
		return 1
	}
	// On SIGINT/SIGTERM deferred cleanups do not run: undo via cleanup.sh.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigs
		fmt.Fprintln(os.Stderr, "interrupted: cleaning up")
		out, _ := exec.Command("sh", "./cleanup.sh").CombinedOutput()
		os.Stderr.Write(out)
		os.Exit(130)
	}()
	if c, err := net.Dial("unix", sockPath); err == nil {
		c.Close()
		fmt.Fprintln(os.Stderr, "a relayd not started by these tests owns", sockPath, "- refusing to run")
		return 1
	}
	var err error
	if fixtures, err = filepath.Abs("../fixtures"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	basicConf = filepath.Join(fixtures, "relayd-basic.conf")
	if tmpDir, err = os.MkdirTemp("", "relaytest"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(tmpDir)
	_ = os.Chmod(tmpDir, 0o755)

	restorePF, err := ensurePF()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer restorePF()
	defer os.Remove(stateFile)

	if iface, err = clone.Create("lo"); err != nil {
		fmt.Fprintln(os.Stderr, "create loopback clone:", err)
		return 1
	}
	saveState("iface", iface)
	defer func() { _ = clone.Destroy(iface); saveState("iface", "") }()
	for i := 1; i <= 4; i++ {
		addr := net.IPv4(192, 0, 2, byte(i))
		if err := ip.Add4(iface, addr, net.CIDRMask(32, 32)); err != nil {
			fmt.Fprintln(os.Stderr, "add address:", err)
			return 1
		}
	}
	if err := ifc.SetUp(iface, true); err != nil {
		fmt.Fprintln(os.Stderr, "interface up:", err)
		return 1
	}
	for _, a := range []string{"192.0.2.2", "192.0.2.3"} {
		b, err := startBackend(a + ":18081")
		if err != nil {
			fmt.Fprintln(os.Stderr, "backend:", err)
			return 1
		}
		backends[a] = b
		defer b.Close()
	}
	if err := startRelayd(basicConf); err != nil {
		fmt.Fprintln(os.Stderr, "start relayd:", err)
		dumpLog()
		return 1
	}
	code := m.Run()
	stopRelayd()
	if code != 0 {
		dumpLog()
	}
	return code
}

// stateFile records what the harness changed on the host, so that
// cleanup.sh (run by the Makefile after go test, even if the test binary
// panicked or timed out) can undo it.
const stateFile = "/var/run/go-freebsd-relay-test.state"

var state = map[string]string{}

func saveState(k, v string) {
	if v == "" {
		delete(state, k)
	} else {
		state[k] = v
	}
	var b strings.Builder
	for k, v := range state {
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	_ = os.WriteFile(stateFile, []byte(b.String()), 0o600)
}

func logPath() string { return filepath.Join(tmpDir, "relayd.log") }

func dumpLog() {
	b, _ := os.ReadFile(logPath())
	fmt.Fprintf(os.Stderr, "---- relayd log ----\n%s\n--------------------\n", b)
}

// startRelayd runs relayd in the foreground with conf and waits until its
// control socket answers.
func startRelayd(conf string) error {
	if out, err := exec.Command(relaydPath, "-n", "-f", conf).CombinedOutput(); err != nil {
		return fmt.Errorf("relayd -n: %v: %s", err, out)
	}
	logf, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	cmd := exec.Command(relaydPath, "-d", "-v", "-f", conf)
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return err
	}
	daemon = cmd
	saveState("relayd_pid", fmt.Sprint(cmd.Process.Pid))
	// PID plus start time identifies this process for cleanup.sh even
	// after relayd's setproctitle rewrites its arguments.
	if out, err := exec.Command("ps", "-o", "lstart=", "-p", fmt.Sprint(cmd.Process.Pid)).Output(); err == nil {
		saveState("relayd_start", strings.TrimSpace(string(out)))
	}
	daemonDone = make(chan struct{})
	go func(c *exec.Cmd, done chan struct{}) { _ = c.Wait(); logf.Close(); close(done) }(cmd, daemonDone)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		c, err := relay.Open(ctx)
		cancel()
		if err == nil {
			s, err := c.Summary(context.Background())
			c.Close()
			if err == nil && configLoaded(s) {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("relayd control socket did not come up")
}

// stopRelayd terminates the relayd started by startRelayd and waits until
// its control socket is gone.
// configLoaded reports whether pfe has received the whole configuration:
// the control socket answers before the parent has sent it, and commands
// for objects pfe does not know yet are rejected. Every fixture has tables,
// and every enabled table has hosts.
func configLoaded(s *relay.Summary) bool {
	if len(s.Tables) == 0 {
		return false
	}
	for _, t := range s.Tables {
		if t.HostsKnown && len(t.Hosts) == 0 {
			return false
		}
	}
	return true
}

func stopRelayd() {
	if daemon == nil {
		return
	}
	_ = daemon.Process.Signal(syscall.SIGTERM)
	select {
	case <-daemonDone:
	case <-time.After(10 * time.Second):
		_ = daemon.Process.Kill()
		<-daemonDone
	}
	daemon = nil
	saveState("relayd_pid", "")
	saveState("relayd_start", "")
	waitSocketGone(10 * time.Second)
}

// killRelayd SIGKILLs the relayd parent and waits until the control socket
// no longer accepts connections (the child processes exit when the parent
// is gone).
func killRelayd(t *testing.T) {
	t.Helper()
	_ = daemon.Process.Kill()
	<-daemonDone
	daemon = nil
	saveState("relayd_pid", "")
	saveState("relayd_start", "")
	if !waitSocketGone(15 * time.Second) {
		t.Fatal("relayd children still serving the control socket after SIGKILL")
	}
}

func waitSocketGone(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		c, err := net.Dial("unix", sockPath)
		if err != nil {
			return true
		}
		c.Close()
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// restartRelayd restarts the test relayd with conf; cleanup restores the
// basic configuration.
func restartRelayd(t *testing.T, conf string) {
	t.Helper()
	stopRelayd()
	if err := startRelayd(conf); err != nil {
		dumpLog()
		t.Fatal(err)
	}
	if conf != basicConf {
		t.Cleanup(func() {
			stopRelayd()
			if err := startRelayd(basicConf); err != nil {
				dumpLog()
				t.Fatal(err)
			}
		})
	}
}

// backend is a TCP server that holds every connection open and echoes.
type backend struct {
	addr  string
	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]struct{}
}

func startBackend(addr string) (*backend, error) {
	b := &backend{addr: addr, conns: map[net.Conn]struct{}{}}
	return b, b.listen()
}

func (b *backend) listen() error {
	ln, err := net.Listen("tcp4", b.addr)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.ln = ln
	b.mu.Unlock()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			b.mu.Lock()
			b.conns[c] = struct{}{}
			b.mu.Unlock()
			go func() {
				_, _ = io.Copy(c, c)
				c.Close()
				b.mu.Lock()
				delete(b.conns, c)
				b.mu.Unlock()
			}()
		}
	}()
	return nil
}

// Close stops listening and drops every connection.
func (b *backend) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ln != nil {
		b.ln.Close()
		b.ln = nil
	}
	for c := range b.conns {
		c.Close()
	}
}

// openClient opens a client that is closed when the test ends.
func openClient(t *testing.T, opts ...relay.Option) *relay.Client {
	t.Helper()
	c, err := relay.Open(context.Background(), append([]relay.Option{relay.WithTimeout(5 * time.Second)}, opts...)...)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func summary(t *testing.T, c *relay.Client) *relay.Summary {
	t.Helper()
	s, err := c.Summary(context.Background())
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	return s
}

// waitFor polls cond until it returns true or d elapses.
func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %v waiting for %s", d, what)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// tableByName finds a table by its relayd name or base name ("t1" matches
// relayd's "t1:18081"); nil if absent.
func tableByName(s *relay.Summary, name string) *relay.Table {
	for i := range s.Tables {
		n := s.Tables[i].Name
		if n == name || strings.HasPrefix(n, name+":") {
			return &s.Tables[i]
		}
	}
	return nil
}

// mustTable is tableByName that fails the test instead of returning nil.
func mustTable(t *testing.T, s *relay.Summary, name string) *relay.Table {
	t.Helper()
	tb := tableByName(s, name)
	if tb == nil {
		t.Fatalf("table %s missing from summary: %+v", name, s.Tables)
	}
	return tb
}

func relayByName(s *relay.Summary, name string) *relay.Relay {
	for i := range s.Relays {
		if s.Relays[i].Name == name {
			return &s.Relays[i]
		}
	}
	return nil
}

// hostIn returns the host name in table, failing the test if absent.
// mustRelay finds a relay by name, failing the test if absent.
func mustRelay(t *testing.T, s *relay.Summary, name string) *relay.Relay {
	t.Helper()
	r := relayByName(s, name)
	if r == nil {
		t.Fatalf("relay %s missing from summary", name)
	}
	return r
}

func hostIn(t *testing.T, s *relay.Summary, table, name string) *relay.Host {
	t.Helper()
	tb := mustTable(t, s, table)
	for i := range tb.Hosts {
		if tb.Hosts[i].Name == name {
			return &tb.Hosts[i]
		}
	}
	t.Fatalf("host %s missing from table %s: %+v", name, tb.Name, tb.Hosts)
	return nil
}

// dialRelay opens n client connections to a relay listener.
func dialRelay(t *testing.T, port, n int) []net.Conn {
	t.Helper()
	var cs []net.Conn
	for i := 0; i < n; i++ {
		c, err := net.DialTimeout("tcp4", fmt.Sprintf("%s:%d", listenIP, port), 2*time.Second)
		if err != nil {
			t.Fatalf("dial relay: %v", err)
		}
		cs = append(cs, c)
	}
	t.Cleanup(func() {
		for _, c := range cs {
			c.Close()
		}
	})
	return cs
}

// pfRuleset is loaded only when PF was disabled with an empty main ruleset.
// It passes everything without state and lets relayd's redirect anchors
// work.
const pfRuleset = `rdr-anchor "relayd/*"
anchor "relayd/*"
pass all no state
`

// ensurePF makes sure PF is running, which relayd requires. It returns a
// function that restores the previous state.
func ensurePF() (restore func(), err error) {
	if _, err := os.Stat("/dev/pf"); err != nil {
		return nil, errors.New("pf(4) is not loaded; relayd needs it: doas kldload pf")
	}
	p, err := pf.OpenDefault()
	if err != nil {
		return nil, err
	}
	defer p.Close()
	st, err := p.Status()
	if err != nil {
		return nil, err
	}
	if st.Running {
		return func() {}, nil // somebody else's firewall: leave it alone
	}
	if os.Getenv("RELAY_TEST_ENABLE_PF") != "1" {
		return nil, errors.New("relayd requires PF to be enabled and PF is disabled; " +
			"set RELAY_TEST_ENABLE_PF=1 to let the tests enable it with a pass-all ruleset and disable it afterwards")
	}
	for _, rs := range []pf.RuleSet{pf.RuleSetFilter, pf.RuleSetRDR, pf.RuleSetNAT} {
		rules, err := p.ListRules(pf.RuleQuery{RuleSet: rs})
		if err != nil {
			return nil, err
		}
		if len(rules) != 0 {
			return nil, errors.New("PF is disabled but its main ruleset is not empty; not touching it")
		}
	}
	cmd := exec.Command("pfctl", "-f", "-")
	cmd.Stdin = strings.NewReader(pfRuleset)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pfctl -f: %v: %s", err, out)
	}
	saveState("pf_enabled", "1")
	restore = func() {
		_ = exec.Command("pfctl", "-d").Run()
		_ = exec.Command("pfctl", "-F", "rules").Run() // only what ensurePF loaded
		_ = exec.Command("pfctl", "-F", "nat").Run()
		saveState("pf_enabled", "")
	}
	if err := p.Enable(); err != nil {
		restore()
		return nil, err
	}
	return restore, nil
}

func fixturesPath(name string) string { return filepath.Join(fixtures, name) }
