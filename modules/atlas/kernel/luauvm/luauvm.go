//go:build cgo

// Package luauvm is the kernel worker's one Luau VM, behind the session
// entries of internal/experimental/kernelprobe/native/include/kp_abi.h. It is
// transport only: each function hands its arguments to the C ABI and returns
// the stop the ABI reports, as the ABI's JSON text. What a stop means is
// decided by the worker's Ergo package (modules/atlas/kernel/worker).
//
// The static library (libluau_c.a, built by
// internal/experimental/kernelprobe/native/build_worker.sh) is linked by the
// build through CGO_LDFLAGS, so this file names no path to it.
package luauvm

/*
#cgo CFLAGS: -I${SRCDIR}/../../../../internal/experimental/kernelprobe/native/include
#include <stdlib.h>
#include "kp_abi.h"
*/
import "C"

import "unsafe"

// session is the process's one VM; Open makes it.
var session *C.kp_session

// noSession is the stop of a cell call before Open.
const noSession = `{"state":"refused","output":[]}`

func take(p *C.char) string {
	if p == nil {
		return noSession
	}
	defer C.kp_free(p)
	return C.GoString(p)
}

// Open makes the process's VM for the session, its clock and its seed; an
// open VM is closed first.
//
//ergo:wait none
func Open(id string, clock int64, seed int64) {
	Close()
	cid := C.CString(id)
	defer C.free(unsafe.Pointer(cid))
	session = C.kp_session_new(cid, C.int64_t(clock), C.int64_t(seed))
}

// Start compiles code as the cell's chunk and runs it until it stops.
//
//ergo:wait none
func Start(cell string, code string) string {
	if session == nil {
		return noSession
	}
	cc, cs := C.CString(cell), C.CString(code)
	defer C.free(unsafe.Pointer(cc))
	defer C.free(unsafe.Pointer(cs))
	return take(C.kp_cell_start(session, cc, cs))
}

// Resume hands the cell's open host call its result (ok) or its error text
// (value, a JSON text) and runs the cell until it stops again.
//
//ergo:wait none
func Resume(cell string, ok bool, value string) string {
	if session == nil {
		return noSession
	}
	cc, cv := C.CString(cell), C.CString(value)
	defer C.free(unsafe.Pointer(cc))
	defer C.free(unsafe.Pointer(cv))
	flag := C.int(0)
	if ok {
		flag = 1
	}
	return take(C.kp_cell_resume(session, cc, flag, cv))
}

// Cut drops the cell: its coroutine is never resumed.
//
//ergo:wait none
func Cut(cell string) string {
	if session == nil {
		return noSession
	}
	cc := C.CString(cell)
	defer C.free(unsafe.Pointer(cc))
	return take(C.kp_cell_cut(session, cc))
}

// Close frees the VM.
//
//ergo:wait none
func Close() {
	if session != nil {
		C.kp_session_free(session)
		session = nil
	}
}
