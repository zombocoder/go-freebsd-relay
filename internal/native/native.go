//go:build freebsd && cgo

package native

/*
#include <sys/socket.h>
#include "shim.h"
*/
import "C"

import (
	"fmt"
	"net/netip"
	"time"
	"unsafe"

	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

type decoder struct{}

// New returns the native wire.Decoder for the compiled-in ABI profile.
func New() wire.Decoder { return decoder{} }

// ptr returns a pointer to b's data for the duration of a C call; C does
// not retain it.
func ptr(b []byte) unsafe.Pointer { return unsafe.Pointer(&b[0]) }

func sizeErr(what string, got int, want C.size_t) error {
	return fmt.Errorf("%w: %s payload is %d bytes, want %d", wire.ErrSize, what, got, int(want))
}

func goAddr(a *C.struct_rs_addr) netip.Addr {
	switch a.family {
	case C.AF_INET:
		return netip.AddrFrom4(*(*[4]byte)(unsafe.Pointer(&a.addr[0])))
	case C.AF_INET6:
		return netip.AddrFrom16(*(*[16]byte)(unsafe.Pointer(&a.addr[0])))
	}
	return netip.Addr{}
}

func goAddrPort(a *C.struct_rs_addr) netip.AddrPort {
	ip := goAddr(a)
	if !ip.IsValid() {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(ip, uint16(a.port))
}

func goName(n *[C.RS_NAME_MAX]C.char) string { return C.GoString(&n[0]) }

func (decoder) Host(b []byte) (wire.Host, error) {
	var h C.struct_rs_host
	if len(b) == 0 || C.rs_decode_host(ptr(b), C.size_t(len(b)), &h) != 0 {
		return wire.Host{}, sizeErr("host", len(b), C.rs_size_host)
	}
	return wire.Host{
		ID: uint32(h.id), ParentID: uint32(h.parentid), TableID: uint32(h.tableid),
		Name: goName(&h.name), Addr: goAddr(&h.addr),
		Up: int8(h.up), Flags: uint32(h.flags),
		CheckCnt: uint64(h.check_cnt), UpCnt: uint64(h.up_cnt),
		RetryCnt: int32(h.retry_cnt), HE: uint16(h.he),
	}, nil
}

func (decoder) Table(b []byte) (wire.Table, error) {
	var t C.struct_rs_table
	if len(b) == 0 || C.rs_decode_table(ptr(b), C.size_t(len(b)), &t) != 0 {
		return wire.Table{}, sizeErr("table", len(b), C.rs_size_table)
	}
	return wire.Table{ID: uint32(t.id), Name: goName(&t.name), Port: uint16(t.port),
		Check: int32(t.check), Flags: uint32(t.flags), Up: int32(t.up)}, nil
}

func (decoder) Rdr(b []byte) (wire.Rdr, error) {
	var r C.struct_rs_rdr
	if len(b) == 0 || C.rs_decode_rdr(ptr(b), C.size_t(len(b)), &r) != 0 {
		return wire.Rdr{}, sizeErr("redirect", len(b), C.rs_size_rdr)
	}
	return wire.Rdr{ID: uint32(r.id), Name: goName(&r.name), Port: uint16(r.port),
		Flags: uint32(r.flags), TableID: uint32(r.table_id), BackupID: uint32(r.backup_id)}, nil
}

func (decoder) Relay(b []byte) (wire.Relay, error) {
	var r C.struct_rs_relay
	if len(b) == 0 || C.rs_decode_relay(ptr(b), C.size_t(len(b)), &r) != 0 {
		return wire.Relay{}, sizeErr("relay", len(b), C.rs_size_relay)
	}
	return wire.Relay{ID: uint32(r.id), Name: goName(&r.name), Flags: uint32(r.flags), Addr: goAddrPort(&r.addr)}, nil
}

func goStats(s *C.struct_rs_stats) wire.Stats {
	return wire.Stats{
		ID: uint32(s.id), Proc: int32(s.proc),
		Interval: time.Duration(s.interval_sec) * time.Second, Cnt: uint64(s.cnt),
		Tick: uint32(s.tick), Avg: uint32(s.avg), Last: uint32(s.last),
		AvgHour: uint32(s.avg_hour), LastHour: uint32(s.last_hour),
		AvgDay: uint32(s.avg_day), LastDay: uint32(s.last_day),
	}
}

func (decoder) Stats(b []byte) (wire.Stats, error) {
	var s C.struct_rs_stats
	if len(b) == 0 || C.rs_decode_stats(ptr(b), C.size_t(len(b)), &s) != 0 {
		return wire.Stats{}, sizeErr("stats", len(b), C.rs_size_stats)
	}
	return goStats(&s), nil
}

func (decoder) RelayStats(b []byte) ([]wire.Stats, error) {
	var s [wire.ProcMax + 1]C.struct_rs_stats
	n := C.int(-1)
	if len(b) > 0 {
		n = C.rs_decode_relay_stats(ptr(b), C.size_t(len(b)), &s[0], C.int(len(s)))
	}
	if n < 0 {
		return nil, sizeErr("relay stats", len(b), C.rs_size_relay_stats)
	}
	out := make([]wire.Stats, int(n))
	for i := range out {
		out[i] = goStats(&s[i])
	}
	return out, nil
}

func (decoder) Session(b []byte) (wire.Session, error) {
	var s C.struct_rs_session
	if len(b) == 0 || C.rs_decode_session(ptr(b), C.size_t(len(b)), &s) != 0 {
		return wire.Session{}, sizeErr("session", len(b), C.rs_size_session)
	}
	return wire.Session{
		ID: uint32(s.id), RelayID: uint32(s.relayid),
		In: goAddrPort(&s.in), Out: goAddrPort(&s.out), Local: goAddrPort(&s.local),
		StartMono: time.Duration(s.start_ns), LastMono: time.Duration(s.last_ns),
		PID: int32(s.pid), Done: s.done != 0,
	}, nil
}

func (decoder) EncodeCtlID(id uint32) []byte {
	b := make([]byte, int(C.rs_size_ctl_id))
	C.rs_encode_ctl_id(C.uint32_t(id), ptr(b))
	return b
}

func (decoder) MonoNow() time.Duration { return time.Duration(C.rs_mono_now_ns()) }

func (decoder) HealthErrorName(code uint16) string {
	return C.GoString(C.rs_host_error(C.int(code)))
}
