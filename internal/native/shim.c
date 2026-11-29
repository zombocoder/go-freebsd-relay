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
