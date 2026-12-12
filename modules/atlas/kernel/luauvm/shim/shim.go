//go:build cgo

// Package shim is the kernel worker's one Luau VM, behind the session
// entries of internal/experimental/kernelprobe/native/include/kp_abi.h. It is
// transport only: each function hands its arguments to the C ABI and returns
// the stop the ABI reports, as the ABI's JSON text. What a stop means is
// decided by the worker's Ergo package (modules/atlas/kernel/worker); package
// kernel/luauvm binds these functions and reads the stops.
//
// The static library (libluau_c.a, built by
// internal/experimental/kernelprobe/native/build_worker.sh) is linked by the
// build through CGO_LDFLAGS, so this file names no path to it.
package shim

/*
#cgo CFLAGS: -I${SRCDIR}/../../../../../internal/experimental/kernelprobe/native/include
#include <stdlib.h>
#include <string.h>
#include "kp_abi.h"

// kpw_dup is a NUL-terminated copy of a Go string the caller frees: the Go
// side passes strings as they are, so it needs no package unsafe.
static char* kpw_dup(_GoString_ s) {
	size_t n = _GoStringLen(s);
	char* p = (char*)malloc(n + 1);
	if (p) {
		memcpy(p, _GoStringPtr(s), n);
		p[n] = 0;
	}
	return p;
}

static kp_session* kpw_new(_GoString_ id, int64_t clock, int64_t seed, int64_t heap) {
	char* i = kpw_dup(id);
	kp_session* s = kp_session_new(i, clock, seed, heap);
	free(i);
	return s;
}

static char* kpw_start(kp_session* s, _GoString_ cell, _GoString_ code, _GoString_ given) {
	char* c = kpw_dup(cell);
	char* k = kpw_dup(code);
	char* g = kpw_dup(given);
	char* r = kp_cell_start(s, c, k, _GoStringLen(code), g);
	free(c);
	free(k);
	free(g);
	return r;
}

static void kpw_settle(kp_session* s, int64_t call, int ok, _GoString_ value) {
	char* v = kpw_dup(value);
	kp_cell_settle(s, call, ok, v);
	free(v);
}

static void kpw_settle_held(kp_session* s, int64_t call, _GoString_ handle, _GoString_ tool, _GoString_ message) {
	char* h = kpw_dup(handle);
	char* t = kpw_dup(tool);
	char* m = kpw_dup(message);
	kp_cell_settle_held(s, call, h, t, m);
	free(h);
	free(t);
	free(m);
}

static char* kpw_resume(kp_session* s, _GoString_ cell) {
	char* c = kpw_dup(cell);
	char* r = kp_cell_resume(s, c);
	free(c);
	return r;
}

static char* kpw_restore(kp_session* s, _GoString_ bindings) {
	char* b = kpw_dup(bindings);
	char* r = kp_session_restore(s, b);
	free(b);
	return r;
}

static void kpw_interrupt(_GoString_ cell) {
	char* c = kpw_dup(cell);
	kp_interrupt(c);
	free(c);
}

static char* kpw_cut(kp_session* s, _GoString_ cell) {
	char* c = kpw_dup(cell);
	char* r = kp_cell_cut(s, c);
	free(c);
	return r;
}
*/
import "C"

// session is the process's one VM; Open makes it.
var session *C.kp_session

// noSession is the stop of a cell call before Open.
const noSession = `{"state":"refused","output":[]}`

// noSnapshot and noRestore are the answers before Open: no globals.
const (
	noSnapshot = `{"bindings":[],"omitted":[],"same":[]}`
	noRestore  = `{"names":[]}`
)

func take(p *C.char) string {
	if p == nil {
		return noSession
	}
	defer C.kp_free(p)
	return C.GoString(p)
}

// Open makes the process's VM for the session, its clock, its seed and its
// heap limit (heapBytes, the most bytes the VM may hold; 0 or less: the
// ABI's default); an open VM is closed first. A VM that cannot be made under
// the limit is no session.
//
//ergo:wait none
func Open(id string, clock int64, seed int64, heapBytes int64) {
	Close()
	session = C.kpw_new(id, C.int64_t(clock), C.int64_t(seed), C.int64_t(heapBytes))
}

// Start compiles code as the cell's chunk and runs it until it stops, with
// what the host gives the cell (given, one JSON object: {"computeMs":N}).
//
//ergo:wait none
func Start(cell string, code string, given string) string {
	if session == nil {
		return noSession
	}
	return take(C.kpw_start(session, cell, code, given))
}

// Settle records call n's result (ok, value a JSON text) or its error (value
// a JSON string) without running anything.
//
//ergo:wait none
func Settle(n int64, ok bool, value string) {
	if session == nil {
		return
	}
	flag := C.int(0)
	if ok {
		flag = 1
	}
	C.kpw_settle(session, C.int64_t(n), flag, value)
}

// SettleHeld records that call n of tool failed as still running: the host
// keeps it going as handle, and message is what it answered.
//
//ergo:wait none
func SettleHeld(n int64, handle string, tool string, message string) {
	if session == nil {
		return
	}
	C.kpw_settle_held(session, C.int64_t(n), handle, tool, message)
}

// Resume runs the cell, which waits on its calls, until it stops again.
//
//ergo:wait none
func Resume(cell string) string {
	if session == nil {
		return noSession
	}
	return take(C.kpw_resume(session, cell))
}

// Cut drops the cell: its coroutine is never resumed.
//
//ergo:wait none
func Cut(cell string) string {
	if session == nil {
		return noSession
	}
	return take(C.kpw_cut(session, cell))
}

// Interrupt asks the VM to stop cell at its next interrupt point; an empty
// cell says the host is gone, and the process exits 0 there. It is the one
// function another task may call while Start or Resume runs: it reads no
// session, only sets what the VM's interrupt reads.
//
//ergo:wait none
func Interrupt(cell string) {
	C.kpw_interrupt(cell)
}

// Snapshot is the session's globals as the ABI's JSON text:
// {"bindings":[{"name","value"}...],"omitted":[{"name","reason"}...],
// "same":[name...]}. With delta, a kept global whose text equals the one
// the VM last answered is named in same and left out of bindings.
//
//ergo:wait none
func Snapshot(delta bool) string {
	if session == nil {
		return noSnapshot
	}
	flag := C.int(0)
	if delta {
		flag = 1
	}
	return take(C.kp_session_snapshot(session, flag))
}

// Restore defines the bindings (a JSON list of {"name","value"}) the ABI can
// read and returns {"names":[...]}, the names it defined.
//
//ergo:wait none
func Restore(bindings string) string {
	if session == nil {
		return noRestore
	}
	return take(C.kpw_restore(session, bindings))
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
