# Compatibility

relayd has no protocol version negotiation, and its control socket carries
raw C structures. Compatibility is therefore defined per **ABI profile**:
an exact relayd release on an exact architecture. The library compiles
against the vendored headers of that release (`third_party/relayd`). The
build fails if any structure size or message number differs from the
profile.

## Tested matrix

| ABI profile | relayd package | Upstream | FreeBSD | Arch | Go | Result | Date |
|---|---|---|---|---|---|---|---|
| `freebsd-relayd-7.4.2024.01.15-p3/amd64` | `relayd-7.4.2024.01.15.p3` (pkg) | KlaraSystems/freebsd-relayd `7.4.2024.01.15-p3` (OpenBSD relayd 7.4) | 15.1-RELEASE-p6 | amd64 | 1.26 | unit, native (ASan/UBSan), integration: pass | 2026-12-06 |
| `freebsd-relayd-7.4.2024.01.15-p3/amd64` | `relayd-7.4.2024.01.15.p3` (pkg) | same | 15.1-RELEASE-p3 (CI) | amd64 | stable | unit, native (ASan/UBSan), integration: pass | 2026-12-06 |
| `freebsd-relayd-7.4.2024.01.15-p3/amd64` | `relayd-7.4.2024.01.15.p3` (pkg) | same | 14.5-RELEASE (CI) | amd64 | stable | unit, native (ASan/UBSan), integration: pass | 2026-12-06 |

The OS version alone says nothing about compatibility. What matters is the
relayd package version.

| Platform | Status |
|---|---|
| FreeBSD 15.x amd64 | supported (profile above), tested in CI on 15.1 |
| FreeBSD 14.x amd64 | supported with the same package version, tested in CI on 14.5 |
| FreeBSD arm64 | planned: needs its own profile |
| Linux, macOS, FreeBSD without cgo | the package compiles; `Open` returns `ErrUnsupportedPlatform` |

## Runtime requirements

- relayd running with PF loaded **and enabled**. relayd refuses to start
  otherwise.
- The caller can open `/var/run/relayd.sock`, which relayd creates as
  `root:wheel 0660`: run as root, or as a member of `wheel`.

## Differences from the original specification

The design follows specification v1.0.0 §29: fields and operations that
relayd does not provide are removed or replaced.

| Spec | Implemented | Reason |
|---|---|---|
| Transport in the C shim | imsg framing and transport in Go; C only decodes structures | natural context cancellation; same ABI guarantees |
| `HealthStatus.LastCheck`, `LastError`, `ResponseLatency`, `SuccessCount`, `FailureCount` | `CheckCount`, `UpCount`, `RetryCount`, `Error` (`HealthError` code with relayd's text) | relayd records only these |
| `Session.BytesIn`, `BytesOut`, `CreatedAt` | `Age`, `Idle`, `Local`, `PID`, `Done` | no byte counters; times are monotonic |
| `RelayStats{Connections, ActiveSessions, ConnectionsLast, BytesIn, BytesOut}` | `StatCounters{Total, Interval, Avg, Last, AvgHour, LastHour, AvgDay, LastDay}`, per process and summed | relayd's native counters |
| `Table.HostsDown` field | `HostsKnown` field + `HostsDown()` method | hosts of disabled tables are not reported |
| `Host.ParentID`, `Table.Port`/`Check`, `Relay.Disabled`/`TableIDs`, `Redirect.Port`/`TableID`/`BackupTableID`/`Stats` | added | available in the protocol |
| `Routers()` | returns `ErrUnsupportedOperation` | routers are compiled out on FreeBSD |
| `Reload()` | plus `Load(path)` | relayd supports loading another file (`relayctl load`) |
| `LoggingControl` capability | `SetLogVerbose(bool)` | `relayctl log verbose\|brief` |
| — | `ErrRejected` | relayd answered `IMSG_CTL_FAIL` |
| Event monitoring | not yet (v0.3); `Capabilities.Monitoring == false` | out of MVP scope |
| — | `Shutdown` not exposed | destructive; not in the spec |

## Adding a profile

1. Vendor the new release's headers into `third_party/relayd` and record
   the release in its README and in `THIRD_PARTY_NOTICES`.
2. Build on the target. Every failing `_Static_assert` or `asserts.go`
   constant shows a layout change. Update the constants in
   `internal/wire` and the asserts after you have reviewed the changed
   structures.
3. Re-capture the fixtures (`tests/fixtures/captures/README.md`) and run
   `make test-native`, `make test-unit` and `make test-integration`.
4. Add a row to the matrix. Do not claim compatibility for a release that
   has not passed these tests.
