//go:build !cgo

// Package luauvm is the kernel worker's one Luau VM. Built without cgo there
// is no VM: every cell stops as refused, and the worker ends it with an error.
package luauvm

const noVM = `{"state":"refused","output":[]}`

// Open does nothing: there is no VM without cgo.
//
//ergo:wait none
func Open(id string, clock int64, seed int64) {}

// Start reports that there is no VM.
//
//ergo:wait none
func Start(cell string, code string) string { return noVM }

// Resume reports that there is no VM.
//
//ergo:wait none
func Resume(cell string, ok bool, value string) string { return noVM }

// Cut reports that there is no VM.
//
//ergo:wait none
func Cut(cell string) string { return noVM }

// Close does nothing: there is no VM without cgo.
//
//ergo:wait none
func Close() {}
