#!/bin/sh
# Undo what the integration harness changed on the host, using the state
# file it maintains. Run by `make test-integration` after `go test`, so the
# host is restored even if the test binary panicked or timed out. Safe to
# run when nothing is left to clean up.
state=/var/run/go-freebsd-relay-test.state
[ -f "$state" ] || exit 0

val() { sed -n "s/^$1=//p" "$state"; }

pid=$(val relayd_pid)
if [ -n "$pid" ] && ps -p "$pid" -o comm= 2>/dev/null | grep -q '^relayd$'; then
	echo "cleanup: stopping relayd $pid"
	kill "$pid"; sleep 2; kill -9 "$pid" 2>/dev/null
fi
iface=$(val iface)
if [ -n "$iface" ] && ifconfig "$iface" >/dev/null 2>&1; then
	echo "cleanup: destroying $iface"
	ifconfig "$iface" destroy
fi
if [ "$(val pf_enabled)" = "1" ]; then
	echo "cleanup: disabling PF and flushing the test ruleset"
	pfctl -d >/dev/null 2>&1
	pfctl -F all >/dev/null 2>&1
fi
rm -f "$state"
