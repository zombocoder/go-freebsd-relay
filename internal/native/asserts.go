//go:build freebsd && cgo

package native

/*
#include <sys/cdefs.h>
#ifndef __dead
#define __dead __dead2
#endif
#include "relayd.h"
*/
import "C"

import "github.com/zombocoder/go-freebsd-relay/internal/wire"

// Compile-time checks that the pure-Go constants in internal/wire equal the
// vendored C definitions. For each pair, (a-b)+(b-a) is a typed constant
// expression that overflows, and fails to compile, unless a == b.

const (
	_ = (wire.CtlOK - C.IMSG_CTL_OK) + (C.IMSG_CTL_OK - wire.CtlOK)
	_ = (wire.CtlFail - C.IMSG_CTL_FAIL) + (C.IMSG_CTL_FAIL - wire.CtlFail)
	_ = (wire.CtlVerbose - C.IMSG_CTL_VERBOSE) + (C.IMSG_CTL_VERBOSE - wire.CtlVerbose)
	_ = (wire.CtlEnd - C.IMSG_CTL_END) + (C.IMSG_CTL_END - wire.CtlEnd)
	_ = (wire.CtlRdr - C.IMSG_CTL_RDR) + (C.IMSG_CTL_RDR - wire.CtlRdr)
	_ = (wire.CtlTable - C.IMSG_CTL_TABLE) + (C.IMSG_CTL_TABLE - wire.CtlTable)
	_ = (wire.CtlHost - C.IMSG_CTL_HOST) + (C.IMSG_CTL_HOST - wire.CtlHost)
	_ = (wire.CtlRelay - C.IMSG_CTL_RELAY) + (C.IMSG_CTL_RELAY - wire.CtlRelay)
	_ = (wire.CtlSession - C.IMSG_CTL_SESSION) + (C.IMSG_CTL_SESSION - wire.CtlSession)
	_ = (wire.CtlShowSum - C.IMSG_CTL_SHOW_SUM) + (C.IMSG_CTL_SHOW_SUM - wire.CtlShowSum)
	_ = (wire.CtlRdrEnable - C.IMSG_CTL_RDR_ENABLE) + (C.IMSG_CTL_RDR_ENABLE - wire.CtlRdrEnable)
	_ = (wire.CtlRdrDisable - C.IMSG_CTL_RDR_DISABLE) + (C.IMSG_CTL_RDR_DISABLE - wire.CtlRdrDisable)
	_ = (wire.CtlTableEnable - C.IMSG_CTL_TABLE_ENABLE) + (C.IMSG_CTL_TABLE_ENABLE - wire.CtlTableEnable)
	_ = (wire.CtlTableDisable - C.IMSG_CTL_TABLE_DISABLE) + (C.IMSG_CTL_TABLE_DISABLE - wire.CtlTableDisable)
	_ = (wire.CtlHostEnable - C.IMSG_CTL_HOST_ENABLE) + (C.IMSG_CTL_HOST_ENABLE - wire.CtlHostEnable)
	_ = (wire.CtlHostDisable - C.IMSG_CTL_HOST_DISABLE) + (C.IMSG_CTL_HOST_DISABLE - wire.CtlHostDisable)
	_ = (wire.CtlReload - C.IMSG_CTL_RELOAD) + (C.IMSG_CTL_RELOAD - wire.CtlReload)
	_ = (wire.CtlPoll - C.IMSG_CTL_POLL) + (C.IMSG_CTL_POLL - wire.CtlPoll)
	_ = (wire.CtlNotify - C.IMSG_CTL_NOTIFY) + (C.IMSG_CTL_NOTIFY - wire.CtlNotify)
	_ = (wire.CtlRdrStats - C.IMSG_CTL_RDR_STATS) + (C.IMSG_CTL_RDR_STATS - wire.CtlRdrStats)
	_ = (wire.CtlRelayStats - C.IMSG_CTL_RELAY_STATS) + (C.IMSG_CTL_RELAY_STATS - wire.CtlRelayStats)

	_ = (uint(wire.SizeCtlID) - C.sizeof_struct_ctl_id) + (C.sizeof_struct_ctl_id - uint(wire.SizeCtlID))
	_ = (uint(wire.SizeHost) - C.sizeof_struct_host) + (C.sizeof_struct_host - uint(wire.SizeHost))
	_ = (uint(wire.SizeTable) - C.sizeof_struct_table) + (C.sizeof_struct_table - uint(wire.SizeTable))
	_ = (uint(wire.SizeRdr) - C.sizeof_struct_rdr) + (C.sizeof_struct_rdr - uint(wire.SizeRdr))
	_ = (uint(wire.SizeRelay) - C.sizeof_struct_relay) + (C.sizeof_struct_relay - uint(wire.SizeRelay))
	_ = (uint(wire.SizeStats) - C.sizeof_struct_ctl_stats) + (C.sizeof_struct_ctl_stats - uint(wire.SizeStats))
	_ = (uint(wire.SizeSession) - C.sizeof_struct_rsession) + (C.sizeof_struct_rsession - uint(wire.SizeSession))
	_ = (uint(wire.ProcMax) - C.PROC_MAX_INSTANCES) + (C.PROC_MAX_INSTANCES - uint(wire.ProcMax))
	_ = (uint(wire.MaxNameSize) - C.MAX_NAME_SIZE) + (C.MAX_NAME_SIZE - uint(wire.MaxNameSize))
	_ = (uint(wire.FlagDisable) - C.F_DISABLE) + (C.F_DISABLE - uint(wire.FlagDisable))
)
