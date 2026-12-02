//go:build freebsd && cgo && relaytesthelpers

#ifndef RELAY_SHIM_TESTHELPERS_H
#define RELAY_SHIM_TESTHELPERS_H
#include <stddef.h>
size_t rs_test_make_host(void *out, int v6);
size_t rs_test_make_host_unterminated(void *out);
size_t rs_test_make_table(void *out);
size_t rs_test_make_rdr(void *out);
size_t rs_test_make_relay(void *out);
size_t rs_test_make_relay_stats(void *out, int n);
size_t rs_test_make_session(void *out);
#endif
