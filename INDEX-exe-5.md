# Ember batch exe-5 (for the exe box): 5 linux-only units, on main 544

Base for all: 47f19a6ecba7dcfbff2eaa818f5191103ff6dc3d (origin main 544, landed 2026-12-15T01:05Z). Heads come back as origin ember/<id lowercased>. The exe box takes two lanes at load1 <= 20; the rest are its backlog, in this order.

Cut by planner SWARM-STDX; each Done screened by the hel root at 84c07273c1 (what main 544 landed): red for its named cause (a missing law). All five are LINUX-ONLY (freestanding Linux ELF64 C units under /usr/bin/cc and /usr/bin/prlimit: pipe2, /dev/ptmx, clone, pidfd_open, wait4), which is why they are the exe box's and not the Mac's. Each adds its OWN new C file, C test and Ergo test in compiler/nativert and touches no existing C file, header, Makefile or prebuilt file; all five share compiler/nativert/testdata/mutants.json: own rows only, new rows at the END; the root merges the ledger at intake. None depends on a head that is not on main.

- STD-EXEC-PIPE-PRIMITIVES-HAVE-C-ROWS: compiler/nativert/ergo_exec_pipe.c implements freestanding pipe2/reattach/dup/read/write/close primitives with broken-pipe SIGPIPE safety (70 min)
- STD-EXEC-PTY-CHILD-START-AND-SPAWN-HAVE-C-ROWS: compiler/nativert/ergo_exec_ptyproc.c implements freestanding PTY-slave child launch with setsid, TIOCSCTTY, and start-tick capture (80 min)
- STD-EXEC-DETACHED-RUN-HAS-C-ROWS: compiler/nativert/ergo_exec_detach.c implements freestanding ErgoDetachedRun one-shot stdio handoff and non-terminating close (70 min)
- STD-EXEC-WAIT-FOR-DEADLINE-HAS-A-C-ROW: compiler/nativert/ergo_exec_waitfor.c implements freestanding pidfd+ppoll bounded wait leaving child unkilled and unreaped on expiry (70 min)
- STD-PROCESS-CHILD-PROC-HAS-C-ROWS: compiler/nativert/ergo_process.c implements freestanding line-oriented ErgoChildProc with ReadLineWithin, RLIMIT_AS, and group kill (85 min)
