//go:build ignore

/*
 * Standalone C tests for the shim, built with AddressSanitizer and
 * UndefinedBehaviorSanitizer by `make test-native`.
 */
#include <sys/socket.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "shim.h"
#include "shim_testhelpers.h"

static int failures;
#define CHECK(c) do { if (!(c)) { fprintf(stderr, "%s:%d: CHECK(%s) failed\n", __FILE__, __LINE__, #c); failures++; } } while (0)

static unsigned char buf[16384];

static void
test_host(void)
{
	struct rs_host h;
	size_t n = rs_test_make_host(buf, 0);
	CHECK(n == rs_size_host);
	CHECK(rs_decode_host(buf, n, &h) == 0);
	CHECK(h.id == 7 && h.parentid == 0 && h.tableid == 3);
	CHECK(strcmp(h.name, "web1") == 0);
	CHECK(h.addr.family == AF_INET);
	CHECK(memcmp(h.addr.addr, "\x0a\xfa\x00\x01", 4) == 0);
	CHECK(h.up == -1 && h.flags == 1);
	CHECK(h.check_cnt == 4 && h.up_cnt == 3 && h.retry_cnt == 2);
	CHECK(strcmp(rs_host_error(h.he), "tcp connect failed") == 0);

	n = rs_test_make_host(buf, 1);
	CHECK(rs_decode_host(buf, n, &h) == 0);
	CHECK(h.addr.family == AF_INET6);
	CHECK(h.addr.addr[0] == 0xfd && h.addr.addr[15] == 1);

	n = rs_test_make_host_unterminated(buf);
	CHECK(rs_decode_host(buf, n, &h) == 0);
	CHECK(strlen(h.name) < RS_NAME_MAX);

	CHECK(rs_decode_host(buf, n - 1, &h) == -1);
	CHECK(rs_decode_host(buf, n + 1, &h) == -1);
	CHECK(rs_decode_host(buf, 0, &h) == -1);
}

static void
test_table_rdr_relay(void)
{
	struct rs_table t;
	struct rs_rdr r;
	struct rs_relay rl;
	size_t n;

	n = rs_test_make_table(buf);
	CHECK(rs_decode_table(buf, n, &t) == 0);
	CHECK(t.id == 3 && strcmp(t.name, "t1") == 0 && t.port == 18081 && t.check == 2 && t.up == 2);
	CHECK(rs_decode_table(buf, n - 1, &t) == -1);

	n = rs_test_make_rdr(buf);
	CHECK(rs_decode_rdr(buf, n, &r) == 0);
	CHECK(r.id == 1 && strcmp(r.name, "w") == 0 && r.port == 18200 && r.flags == 1);
	CHECK(r.table_id == 3 && r.backup_id == 0xffffffffu);
	CHECK(rs_decode_rdr(buf, n + 1, &r) == -1);

	n = rs_test_make_relay(buf);
	CHECK(rs_decode_relay(buf, n, &rl) == 0);
	CHECK(rl.id == 5 && strcmp(rl.name, "r1") == 0 && rl.addr.family == AF_INET && rl.addr.port == 18080);
	CHECK(rs_decode_relay(buf, 0, &rl) == -1);
}

static void
test_stats(void)
{
	struct rs_stats s[33];
	size_t n = rs_test_make_relay_stats(buf, 2);
	CHECK(n == rs_size_relay_stats);
	CHECK(rs_decode_relay_stats(buf, n, s, 33) == 2);
	CHECK(s[0].id == 5 && s[1].proc == 1 && s[1].cnt == 101 && s[0].interval_sec == 10);
	CHECK(s[0].avg == 1 && s[0].last == 2 && s[0].avg_hour == 3 && s[0].last_hour == 4 && s[0].avg_day == 5 && s[0].last_day == 6 && s[0].tick == 7);
	CHECK(rs_decode_relay_stats(buf, n, s, 33) == 2);
	n = rs_test_make_relay_stats(buf, 33);
	CHECK(rs_decode_relay_stats(buf, n, s, 33) == 33);
	CHECK(rs_decode_relay_stats(buf, n, s, 4) == 4);
	CHECK(rs_decode_relay_stats(buf, n - 1, s, 33) == -1);
	CHECK(rs_decode_stats(buf, rs_size_stats, s) == 0 && s[0].id == 5);
	CHECK(rs_decode_stats(buf, rs_size_stats + 1, s) == -1);
}

static void
test_session(void)
{
	struct rs_session s;
	size_t n = rs_test_make_session(buf);
	CHECK(rs_decode_session(buf, n, &s) == 0);
	CHECK(s.id == 42 && s.relayid == 5 && s.pid == 1234 && s.done == 0);
	CHECK(s.in.family == AF_INET && s.in.port == 40000);
	CHECK(s.out.family == AF_INET6 && s.out.port == 18081);
	CHECK(s.local.family == AF_INET && s.local.port == 18080);
	CHECK(s.start_ns == 100500000000LL && s.last_ns == 105000000000LL);
	CHECK(rs_decode_session(buf, n - 1, &s) == -1);
}

static void
test_misc(void)
{
	unsigned char id[128];
	memset(id, 0xff, sizeof(id));
	rs_encode_ctl_id(9, id);
	CHECK(id[0] == 9 && id[1] == 0 && id[2] == 0 && id[3] == 0);
	for (size_t i = 4; i < rs_size_ctl_id; i++)
		CHECK(id[i] == 0);
	CHECK(id[rs_size_ctl_id] == 0xff);	/* no overrun */
	CHECK(rs_size_ctl_id == 68);
	CHECK(rs_mono_now_ns() > 0);
	CHECK(strcmp(rs_host_error(0), "none") == 0);
	CHECK(strcmp(rs_host_error(9999), "invalid") == 0);
}

int
main(void)
{
	test_host();
	test_table_rdr_relay();
	test_stats();
	test_session();
	test_misc();
	if (failures) {
		fprintf(stderr, "%d failure(s)\n", failures);
		return 1;
	}
	printf("shim_test: all checks passed\n");
	return 0;
}
