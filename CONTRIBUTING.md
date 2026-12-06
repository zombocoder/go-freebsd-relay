# Contributing

Thanks for your interest in improving go-freebsd-relay.

## Ground rules

- **Never guess a relayd structure or message.** Every protocol fact must
  come from the vendored source (`third_party/relayd`) and be recorded in
  `docs/protocol.md`.
- **The C layouts belong to `internal/native` and nowhere else.** The
  other packages are pure Go and must build on any OS.
- **No shell, no `relayctl`, no `os/exec`** in library code.
  `TestNoExecImports` enforces this.
- **Every exported identifier has a GoDoc comment.**
  `TestAllExportedHaveDocs` enforces this.
- **Write the test first.** Protocol fixes come with a fixture or a
  `shim_test.c` case that reproduces the problem.

## Running the tests

```sh
make fmt-check vet test-unit test-race          # test-race: Linux/macOS only
make test-native                                 # FreeBSD: C shim under ASan/UBSan
doas env RELAY_TEST_ENABLE_PF=1 make test-integration   # FreeBSD test machine only
```

From a non-FreeBSD workstation, `make remote T=<target> TEST_HOST=<host>`
runs a target on a FreeBSD host over ssh. The host's login shell may be
anything; root is reached through `doas`.

The integration suite changes the host while it runs: it enables PF with
a pass-all ruleset (only if PF was disabled with an empty ruleset),
creates a loopback clone, and runs relayd. `tests/integration/cleanup.sh`
undoes all of this, even after a crash. Never run the suite on a
production machine.

## Supporting a new relayd release

Follow "Adding a profile" in [docs/compatibility.md](docs/compatibility.md).

## Pull requests

Keep changes focused. Update `CHANGELOG.md` and, when you change what is
supported, `FEATURES.md` and `docs/compatibility.md`.
