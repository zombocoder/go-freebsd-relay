//go:build integration && freebsd

package integration

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"

	relay "github.com/zombocoder/go-freebsd-relay"
)

// openFDs counts the process's open file descriptors (fdescfs may not be
// mounted, so /dev/fd cannot be used).
func openFDs() int {
	n := 0
	for fd := 0; fd < 4096; fd++ {
		if _, err := fcntl(fd); err == nil {
			n++
		}
	}
	return n
}

func fcntl(fd int) (int, error) {
	r, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0)
	if e != 0 {
		return 0, e
	}
	return int(r), nil
}

func TestRepeatedLifecycleNoLeaks(t *testing.T) {
	ctx := context.Background()
	cycle := func() {
		c, err := relay.Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Summary(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Sessions(ctx); err != nil {
			t.Fatal(err)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	cycle() // warm up lazily created runtime descriptors
	runtime.GC()
	fds, gs := openFDs(), runtime.NumGoroutine()
	for i := 0; i < 200; i++ {
		cycle()
	}
	time.Sleep(time.Second)
	runtime.GC()
	if after := openFDs(); after != fds {
		t.Errorf("open descriptors: %d before, %d after", fds, after)
	}
	if after := runtime.NumGoroutine(); after > gs+2 {
		t.Errorf("goroutines: %d before, %d after", gs, after)
	}
}

func TestConcurrentClient(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	ref := relay.HostRef{Name: "10.250.0.3"}
	t.Cleanup(func() { _ = c.EnableHost(ctx, ref) })
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for g := 0; g < 20; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				var err error
				switch (g + i) % 4 {
				case 0:
					_, err = c.Summary(ctx)
				case 1:
					_, err = c.Sessions(ctx)
				case 2:
					err = c.DisableHost(ctx, ref)
				default:
					err = c.EnableHost(ctx, ref)
				}
				if err != nil {
					errs <- err
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// relayd restarted between two calls: the client's next call redials
// transparently and succeeds.
func TestRestartBetweenCalls(t *testing.T) {
	c := openClient(t)
	summary(t, c)
	restartRelayd(t, basicConf)
	if _, err := c.Summary(context.Background()); err != nil {
		t.Fatalf("first call after restart: %v", err)
	}
	id := mustTable(t, summary(t, c), "t2").Hosts[0].ID
	restartRelayd(t, basicConf)
	if err := c.DisableHost(context.Background(), relay.HostRef{ID: &id}); err != nil {
		t.Fatalf("mutation after restart: %v", err)
	}
	if err := c.EnableHost(context.Background(), relay.HostRef{ID: &id}); err != nil {
		t.Fatal(err)
	}
}

// Runs last among the lifecycle tests: it restarts relayd.
func TestDaemonKilled(t *testing.T) {
	c := openClient(t)
	ctx := context.Background()
	summary(t, c)
	killRelayd(t)
	if _, err := c.Summary(ctx); !errors.Is(err, relay.ErrDisconnected) {
		t.Fatalf("after kill: err = %v, want ErrDisconnected", err)
	}
	if err := startRelayd(basicConf); err != nil {
		dumpLog()
		t.Fatal(err)
	}
	// The same client reconnects on the next call.
	if _, err := c.Summary(ctx); err != nil {
		t.Fatalf("after restart: %v", err)
	}
}
