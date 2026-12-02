//go:build freebsd && cgo

/*
 * Copyright (c) 2026 zombocoder. BSD-2-Clause.
 *
 * rs_host_error() below is copied from relayd usr.sbin/relayd/util.c
 * host_error(): Copyright (c) 2006 - 2013 Reyk Floeter <reyk@openbsd.org>,
 * ISC license (see THIRD_PARTY_NOTICES).
 */

#if !defined(__FreeBSD__) || !defined(__amd64__)
#error "go-freebsd-relay: the only supported ABI profile is freebsd-relayd-7.4.2024.01.15-p3/amd64"
#endif

/* OpenBSD's __dead is FreeBSD's __dead2; relayd.h expects the former. */
#include <sys/cdefs.h>
#ifndef __dead
#define __dead __dead2
#endif

#include "relayd.h"
#include "shim.h"

/*
 * ABI profile freebsd-relayd-7.4.2024.01.15-p3/amd64.
 * Values measured on FreeBSD 15.1-RELEASE amd64 against the vendored
 * headers (and against real LibreSSL headers, with identical results).
 */
_Static_assert(sizeof(struct imsg_hdr) == 16, "unsupported relayd ABI: imsg_hdr");
_Static_assert(sizeof(struct ctl_id) == 68, "unsupported relayd ABI: ctl_id");
_Static_assert(sizeof(struct ctl_status) == 40, "unsupported relayd ABI: ctl_status");
_Static_assert(sizeof(struct ctl_stats) == 56, "unsupported relayd ABI: ctl_stats");
_Static_assert(sizeof(struct host) == 720, "unsupported relayd ABI: host");
_Static_assert(sizeof(struct table) == 1672, "unsupported relayd ABI: table");
_Static_assert(sizeof(struct rdr) == 256, "unsupported relayd ABI: rdr");
_Static_assert(sizeof(struct relay) == 2968, "unsupported relayd ABI: relay");
_Static_assert(sizeof(struct rsession) == 1000, "unsupported relayd ABI: rsession");
_Static_assert(MAX_IMSGSIZE == 16384, "unsupported relayd ABI: MAX_IMSGSIZE");
_Static_assert(PROC_MAX_INSTANCES == 32, "unsupported relayd ABI: PROC_MAX_INSTANCES");
_Static_assert(MAX_NAME_SIZE == 64, "unsupported relayd ABI: MAX_NAME_SIZE");

#include <string.h>
#include <time.h>
#include <arpa/inet.h>
#include <netinet/in.h>

const size_t rs_size_ctl_id = sizeof(struct ctl_id);
const size_t rs_size_host = sizeof(struct host);
const size_t rs_size_table = sizeof(struct table);
const size_t rs_size_rdr = sizeof(struct rdr);
const size_t rs_size_relay = sizeof(struct relay);
const size_t rs_size_stats = sizeof(struct ctl_stats);
const size_t rs_size_relay_stats = sizeof(((struct relay *)0)->rl_stats);
const size_t rs_size_session = sizeof(struct rsession);

/* Copies a possibly unterminated fixed-size name, always terminating it. */
static void
copy_name(char *dst, const char *src, size_t srcsize)
{
	size_t n = strnlen(src, srcsize);
	if (n > RS_NAME_MAX - 1)
		n = RS_NAME_MAX - 1;
	memcpy(dst, src, n);
	dst[n] = '\0';
}

/*
 * Converts a sockaddr_storage. port_net is used when the structure keeps
 * the port outside the sockaddr (relayd does for relays and sessions);
 * pass -1 to take the port from the sockaddr itself.
 */
static void
copy_addr(struct rs_addr *dst, const struct sockaddr_storage *ss, int port_net)
{
	memset(dst, 0, sizeof(*dst));
	switch (ss->ss_family) {
	case AF_INET: {
		const struct sockaddr_in *sin = (const struct sockaddr_in *)ss;
		dst->family = AF_INET;
		memcpy(dst->addr, &sin->sin_addr, 4);
		dst->port = ntohs(port_net >= 0 ? (in_port_t)port_net : sin->sin_port);
		break;
	}
	case AF_INET6: {
		const struct sockaddr_in6 *sin6 = (const struct sockaddr_in6 *)ss;
		dst->family = AF_INET6;
		memcpy(dst->addr, &sin6->sin6_addr, 16);
		dst->port = ntohs(port_net >= 0 ? (in_port_t)port_net : sin6->sin6_port);
		break;
	}
	default:
		break;
	}
}

int
rs_decode_host(const void *buf, size_t len, struct rs_host *out)
{
	struct host h;

	if (len != sizeof(h))
		return (-1);
	memcpy(&h, buf, sizeof(h));	/* buf may be unaligned */
	memset(out, 0, sizeof(*out));
	out->id = h.conf.id;
	out->parentid = h.conf.parentid;
	out->tableid = h.conf.tableid;
	copy_name(out->name, h.conf.name, sizeof(h.conf.name));
	copy_addr(&out->addr, &h.conf.ss, -1);
	out->up = h.up;
	out->flags = h.flags;
	out->check_cnt = h.check_cnt;
	out->up_cnt = h.up_cnt;
	out->retry_cnt = h.retry_cnt;
	out->he = h.he;
	return (0);
}

int
rs_decode_table(const void *buf, size_t len, struct rs_table *out)
{
	struct table t;

	if (len != sizeof(t))
		return (-1);
	memcpy(&t, buf, sizeof(t));
	memset(out, 0, sizeof(*out));
	out->id = t.conf.id;
	copy_name(out->name, t.conf.name, sizeof(t.conf.name));
	out->port = ntohs(t.conf.port);
	out->check = t.conf.check;
	out->flags = t.conf.flags;
	out->up = t.up;
	return (0);
}

int
rs_decode_rdr(const void *buf, size_t len, struct rs_rdr *out)
{
	struct rdr r;

	if (len != sizeof(r))
		return (-1);
	memcpy(&r, buf, sizeof(r));
	memset(out, 0, sizeof(*out));
	out->id = r.conf.id;
	copy_name(out->name, r.conf.name, sizeof(r.conf.name));
	out->port = ntohs(r.conf.port);
	out->flags = r.conf.flags;
	out->table_id = r.conf.table_id;
	out->backup_id = r.conf.backup_id;
	return (0);
}

int
rs_decode_relay(const void *buf, size_t len, struct rs_relay *out)
{
	struct relay r;

	if (len != sizeof(r))
		return (-1);
	memcpy(&r, buf, sizeof(r));
	memset(out, 0, sizeof(*out));
	out->id = r.rl_conf.id;
	copy_name(out->name, r.rl_conf.name, sizeof(r.rl_conf.name));
	out->flags = r.rl_conf.flags;
	copy_addr(&out->addr, &r.rl_conf.ss, r.rl_conf.port);
	return (0);
}

static void
copy_stats(struct rs_stats *dst, const struct ctl_stats *s)
{
	memset(dst, 0, sizeof(*dst));
	dst->id = s->id;
	dst->proc = s->proc;
	dst->interval_sec = s->interval;
	dst->cnt = s->cnt;
	dst->tick = s->tick;
	dst->avg = s->avg;
	dst->last = s->last;
	dst->avg_hour = s->avg_hour;
	dst->last_hour = s->last_hour;
	dst->avg_day = s->avg_day;
	dst->last_day = s->last_day;
}

int
rs_decode_stats(const void *buf, size_t len, struct rs_stats *out)
{
	struct ctl_stats s;

	if (len != sizeof(s))
		return (-1);
	memcpy(&s, buf, sizeof(s));
	copy_stats(out, &s);
	return (0);
}

int
rs_decode_relay_stats(const void *buf, size_t len, struct rs_stats *out, int max)
{
	struct ctl_stats s[PROC_MAX_INSTANCES + 1];
	int i;

	if (len != sizeof(s) || max < 0)
		return (-1);
	memcpy(s, buf, sizeof(s));
	for (i = 0; i < PROC_MAX_INSTANCES + 1 && i < max; i++) {
		if (s[i].id == EMPTY_ID)
			break;
		copy_stats(&out[i], &s[i]);
	}
	return (i);
}

static int64_t
tv_ns(const struct timeval *tv)
{
	return ((int64_t)tv->tv_sec * 1000000000LL + (int64_t)tv->tv_usec * 1000LL);
}

int
rs_decode_session(const void *buf, size_t len, struct rs_session *out)
{
	struct rsession s;

	if (len != sizeof(s))
		return (-1);
	memcpy(&s, buf, sizeof(s));
	memset(out, 0, sizeof(*out));
	out->id = s.se_id;
	out->relayid = s.se_relayid;
	copy_addr(&out->in, &s.se_in.ss, s.se_in.port);
	copy_addr(&out->out, &s.se_out.ss, s.se_out.port);
	copy_addr(&out->local, &s.se_sockname, -1);
	out->start_ns = tv_ns(&s.se_tv_start);
	out->last_ns = tv_ns(&s.se_tv_last);
	out->pid = s.se_pid;
	out->done = s.se_done;
	return (0);
}

void
rs_encode_ctl_id(uint32_t id, void *out)
{
	struct ctl_id cid;

	memset(&cid, 0, sizeof(cid));
	cid.id = id;
	memcpy(out, &cid, sizeof(cid));
}

int64_t
rs_mono_now_ns(void)
{
	struct timespec ts;

	if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0)
		return (0);
	return ((int64_t)ts.tv_sec * 1000000000LL + ts.tv_nsec);
}

/* Copied from relayd util.c host_error() (ISC license). */
const char *
rs_host_error(int code)
{
	enum host_error he = (enum host_error)code;

	switch (he) {
	case HCE_NONE:
		return ("none");
		break;
	case HCE_ABORT:
		return ("aborted");
		break;
	case HCE_INTERVAL_TIMEOUT:
		return ("interval timeout");
		break;
	case HCE_ICMP_OK:
		return ("icmp ok");
		break;
	case HCE_ICMP_READ_TIMEOUT:
		return ("icmp read timeout");
		break;
	case HCE_ICMP_WRITE_TIMEOUT:
		return ("icmp write timeout");
		break;
	case HCE_TCP_SOCKET_ERROR:
		return ("tcp socket error");
		break;
	case HCE_TCP_SOCKET_LIMIT:
		return ("tcp socket limit");
		break;
	case HCE_TCP_SOCKET_OPTION:
		return ("tcp socket option");
		break;
	case HCE_TCP_CONNECT_FAIL:
		return ("tcp connect failed");
		break;
	case HCE_TCP_CONNECT_TIMEOUT:
		return ("tcp connect timeout");
		break;
	case HCE_TCP_CONNECT_OK:
		return ("tcp connect ok");
		break;
	case HCE_TCP_WRITE_TIMEOUT:
		return ("tcp write timeout");
		break;
	case HCE_TCP_WRITE_FAIL:
		return ("tcp write failed");
		break;
	case HCE_TCP_READ_TIMEOUT:
		return ("tcp read timeout");
		break;
	case HCE_TCP_READ_FAIL:
		return ("tcp read failed");
		break;
	case HCE_SCRIPT_OK:
		return ("script ok");
		break;
	case HCE_SCRIPT_FAIL:
		return ("script failed");
		break;
	case HCE_TLS_CONNECT_OK:
		return ("tls connect ok");
		break;
	case HCE_TLS_CONNECT_FAIL:
		return ("tls connect failed");
		break;
	case HCE_TLS_CONNECT_TIMEOUT:
		return ("tls connect timeout");
		break;
	case HCE_TLS_CONNECT_ERROR:
		return ("tls connect error");
		break;
	case HCE_TLS_READ_TIMEOUT:
		return ("tls read timeout");
		break;
	case HCE_TLS_WRITE_TIMEOUT:
		return ("tls write timeout");
		break;
	case HCE_TLS_READ_ERROR:
		return ("tls read error");
		break;
	case HCE_TLS_WRITE_ERROR:
		return ("tls write error");
		break;
	case HCE_SEND_EXPECT_FAIL:
		return ("send/expect failed");
		break;
	case HCE_SEND_EXPECT_OK:
		return ("send/expect ok");
		break;
	case HCE_HTTP_CODE_ERROR:
		return ("http code malformed");
		break;
	case HCE_HTTP_CODE_FAIL:
		return ("http code mismatch");
		break;
	case HCE_HTTP_CODE_OK:
		return ("http code ok");
		break;
	case HCE_HTTP_DIGEST_ERROR:
		return ("http digest malformed");
		break;
	case HCE_HTTP_DIGEST_FAIL:
		return ("http digest mismatch");
		break;
	case HCE_HTTP_DIGEST_OK:
		return ("http digest ok");
		break;
	}
	/* NOTREACHED */
	return ("invalid");
}
