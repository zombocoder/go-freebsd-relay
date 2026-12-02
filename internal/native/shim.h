//go:build freebsd && cgo

/*
 * C shim between relayd's raw control-socket structures and Go.
 *
 * Everything relayd sends on its control socket is a byte copy of an
 * in-memory C structure. This shim is the only code that knows those
 * layouts: it is compiled against the vendored headers of the supported
 * relayd release (third_party/relayd) and converts each structure into a
 * small, pointer-free struct that Go copies out. The shim keeps no state
 * and retains no pointers.
 */
#ifndef RELAY_SHIM_H
#define RELAY_SHIM_H

#include <stddef.h>
#include <stdint.h>

#define RS_NAME_MAX 256 /* >= every relayd name buffer, incl. NUL */

struct rs_addr {
	uint8_t		family;		/* 0, AF_INET or AF_INET6 */
	uint8_t		addr[16];	/* 4 or 16 bytes used */
	uint16_t	port;		/* host byte order */
};

struct rs_host {
	uint32_t	id, parentid, tableid;
	char		name[RS_NAME_MAX];
	struct rs_addr	addr;
	int32_t		up;
	uint32_t	flags;
	uint64_t	check_cnt, up_cnt;
	int32_t		retry_cnt;
	uint16_t	he;
};

struct rs_table {
	uint32_t	id;
	char		name[RS_NAME_MAX];
	uint16_t	port;		/* host byte order */
	int32_t		check;
	uint32_t	flags;
	int32_t		up;
};

struct rs_rdr {
	uint32_t	id;
	char		name[RS_NAME_MAX];
	uint16_t	port;		/* host byte order */
	uint32_t	flags;
	uint32_t	table_id, backup_id;
};

struct rs_relay {
	uint32_t	id;
	char		name[RS_NAME_MAX];
	uint32_t	flags;
	struct rs_addr	addr;		/* listen address and port */
};

struct rs_stats {
	uint32_t	id;
	int32_t		proc;
	uint64_t	interval_sec;
	uint64_t	cnt;
	uint32_t	tick, avg, last, avg_hour, last_hour, avg_day, last_day;
};

struct rs_session {
	uint32_t	id, relayid;
	struct rs_addr	in, out, local;
	int64_t		start_ns, last_ns;	/* CLOCK_MONOTONIC */
	int32_t		pid;
	int32_t		done;
};

/* Sizes of the raw relayd structures, for the Go side. */
extern const size_t rs_size_ctl_id, rs_size_host, rs_size_table, rs_size_rdr,
    rs_size_relay, rs_size_stats, rs_size_relay_stats, rs_size_session;

/* Each decoder returns 0, or -1 if len is not the raw structure's size. */
int rs_decode_host(const void *buf, size_t len, struct rs_host *out);
int rs_decode_table(const void *buf, size_t len, struct rs_table *out);
int rs_decode_rdr(const void *buf, size_t len, struct rs_rdr *out);
int rs_decode_relay(const void *buf, size_t len, struct rs_relay *out);
int rs_decode_stats(const void *buf, size_t len, struct rs_stats *out);
/* Returns the number of entries before the first EMPTY_ID, or -1. */
int rs_decode_relay_stats(const void *buf, size_t len, struct rs_stats *out, int max);
int rs_decode_session(const void *buf, size_t len, struct rs_session *out);

/* Writes a struct ctl_id (rs_size_ctl_id bytes) selecting id. */
void rs_encode_ctl_id(uint32_t id, void *out);

int64_t rs_mono_now_ns(void);
const char *rs_host_error(int code);

#endif
