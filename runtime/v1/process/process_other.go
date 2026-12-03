//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package process

import (
	"os"
	"runtime/debug"
	"strconv"
	"syscall"
)

const (
	processWrapEnv   = "__ERGO_PROCESS_WRAP"
	processTargetEnv = "__ERGO_PROCESS_TARGET"
	processBytesEnv  = "__ERGO_PROCESS_BYTES"
)

func init() {
	if os.Getenv(processWrapEnv) == "1" {
		target := os.Getenv(processTargetEnv)
		rawBytes := os.Getenv(processBytesEnv)
		_ = os.Unsetenv(processWrapEnv)
		_ = os.Unsetenv(processTargetEnv)
		_ = os.Unsetenv(processBytesEnv)
		if target == "" {
			processWrapperExit(127, "ergo process wrapper: missing target binary")
		}
		if rawBytes != "" {
			if limitBytes, err := strconv.ParseInt(rawBytes, 10, 64); err == nil && limitBytes > 0 {
				_ = applyProcessBytesLimit(limitBytes)
			}
		}
		processWrapperExec(target)
	}
	if rawBytes := os.Getenv(processBytesEnv); rawBytes != "" {
		_ = os.Unsetenv(processBytesEnv)
		if limitBytes, err := strconv.ParseInt(rawBytes, 10, 64); err == nil && limitBytes > 0 {
			_ = applyProcessBytesLimit(limitBytes)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == processWorkerFlag {
		runProcessWorkerMain()
		os.Exit(0)
	}
}

func applyProcessBytesLimit(limitBytes int64) error {
	if limitBytes > 0 {
		debug.SetMemoryLimit(limitBytes)
	}
	return nil
}

func processGroupAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func signalProcessGroup(pgid int, sig syscall.Signal) error {
	if pgid <= 0 {
		return nil
	}
	return syscall.Kill(-pgid, sig)
}

func processWrapperExecutable() (string, error) {
	return os.Executable()
}
