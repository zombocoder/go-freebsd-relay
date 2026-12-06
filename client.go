package relay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/protocol"
	"github.com/zombocoder/go-freebsd-relay/internal/transport"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

type dialFunc func(ctx context.Context, path string) (transport.Transport, error)

// Client is a connection to relayd's control socket. It is safe for
// concurrent use; requests are serialized on one connection, which is
// re-established on the next call after a failure. Waiting for another
// caller's request counts against the operation's context and timeout.
type Client struct {
	opts clientOptions
	dial dialFunc
	dec  wire.Decoder

	// sem is held for a whole exchange (a channel, so that waiting for it
	// honours the caller's context). conn is guarded by sem.
	sem  chan struct{}
	conn *protocol.Conn

	// state guards closed and live, the current connection, which Close
	// aborts to interrupt an exchange in flight.
	state  sync.Mutex
	closed bool
	live   *protocol.Conn
}

func newClient(ctx context.Context, o clientOptions, dial dialFunc, dec wire.Decoder) (*Client, error) {
	c := &Client{opts: o, dial: dial, dec: dec, sem: make(chan struct{}, 1)}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	if err := c.connect(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Close closes the connection. It is idempotent; afterwards every
// operation returns ErrClosed. An operation in flight is interrupted and
// returns an error wrapping ErrClosed (for a mutation whose request was
// already written, also ErrOutcomeUnknown). Close does not wait for it.
func (c *Client) Close() error {
	c.state.Lock()
	defer c.state.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.live != nil {
		c.live.Abort()
		c.live = nil
	}
	return nil
}

func (c *Client) isClosed() bool {
	c.state.Lock()
	defer c.state.Unlock()
	return c.closed
}

// Capabilities returns the operations implemented for the compiled-in ABI
// profile.
func (c *Client) Capabilities() Capabilities { return supportedCapabilities() }

func (c *Client) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.opts.timeout)
}

// connect dials the socket; sem must be held (or c unpublished).
func (c *Client) connect(ctx context.Context) error {
	t, err := c.dial(ctx, c.opts.socket)
	if err != nil {
		return dialError(c.opts.socket, err)
	}
	conn := protocol.NewConn(t, c.dec)
	c.state.Lock()
	defer c.state.Unlock()
	if c.closed {
		conn.Close()
		return &OpError{Operation: "connect", Object: c.opts.socket, Err: ErrClosed}
	}
	c.conn, c.live = conn, conn
	c.opts.logger.Debug("relay: connected", "socket", c.opts.socket)
	return nil
}

// connectFor dials for operation o; a failure carries o's name and object.
func (c *Client) connectFor(ctx context.Context, o op) error {
	err := c.connect(ctx)
	if err == nil {
		return nil
	}
	oe := err.(*OpError)
	oe.Operation = o.name
	msg := "socket " + c.opts.socket
	if oe.Message != "" {
		msg += ": " + oe.Message
	}
	oe.Object, oe.Message = o.object, msg
	return oe
}

func dialError(socket string, err error) error {
	oe := &OpError{Operation: "connect", Object: socket}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		oe.Err = err
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM), errors.Is(err, fs.ErrPermission):
		oe.Err = fmt.Errorf("%w: %w", ErrPermissionDenied, err)
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, fs.ErrNotExist):
		oe.Message = "relayd not running or socket missing"
		oe.Err = fmt.Errorf("%w: %w", ErrDisconnected, err)
	default:
		oe.Err = fmt.Errorf("%w: %w", ErrDisconnected, err)
	}
	return oe
}

// op describes one public operation.
type op struct {
	name     string
	object   string
	mutating bool
}

// do runs fn on the connection, holding the client for the whole
// exchange.
func (c *Client) do(ctx context.Context, o op, fn func(ctx context.Context, conn *protocol.Conn) error) error {
	if c.isClosed() {
		return &OpError{Operation: o.name, Object: o.object, Err: ErrClosed}
	}
	if err := ctx.Err(); err != nil {
		return &OpError{Operation: o.name, Object: o.object, Err: err}
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return &OpError{Operation: o.name, Object: o.object, Message: "waiting for another operation", Err: ctx.Err()}
	}
	defer func() { <-c.sem }()
	if c.isClosed() {
		return &OpError{Operation: o.name, Object: o.object, Err: ErrClosed}
	}
	fresh := c.conn == nil
	if fresh {
		if err := c.connectFor(ctx, o); err != nil {
			return err
		}
	}
	err := c.run(ctx, fn)
	if err != nil && !fresh && notDelivered(err) && ctx.Err() == nil && !c.isClosed() {
		// A reused connection failed before anything was delivered
		// (typically relayd restarted since the last call): redial once.
		c.opts.logger.Debug("relay: stale connection, redialing", "op", o.name, "err", err)
		if cerr := c.connectFor(ctx, o); cerr != nil {
			return cerr
		}
		err = c.run(ctx, fn)
	}
	if err == nil {
		return nil
	}
	var oe *OpError
	if errors.As(err, &oe) {
		return err // already classified (resolution, rejection)
	}
	c.opts.logger.Debug("relay: operation failed", "op", o.name, "err", err)
	cerr := classify(err, o.mutating)
	if c.isClosed() {
		cerr = fmt.Errorf("%w: %w", ErrClosed, cerr)
	}
	return &OpError{Operation: o.name, Object: o.object, Err: cerr}
}

// run calls fn on the current connection and drops the connection if it
// broke (or the client was closed meanwhile); sem must be held.
func (c *Client) run(ctx context.Context, fn func(ctx context.Context, conn *protocol.Conn) error) error {
	conn := c.conn
	err := fn(ctx, conn)
	if conn.Broken() || c.isClosed() {
		conn.Close()
		c.conn = nil
		c.state.Lock()
		if c.live == conn {
			c.live = nil
		}
		c.state.Unlock()
	}
	return err
}

// notDelivered reports whether err is a failure to write the request, so
// relayd saw no complete request.
func notDelivered(err error) bool {
	var se *protocol.SendError
	return errors.As(err, &se)
}

// classify maps a protocol/transport error to the package's sentinels.
func classify(err error, mutating bool) error {
	var sent *protocol.SentError
	if mutating && errors.As(err, &sent) {
		return fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, protocol.ErrUnexpected), errors.Is(err, wire.ErrSize),
		errors.Is(err, imsg.ErrMalformed), errors.Is(err, transport.ErrFDPassed):
		return fmt.Errorf("%w: %w", ErrProtocol, err)
	}
	return fmt.Errorf("%w: %w", ErrDisconnected, err)
}

// Summary returns relayd's runtime state: redirects, relays, tables and
// hosts. Hosts of disabled tables, and tables of disabled redirects, are
// not reported by relayd.
func (c *Client) Summary(ctx context.Context) (*Summary, error) {
	var s *Summary
	err := c.do(ctx, op{name: "summary"}, func(ctx context.Context, conn *protocol.Conn) error {
		raw, err := conn.Summary(ctx)
		if err != nil {
			return err
		}
		s = convertSummary(raw)
		return nil
	})
	return s, err
}

// Hosts returns all hosts relayd reports.
func (c *Client) Hosts(ctx context.Context) ([]Host, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	return s.Hosts, nil
}

// Host returns one host.
func (c *Client) Host(ctx context.Context, ref HostRef) (*Host, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	h, err := resolveHost(s, ref, "host")
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// Tables returns all tables relayd reports.
func (c *Client) Tables(ctx context.Context) ([]Table, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	return s.Tables, nil
}

// Table returns one table.
func (c *Client) Table(ctx context.Context, ref TableRef) (*Table, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	t, err := resolveTable(s, ref, "table")
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Relays returns all relays.
func (c *Client) Relays(ctx context.Context) ([]Relay, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	return s.Relays, nil
}

// Relay returns the relay with the given name.
func (c *Client) Relay(ctx context.Context, name string) (*Relay, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	var found []Relay
	for _, r := range s.Relays {
		if r.Name == name {
			found = append(found, r)
		}
	}
	if err := matchCount("relay", name, len(found)); err != nil {
		return nil, err
	}
	return &found[0], nil
}

// Redirects returns all redirects.
func (c *Client) Redirects(ctx context.Context) ([]Redirect, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	return s.Redirects, nil
}

// Routers is not supported: relayd on FreeBSD is built without routers.
func (c *Client) Routers(ctx context.Context) ([]Router, error) {
	return nil, &OpError{Operation: "routers", Err: ErrUnsupportedOperation}
}

// Statistics returns relay and redirect statistics. Counters keep relayd's
// semantics: see StatCounters.
func (c *Client) Statistics(ctx context.Context) (*Statistics, error) {
	s, err := c.Summary(ctx)
	if err != nil {
		return nil, err
	}
	st := &Statistics{CollectedAt: s.CollectedAt, Relays: map[uint32]RelayStats{}, Redirects: map[uint32]StatCounters{}}
	for _, r := range s.Relays {
		st.Relays[r.ID] = r.Stats
	}
	for _, r := range s.Redirects {
		if r.Stats != nil {
			st.Redirects[r.ID] = *r.Stats
		}
	}
	return st, nil
}

// WalkSessions calls fn for each active session, streaming them without
// collecting the full list. If fn returns an error, iteration stops (the
// rest of relayd's answer is discarded) and that error is returned.
//
// fn runs while the Client is busy with this exchange: another method of
// the same Client called from fn waits for it and fails when its context
// or timeout expires (Close is the exception: it interrupts the walk). Use
// Sessions, or a second Client, to combine sessions with other queries.
func (c *Client) WalkSessions(ctx context.Context, fn func(Session) error) error {
	var fnErr error
	err := c.do(ctx, op{name: "sessions"}, func(ctx context.Context, conn *protocol.Conn) error {
		now := c.dec.MonoNow()
		return conn.WalkSessions(ctx, func(ws wire.Session) error {
			if fnErr = fn(convertSession(ws, now)); fnErr != nil {
				return fnErr
			}
			return nil
		})
	})
	if fnErr != nil && errors.Is(err, fnErr) {
		return fnErr
	}
	return err
}

// Sessions returns all active sessions.
func (c *Client) Sessions(ctx context.Context) ([]Session, error) {
	var out []Session
	err := c.WalkSessions(ctx, func(s Session) error {
		out = append(out, s)
		return nil
	})
	return out, err
}

func refName(id *uint32, name string) string {
	if id != nil {
		return fmt.Sprintf("id %d", *id)
	}
	return name
}

// target selects the object of a command: a fixed ID, a resolver run
// against a fresh summary, or neither (no payload).
type target struct {
	id      *uint32
	resolve func(*Summary) (uint32, error)
}

// command resolves the target and sends one OK/FAIL command, both under
// the client lock, so no other request can interleave.
func (c *Client) command(ctx context.Context, o op, typ uint32, tg target) error {
	return c.do(ctx, o, func(ctx context.Context, conn *protocol.Conn) error {
		var payload []byte
		switch {
		case tg.id != nil:
			payload = c.dec.EncodeCtlID(*tg.id)
		case tg.resolve != nil:
			raw, err := conn.Summary(ctx)
			var sent *protocol.SentError
			if errors.As(err, &sent) {
				// The command itself has not been written: a read failure.
				return &OpError{Operation: o.name, Object: o.object, Err: classify(err, false)}
			}
			if err != nil {
				return err
			}
			id, err := tg.resolve(convertSummary(raw))
			if err != nil {
				return err
			}
			payload = c.dec.EncodeCtlID(id)
		}
		res, err := conn.Command(ctx, typ, payload)
		if err != nil {
			return err
		}
		if res == protocol.ResultFail {
			return &OpError{Operation: o.name, Object: o.object, Message: "daemon rejected request", Err: ErrRejected}
		}
		return nil
	})
}

func (c *Client) hostCommand(ctx context.Context, name string, typ uint32, ref HostRef) error {
	o := op{name: name, object: refName(ref.ID, ref.Name), mutating: true}
	return c.command(ctx, o, typ, target{id: ref.ID, resolve: func(s *Summary) (uint32, error) {
		h, err := resolveHost(s, ref, name)
		return h.ID, err
	}})
}

// EnableHost enables a host (relayctl host enable). A name reference is
// resolved against a fresh summary; host IDs change on reload.
func (c *Client) EnableHost(ctx context.Context, ref HostRef) error {
	return c.hostCommand(ctx, "enable-host", wire.CtlHostEnable, ref)
}

// DisableHost disables a host (relayctl host disable).
func (c *Client) DisableHost(ctx context.Context, ref HostRef) error {
	return c.hostCommand(ctx, "disable-host", wire.CtlHostDisable, ref)
}

func (c *Client) tableCommand(ctx context.Context, name string, typ uint32, ref TableRef) error {
	o := op{name: name, object: refName(ref.ID, ref.Name), mutating: true}
	return c.command(ctx, o, typ, target{id: ref.ID, resolve: func(s *Summary) (uint32, error) {
		t, err := resolveTable(s, ref, name)
		return t.ID, err
	}})
}

// EnableTable enables a table (relayctl table enable).
func (c *Client) EnableTable(ctx context.Context, ref TableRef) error {
	return c.tableCommand(ctx, "enable-table", wire.CtlTableEnable, ref)
}

// DisableTable disables a table (relayctl table disable).
func (c *Client) DisableTable(ctx context.Context, ref TableRef) error {
	return c.tableCommand(ctx, "disable-table", wire.CtlTableDisable, ref)
}

func (c *Client) redirectCommand(ctx context.Context, name string, typ uint32, ref RedirectRef) error {
	o := op{name: name, object: refName(ref.ID, ref.Name), mutating: true}
	return c.command(ctx, o, typ, target{id: ref.ID, resolve: func(s *Summary) (uint32, error) {
		r, err := resolveRedirect(s, ref, name)
		return r.ID, err
	}})
}

// EnableRedirect enables a redirect (relayctl redirect enable).
func (c *Client) EnableRedirect(ctx context.Context, ref RedirectRef) error {
	return c.redirectCommand(ctx, "enable-redirect", wire.CtlRdrEnable, ref)
}

// DisableRedirect disables a redirect (relayctl redirect disable).
func (c *Client) DisableRedirect(ctx context.Context, ref RedirectRef) error {
	return c.redirectCommand(ctx, "disable-redirect", wire.CtlRdrDisable, ref)
}

// Poll asks relayd to run its health checks now. relayd acknowledges the
// request; it does not report when the checks complete.
func (c *Client) Poll(ctx context.Context) error {
	return c.command(ctx, op{name: "poll", mutating: true}, wire.CtlPoll, target{})
}

// Reload asks relayd to reload its configuration file. relayd sends no
// reply: success means the request was delivered. Verify the result with
// Summary.
func (c *Client) Reload(ctx context.Context) error {
	return c.do(ctx, op{name: "reload", mutating: true}, func(ctx context.Context, conn *protocol.Conn) error {
		return conn.Notify(ctx, wire.CtlReload, nil)
	})
}

// Load asks relayd to load the configuration file at path (relayctl
// load). The path is read by relayd, so it must be absolute and readable
// by the daemon. relayd sends no reply: success means the request was
// delivered. Verify the result with Summary.
func (c *Client) Load(ctx context.Context, path string) error {
	o := op{name: "load", object: path, mutating: true}
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 || len(path) > imsg.MaxSize-imsg.HeaderSize {
		return &OpError{Operation: o.name, Object: path, Message: "path must be absolute and contain no NUL", Err: ErrInvalidArgument}
	}
	return c.do(ctx, o, func(ctx context.Context, conn *protocol.Conn) error {
		return conn.Notify(ctx, wire.CtlReload, []byte(path))
	})
}

// SetLogVerbose switches relayd's logging between verbose and brief
// (relayctl log verbose|brief). relayd sends no reply.
func (c *Client) SetLogVerbose(ctx context.Context, verbose bool) error {
	var v uint32 // relayd reads a native C int: 2 verbose, 0 brief
	if verbose {
		v = 2
	}
	level := binary.NativeEndian.AppendUint32(nil, v)
	return c.do(ctx, op{name: "log-verbose", mutating: true}, func(ctx context.Context, conn *protocol.Conn) error {
		return conn.Notify(ctx, wire.CtlVerbose, level)
	})
}

// now is replaced in tests.
var now = time.Now
