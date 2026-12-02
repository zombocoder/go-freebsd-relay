//go:build freebsd && cgo && relaytesthelpers

/*
 * Test helpers: build raw relayd structures the way relayd fills them, so
 * the decoders can be tested without a daemon. Compiled into the Go
 * package only with -tags relaytesthelpers, and into the standalone
 * sanitizer test (make test-native).
 */
#include <sys/cdefs.h>
#ifndef __dead
#define __dead __dead2
#endif
#include <arpa/inet.h>
#include <string.h>
#include "relayd.h"
#include "shim_testhelpers.h"

static void
set_in4(struct sockaddr_storage *ss, const char *a, uint16_t port)
{
	struct sockaddr_in *sin = (struct sockaddr_in *)ss;
	memset(ss, 0, sizeof(*ss));
	sin->sin_family = AF_INET;
	sin->sin_len = sizeof(*sin);
	sin->sin_port = htons(port);
	inet_pton(AF_INET, a, &sin->sin_addr);
}

static void
set_in6(struct sockaddr_storage *ss, const char *a, uint16_t port)
{
	struct sockaddr_in6 *sin6 = (struct sockaddr_in6 *)ss;
	memset(ss, 0, sizeof(*ss));
	sin6->sin6_family = AF_INET6;
	sin6->sin6_len = sizeof(*sin6);
	sin6->sin6_port = htons(port);
	inet_pton(AF_INET6, a, &sin6->sin6_addr);
}

size_t
rs_test_make_host(void *out, int v6)
{
	struct host h;
	memset(&h, 0xa5, sizeof(h));	/* garbage in pointers/unused fields */
	h.conf.id = 7;
	h.conf.parentid = 0;
	h.conf.tableid = 3;
	memset(h.conf.name, 0, sizeof(h.conf.name));
	strlcpy(h.conf.name, v6 ? "fd00::1" : "web1", sizeof(h.conf.name));
	if (v6)
		set_in6(&h.conf.ss, "fd00::1", 0);
	else
		set_in4(&h.conf.ss, "10.250.0.1", 0);
	h.up = HOST_DOWN;
	h.flags = F_DISABLE;
	h.check_cnt = 4;
	h.up_cnt = 3;
	h.retry_cnt = 2;
	h.he = HCE_TCP_CONNECT_FAIL;
	memcpy(out, &h, sizeof(h));
	return sizeof(h);
}

size_t
rs_test_make_host_unterminated(void *out)
{
	struct host h;
	rs_test_make_host(&h, 0);
	memset(h.conf.name, 'x', sizeof(h.conf.name));	/* no NUL */
	memcpy(out, &h, sizeof(h));
	return sizeof(h);
}

size_t
rs_test_make_table(void *out)
{
	struct table t;
	memset(&t, 0xa5, sizeof(t));
	t.conf.id = 3;
	memset(t.conf.name, 0, sizeof(t.conf.name));
	strlcpy(t.conf.name, "t1", sizeof(t.conf.name));
	t.conf.port = htons(18081);
	t.conf.check = CHECK_TCP;
	t.conf.flags = 0;
	t.up = 2;
	memcpy(out, &t, sizeof(t));
	return sizeof(t);
}

size_t
rs_test_make_rdr(void *out)
{
	struct rdr r;
	memset(&r, 0xa5, sizeof(r));
	r.conf.id = 1;
	memset(r.conf.name, 0, sizeof(r.conf.name));
	strlcpy(r.conf.name, "w", sizeof(r.conf.name));
	r.conf.port = htons(18200);
	r.conf.flags = F_DISABLE;
	r.conf.table_id = 3;
	r.conf.backup_id = EMPTY_TABLE;
	memcpy(out, &r, sizeof(r));
	return sizeof(r);
}

size_t
rs_test_make_relay(void *out)
{
	struct relay r;
	memset(&r, 0xa5, sizeof(r));
	r.rl_conf.id = 5;
	memset(r.rl_conf.name, 0, sizeof(r.rl_conf.name));
	strlcpy(r.rl_conf.name, "r1", sizeof(r.rl_conf.name));
	r.rl_conf.flags = 0;
	set_in4(&r.rl_conf.ss, "10.250.0.1", 0);
	r.rl_conf.port = htons(18080);
	memcpy(out, &r, sizeof(r));
	return sizeof(r);
}

size_t
rs_test_make_relay_stats(void *out, int n)
{
	struct ctl_stats s[PROC_MAX_INSTANCES + 1];
	memset(s, 0, sizeof(s));
	for (int i = 0; i <= PROC_MAX_INSTANCES; i++)
		s[i].id = (i < n) ? 5 : EMPTY_ID;
	for (int i = 0; i < n; i++) {
		s[i].proc = i;
		s[i].interval = 10;
		s[i].cnt = 100 + i;
		s[i].avg = 1;
		s[i].last = 2;
		s[i].avg_hour = 3;
		s[i].last_hour = 4;
		s[i].avg_day = 5;
		s[i].last_day = 6;
		s[i].tick = 7;
	}
	memcpy(out, s, sizeof(s));
	return sizeof(s);
}

size_t
rs_test_make_session(void *out)
{
	struct rsession s;
	memset(&s, 0xa5, sizeof(s));
	s.se_id = 42;
	s.se_relayid = 5;
	set_in4(&s.se_in.ss, "10.250.0.9", 0);
	s.se_in.port = htons(40000);
	set_in6(&s.se_out.ss, "fd00::2", 0);
	s.se_out.port = htons(18081);
	set_in4(&s.se_sockname, "10.250.0.1", 18080);
	s.se_tv_start.tv_sec = 100;
	s.se_tv_start.tv_usec = 500000;
	s.se_tv_last.tv_sec = 105;
	s.se_tv_last.tv_usec = 0;
	s.se_pid = 1234;
	s.se_done = 0;
	memcpy(out, &s, sizeof(s));
	return sizeof(s);
}
