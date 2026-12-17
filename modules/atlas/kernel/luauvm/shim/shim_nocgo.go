//go:build !cgo

// Package shim is the kernel worker's one Luau VM. Built without cgo there is
// no VM: every cell stops as refused, and the worker ends it with an error.
package shim

const noVM = `{"state":"refused","output":[]}`

// Open does nothing: there is no VM without cgo.
//
//ergo:wait none
func Open(id string, clock int64, seed int64, heapBytes int64) {}

// Start reports that there is no VM.
//
//ergo:wait none
func Start(cell string, code string, given string) string { return noVM }

// Settle does nothing: there is no VM without cgo.
//
//ergo:wait none
func Settle(n int64, ok bool, value string) {}

// SettleHeld does nothing: there is no VM without cgo.
//
//ergo:wait none
func SettleHeld(n int64, handle string, tool string, message string) {}

// Resume reports that there is no VM.
//
//ergo:wait none
func Resume(cell string) string { return noVM }

// Cut reports that there is no VM.
//
//ergo:wait none
func Cut(cell string) string { return noVM }

// Interrupt does nothing: there is no VM without cgo.
//
//ergo:wait none
func Interrupt(cell string) {}

// Snapshot reports no globals: there is no VM without cgo.
//
//ergo:wait none
func Snapshot(delta bool) string { return `{"bindings":[],"omitted":[],"same":[]}` }

// Restore defines nothing: there is no VM without cgo.
//
//ergo:wait none
func Restore(bindings string) string { return `{"names":[]}` }

// Close does nothing: there is no VM without cgo.
//
//ergo:wait none
func Close() {}
