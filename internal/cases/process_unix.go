//go:build unix

package cases

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ownGroup starts the command as the leader of a new process group, so the
// runner can stop it with everything it started.
func ownGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// stopGroup sends SIGKILL to the process group the runner started with
// process as its leader (ownGroup). It is the runner's only signal: never to
// another group, and never to pid -1, 0 or 1. A group whose members are all
// gone is no error.
func stopGroup(process *os.Process) {
	if process == nil || process.Pid <= 1 {
		return
	}
	_ = syscall.Kill(-process.Pid, syscall.SIGKILL)
}

// stopGroupDir is stopGroup for a command that ran in workDir: it stops the
// group of process and then every process the command started that left
// it. A child that makes itself the leader of its own process group (a Go
// program's Setpgid, sh's setsid) is no member of process's group, so the
// group kill misses it and it outlives its case. Where /proc names a
// process by its working directory, the case's scratch folder finds such a
// child even after its leader exited and reparented it. A host with no
// /proc (darwin) sweeps nothing: this is stopGroup alone.
func stopGroupInDir(process *os.Process, workDir string) {
	if process == nil || process.Pid <= 1 {
		return
	}
	// The descendants before the group stop: after it the leader's
	// children have another parent, and only their group and folder name
	// them, so read both sides of the stop.
	before := groupSurvivors(process.Pid, workDir)
	stopGroup(process)
	after := groupSurvivors(process.Pid, workDir)
	for _, s := range append(before, after...) {
		s.kill()
	}
}

func init() { stopGroupDir = stopGroupInDir }

// survivor is a process the group stop at its leader misses: the process
// group it belongs to and its pid.
type survivor struct{ pid, pgrp int }

// kill stops the survivor's group (pgrp > 1 names one) and the survivor
// itself; a process already gone is no error.
func (s survivor) kill() {
	if s.pgrp > 1 {
		_ = syscall.Kill(-s.pgrp, syscall.SIGKILL)
	}
	if s.pid > 1 {
		_ = syscall.Kill(s.pid, syscall.SIGKILL)
	}
}

// groupSurvivors lists the processes that the SIGKILL to the process group
// of leader does not reach but the runner still owns: descendants of leader
// that joined another group, and every process working in workDir or below.
// It reads /proc (proc(5)); a host with none lists nothing. It never lists
// pid <= 1, this process, or a process in this process's own group.
func groupSurvivors(leader int, workDir string) []survivor {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	type parent struct{ ppid, pgrp int }
	procs := map[int]parent{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		ppid, pgrp, ok := procFields(pid)
		if ok {
			procs[pid] = parent{ppid: ppid, pgrp: pgrp}
		}
	}
	// Transitive descendants of leader, as a set that grows until it holds
	// the whole subtree.
	descendants := map[int]bool{leader: true}
	for changed := true; changed; {
		changed = false
		for pid, p := range procs {
			if !descendants[pid] && descendants[p.ppid] {
				descendants[pid] = true
				changed = true
			}
		}
	}
	self := os.Getpid()
	own, _ := syscall.Getpgid(self)
	var out []survivor
	for pid, p := range procs {
		if pid <= 1 || pid == self || pid == leader {
			continue
		}
		matched := descendants[pid]
		if !matched && workDir != "" {
			matched = worksIn(pid, workDir)
		}
		// A process of this runner's own group is never ours to stop.
		if matched && p.pgrp > 1 && p.pgrp != own {
			out = append(out, survivor{pid: pid, pgrp: p.pgrp})
		}
	}
	return out
}

// procFields reads /proc/<pid>/stat's ppid and pgrp. The command name is
// parenthesised and may hold spaces and ')' itself, so the fields after its
// last ')' are the state, the parent and the group (proc(5)).
func procFields(pid int) (ppid, pgrp int, ok bool) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, 0, false
	}
	text := string(data)
	end := strings.LastIndexByte(text, ')')
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(text[end+1:])
	if len(fields) < 3 {
		return 0, 0, false
	}
	ppid, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, false
	}
	pgrp, err = strconv.Atoi(fields[2])
	if err != nil {
		return 0, 0, false
	}
	return ppid, pgrp, true
}

// worksIn reports whether pid's working directory is workDir or inside it.
// /proc/<pid>/cwd is a link to that directory; a process of another user is
// unreadable, and such a process is not this runner's.
func worksIn(pid int, workDir string) bool {
	cwd, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "cwd"))
	if err != nil {
		return false
	}
	cwd = filepath.Clean(cwd)
	workDir = filepath.Clean(workDir)
	return cwd == workDir || strings.HasPrefix(cwd, workDir+string(filepath.Separator))
}

// stopSignals stop a run: the runner stops every group it started, removes
// its directories and exits 128 plus the signal number (live.HandleSignals).
var stopSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// signalExit names a stop signal and gives the status of a run it stopped.
func signalExit(sig os.Signal) (string, int) {
	names := map[os.Signal]string{syscall.SIGINT: "SIGINT", syscall.SIGTERM: "SIGTERM", syscall.SIGHUP: "SIGHUP"}
	number, ok := sig.(syscall.Signal)
	if !ok {
		return sig.String(), 1
	}
	name, ok := names[sig]
	if !ok {
		name = sig.String()
	}
	return name, 128 + int(number)
}

func signalName(state *os.ProcessState) string {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return status.Signal().String()
	}
	return "unknown"
}
