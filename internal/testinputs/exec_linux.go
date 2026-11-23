//go:build linux && (amd64 || arm64)

package testinputs

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// prSetChildSubreaper is prctl's PR_SET_CHILD_SUBREAPER: a process the
// command leaves running becomes this process's child, so Exec sees it.
const prSetChildSubreaper = 36

// Exec runs a command under observation (ergo task exec): this binary,
// which links this package, starts again as a child that installs the
// filter, hands its listener over and executes the command in its place
// (runTarget). It returns when the command exits, with what its process
// tree depended on and wrote. Result.Reason is not empty when the
// observation is incomplete; the result must then not be reused.
//
// The command gets spec.Env and nothing else (no variable of this
// process), standard input from /dev/null (a pipe or a terminal is an
// input no path names), and spec.Dir as its working directory.
func Exec(spec ExecSpec) (ExecResult, error) {
	if len(spec.Argv) == 0 {
		return ExecResult{}, fmt.Errorf("no command")
	}
	executable, err := os.Executable()
	if err != nil {
		return ExecResult{}, err
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); errno != 0 {
		return ExecResult{}, fmt.Errorf("prctl(PR_SET_CHILD_SUBREAPER): %w", errno)
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return ExecResult{}, err
	}
	parent, child := os.NewFile(uintptr(pair[0]), "testinputs"), os.NewFile(uintptr(pair[1]), "testinputs")
	defer parent.Close()
	command := exec.Command(executable)
	command.Args = spec.Argv
	command.Dir = spec.Dir
	for _, kv := range spec.Env {
		if !strings.HasPrefix(kv, "ERGO_TESTINPUTS_") {
			command.Env = append(command.Env, kv)
		}
	}
	command.Env = append(command.Env, listenerVariable+"="+strconv.Itoa(childSocket), targetVariable+"=1")
	command.Stdout, command.Stderr = spec.Stdout, spec.Stderr
	if command.Stdout == nil {
		command.Stdout = io.Discard
	}
	if command.Stderr == nil {
		command.Stderr = io.Discard
	}
	command.ExtraFiles = []*os.File{child}
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err = command.Start()
	child.Close()
	if err != nil {
		return ExecResult{}, err
	}
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP)
	defer signal.Stop(signals)
	go func() {
		for sig := range signals {
			command.Process.Signal(sig)
		}
	}()
	log := newAccessLog(spec.Snap)
	o := &observer{sink: log, dirs: linkedDirs{aliases: map[string][]string{}}, target: true}
	o.child, o.executable = command.Process.Pid, executable
	listener, err := takeListener(int(parent.Fd()), command.Process.Pid)
	if err != nil {
		log.fail(err.Error())
	} else {
		o.serve(listener)
	}
	err = command.Wait()
	log.stop()
	if !o.armed.Load() {
		log.refuse("the command never ran under the filter")
	}
	if left := orphans(); len(left) > 0 {
		log.refuse("processes the command started still run after it: " + strings.Join(left, ", "))
	}
	var res ExecResult
	state := command.ProcessState
	switch {
	case state == nil:
		log.refuse(fmt.Sprintf("wait for the command: %v", err))
		res.Exit = 1
	default:
		res.Exit = state.ExitCode()
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			res.Exit = 128 + int(status.Signal())
		}
	}
	res.Inputs, res.Written = log.result()
	res.Reason = log.reason()
	return res, nil
}

// orphans reaps the exited processes the command left behind (this
// process is their subreaper) and returns the pids of those still running.
func orphans() []string {
	self := strconv.Itoa(os.Getpid())
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return []string{"/proc: " + err.Error()}
	}
	var running []string
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...: comm may hold spaces and parentheses.
		end := strings.LastIndexByte(string(stat), ')')
		fields := strings.Fields(string(stat[end+1:]))
		if len(fields) < 2 || fields[1] != self {
			continue
		}
		if fields[0] == "Z" {
			var status syscall.WaitStatus
			syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
			continue
		}
		running = append(running, e.Name())
	}
	return running
}
