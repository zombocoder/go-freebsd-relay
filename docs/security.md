# Security

## Privilege model

- The library runs with the caller's privileges. It never escalates
  privileges, runs `sudo` or `doas`, changes socket permissions, or calls
  external programs. A unit test enforces that the library does not import
  `os/exec`.
- relayd creates `/var/run/relayd.sock` as `root:wheel 0660`. Every
  process that can open it has full control of relayd, because relayd has
  no read-only control socket. Grant access to that socket the way you
  would grant root over load balancing.
- `Load(path)` makes relayd read a file as root. Pass only trusted,
  absolute paths.
- Jails: the library works inside a jail that has its own relayd. It never
  exposes a host socket to a jail on its own.

## Threats and mitigations (v0.1/v0.2)

| Threat | Mitigation |
|---|---|
| Malformed IPC from the daemon | Header length is checked to be 16–16384 bytes. Payloads must have the exact size of the expected structure. Unexpected message types are rejected. The connection is discarded on any of these errors. Fuzz tests cover the framing reader and the host decoder. |
| Memory corruption in the C shim | Inputs are copied into correctly aligned locals. Names are copied with bounded `strnlen` and always NUL-terminated. Every function checks the length first. C tests run under AddressSanitizer and UndefinedBehaviorSanitizer (`make test-native`). |
| Crashing relayd with a bad request | Request payloads come only from the C `sizeof` of the vendored structure. relayd calls `fatalx()` on a wrong size. |
| Desynchronizing or closing a connection by pipelining | One request in flight per connection. |
| Descriptors passed over the socket | They are closed, and the message is rejected with `ErrProtocol`. |
| ABI mismatch | Compile-time asserts in C and Go against the vendored headers. Explicit ABI profile. |
| Resource exhaustion | A fixed 16 KiB receive buffer per connection. Every operation is bounded by a timeout. `WalkSessions` streams instead of collecting. |
| Wrong object changed after a reload | Names are resolved against a fresh summary and the command is sent in the same locked exchange, so no request of this Client interleaves. This narrows the window but does not close it: relayctl or another process can reload relayd between the summary and the command, and IDs are renumbered on reload. relayd offers no way to make the pair atomic. |
| Sensitive data in logs | The library logs only at Debug level, through a caller-supplied `slog.Logger`, and never logs payloads. |

Configuration injection, deployment locking and path validation belong to
the configuration subsystem (v0.4/v0.5).

## Reporting

See [SECURITY.md](../SECURITY.md).
