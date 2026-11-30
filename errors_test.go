package relay

import (
	"errors"
	"testing"
)

func TestOpErrorIsAs(t *testing.T) {
	err := error(&OpError{Operation: "disable-host", Object: "web1", Message: "daemon rejected request", Err: ErrRejected})
	if !errors.Is(err, ErrRejected) {
		t.Fatal("errors.Is(err, ErrRejected) = false")
	}
	var oe *OpError
	if !errors.As(err, &oe) || oe.Object != "web1" {
		t.Fatalf("errors.As failed: %v", oe)
	}
	want := "relay: disable-host web1: daemon rejected request: request rejected by daemon"
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestOpErrorOmitsEmptyParts(t *testing.T) {
	err := &OpError{Operation: "summary", Err: ErrDisconnected}
	if got, want := err.Error(), "relay: summary: daemon disconnected"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}
