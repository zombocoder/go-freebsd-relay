//go:build freebsd && cgo

package native

/*
#cgo CFLAGS: -std=c17 -Wall -Werror -I${SRCDIR}/../../third_party/relayd/include -I${SRCDIR}/../../third_party/relayd/stubs
#include "shim.h"
*/
import "C"
