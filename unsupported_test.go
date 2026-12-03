//go:build !freebsd || !cgo

package relay

import (
	"errors"
	"testing"
)

func TestOpenUnsupported(t *testing.T) {
	if _, err := Open(bg); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("err = %v", err)
	}
}
