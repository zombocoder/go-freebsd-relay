# go-freebsd-relay Features

Operations of profile `freebsd-relayd-7.4.2024.01.15-p3/amd64`, and the
relayd control message each one uses. Nothing runs `relayctl`.

Legend: ✅ works, ⚠️ works with a caveat (see note), ❌ not available.

| Function | Message | Status | Note |
|---|---|:---:|---|
| `Open`, `Close`, `Capabilities` | — | ✅ | `Open` connects right away |
| `Summary`, `Hosts`, `Tables`, `Relays`, `Redirects` | `IMSG_CTL_SHOW_SUM` | ✅ | hosts of disabled tables are not reported |
| `Host`, `Table`, `Relay` | `IMSG_CTL_SHOW_SUM` | ✅ | name or ID; ambiguous names are rejected |
| `Statistics` | `IMSG_CTL_SHOW_SUM` | ⚠️ | relayd's counters update every 60 s |
| `Sessions`, `WalkSessions` | `IMSG_CTL_SESSION` | ✅ | streamed; `Age`/`Idle` from the monotonic clock |
| `EnableHost`, `DisableHost` | `IMSG_CTL_HOST_ENABLE/DISABLE` | ✅ | relayd rejects child hosts (`ParentID != 0`) |
| `EnableTable`, `DisableTable` | `IMSG_CTL_TABLE_ENABLE/DISABLE` | ✅ | |
| `EnableRedirect`, `DisableRedirect` | `IMSG_CTL_RDR_ENABLE/DISABLE` | ✅ | verified against pf anchors `relayd/<name>` |
| `Poll` | `IMSG_CTL_POLL` | ✅ | acknowledged; check completion is not reported |
| `Reload` | `IMSG_CTL_RELOAD` | ⚠️ | no reply from relayd |
| `Load(path)` | `IMSG_CTL_RELOAD` + path | ⚠️ | no reply from relayd |
| `SetLogVerbose` | `IMSG_CTL_VERBOSE` | ⚠️ | no reply from relayd |
| `Routers` | — | ❌ | compiled out of relayd on FreeBSD |
| Event monitoring | `IMSG_CTL_NOTIFY` | ❌ | planned for v0.3 |
| Shutdown | `IMSG_CTL_SHUTDOWN` | ❌ | intentionally not exposed |
| Configuration rendering and deployment | — | ❌ | planned for v0.4/v0.5 (`config` package) |
