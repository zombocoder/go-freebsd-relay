# relayd protocol captures

Raw replies of a real relayd, captured by `tests/integration/capture_test.go`
from the daemon the integration harness runs with `../relayd-basic.conf`.
Each `.bin` is the concatenation of the framed imsg messages relayd sent for
one request; the `.json` next to it records the relayd release, FreeBSD
version, architecture, ABI profile, request type and capture time.

`internal/native/fixtures_test.go` replays them through the native decoder
and the protocol layer on FreeBSD.

The payloads are byte copies of relayd's in-memory structures, so besides
the decoded fields they contain heap pointer values and per-process hash
state of the short-lived test daemon. They contain no host-specific names
or addresses: everything is in the RFC 5737 documentation network 192.0.2.0/24 the
harness uses.

Re-capture after changing the ABI profile:

    doas env RELAY_TEST_ENABLE_PF=1 go test -tags integration,capture -run TestCapture ./tests/integration
