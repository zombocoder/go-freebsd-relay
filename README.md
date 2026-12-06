# go-freebsd-relay

[![CI](https://github.com/zombocoder/go-freebsd-relay/actions/workflows/ci.yml/badge.svg)](https://github.com/zombocoder/go-freebsd-relay/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/zombocoder/go-freebsd-relay.svg)](https://pkg.go.dev/github.com/zombocoder/go-freebsd-relay)
[![Go Report Card](https://goreportcard.com/badge/github.com/zombocoder/go-freebsd-relay)](https://goreportcard.com/report/github.com/zombocoder/go-freebsd-relay)
[![Release](https://img.shields.io/github/v/release/zombocoder/go-freebsd-relay?sort=semver)](https://github.com/zombocoder/go-freebsd-relay/releases)
[![License](https://img.shields.io/badge/license-BSD--2--Clause-green.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-%3E%3D1.22-00ADD8.svg)](https://golang.org/)

Native Go bindings for the FreeBSD relay daemon, relayd(8).

The library talks to relayd's control socket (`/var/run/relayd.sock`) in
relayd's own imsg protocol. It does not run `relayctl`, and it does not
parse text. You get structured hosts, tables, relays, redirects, sessions
and statistics. You can also enable or disable hosts, tables and
redirects, trigger health checks, and reload configurations.

**This library only works on FreeBSD with cgo.** On other platforms it
compiles, and `Open` returns `ErrUnsupportedPlatform`.

## Requirements

- FreeBSD 14.x or 15.x amd64 with the `relayd` package
  `7.4.2024.01.15-p3` (tested in CI on 14.5 and 15.1). See [docs/compatibility.md](docs/compatibility.md):
  support is per relayd release, not per OS version.
- Go 1.22 or later, `CGO_ENABLED=1`, and the base system C compiler.
  LibreSSL headers are not needed.
- relayd needs pf(4) loaded **and enabled**. Without it relayd does not
  start.
- Access to `/var/run/relayd.sock` (`root:wheel 0660`): run as root or as a
  member of `wheel`. Whoever can open the socket fully controls relayd.

## Installation

```sh
pkg install relayd
go get github.com/zombocoder/go-freebsd-relay
```

## Quick start

```go
ctx := context.Background()

client, err := relay.Open(ctx,
	relay.WithSocket("/var/run/relayd.sock"),
	relay.WithTimeout(5*time.Second),
)
if err != nil {
	return err
}
defer client.Close()

s, err := client.Summary(ctx)
if err != nil {
	return err
}
for _, t := range s.Tables {
	if !t.HostsKnown { // relayd does not report the hosts of a disabled table
		fmt.Printf("%s: disabled\n", t.Name)
		continue
	}
	fmt.Printf("%s: %d/%d hosts up\n", t.Name, t.HostsUp, len(t.Hosts))
}

// Take a backend out of rotation. Names are resolved against a fresh
// summary; an ambiguous name returns ErrAmbiguousReference.
err = client.DisableHost(ctx, relay.HostRef{Name: "10.0.0.11", Table: "web"})
```

More: [examples/summary](examples/summary), [examples/hosts](examples/hosts),
[examples/tables](examples/tables), [examples/sessions](examples/sessions).

## API overview

| Area | Methods |
|---|---|
| Lifecycle | `Open`, `Close`, `Capabilities` |
| State | `Summary`, `Hosts`, `Host`, `Tables`, `Table`, `Relays`, `Relay`, `Redirects`, `Statistics` |
| Sessions | `Sessions`, `WalkSessions` (streaming) |
| Administration | `EnableHost`/`DisableHost`, `EnableTable`/`DisableTable`, `EnableRedirect`/`DisableRedirect`, `Poll` |
| Configuration | `Reload`, `Load(path)`, `SetLogVerbose` |

Errors wrap sentinels (`ErrNotFound`, `ErrAmbiguousReference`,
`ErrRejected`, `ErrDisconnected`, `ErrPermissionDenied`, `ErrProtocol`,
`ErrOutcomeUnknown`, ...) in `*OpError`. Check them with `errors.Is`.

## Things relayd does not tell you

These are properties of relayd's control protocol, not gaps in the
library. Details are in [docs/protocol.md](docs/protocol.md).

- `Reload`, `Load` and `SetLogVerbose` get no reply. Success means the
  request was delivered. Check the result with `Summary`.
- relayd does not report the hosts of a disabled table
  (`Table.HostsKnown == false`).
- A table that a relay or redirect forwards to is a per-port copy named
  `<name>:<port>`, with its own table and host IDs. `TableRef{Name: "web"}`
  matches `web:80`.
- IDs are assigned by relayd and change on every reload.
- Health data is limited to check counters, the retry count and a
  last-result code. relayd keeps no check times, latency or byte counters.
  Statistics are relayd's own counters and update every 60 s.
- If a request was sent but its reply was lost, the result is
  `ErrOutcomeUnknown`. The library never retries automatically.
- Routers are compiled out of relayd on FreeBSD. Event monitoring arrives
  in v0.3.

## Testing

```sh
make test-unit          # any OS; native decoder tests run on FreeBSD
make test-race          # Linux/macOS (needs ASLR off on FreeBSD)
doas make test-native   # C shim under ASan/UBSan (FreeBSD)
doas env RELAY_TEST_ENABLE_PF=1 make test-integration
```

The integration suite starts its own relayd on a loopback clone
(four /32 addresses from 192.0.2.0/24, the RFC 5737 documentation
network, created with go-freebsd-ifc). It verifies redirects
against pf with go-freebsd-pf. Because relayd needs PF enabled, the suite
enables it only with `RELAY_TEST_ENABLE_PF=1` and only when the main
ruleset is empty, and it restores PF afterwards. It refuses to run if
another relayd owns the socket. Run it on a test machine.

`make remote T=<target> TEST_HOST=<host>` copies the tree to a FreeBSD host
over ssh and runs the target there.

## Documentation

- [docs/architecture.md](docs/architecture.md): layers, concurrency, memory ownership
- [docs/protocol.md](docs/protocol.md): the audited control protocol
- [docs/compatibility.md](docs/compatibility.md): ABI profiles, tested matrix, deviations from the spec
- [docs/security.md](docs/security.md): privilege model and threat mitigations
- [FEATURES.md](FEATURES.md): operation-by-operation support

## License

BSD-2-Clause. Vendored relayd and libevent headers in `third_party/` keep
their ISC and BSD-3-Clause licenses; see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
