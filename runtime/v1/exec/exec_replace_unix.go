//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd

package exec

import (
	"os"
	"os/exec"
	"syscall"

	v1 "github.com/cevr/ergo/runtime/v1"
)

// ExecReplace is the body of exec.Replace: this process becomes the
// program name, resolved as Run resolves it, with args after it, exactly
// env as its environment, and dir as its working directory ("" keeps
// this one's). It keeps this
// process's id, its standard streams and its process group, so the shell
// that waits for this process waits for the program and a terminal's
// interrupt reaches the program. It flushes standard output first, as an
// exit does. It returns only with a failure; then this process is as it
// was, its working directory included.
//
//ergo:host
//ergo:wait none
func ExecReplace(name string, args []string, env map[string]string, dir string) error {
	cmd, err := ExecCommand(name, args, env, dir, "")
	if err != nil {
		return err
	}
	switch step, err := execReplaceCmd(cmd, dir); step {
	case 5:
		return ExecFailed{Name: name, Reason: "getwd: " + fsReason(err)}
	case 6:
		return ExecFailed{Name: name, Reason: "dir " + dir + ": " + fsReason(err)}
	default:
		return execErr(name, err)
	}
}

// execReplaceCmd is the replace of Replace and its twin ExecHostReplace:
// this process becomes cmd in dir ("" keeps this one's), standard output
// flushed first. It returns only with a failure and its step: 5 the
// working directory that could not be read, 6 dir that could not be
// entered, 4 the exec, after which the working directory is back.
func execReplaceCmd(cmd *exec.Cmd, dir string) (int, error) {
	var back string
	var err error
	if dir != "" {
		if back, err = os.Getwd(); err != nil {
			return 5, err
		}
		if err := os.Chdir(dir); err != nil {
			return 6, err
		}
	}
	v1.FlushStdout()
	err = syscall.Exec(cmd.Path, cmd.Args, cmd.Env)
	if dir != "" {
		_ = os.Chdir(back)
	}
	return 4, err
}

// ExecHostReplace is ExecReplace over ExecHostRun's request (its standard
// input unused): it returns only with a failure, ExecHostRun's kind and
// errno, or 5 for the working directory that could not be read and 6 for
// the one that could not be entered.
//
//ergo:host
//ergo:wait none
func ExecHostReplace(req string) (int, int) {
	cmd, kind, e := hostCommand(hostFields(req))
	if kind != 0 {
		return kind, e
	}
	step, err := execReplaceCmd(cmd, cmd.Dir)
	return step, errnoOf(err)
}
