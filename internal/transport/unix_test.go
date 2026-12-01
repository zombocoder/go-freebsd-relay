package transport

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
)

func socketpair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conv := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "sp")
		c, err := net.FileConn(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		return c.(*net.UnixConn)
	}
	a, b := conv(fds[0]), conv(fds[1])
	t.Cleanup(func() { a.Close(); b.Close() })
	return a, b
}

func TestSendReceiveRoundTrip(t *testing.T) {
	a, b := socketpair(t)
	ta, tb := FromConn(a), FromConn(b)
	ctx := context.Background()
	if err := ta.Send(ctx, imsg.Message{Header: imsg.Header{Type: 16}, Data: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	m, err := tb.Receive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != 16 || string(m.Data) != "x" || m.Len != 17 {
		t.Fatalf("got %+v", m)
	}
}

func TestReceiveCancel(t *testing.T) {
	a, _ := socketpair(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := FromConn(a).Receive(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("cancellation took too long")
	}
}

func TestReceiveDeadline(t *testing.T) {
	a, _ := socketpair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := FromConn(a).Receive(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}

func TestSendAlreadyCancelled(t *testing.T) {
	a, b := socketpair(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := FromConn(a).Send(ctx, imsg.Message{Header: imsg.Header{Type: 1}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	b.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if n, _ := b.Read(make([]byte, 16)); n != 0 {
		t.Fatal("cancelled send wrote bytes")
	}
}

// lowestFreeFD returns the descriptor number the kernel hands out next.
func lowestFreeFD(t *testing.T) int {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	n := int(f.Fd())
	f.Close()
	return n
}

func TestRejectsPassedFD(t *testing.T) {
	a, b := socketpair(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	msg, _ := imsg.Compose(5, 0, 0, nil)
	before := lowestFreeFD(t)
	if _, _, err := b.WriteMsgUnix(msg, syscall.UnixRights(int(r.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	_, err = FromConn(a).Receive(context.Background())
	if !errors.Is(err, ErrFDPassed) {
		t.Fatalf("err = %v, want ErrFDPassed", err)
	}
	if after := lowestFreeFD(t); after != before {
		t.Fatalf("received descriptor leaked: lowest free fd %d before, %d after", before, after)
	}
}

func TestDialMissingSocket(t *testing.T) {
	_, err := Dial(context.Background(), "/nonexistent/relayd.sock")
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("err = %v, want ENOENT", err)
	}
}

func TestDialAndClose(t *testing.T) {
	path := t.TempDir() + "/s.sock"
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			msg, _ := imsg.Compose(1, 0, 0, nil)
			c.Write(msg)
			c.Close()
		}
	}()
	tr, err := Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := tr.Receive(context.Background()); err != nil || m.Type != 1 {
		t.Fatalf("receive: %v %+v", err, m)
	}
	if err := tr.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMockRecordsSent(t *testing.T) {
	m, tr := NewMock()
	ctx := context.Background()
	if err := tr.Send(ctx, imsg.Message{Header: imsg.Header{Type: 16}}); err != nil {
		t.Fatal(err)
	}
	if s := m.Sent(); len(s) != 1 || s[0].Type != 16 {
		t.Fatalf("sent = %+v", s)
	}
	m.Reply(imsg.Message{Header: imsg.Header{Type: 5}})
	if got, err := tr.Receive(ctx); err != nil || got.Type != 5 {
		t.Fatalf("receive: %v %+v", err, got)
	}
	m.CloseRemote()
	if _, err := tr.Receive(ctx); err == nil {
		t.Fatal("want error after CloseRemote")
	}
}
