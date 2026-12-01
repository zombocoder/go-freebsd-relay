package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
)

type unixTransport struct {
	conn *net.UnixConn
	rd   *imsg.Reader
}

// Dial connects to the Unix socket at path.
func Dial(ctx context.Context, path string) (Transport, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	return FromConn(c.(*net.UnixConn)), nil
}

// FromConn wraps an established Unix connection.
func FromConn(c *net.UnixConn) Transport {
	t := &unixTransport{conn: c}
	t.rd = imsg.NewReader(fdRejectingReader{c})
	return t
}

func (t *unixTransport) Send(ctx context.Context, m imsg.Message) error {
	b, err := imsg.Compose(m.Type, m.PeerID, m.PID, m.Data)
	if err != nil {
		return err
	}
	return withContext(ctx, t.conn.SetWriteDeadline, func() error {
		for len(b) > 0 {
			n, err := t.conn.Write(b)
			if err != nil {
				return err
			}
			b = b[n:]
		}
		return nil
	})
}

func (t *unixTransport) Receive(ctx context.Context) (imsg.Message, error) {
	var m imsg.Message
	err := withContext(ctx, t.conn.SetReadDeadline, func() error {
		var err error
		m, err = t.rd.Next()
		return err
	})
	return m, err
}

func (t *unixTransport) Close() error { return t.conn.Close() }

// withContext runs fn with the connection deadline taken from ctx, and
// interrupts it when ctx is cancelled. Errors caused by ctx are returned as
// ctx.Err() (wrapped).
func withContext(ctx context.Context, setDeadline func(time.Time) error, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dl, _ := ctx.Deadline() // zero means none
	if err := setDeadline(dl); err != nil {
		return err
	}
	fired := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = setDeadline(time.Unix(1, 0))
		close(fired)
	})
	err := fn()
	if !stop() {
		<-fired // the interrupt ran; make sure it is finished
	}
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("%w (%v)", cerr, err)
		}
		// The socket deadline can fire just before ctx's own timer does.
		if errors.Is(err, os.ErrDeadlineExceeded) && !dl.IsZero() && !time.Now().Before(dl) {
			return fmt.Errorf("%w (%v)", context.DeadlineExceeded, err)
		}
	}
	return err
}

// fdRejectingReader reads with recvmsg so that any SCM_RIGHTS descriptors
// can be closed instead of leaking into the process.
type fdRejectingReader struct{ c *net.UnixConn }

func (r fdRejectingReader) Read(p []byte) (int, error) {
	oob := make([]byte, syscall.CmsgSpace(8*4))
	n, oobn, _, _, err := r.c.ReadMsgUnix(p, oob)
	if oobn > 0 {
		closePassedFDs(oob[:oobn])
		return 0, ErrFDPassed
	}
	return n, err
}

func closePassedFDs(oob []byte) {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return
	}
	for i := range msgs {
		fds, err := syscall.ParseUnixRights(&msgs[i])
		if err != nil {
			continue
		}
		for _, fd := range fds {
			_ = syscall.Close(fd)
		}
	}
}
