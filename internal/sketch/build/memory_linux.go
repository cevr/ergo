package build

import (
	"os"
	"syscall"
)

// machineMemory is the host's memory in bytes, or 0 when it is unknown.
func machineMemory() int64 {
	var info syscall.Sysinfo_t
	if syscall.Sysinfo(&info) != nil {
		return 0
	}
	return int64(info.Totalram) * int64(info.Unit)
}

// peakRSS is the peak resident bytes of an exited process, or 0.
func peakRSS(state *os.ProcessState) int64 {
	if usage, ok := state.SysUsage().(*syscall.Rusage); ok {
		return usage.Maxrss << 10 // KiB on Linux
	}
	return 0
}
