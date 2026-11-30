package relay

import "testing"

func TestHostStateString(t *testing.T) {
	for s, want := range map[HostState]string{HostUnknown: "unknown", HostUp: "up", HostDown: "down"} {
		if s.String() != want {
			t.Errorf("%d.String() = %q, want %q", s, s.String(), want)
		}
	}
	if HostDown != -1 || HostUp != 1 || HostUnknown != 0 {
		t.Fatal("HostState values must equal relayd's enum host_status")
	}
}

func TestCheckTypeString(t *testing.T) {
	want := []string{"none", "icmp", "tcp", "http code", "http digest", "send expect", "send expect", "script"}
	for i, w := range want {
		if got := CheckType(i).String(); got != w {
			t.Errorf("CheckType(%d) = %q, want %q", i, got, w)
		}
	}
	if got := CheckType(99).String(); got != "invalid" {
		t.Errorf("CheckType(99) = %q", got)
	}
}

func TestHealthErrorStringFallback(t *testing.T) {
	saved := healthErrorName
	defer func() { healthErrorName = saved }()
	healthErrorName = nil
	if got := HealthError(9).String(); got != "error 9" {
		t.Fatalf("got %q", got)
	}
	healthErrorName = func(c uint16) string { return "tcp connect failed" }
	if got := HealthError(9).String(); got != "tcp connect failed" {
		t.Fatalf("got %q", got)
	}
}

func TestAvailability(t *testing.T) {
	if a, ok := (HealthStatus{}).Availability(); ok || a != 0 {
		t.Fatalf("no checks: %v %v", a, ok)
	}
	if a, ok := (HealthStatus{CheckCount: 4, UpCount: 3}).Availability(); !ok || a != 0.75 {
		t.Fatalf("3/4: %v %v", a, ok)
	}
}

func TestHostsDown(t *testing.T) {
	if _, ok := (Table{HostsKnown: false}).HostsDown(); ok {
		t.Fatal("unknown hosts must report ok=false")
	}
	tb := Table{HostsKnown: true, HostsUp: 1, Hosts: make([]Host, 3)}
	if n, ok := tb.HostsDown(); !ok || n != 2 {
		t.Fatalf("got %d %v", n, ok)
	}
}
