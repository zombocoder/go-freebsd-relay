# Vendored relayd headers

These headers are copied unmodified from the FreeBSD relayd port source so
that `internal/native` can decode the raw C structures relayd sends over its
control socket.

| Property | Value |
|---|---|
| Upstream | https://github.com/KlaraSystems/freebsd-relayd |
| Release | `7.4.2024.01.15-p3` (FreeBSD port `net/relayd`) |
| Tarball | `relayd-7.4.2024.01.15-p3.tar.gz` |
| SHA-256 | `bd812c0cb837c35a11a0042f13ceda965f0bcb1468972889202cae0eb4964124` |
| Based on | OpenBSD relayd 7.4 (`relayd.h` rev 1.271) |

| File | Upstream path | License |
|---|---|---|
| `include/relayd.h` | `usr.sbin/relayd/relayd.h` | ISC |
| `include/siphash.h` | `usr.sbin/relayd/siphash.h` | BSD-3-Clause |
| `include/imsg.h` | `lib/libutil/imsg.h` | ISC |
| `include/event.h` | `lib/libevent/event.h` | BSD-3-Clause |
| `include/evutil.h` | `lib/libevent/evutil.h` | BSD-3-Clause |
| `include/event-config.h` | `lib/libevent/event-config.h` | (generated config, part of libevent) |

## Modifications

None to the files above. `stubs/tls.h` is original to this project and
replaces LibreSSL's `<tls.h>` (see the comment in that file).

When targeting a new relayd release, replace these files from the new
tarball, update this table, and rebuild: the `_Static_assert`s in
`internal/native/shim.c` will fail if any structure layout changed.
