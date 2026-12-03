//go:build linux

package process

import (
	"errors"
	"os"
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
			limitBytes, err := strconv.ParseInt(rawBytes, 10, 64)
			if err != nil || limitBytes <= 0 {
				processWrapperExit(126, "ergo process wrapper: invalid memory limit "+strconv.Quote(rawBytes))
			}
			if err := applyProcessBytesLimit(limitBytes); err != nil {
				processWrapperExit(126, "ergo process wrapper: "+err.Error())
			}
		}
		processWrapperExec(target)
	}
	if rawBytes := os.Getenv(processBytesEnv); rawBytes != "" {
		_ = os.Unsetenv(processBytesEnv)
		if limitBytes, err := strconv.ParseInt(rawBytes, 10, 64); err == nil && limitBytes > 0 {
			if err := applyProcessBytesLimit(limitBytes); err != nil {
				processWrapperExit(126, "ergo process limit: "+err.Error())
			}
		}
	}
	if len(os.Args) > 1 && os.Args[1] == processWorkerFlag {
		runProcessWorkerMain()
		os.Exit(0)
	}
}

func applyProcessBytesLimit(limitBytes int64) error {
	var cur syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_DATA, &cur); err != nil {
		return processLimitError{op: "getrlimit(RLIMIT_DATA)", err: err}
	}
	want := uint64(limitBytes)
	if cur.Max != ^uint64(0) && want > cur.Max {
		want = cur.Max
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: want, Max: want}); err != nil {
		return processLimitError{op: "setrlimit(RLIMIT_DATA, " + strconv.FormatUint(want, 10) + ")", err: err}
	}
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0o644)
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
	exe, err := os.Executable()
	if err == nil && exe != "" {
		return exe, nil
	}
	if _, statErr := os.Stat("/proc/self/exe"); statErr == nil {
		return "/proc/self/exe", nil
	}
	if err != nil {
		return "", err
	}
	return "", errors.New("cannot locate current executable")
}

type processLimitError struct {
	op  string
	err error
}

func (e processLimitError) Error() string { return e.op + ": " + e.err.Error() }

func (e processLimitError) Unwrap() error { return e.err }
