implementor NATIVERT-EXEC-HAS-A-DARWIN-ARM r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nativert-exec-has-a-darwin-arm/REPORT.md
Digest: compiler/nativert/ergo_exec_darwin.c (#if __APPLE__; Linux ergo_exec.c untouched) implements all 27 exported ergo_exec_* entry points over libSystem (the brief says 26; ergo_rt.h plus the pty/fd externs count 27). ergo_exec_darwin_test.c holds 40 laws over Run, RunIn, Spawn, Alive, Kill, Poll/WaitDetached, Start/Running, PTY and fd. Subprocess and PTY std exec now have a macOS arm.
Head: ad1691b3a79e99701bedd6f2e0aa5070da1f22a1
Checks: Done (exit 0); make -C compiler/nativert test-free-darwin (exit 0); go run ./scripts/residue (exit 0, no output); go run ./scripts/linked (exit 0, rewrote nothing)
Left: none

# REPORT: NATIVERT-EXEC-HAS-A-DARWIN-ARM

Branch ember/nativert-exec-has-a-darwin-arm, base a4d1e0e25e6bd01fd4c0068d1a29915b0c01fa42.
Commits: d10912ea95 feat(nativert): give ergo_exec a darwin arm over libSystem; ad1691b3a7 fix(nativert): hold the darwin pty slave so the master keeps its size.

## Done
- At the base (a4d1e0e25e): exit 1. Last line: `missing compiler/nativert/ergo_exec_darwin.c: ergo_exec has no darwin arm over libSystem`
- At the head (ad1691b3a7): exit 0. Last line: `ergo_exec_darwin_test: all laws hold` (green 4 times in a row: after the fix, after each mutant restore, and in the final run)
- The scratch is `mktemp -d` under my scratch folder, not /tmp. The run goes through slot.sh, and from the orchestrator's ruling on it has a 300 s watchdog (HUNG + `sample`). None of my runs hung. The net lane's hung test held the slot for about 85 min. I did not touch it, and it ended without me.

## Also green
1. `{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || ...; } && make -C compiler/nativert test-free-darwin`: exit 0 (last line: `rm -f heap_test_darwin_bin`)
2. `go run ./scripts/residue`: exit 0, no output
- `go run ./scripts/linked`: exit 0, git status clean (no rewrite, so no linked commit)

## Ledger rows (not put in testdata/mutants.json, as ruled; owed by the JOINS-HOST-UNITS row)
```
{"name":"darwin-exec-alive-ignores-start","origin":"wf10 NATIVERT-EXEC-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_exec_darwin.c","from":"    return proc_stat(pid, &z, &s) && !z && s == start;\n","to":"    return proc_stat(pid, &z, &s) && !z && (s == start || s != 0);\n","rule":"On Darwin a spawned program is named by its pid and its proc_pidinfo start time (pbi_start_tvsec * 1000000 + pbi_start_tvusec); Alive, Kill and PollDetached act only on the process that started at the start Spawn gave, so a reused pid is never signalled (Linux's /proc/<pid>/stat field 22 guard).","killers":["compiler/nativert:ergo_exec_darwin_test.c (Done of NATIVERT-EXEC-HAS-A-DARWIN-ARM; LAW alive-not-at-another-start)"]}
{"name":"darwin-pty-holds-no-slave","origin":"wf10 NATIVERT-EXEC-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_exec_darwin.c","from":"        sfd = open(name, O_RDWR | O_NOCTTY | O_CLOEXEC);\n        e = sfd < 0 ? errno : 0;\n","to":"        e = 0;\n","rule":"Darwin's pty master answers TIOCSWINSZ/TIOCGWINSZ only while a slave is open, and a slave's first open clears the size; ergo_exec_pty_open holds the slave (as Go's openOSPTY keeps it) until ergo_exec_fd_close closes the master, so a resize before the caller opens the slave holds and the slave sees it, as on Linux.","killers":["compiler/nativert:ergo_exec_darwin_test.c (Done of NATIVERT-EXEC-HAS-A-DARWIN-ARM; LAW pty-resize)"]}
```
Fresh manual runs (scratch mutants.ts: apply the mutant, run Done, restore):
- darwin-exec-alive-ignores-start, mutant in: Done exit 1, `ergo_exec_darwin_test: LAW alive-not-at-another-start failed (line 164)`. (A first form, which dropped `s == start`, died only at compile with -Wunused-parameter. I replaced it with the form above, which compiles.)
- darwin-pty-holds-no-slave, mutant in: Done exit 1, `ergo_exec_darwin_test: LAW pty-resize failed (line 303)`
- restored: Done exit 0, `ergo_exec_darwin_test: all laws hold`

## How each Linux call maps to Darwin (decisions)
- pipe2(O_CLOEXEC) becomes pipe + fcntl(FD_CLOEXEC) under a lock that each fork here also takes (Go's syscall.ForkLock). That way no child of another thread inherits an end before close-on-exec is set. I did NOT add the brief's "close-range/fd walk" in the child. Go (the floor) closes no inherited non-cloexec descriptors in forkExec, and doing so here would change what a child inherits. ForkLock closes the leak the walk would have guarded against.
- clone becomes fork. The child calls only async-signal-safe functions (sigprocmask, setsid/setpgid, dup2, chdir, execve, write, _exit). The pre-exec errno goes back over the close-on-exec report pipe.
- pidfd becomes a kqueue with EVFILT_PROC/NOTE_EXIT, polled with poll(2). When the leader ended before the watch (ESRCH), its end is "now": the wait_delay deadline starts.
- /proc/<pid>/stat becomes proc_pidinfo(PROC_PIDTBSDINFO): the state (SZOMB = 5) and start = tvsec*1e6 + tvusec.
- PR_SET_PDEATHSIG for the stdin writer helper becomes a kqueue watch on the parent inside the helper, which writes non-blocking under poll and exits when the parent ends.
- rt_sigtimedwait (taking a pending SIGPIPE) becomes sigpending + sigwait, called only while SIGPIPE is pending.
- ppoll(ns) becomes poll(ms), rounded up. A timeout of 0 with time still left loops again, so a deadline never ends early.
- The sandbox (RunIn; Start with a root) runs the same checks first (decode, NUL, root validation as SB_BIND EINVAL/ENOENT). It then fails at SB_START with ENOTSUP (45): RunIn gives kind 5, status 256; Start gives kind 8, which 256. That is the shape of a Linux kernel whose namespace clone fails.
- PTY: posix_openpt(O_RDWR|O_NOCTTY), FD_CLOEXEC, grantpt, unlockpt, ptsname_r (ERANGE when the name does not fit). A probe showed that Darwin's master gives ENOTTY on TIOCSWINSZ until a slave is open, and a slave's first open clears the size. So pty_open holds the slave open (cloexec, at most 256 terminals at once, past that EMFILE), as Go's darwin openOSPTY keeps it. ergo_exec_fd_close of the master closes it too. This keeps ergo_exec_test.c's Linux order, a resize before the slave is opened, working.
- ergo_host_block and ergo_host_text are weak, over ergo_rc_alloc (HOST_BYTES tag), and the directory check uses stat(2), so the link needs no ergo_fs.c. No weak scheduler stand-ins were needed: the Done link resolved without them.
- Every errnum is Darwin's errno, as ergo_sys_darwin.c gives it.

## Assumed
- That Darwin errno numbers are the right errnum, as the brief's ENOTSUP (45) implies.
- That the run_grandchild law's "group gone" means kill(-group, 0) fails. macOS answers EPERM, not ESRCH, right after the group's last process ends, and ps shows no process left in the group.

## Follow-ups (not this unit)
- std os.ErrnoText maps errno numbers. If its table is Linux's, Darwin errnums from this file (and from ergo_sys_darwin.c) print wrong text for the numbers that differ (EAGAIN 35, ENAMETOOLONG 63, ENOTSUP 45 and others).
- ergo_exec.c's comment says that past the four argument registers the req string of ergo_exec_start goes whole on the stack, per System V. The arm64 Darwin ABI differs, and nb2's Mach-O emitter needs to agree. That belongs to the JOINS-HOST-UNITS row.
- The new files join the darwin unit list and test-free-darwin in NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS, with the two ledger rows above.

## Prior art
- Gleam: on BEAM, ports and os:cmd go through erl_child_setup (a fork server that is fork/exec over libc on macOS, with no namespace sandbox). On JS, Node's child_process (libuv uv_spawn: fork/exec, or posix_spawn on macOS, with exit seen through SIGCHLD and kqueue). There is no PTY in its std.
- ReScript: compiles to JS and binds Node's child_process, so libuv does the work: a cloexec pipe pair and a report pipe for the exec errno, the same pattern as here. PTYs come from node-pty, which uses openpty/forkpty and keeps the slave open on macOS.
- Elixir: System.cmd and Port go through BEAM's erl_child_setup (fork server, close-on-exec, waitpid in a reaper). There is no native PTY (people wrap `script`), and no pid start-time guard: a port owns its process instead.
