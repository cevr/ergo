//go:build !unix

package main

// dataLimit is the process's data limit: none on a system without
// RLIMIT_DATA.
func dataLimit() (uint64, bool) { return 0, false }
