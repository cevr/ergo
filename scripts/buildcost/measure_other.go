//go:build !linux

package main

import (
	"os/exec"
	"time"
)

func instructionsCounted() bool { return false }

// measure runs cmd and reports its times; this host counts no
// instructions.
func measure(cmd *exec.Cmd) result {
	start := time.Now()
	res := result{exit: exitOf(cmd.Run())}
	res.wall = time.Since(start)
	if cmd.ProcessState != nil {
		res.user, res.sys = cmd.ProcessState.UserTime(), cmd.ProcessState.SystemTime()
	}
	return res
}
