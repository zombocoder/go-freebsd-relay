/*
 * Minimal stand-in for LibreSSL's <tls.h>, used only so that the vendored
 * relayd.h can be compiled on a stock FreeBSD base system (which ships
 * OpenSSL but not libtls).
 *
 * relayd.h only stores pointers to these opaque types and uses one
 * constant to size an array. Struct layouts compiled with this stub were
 * verified on 2026-12-06 (FreeBSD 15.1 amd64) to be byte-identical to those
 * compiled against LibreSSL 4.3.5 headers.
 */
#ifndef RELAY_STUB_TLS_H
#define RELAY_STUB_TLS_H

struct tls;
struct tls_config;

/* Value from LibreSSL <tls.h>; must match for struct relay_ticket_key. */
#define TLS_TICKET_KEY_SIZE 48

#endif
