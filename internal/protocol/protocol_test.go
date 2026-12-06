package protocol

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/testutil"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

func newConn() (*transport.Mock, *Conn) {
	m, tr := transport.NewMock()
	return m, NewConn(tr, &testutil.FakeDecoder{})
}

var ctx = context.Background()

func TestSummaryAssembly(t *testing.T) {
	m, c := newConn()
	M := testutil.Msg
	m.Reply(
		M(wire.CtlRdr, wire.Rdr{ID: 1, Name: "w", TableID: 1}),
		M(wire.CtlRdrStats, wire.Stats{ID: 1, Cnt: 9}),
		M(wire.CtlTable, wire.Table{ID: 1, Name: "t1"}),
		M(wire.CtlHost, wire.Host{ID: 10, TableID: 1}),
		M(wire.CtlHost, wire.Host{ID: 11, TableID: 1}),
		M(wire.CtlRelay, wire.Relay{ID: 5, Name: "r1"}),
		M(wire.CtlRelayStats, []wire.Stats{{ID: 5, Cnt: 3}}),
		M(wire.CtlTable, wire.Table{ID: 1, Name: "t1"}),
		M(wire.CtlHost, wire.Host{ID: 10, TableID: 1}),
		M(wire.CtlHost, wire.Host{ID: 11, TableID: 1}),
		M(wire.CtlRelay, wire.Relay{ID: 6, Name: "r2"}),
		M(wire.CtlRelayStats, []wire.Stats{{ID: 6}, {ID: 6, Proc: 1}}),
		M(wire.CtlTable, wire.Table{ID: 2, Name: "t2"}),
		M(wire.CtlEnd, nil),
	)
	s, err := c.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rdrs) != 1 || s.Rdrs[0].Stats == nil || s.Rdrs[0].Stats.Cnt != 9 {
		t.Fatalf("rdrs = %+v", s.Rdrs)
	}
	if len(s.Relays) != 2 || len(s.Relays[0].TableIDs) != 1 || s.Relays[0].TableIDs[0] != 1 ||
		len(s.Relays[1].TableIDs) != 1 || s.Relays[1].TableIDs[0] != 2 || len(s.Relays[1].Stats) != 2 {
		t.Fatalf("relays = %+v", s.Relays)
	}
	if len(s.Tables) != 2 || s.Tables[0].ID != 1 || s.Tables[1].ID != 2 {
		t.Fatalf("tables = %+v", s.Tables)
	}
	if len(s.Hosts) != 2 || s.Hosts[0].ID != 10 || s.Hosts[1].ID != 11 {
		t.Fatalf("hosts = %+v", s.Hosts)
	}
	if sent := m.Sent(); len(sent) != 1 || sent[0].Type != wire.CtlShowSum || len(sent[0].Data) != 0 {
		t.Fatalf("sent = %+v", sent)
	}
	if c.Broken() {
		t.Fatal("conn broken after a clean exchange")
	}
}

func TestSummaryEmptyAndDisabled(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlRdr, wire.Rdr{ID: 1, Flags: wire.FlagDisable}), testutil.Msg(wire.CtlEnd, nil))
	s, err := c.Summary(ctx)
	if err != nil || len(s.Rdrs) != 1 || s.Rdrs[0].Stats != nil || len(s.Tables) != 0 {
		t.Fatalf("%v %+v", err, s)
	}
	m.Reply(testutil.Msg(wire.CtlEnd, nil))
	s, err = c.Summary(ctx)
	if err != nil || len(s.Rdrs)+len(s.Relays)+len(s.Tables)+len(s.Hosts) != 0 {
		t.Fatalf("empty: %v %+v", err, s)
	}
	m.Reply(testutil.Msg(wire.CtlRelay, wire.Relay{ID: 5}), testutil.Msg(wire.CtlRelayStats, []wire.Stats{}),
		testutil.Msg(wire.CtlTable, wire.Table{ID: 1, Flags: wire.FlagDisable}), testutil.Msg(wire.CtlEnd, nil))
	s, err = c.Summary(ctx)
	if err != nil || len(s.Tables) != 1 || len(s.Hosts) != 0 {
		t.Fatalf("disabled table: %v %+v", err, s)
	}
}

func TestSummaryUnexpectedType(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlTable, wire.Table{ID: 1}), testutil.Msg(wire.CtlOK, nil))
	_, err := c.Summary(ctx)
	if !errors.Is(err, ErrUnexpected) || !c.Broken() {
		t.Fatalf("err = %v broken = %v", err, c.Broken())
	}
}

func TestSummaryStatsWithoutOwner(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlRelayStats, []wire.Stats{}))
	if _, err := c.Summary(ctx); !errors.Is(err, ErrUnexpected) {
		t.Fatalf("err = %v", err)
	}
}

func TestSummaryDecodeError(t *testing.T) {
	m, c := newConn()
	bad := testutil.Msg(wire.CtlHost, nil)
	bad.Data = []byte("{not json")
	m.Reply(bad)
	_, err := c.Summary(ctx)
	if !errors.Is(err, wire.ErrSize) || !c.Broken() {
		t.Fatalf("err = %v broken = %v", err, c.Broken())
	}
}

func TestWalkSessionsCallbackErrorDrains(t *testing.T) {
	m, c := newConn()
	for i := uint32(1); i <= 3; i++ {
		m.Reply(testutil.Msg(wire.CtlSession, wire.Session{ID: i}))
	}
	m.Reply(testutil.Msg(wire.CtlEnd, nil))
	stop := errors.New("stop")
	var seen []uint32
	err := c.WalkSessions(ctx, func(s wire.Session) error {
		seen = append(seen, s.ID)
		return stop
	})
	if !errors.Is(err, stop) || len(seen) != 1 || c.Broken() {
		t.Fatalf("err = %v seen = %v broken = %v", err, seen, c.Broken())
	}
	m.Reply(testutil.Msg(wire.CtlEnd, nil))
	if _, err := c.Summary(ctx); err != nil {
		t.Fatalf("summary after walk: %v", err)
	}
	if sent := m.Sent(); sent[0].Type != wire.CtlSession {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestCommandOKFail(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlOK, nil))
	if r, err := c.Command(ctx, wire.CtlPoll, nil); err != nil || r != ResultOK {
		t.Fatalf("%v %v", r, err)
	}
	m.Reply(testutil.Msg(wire.CtlFail, nil))
	if r, err := c.Command(ctx, wire.CtlHostDisable, make([]byte, 68)); err != nil || r != ResultFail {
		t.Fatalf("%v %v", r, err)
	}
	m.Reply(testutil.Msg(wire.CtlEnd, nil))
	if _, err := c.Command(ctx, wire.CtlPoll, nil); !errors.Is(err, ErrUnexpected) {
		t.Fatalf("unexpected reply: %v", err)
	}
}

func TestNotifySendsOnly(t *testing.T) {
	m, c := newConn()
	if err := c.Notify(ctx, wire.CtlReload, []byte("/etc/x")); err != nil {
		t.Fatal(err)
	}
	if s := m.Sent(); len(s) != 1 || s[0].Type != wire.CtlReload || string(s[0].Data) != "/etc/x" {
		t.Fatalf("sent = %+v", s)
	}
}

func TestRemoteCloseMidSummary(t *testing.T) {
	m, c := newConn()
	m.OnSend = func(imsg.Message) {
		m.Reply(testutil.Msg(wire.CtlTable, wire.Table{ID: 1}))
		m.CloseRemote()
	}
	_, err := c.Summary(ctx)
	var se *SentError
	if !errors.Is(err, io.EOF) || !errors.As(err, &se) || !c.Broken() {
		t.Fatalf("err = %v broken = %v", err, c.Broken())
	}
}

func TestSendFailureIsNotSentError(t *testing.T) {
	m, c := newConn()
	m.CloseRemote()
	_, err := c.Command(ctx, wire.CtlPoll, nil)
	var se *SentError
	if err == nil || errors.As(err, &se) || !c.Broken() {
		t.Fatalf("err = %v broken = %v", err, c.Broken())
	}
}

// A write failure is a SendError: the request was not delivered.
func TestSendFailureIsSendError(t *testing.T) {
	m, tr := transport.NewMock()
	m.CloseRemote()
	c := NewConn(tr, &testutil.FakeDecoder{})
	_, err := c.Summary(context.Background())
	var se *SendError
	var sent *SentError
	if !errors.As(err, &se) || errors.As(err, &sent) || !c.Broken() {
		t.Fatalf("err = %v (%T), broken %v", err, err, c.Broken())
	}
}

// relayd routes late session replies by control fd (pfe.c), so after an
// abandoned sessions request a new connection reusing the fd can receive
// stray SESSION messages (the late END is dropped because nothing is
// waiting). They are never part of a summary or command reply: skip them.
func TestStraySessionsSkippedInSummary(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlSession, wire.Session{ID: 9}),
		testutil.Msg(wire.CtlTable, wire.Table{ID: 1}),
		testutil.Msg(wire.CtlSession, wire.Session{ID: 10}),
		testutil.Msg(wire.CtlEnd, nil))
	s, err := c.Summary(ctx)
	if err != nil || len(s.Tables) != 1 || c.Broken() {
		t.Fatalf("err = %v tables = %d broken = %v", err, len(s.Tables), c.Broken())
	}
}

func TestStraySessionsSkippedInCommand(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlSession, wire.Session{ID: 9}), testutil.Msg(wire.CtlOK, nil))
	r, err := c.Command(ctx, wire.CtlPoll, nil)
	if err != nil || r != ResultOK || c.Broken() {
		t.Fatalf("r = %v err = %v broken = %v", r, err, c.Broken())
	}
}

// A callback that panics leaves the reply half-read: the Conn must be
// broken so a caller that recovers does not reuse a desynchronized stream.
func TestWalkSessionsPanicBreaksConn(t *testing.T) {
	m, c := newConn()
	m.Reply(testutil.Msg(wire.CtlSession, wire.Session{ID: 1}),
		testutil.Msg(wire.CtlSession, wire.Session{ID: 2}),
		testutil.Msg(wire.CtlEnd, nil))
	func() {
		defer func() { _ = recover() }()
		_ = c.WalkSessions(ctx, func(wire.Session) error { panic("boom") })
	}()
	if !c.Broken() {
		t.Fatal("conn not broken after callback panic")
	}
}
