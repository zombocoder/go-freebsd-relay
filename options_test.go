package relay

import (
	"errors"
	"log/slog"
	"testing"
	"time"
)

func TestOptionsDefaults(t *testing.T) {
	o := defaultOptions()
	if o.socket != "/var/run/relayd.sock" || o.timeout != 10*time.Second || o.logger == nil {
		t.Fatalf("defaults = %+v", o)
	}
}

func TestOptionsValidation(t *testing.T) {
	for name, opt := range map[string]Option{
		"relative socket": WithSocket("relayd.sock"),
		"empty socket":    WithSocket(""),
		"long socket":     WithSocket("/" + string(make([]byte, 110))),
		"zero timeout":    WithTimeout(0),
		"nil logger":      WithLogger(nil),
	} {
		o := defaultOptions()
		if err := opt(&o); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	o := defaultOptions()
	if err := WithABIProfile("other/amd64")(&o); !errors.Is(err, ErrIncompatibleABI) {
		t.Fatalf("WithABIProfile(other) = %v, want ErrIncompatibleABI", err)
	}
	if err := WithABIProfile(DefaultABIProfile)(&o); err != nil {
		t.Fatalf("WithABIProfile(default) = %v", err)
	}
	if err := WithSocket("/tmp/r.sock")(&o); err != nil || o.socket != "/tmp/r.sock" {
		t.Fatalf("WithSocket: %v %q", err, o.socket)
	}
	if err := WithLogger(slog.Default())(&o); err != nil {
		t.Fatal(err)
	}
}

func TestCapabilities(t *testing.T) {
	c := supportedCapabilities()
	if c.ABIProfile != "freebsd-relayd-7.4.2024.01.15-p3/amd64" || c.Monitoring || !c.Summary || !c.Reload || !c.LoggingControl {
		t.Fatalf("capabilities = %+v", c)
	}
}
