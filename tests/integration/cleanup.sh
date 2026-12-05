#!/bin/sh
# Undo what the integration harness changed on the host, using the state
# file it maintains. Run by `make test-integration` after `go test` (and on
# interrupt), so the host is restored even if the test binary panicked or
# timed out. Each step only acts on what it can still recognise as the
# tests' own: the relayd process the harness started (same PID and start
# time), a loopback clone
# carrying the 10.250.0.1 test address, a PF main ruleset identical to the
# harness's pass-all ruleset. Safe to run when nothing is left to clean up.
state=/var/run/go-freebsd-relay-test.state
[ -f "$state" ] || exit 0

val() { sed -n "s/^$1=//p" "$state"; }

pid=$(val relayd_pid)
if [ -n "$pid" ] && [ -n "$(val relayd_start)" ] &&
	[ "$(ps -p "$pid" -o lstart= 2>/dev/null | sed 's/ *$//')" = "$(val relayd_start)" ] &&
	[ "$(ps -p "$pid" -o comm=)" = relayd ]; then
	echo "cleanup: stopping test relayd $pid"
	kill "$pid"; sleep 2; kill -9 "$pid" 2>/dev/null
elif [ -n "$pid" ]; then
	echo "cleanup: pid $pid is not the tests' relayd; leaving it alone"
fi
iface=$(val iface)
if [ -n "$iface" ] && ifconfig "$iface" 2>/dev/null | grep -q 'inet 10\.250\.0\.1 '; then
	echo "cleanup: destroying $iface"
	ifconfig "$iface" destroy
fi
if [ "$(val pf_enabled)" = "1" ]; then
	rules=$(pfctl -sr 2>/dev/null)
	want=$(printf 'anchor "relayd/*" all\npass all no state')
	if [ "$rules" = "$want" ]; then
		echo "cleanup: disabling PF and flushing the test ruleset"
		pfctl -d >/dev/null 2>&1
		pfctl -F rules >/dev/null 2>&1
		pfctl -F nat >/dev/null 2>&1
	else
		echo "cleanup: PF ruleset is not the tests' ruleset; leaving PF alone"
	fi
fi
rm -f "$state"
