//go:build freebsd && cgo

/*
 * C shim between relayd's raw control-socket structures and Go.
 *
 * Everything relayd sends on its control socket is a byte copy of an
 * in-memory C structure. This shim is the only code that knows those
 * layouts: it is compiled against the vendored headers of the supported
 * relayd release (third_party/relayd) and converts each structure into a
 * small, pointer-free struct that Go copies out.
 */
#ifndef RELAY_SHIM_H
#define RELAY_SHIM_H

#include <stddef.h>
#include <stdint.h>

#endif
