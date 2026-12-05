# Architecture

```
 consumer (controller, exporter, CLI)
        │
        ▼
 relay (root package)          public API: Client, types, errors, options
   client.go                   lock → (re)dial → exchange → map errors
   resolve.go / convert.go     name → ID resolution; wire → public types
        │
        ▼
 internal/protocol             one exchange at a time on a Conn:
                               Summary, WalkSessions, Command, Notify
        │                  ╲
        ▼                   ╲ wire.Decoder (interface)
 internal/transport          ▼
   unix.go (net.UnixConn)   internal/native  (FreeBSD + cgo only)
   mock.go (tests)            shim.c / shim.h: raw relayd struct → flat C struct
        │                     native.go: flat C struct → internal/wire types
        ▼                     asserts.go: wire constants == C constants
 internal/imsg                  ▲
   header + bounded reader      │ vendored headers: third_party/relayd
        │
        ▼
 /var/run/relayd.sock ── relayd (pfe process: control socket)
```

## Boundaries

- **`internal/imsg`, `internal/transport`, `internal/protocol`,
  `internal/wire` and the root package are pure Go** and are unit-tested
  on any OS. They use `testutil.FakeDecoder` in place of the C layouts.
- **`internal/native` is the only package that knows relayd's C layouts.**
  It is built only with `freebsd && cgo`. The C side copies the input into
  a local struct (the input may be unaligned), extracts the fields, and
  returns pointer-free structs. Go copies them into Go values before the
  call returns, and C keeps no state or pointers. Test-only C helpers that
  build raw structures are compiled in only with `-tags relaytesthelpers`.
- **Public types never expose C types or pointers.**

## Concurrency and cancellation

- A `Client` has one connection, guarded by a mutex that is held for the
  whole exchange, from write to terminator. relayd cannot correlate
  requests, and it closes a connection that pipelines them.
- Commands that take a name resolve it with a summary and send the
  command under the same lock, so no other caller can interleave.
- Each operation runs under the caller's context. If the context has no
  deadline, the client applies `WithTimeout` (10 s by default).
  Cancellation sets an immediate socket deadline through
  `context.AfterFunc`, which is stopped before the call returns, so no
  goroutine outlives the call.
- After an error that may have desynchronized the stream, the connection
  is closed and discarded, and the next call dials again. Such errors are
  a broken socket, a decode failure, an unexpected message, or
  cancellation after the request was written. If a reused connection
  fails while the request is being written (relayd restarted since the
  last call), relayd cannot have seen the request, so the client redials
  once and repeats the call transparently.
- A `WalkSessions` callback runs while the client lock is held: it must
  not call the same `Client`.
- Mutations that were written but got no reply return
  `ErrOutcomeUnknown`. Nothing is retried automatically.

## Configuration management

Not part of v0.1/v0.2. The planned `config` package (rendering, validation,
deployment) is pure Go and independent of the runtime client.
