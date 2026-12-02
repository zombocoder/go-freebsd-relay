//go:build freebsd && cgo && relaytesthelpers

package native

/*
#include "shim_testhelpers.h"
*/
import "C"

import "unsafe"

func makeRaw(fn func(unsafe.Pointer) C.size_t) []byte {
	buf := make([]byte, 16384)
	n := fn(unsafe.Pointer(&buf[0]))
	return buf[:n]
}

// The functions below build raw relayd structures for tests.

func testHostRaw(v6 bool) []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t {
		var f C.int
		if v6 {
			f = 1
		}
		return C.rs_test_make_host(p, f)
	})
}

func testTableRaw() []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t { return C.rs_test_make_table(p) })
}

func testRdrRaw() []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t { return C.rs_test_make_rdr(p) })
}

func testRelayRaw() []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t { return C.rs_test_make_relay(p) })
}

func testRelayStatsRaw(n int) []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t { return C.rs_test_make_relay_stats(p, C.int(n)) })
}

func testSessionRaw() []byte {
	return makeRaw(func(p unsafe.Pointer) C.size_t { return C.rs_test_make_session(p) })
}
