package relay

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/testutil"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// fakeDaemon answers requests on mock transports like relayd would.
type fakeDaemon struct {
	t        *testing.T
	mu       sync.Mutex
	summary  []imsg.Message // without the END
	sessions []wire.Session
	result   uint32 // CtlOK or CtlFail for commands
	dials    atomic.Int32
	mocks    []*transport.Mock
	// silent: accept requests but never answer (lost reply).
	silent bool
	// closeAfterSend closes the connection right after a request arrives.
	closeAfterSend bool
	// dialErr makes dialing fail.
	dialErr error
	// outstanding detects pipelined or concurrent requests.
	outstanding atomic.Bool
	dec         *testutil.FakeDecoder
}

func newFakeDaemon(t *testing.T) *fakeDaemon {
	return &fakeDaemon{t: t, result: wire.CtlOK, dec: &testutil.FakeDecoder{}}
}

func (d *fakeDaemon) dial(ctx context.Context, path string) (transport.Transport, error) {
	if d.dialErr != nil {
		return nil, d.dialErr
	}
	d.dials.Add(1)
	m, tr := transport.NewMock()
	m.OnSend = func(req imsg.Message) { d.handle(m, req) }
	m.OnReceive = func(rep imsg.Message) {
		switch rep.Type {
		case wire.CtlEnd, wire.CtlOK, wire.CtlFail:
			d.outstanding.Store(false)
		}
	}
	d.mu.Lock()
	d.mocks = append(d.mocks, m)
	d.mu.Unlock()
	return tr, nil
}

func (d *fakeDaemon) handle(m *transport.Mock, req imsg.Message) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if req.Type == wire.CtlReload || req.Type == wire.CtlVerbose {
		return // relayd does not answer these
	}
	if d.outstanding.Swap(true) {
		d.t.Errorf("request type %d sent while another request was outstanding", req.Type)
	}
	if d.closeAfterSend {
		m.CloseRemote()
		return
	}
	if d.silent {
		return
	}
	switch req.Type {
	case wire.CtlShowSum:
		m.Reply(d.summary...)
		m.Reply(testutil.Msg(wire.CtlEnd, nil))
	case wire.CtlSession:
		for _, s := range d.sessions {
			m.Reply(testutil.Msg(wire.CtlSession, s))
		}
		m.Reply(testutil.Msg(wire.CtlEnd, nil))
	default:
		m.Reply(testutil.Msg(d.result, nil))
	}
}

// sent returns all requests over all connections.
func (d *fakeDaemon) sent() []imsg.Message {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []imsg.Message
	for _, m := range d.mocks {
		out = append(out, m.Sent()...)
	}
	return out
}

func (d *fakeDaemon) client(t *testing.T) *Client {
	t.Helper()
	c, err := newClient(context.Background(), defaultOptions(), d.dial, d.dec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

var bg = context.Background()

// standardSummary: tables t1(1) and t2(2) both containing a host named web1.
func standardSummary() []imsg.Message {
	M := testutil.Msg
	return []imsg.Message{
		M(wire.CtlRelay, wire.Relay{ID: 5, Name: "r1", Addr: netip.MustParseAddrPort("192.0.2.1:18080")}),
		M(wire.CtlRelayStats, []wire.Stats{{ID: 5, Proc: 0, Cnt: 3, Last: 1, Interval: 10 * time.Second}, {ID: 5, Proc: 1, Cnt: 4, Last: 2, Interval: 10 * time.Second}}),
		M(wire.CtlTable, wire.Table{ID: 1, Name: "t1", Port: 18081, Check: 2, Up: 1}),
		M(wire.CtlHost, wire.Host{ID: 10, TableID: 1, Name: "web1", Addr: netip.MustParseAddr("192.0.2.2"), Up: 1, CheckCnt: 4, UpCnt: 3, HE: 11}),
		M(wire.CtlHost, wire.Host{ID: 11, TableID: 1, Name: "web2", Addr: netip.MustParseAddr("192.0.2.3"), Up: -1, Flags: wire.FlagDisable}),
		M(wire.CtlRelay, wire.Relay{ID: 6, Name: "r2"}),
		M(wire.CtlRelayStats, []wire.Stats{}),
		M(wire.CtlTable, wire.Table{ID: 2, Name: "t2", Up: 1}),
		M(wire.CtlHost, wire.Host{ID: 12, TableID: 2, Name: "web1", Addr: netip.MustParseAddr("192.0.2.2"), Up: 1}),
		M(wire.CtlRelay, wire.Relay{ID: 7, Name: "r3"}),
		M(wire.CtlRelayStats, []wire.Stats{}),
		M(wire.CtlTable, wire.Table{ID: 3, Name: "tdis", Flags: wire.FlagDisable}),
	}
}

func TestOpenDialErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want error
	}{
		{syscall.ENOENT, ErrDisconnected},
		{syscall.ECONNREFUSED, ErrDisconnected},
		{syscall.EACCES, ErrPermissionDenied},
		{syscall.EPERM, ErrPermissionDenied},
	} {
		d := newFakeDaemon(t)
		d.dialErr = tc.err
		_, err := newClient(bg, defaultOptions(), d.dial, d.dec)
		var oe *OpError
		if !errors.Is(err, tc.want) || !errors.As(err, &oe) {
			t.Errorf("dial %v: err = %v, want %v", tc.err, err, tc.want)
		}
	}
}

func TestCloseIdempotentAndErrClosed(t *testing.T) {
	c := newFakeDaemon(t).client(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Summary(bg); !errors.Is(err, ErrClosed) {
		t.Fatalf("err = %v", err)
	}
	if err := c.DisableHost(bg, HostRef{Name: "x"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("err = %v", err)
	}
}

func TestSummaryConversion(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	s, err := d.client(t).Summary(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Relays) != 3 || len(s.Tables) != 3 || len(s.Hosts) != 3 || s.CollectedAt.IsZero() {
		t.Fatalf("summary = %+v", s)
	}
	r1 := s.Relays[0]
	if r1.Listener != netip.MustParseAddrPort("192.0.2.1:18080") || len(r1.TableIDs) != 1 || r1.TableIDs[0] != 1 {
		t.Fatalf("r1 = %+v", r1)
	}
	if len(r1.Stats.PerProcess) != 2 || r1.Stats.Total.Total != 7 || r1.Stats.Total.Last != 3 || r1.Stats.Total.Interval != 10*time.Second {
		t.Fatalf("r1 stats = %+v", r1.Stats)
	}
	t1 := s.Tables[0]
	if t1.Name != "t1" || t1.Port != 18081 || t1.Check != CheckTCP || !t1.HostsKnown || len(t1.Hosts) != 2 || t1.HostsUp != 1 {
		t.Fatalf("t1 = %+v", t1)
	}
	if tdis := s.Tables[2]; !tdis.Disabled || tdis.HostsKnown || len(tdis.Hosts) != 0 {
		t.Fatalf("tdis = %+v", tdis)
	}
	h := s.Hosts[0]
	if h.State != HostUp || h.Disabled || h.Address != netip.MustParseAddr("192.0.2.2") || h.Health.CheckCount != 4 || h.Health.UpCount != 3 || h.Health.Error != 11 {
		t.Fatalf("host = %+v", h)
	}
	if h2 := s.Hosts[1]; !h2.Disabled || h2.State != HostDown {
		t.Fatalf("host2 = %+v", h2)
	}
}

// relayd restarted between two calls: the stale connection fails at
// send (nothing delivered), so the client redials once and the call
// succeeds.
func TestClientRedialsAfterPeerClose(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.mu.Lock()
	d.mocks[0].CloseRemote()
	d.mu.Unlock()
	if _, err := c.Summary(bg); err != nil {
		t.Fatalf("call after restart: %v", err)
	}
	if n := d.dials.Load(); n != 2 {
		t.Fatalf("dials = %d, want 2", n)
	}
}

func TestMutationRedialsAfterPeerClose(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	d.mu.Lock()
	d.mocks[0].CloseRemote()
	d.mu.Unlock()
	if err := c.DisableHost(bg, HostRef{Name: "web1", Table: "t1"}); err != nil {
		t.Fatalf("mutation after restart: %v", err)
	}
	n := 0
	for _, m := range d.sent() {
		if m.Type == wire.CtlHostDisable {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("host-disable sent %d times", n)
	}
}

// A freshly dialed connection that fails is not retried.
func TestFreshConnectionFailureNotRetried(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.closeAfterSend = true
	if _, err := c.Summary(bg); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err = %v", err)
	}
	d.outstanding.Store(false)
	if _, err := c.Summary(bg); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("second: %v", err)
	}
	if n := d.dials.Load(); n != 2 {
		t.Fatalf("dials = %d, want 2 (no retry of a fresh dial)", n)
	}
}

// A failure while resolving a name happens before the mutation is
// written, so it is never ErrOutcomeUnknown.
func TestResolutionFailureIsNotOutcomeUnknown(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	d.silent = true
	ctx, cancel := context.WithTimeout(bg, 50*time.Millisecond)
	defer cancel()
	err := c.DisableHost(ctx, HostRef{Name: "web1", Table: "t1"})
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("err = %v", err)
	}
	for _, m := range d.sent() {
		if m.Type == wire.CtlHostDisable {
			t.Fatal("host-disable was sent")
		}
	}
}

func TestDisableHostByIDSkipsSummary(t *testing.T) {
	d := newFakeDaemon(t)
	id := uint32(11)
	if err := d.client(t).DisableHost(bg, HostRef{ID: &id}); err != nil {
		t.Fatal(err)
	}
	s := d.sent()
	if len(s) != 1 || s[0].Type != wire.CtlHostDisable || len(s[0].Data) != wire.SizeCtlID || testutil.CtlID(s[0].Data) != 11 {
		t.Fatalf("sent = %+v", s)
	}
}

func TestCommandsSendRightTypes(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	id := uint32(1)
	steps := []struct {
		fn   func() error
		want uint32
	}{
		{func() error { return c.EnableHost(bg, HostRef{ID: &id}) }, wire.CtlHostEnable},
		{func() error { return c.EnableTable(bg, TableRef{ID: &id}) }, wire.CtlTableEnable},
		{func() error { return c.DisableTable(bg, TableRef{ID: &id}) }, wire.CtlTableDisable},
		{func() error { return c.EnableRedirect(bg, RedirectRef{ID: &id}) }, wire.CtlRdrEnable},
		{func() error { return c.DisableRedirect(bg, RedirectRef{ID: &id}) }, wire.CtlRdrDisable},
		{func() error { return c.Poll(bg) }, wire.CtlPoll},
	}
	for i, st := range steps {
		if err := st.fn(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		s := d.sent()
		if s[len(s)-1].Type != st.want {
			t.Fatalf("step %d sent type %d, want %d", i, s[len(s)-1].Type, st.want)
		}
	}
}

func TestCtlFailIsRejected(t *testing.T) {
	d := newFakeDaemon(t)
	d.result = wire.CtlFail
	id := uint32(3)
	err := d.client(t).DisableTable(bg, TableRef{ID: &id})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v", err)
	}
}

func TestMutationLostReplyIsOutcomeUnknown(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.closeAfterSend = true
	id := uint32(3)
	if err := c.DisableHost(bg, HostRef{ID: &id}); !errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("err = %v", err)
	}
}

func TestMutationTimeoutIsOutcomeUnknown(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.silent = true
	ctx, cancel := context.WithTimeout(bg, 50*time.Millisecond)
	defer cancel()
	id := uint32(3)
	err := c.DisableHost(ctx, HostRef{ID: &id})
	if !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestCancelledBeforeSendIsNotOutcomeUnknown(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	id := uint32(3)
	err := c.DisableHost(ctx, HostRef{ID: &id})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("err = %v", err)
	}
	if s := d.sent(); len(s) != 0 {
		t.Fatalf("sent = %+v", s)
	}
}

func TestWalkSessionsThenSummarySameConn(t *testing.T) {
	d := newFakeDaemon(t)
	d.sessions = []wire.Session{{ID: 1}, {ID: 2}, {ID: 3}}
	c := d.client(t)
	stop := errors.New("stop")
	if err := c.WalkSessions(bg, func(Session) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("walk: %v", err)
	}
	if _, err := c.Summary(bg); err != nil {
		t.Fatal(err)
	}
	if n := d.dials.Load(); n != 1 {
		t.Fatalf("dials = %d", n)
	}
}

func TestSessionsConversion(t *testing.T) {
	d := newFakeDaemon(t)
	d.dec.SetMono(100 * time.Second)
	d.sessions = []wire.Session{{ID: 42, RelayID: 5, In: netip.MustParseAddrPort("10.0.0.9:40000"),
		Out: netip.MustParseAddrPort("10.0.0.2:18081"), StartMono: 90 * time.Second, LastMono: 99 * time.Second, PID: 77}}
	ss, err := d.client(t).Sessions(bg)
	if err != nil || len(ss) != 1 {
		t.Fatalf("%v %v", err, ss)
	}
	s := ss[0]
	if s.ID != 42 || s.RelayID != 5 || s.Age != 10*time.Second || s.Idle != time.Second || s.PID != 77 || s.Source.Port() != 40000 {
		t.Fatalf("session = %+v", s)
	}
}

func TestConcurrentCallers(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = standardSummary()
	c := d.client(t)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var err error
			switch i % 3 {
			case 0:
				_, err = c.Summary(bg)
			case 1:
				_, err = c.Sessions(bg)
			default:
				err = c.DisableHost(bg, HostRef{Name: "web2"})
			}
			if err != nil {
				t.Errorf("call %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
}

func TestLoadValidation(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	for _, p := range []string{"relative.conf", "/etc/a\x00b", ""} {
		if err := c.Load(bg, p); err == nil {
			t.Errorf("Load(%q): want error", p)
		}
	}
	if len(d.sent()) != 0 {
		t.Fatal("invalid Load sent a request")
	}
	if err := c.Load(bg, "/usr/local/etc/relayd.conf"); err != nil {
		t.Fatal(err)
	}
	if err := c.Reload(bg); err != nil {
		t.Fatal(err)
	}
	s := d.sent()
	if len(s) != 2 || s[0].Type != wire.CtlReload || string(s[0].Data) != "/usr/local/etc/relayd.conf" || s[1].Type != wire.CtlReload || len(s[1].Data) != 0 {
		t.Fatalf("sent = %+v", s)
	}
}

func TestSetLogVerbosePayload(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	if err := c.SetLogVerbose(bg, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLogVerbose(bg, false); err != nil {
		t.Fatal(err)
	}
	s := d.sent()
	if len(s) != 2 || len(s[0].Data) != 4 || s[0].Data[0] != 2 || s[1].Data[0] != 0 || s[0].Type != wire.CtlVerbose {
		t.Fatalf("sent = %+v", s)
	}
}

func TestRoutersUnsupported(t *testing.T) {
	if _, err := newFakeDaemon(t).client(t).Routers(bg); !errors.Is(err, ErrUnsupportedOperation) {
		t.Fatalf("err = %v", err)
	}
}

func TestCapabilitiesFromClient(t *testing.T) {
	if c := newFakeDaemon(t).client(t).Capabilities(); c.ABIProfile != DefaultABIProfile {
		t.Fatalf("%+v", c)
	}
}

func TestProtocolErrorMapping(t *testing.T) {
	d := newFakeDaemon(t)
	d.summary = []imsg.Message{testutil.Msg(wire.CtlOK, nil)}
	if _, err := d.client(t).Summary(bg); !errors.Is(err, ErrProtocol) {
		t.Fatalf("err = %v", err)
	}
}

// M1: empty results are empty slices (JSON []), not nil (JSON null).
func TestEmptySummaryHasEmptySlices(t *testing.T) {
	M := testutil.Msg
	d := newFakeDaemon(t)
	d.summary = []imsg.Message{M(wire.CtlTable, wire.Table{ID: 1, Name: "t:80", Flags: wire.FlagDisable})}
	s, err := d.client(t).Summary(bg)
	if err != nil {
		t.Fatal(err)
	}
	if s.Hosts == nil || s.Relays == nil || s.Redirects == nil || s.Tables[0].Hosts == nil {
		t.Fatalf("nil slices in %+v", s)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "null") {
		t.Fatalf("JSON has null: %s", b)
	}
}

// M4: invalid arguments wrap ErrInvalidArgument in an *OpError.
func TestInvalidArgumentErrors(t *testing.T) {
	_, err := applyOptions([]Option{WithTimeout(0)})
	var oe *OpError
	if !errors.Is(err, ErrInvalidArgument) || !errors.As(err, &oe) || oe.Operation != "open" {
		t.Fatalf("option: %v", err)
	}
	if _, err := applyOptions([]Option{WithABIProfile("x/arm64")}); !errors.Is(err, ErrIncompatibleABI) || !errors.As(err, &oe) {
		t.Fatalf("profile: %v", err)
	}
	d := newFakeDaemon(t)
	if err := d.client(t).Load(bg, "relative.conf"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("load: %v", err)
	}
}

// M4: a failed (re)dial keeps the operation's object.
func TestRedialErrorKeepsObject(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.mu.Lock()
	d.mocks[0].CloseRemote()
	d.mu.Unlock()
	d.dialErr = syscall.ENOENT
	err := c.Load(bg, "/etc/relayd.conf")
	var oe *OpError
	if !errors.As(err, &oe) || oe.Operation != "load" || oe.Object != "/etc/relayd.conf" || !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err = %#v", err)
	}
}

// M8: waiting for a busy client honours the caller's context.
func TestLockWaitHonoursContext(t *testing.T) {
	d := newFakeDaemon(t)
	d.sessions = []wire.Session{{ID: 1}}
	c := d.client(t)
	inside, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = c.WalkSessions(bg, func(Session) error { close(inside); <-release; return nil })
	}()
	<-inside
	defer close(release)
	ctx, cancel := context.WithTimeout(bg, 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Summary(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

// M8: Close interrupts an exchange in flight.
func TestCloseInterruptsInFlight(t *testing.T) {
	d := newFakeDaemon(t)
	c := d.client(t)
	d.silent = true
	errc := make(chan error, 1)
	go func() {
		_, err := c.Summary(context.Background()) // 10s default timeout
		errc <- err
	}()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errc:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("in-flight err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight call not interrupted by Close")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("Close blocked")
	}
}

// M11: the verbose level is relayd's native int.
func TestSetLogVerboseNativeInt(t *testing.T) {
	d := newFakeDaemon(t)
	if err := d.client(t).SetLogVerbose(bg, true); err != nil {
		t.Fatal(err)
	}
	want := binary.NativeEndian.AppendUint32(nil, 2)
	for _, m := range d.sent() {
		if m.Type == wire.CtlVerbose && !bytes.Equal(m.Data, want) {
			t.Fatalf("payload = %x, want %x", m.Data, want)
		}
	}
}

// A prefork process that has not reported yet has interval 0; the total's
// interval comes from the processes that have.
func TestRelayStatsIntervalFromReportedProcess(t *testing.T) {
	rs := convertRelayStats([]wire.Stats{{ID: 5, Proc: 0}, {ID: 5, Proc: 1, Cnt: 3, Interval: 60 * time.Second}})
	if rs.Total.Interval != 60*time.Second || rs.Total.Total != 3 {
		t.Fatalf("total = %+v", rs.Total)
	}
}
