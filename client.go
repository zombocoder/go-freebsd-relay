package relay

import (
	"context"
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
// re-established on the next call after a failure.
type Client struct {
	mu     sync.Mutex
	opts   clientOptions
	dial   dialFunc
	dec    wire.Decoder
	conn   *protocol.Conn
	closed bool
}

func newClient(ctx context.Context, o clientOptions, dial dialFunc, dec wire.Decoder) (*Client, error) {
	c := &Client{opts: o, dial: dial, dec: dec}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	if err := c.connect(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Close closes the connection. It is idempotent; afterwards every
// operation returns ErrClosed.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		return err
	}
	return nil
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

// connect dials the socket; c.mu must be held (or c unpublished).
func (c *Client) connect(ctx context.Context) error {
	t, err := c.dial(ctx, c.opts.socket)
	if err != nil {
		return dialError(c.opts.socket, err)
	}
	c.conn = protocol.NewConn(t, c.dec)
	c.opts.logger.Debug("relay: connected", "socket", c.opts.socket)
	return nil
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

// do runs fn on the connection with the client lock held.
func (c *Client) do(ctx context.Context, o op, fn func(ctx context.Context, conn *protocol.Conn) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return &OpError{Operation: o.name, Object: o.object, Err: ErrClosed}
	}
	if err := ctx.Err(); err != nil {
		return &OpError{Operation: o.name, Object: o.object, Err: err}
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	fresh := c.conn == nil
	if fresh {
		if err := c.connect(ctx); err != nil {
			err.(*OpError).Operation = o.name
			return err
		}
	}
	err := fn(ctx, c.conn)
	if c.conn.Broken() {
		c.conn = nil
	}
	if err != nil && !fresh && notDelivered(err) && ctx.Err() == nil {
		// A reused connection failed before anything was delivered
		// (typically relayd restarted since the last call): redial once.
		c.opts.logger.Debug("relay: stale connection, redialing", "op", o.name, "err", err)
		if cerr := c.connect(ctx); cerr != nil {
			cerr.(*OpError).Operation = o.name
			return cerr
		}
		err = fn(ctx, c.conn)
		if c.conn.Broken() {
			c.conn = nil
		}
	}
	if err == nil {
		return nil
	}
	var oe *OpError
	if errors.As(err, &oe) {
		return err // already classified (resolution, rejection)
	}
	c.opts.logger.Debug("relay: operation failed", "op", o.name, "err", err)
	return &OpError{Operation: o.name, Object: o.object, Err: classify(err, o.mutating)}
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
// fn runs while the Client is busy with this exchange: it must not call
// methods of the same Client (including Close), which would deadlock. Use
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
		return &OpError{Operation: o.name, Object: path, Message: "path must be absolute and contain no NUL"}
	}
	return c.do(ctx, o, func(ctx context.Context, conn *protocol.Conn) error {
		return conn.Notify(ctx, wire.CtlReload, []byte(path))
	})
}

// SetLogVerbose switches relayd's logging between verbose and brief
// (relayctl log verbose|brief). relayd sends no reply.
func (c *Client) SetLogVerbose(ctx context.Context, verbose bool) error {
	level := []byte{0, 0, 0, 0} // native int, little-endian amd64
	if verbose {
		level[0] = 2
	}
	return c.do(ctx, op{name: "log-verbose", mutating: true}, func(ctx context.Context, conn *protocol.Conn) error {
		return conn.Notify(ctx, wire.CtlVerbose, level)
	})
}

// now is replaced in tests.
var now = time.Now
