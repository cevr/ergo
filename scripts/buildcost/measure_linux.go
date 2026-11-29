package main

import (
	"os/exec"
	"runtime"
	"time"

	"ergo.local/prototype/internal/opcount"
)

func instructionsCounted() bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, err := opcount.OpenTree(opcount.Instructions)
	if err == nil {
		c.Close()
	}
	return err == nil
}

// measure runs cmd and counts its process tree's instructions and times.
func measure(cmd *exec.Cmd) result {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c, err := opcount.OpenTree(opcount.Instructions)
	start := time.Now()
	res := result{exit: exitOf(cmd.Run())}
	res.wall = time.Since(start)
	if err == nil {
		if counts, err := c.Read(); err == nil {
			res.instructions = counts[0]
		}
		c.Close()
	}
	if cmd.ProcessState != nil {
		res.user, res.sys = cmd.ProcessState.UserTime(), cmd.ProcessState.SystemTime()
	}
	return res
}
