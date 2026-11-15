// Package base carries the base image's linker patch, its lock and the
// base's stub main into the ergo binary (test-speed plan §3.6, design B1):
// ergo builds the patched cmd/link from a pristine Go release with no
// checkout of this repository (internal/toolchain, BaseLinker), and links
// a base image of a program's standard and runtime packages once, then
// each test binary's own packages against it (internal/sketch/build).
package base

import "embed"

// Files holds lock and every *.patch it names.
//
//go:embed lock *.patch
var Files embed.FS

// Stub is the Go source of the base image's main package, beside a file
// that imports every package of the base: its init chains a user module
// in, and its main.main is the word a user link turns into a jump.
//
//go:embed ergolink.go.txt
var Stub []byte
