# relayd control protocol

This is the protocol audit behind go-freebsd-relay. It was done against the
source of the FreeBSD port `net/relayd`, release `7.4.2024.01.15-p3`
(KlaraSystems/freebsd-relayd, based on OpenBSD relayd 7.4; tarball sha256
`bd812c0cb837c35a11a0042f13ceda965f0bcb1468972889202cae0eb4964124`).
Source references are to `usr.sbin/relayd` and `usr.sbin/relayctl` in that
tarball.

## Transport

- Unix stream socket `/var/run/relayd.sock` (`RELAYD_SOCKET`). The path is
  compiled in; relayd has no option to change it. One relayd per host or
  jail.
- Created by relayd as `root:wheel`, mode `0660` (`control.c`).
- Framing: OpenBSD imsg. A 16-byte header in host byte order,
  `{u32 type; u16 len; u16 flags; u32 peerid; u32 pid}`, where `len`
  includes the header, followed by the payload. Maximum message size is
  `MAX_IMSGSIZE` = 16384 bytes.
- No file descriptors are passed on the control socket. The library closes
  any it receives and treats the message as a protocol error.
- There is no version negotiation. Compatibility comes from the ABI
  profile (see compatibility.md).

## Message types

Values are from `enum imsg_type` in `relayd.h` as compiled on FreeBSD,
where some entries are `#ifdef`'d out. `internal/native/asserts.go` checks
them at compile time.

| Name | Value | Direction |
|---|---|---|
| `IMSG_CTL_OK` | 1 | reply |
| `IMSG_CTL_FAIL` | 2 | reply |
| `IMSG_CTL_VERBOSE` | 3 | request |
| `IMSG_CTL_END` | 5 | reply terminator |
| `IMSG_CTL_RDR` | 6 | summary item |
| `IMSG_CTL_TABLE` | 7 | summary item |
| `IMSG_CTL_HOST` | 8 | summary item |
| `IMSG_CTL_RELAY` | 9 | summary item |
| `IMSG_CTL_SESSION` | 10 | request and session item |
| `IMSG_CTL_SHOW_SUM` | 16 | request |
| `IMSG_CTL_RDR_ENABLE` / `_DISABLE` | 17 / 18 | request |
| `IMSG_CTL_TABLE_ENABLE` / `_DISABLE` | 19 / 20 | request |
| `IMSG_CTL_HOST_ENABLE` / `_DISABLE` | 21 / 22 | request |
| `IMSG_CTL_RELOAD` | 25 | request |
| `IMSG_CTL_POLL` | 27 | request |
| `IMSG_CTL_NOTIFY` | 28 | request (monitoring, not used yet) |
| `IMSG_CTL_RDR_STATS` | 29 | summary item |
| `IMSG_CTL_RELAY_STATS` | 30 | summary item |

## Operations

Sizes are for amd64.

| Operation | Request type and payload | Response | Completion | Status |
|---|---|---|---|---|
| Summary | `SHOW_SUM`, empty | stream of RDR (`struct rdr`, 256 B), RDR_STATS (`struct ctl_stats`, 56 B), TABLE (`struct table`, 1672 B), HOST (`struct host`, 720 B), RELAY (`struct relay`, 2968 B), RELAY_STATS (`struct ctl_stats[33]`, 1848 B) | `CTL_END`, empty | supported |
| Sessions | `SESSION`, empty | stream of SESSION (`struct rsession`, 1000 B) | one `CTL_END`. pfe waits for every prefork relay process before sending it. | supported |
| Host/table/redirect enable/disable | the type, `struct ctl_id` (68 B: `u32 id` + `char name[64]`) | `CTL_OK` or `CTL_FAIL` | that reply | supported |
| Poll | `POLL`, empty | `CTL_OK` | `CTL_OK` | supported |
| Reload | `RELOAD`, empty | **none** | after the write | supported |
| Load file | `RELOAD`, path bytes with no NUL | **none** | after the write | supported |
| Log level | `VERBOSE`, `int` (0 brief, 2 verbose) | **none** | after the write | supported |
| Monitor | `NOTIFY`, empty | event stream | none (the stream does not end) | not yet (v0.3) |
| Shutdown | `SHUTDOWN` | none | — | intentionally not exposed |
| Routers | — | compiled out on FreeBSD (`#ifndef __FreeBSD__`) | — | unsupported |

### Summary ordering (`pfe.c` `show()`)

For each redirect, relayd sends: RDR; RDR_STATS (only if the redirect is
enabled); the main TABLE, followed by its HOSTs if the table is enabled;
then the backup TABLE and its HOSTs, if there is a backup. Then, for each
relay, it sends RELAY, RELAY_STATS, and TABLE + HOSTs for each table the
relay forwards to. A table shared by several relays is sent once per relay.
The library deduplicates by ID and treats a TABLE that follows a RELAY as
belonging to that relay. The summary ends with END.

What relayd leaves out:

- the hosts of a disabled table (`Table.HostsKnown == false`);
- the statistics, table and hosts of a disabled redirect;
- template tables. relayd copies every table a relay or redirect forwards
  to as `<name>:<port>`, with fresh table and host IDs (`parse.y`
  `table_inherit()`). Only these copies appear. `TableRef` matches either
  the full name or the base name.

### Statistics semantics (`struct ctl_stats`)

| Field | Meaning |
|---|---|
| `cnt` | cumulative count since start or reload (`StatCounters.Total`) |
| `interval` | statistics interval in seconds, `RELAY_STATINTERVAL` = 60 |
| `avg`, `last` | average and last value in the current interval |
| `avg_hour`, `last_hour`, `avg_day`, `last_day` | the same over an hour and a day |
| `tick` | internal tick counter |

Relays send one entry per prefork process, terminated by `id == EMPTY_ID`.
The relay processes push their counters to pfe every interval, so the
summary lags real traffic by up to 60 s. relayd keeps no byte counters
and no active-session gauge.

### Health data (`struct host`)

relayd provides `up` (`HOST_DOWN` -1, `HOST_UNKNOWN` 0, `HOST_UP` 1), the
`F_DISABLE` flag, `check_cnt`, `up_cnt`, `retry_cnt` and `he` (an
`enum host_error` code; the text comes from `util.c` `host_error()`). It
does not record check times, latency or error strings.

### Sessions (`struct rsession`)

The library uses `se_id`, `se_relayid`, `se_in` (client side: `ss` plus
`port` in network order), `se_out` (backend side), `se_sockname`,
`se_tv_start` and `se_tv_last` (taken with `CLOCK_MONOTONIC`, so the
library computes `Age` and `Idle` against the same clock), `se_pid` and
`se_done`. relayd keeps no per-session byte counters.

## Hazards the library guards against

- **A wrong payload size crashes relayd.** For enable/disable requests,
  `control.c` calls `fatalx("invalid imsg header len")` when the payload is
  not `sizeof(struct ctl_id)`. The library builds that payload only in C,
  from `sizeof` of the vendored type.
- **Pipelining closes the connection.** If a request arrives while
  `c->waiting` is set (during a sessions request), relayd closes the
  connection. The library never has more than one request in flight per
  connection.
- **Name lookups pick the first match.** relayd resolves names with
  `host_findbyname()` and similar functions, so ambiguity is invisible to
  it. The library resolves names itself against a fresh summary, rejects
  ambiguous names, and always sends IDs.
- **Reload, load and verbose have no reply.** The only way to observe
  their effect is a later summary.
- **PF is required.** relayd's pfe process fatals unless `/dev/pf` exists
  and PF is enabled (`pfe.c`), even when the configuration has no
  redirects.

## Re-running the ABI probe

The struct sizes above were measured on the test host by compiling a
probe against the vendored headers, and against real LibreSSL headers,
with identical results. The `_Static_assert`s in `internal/native/shim.c`
and the compile-time checks in `internal/native/asserts.go` repeat that
measurement on every build: any layout change fails compilation.
