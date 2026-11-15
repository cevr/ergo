//go:build !linux

package build

import "os"

// machineMemory is the host's memory in bytes, or 0 when it is unknown:
// here it is.
func machineMemory() int64 { return 0 }

// peakRSS is the peak resident bytes of an exited process, or 0: here 0.
func peakRSS(*os.ProcessState) int64 { return 0 }
