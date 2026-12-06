## What and why

<!-- What does this change do, and what problem does it solve? Link issues with "Fixes #123". -->

## How it was tested

<!-- CI runs the unit tests with -race on Linux and everything (native, unit, integration) in FreeBSD 14.x and 15.x VMs. If you also tested locally, say how, e.g.:
     doas env RELAY_TEST_ENABLE_PF=1 make test-integration on FreeBSD 15.1 -->

## Checklist

- [ ] New behavior is covered by tests (a failing test first, then the fix)
- [ ] Every protocol fact comes from the vendored relayd source and is recorded in `docs/protocol.md`; nothing is guessed
- [ ] relayd's C layouts are touched only in `internal/native`; other packages stay pure Go and build on any OS
- [ ] C shim changes check the payload size first, copy into aligned locals, bound every string, and pass `make test-native` (ASan/UBSan)
- [ ] Integration tests use the `integration` build tag, need root, enable PF only through the harness (gated by `RELAY_TEST_ENABLE_PF=1`), use only the 192.0.2.0/24 test addresses on the loopback clone they create, and leave nothing behind (`cleanup.sh`)
- [ ] No `os/exec`, `relayctl` or shell in library code
- [ ] Public API changes are documented (doc comments, README, examples) and listed in `CHANGELOG.md`; support changes update `FEATURES.md` and `docs/compatibility.md`
- [ ] `gofmt -l .` prints nothing
