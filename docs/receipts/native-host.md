# Receipt: a native host program against the Go route (HOST-EXTERNS-NATIVE r2)

2026-11-30, kernel 6.12.115, x86_64. Instructions are perf's `instructions:u` for the whole process, the mean of 10 runs. System calls are `strace -f -c` totals. Nothing is timed.

## The programs

- **cat** reads its first argument, a file of 1 MiB of random bytes, and prints it.
- **ls** lists its first argument, a folder of 1,000 empty files, and prints each name and a line feed.

Go route: each is the Ergo program below, built with `ergo build`:

```
let args = os.Process.Args()
io.Stdout.Print(try fs.Files.ReadFile(args[0]))          // cat
for n in try fs.Files.ReadDir(args[0]) {                 // ls
	io.Stdout.Print(n)
	io.Stdout.Print("\n")
}
```

Native: the native route cannot build these programs yet. It refuses the multi-result extern call (`statement tdef`), which is the lowering lane's seam. So each program is a C `main` that makes the calls the lowered program makes:
- `ergo_os_args`;
- the primitive, `ergo_fs_read_file` or `ergo_fs_read_dir`, and the errno test of its Ergo body;
- `ergo_io_print`;
- the exit's `ergo_stdout_flush`.

It is linked in process by `nativelower.LinkProgram` (`nativeagree link`) with `nativert.Freestanding`'s objects. Both routes' outputs are byte-equal.

| program | route | instructions:u | system calls (errors) | file bytes |
| --- | --- | ---: | ---: | ---: |
| cat 1 MiB | native | 1,670 | 16 (1) | 31,832 |
| cat 1 MiB | Go | 925,207 | 269 (7) | 2,134,176 |
| ls 1,000 | native | 821,303 | 19 (1) | 31,872 |
| ls 1,000 | Go | 3,099,191 | 236 (6) | 2,162,848 |

## Where the kernel work goes

- **Native cat (16 calls):**
  - execve and arch_prctl;
  - the allocator's arena: one mmap and two munmap trims;
  - openat, fstat;
  - the 1 MiB block: one mmap and two munmap trims;
  - two reads (the file, then the empty read at its end, as Go's os.ReadFile makes);
  - close;
  - stdout's TCGETS, which fails ENOTTY on a pipe (the terminal test of the output buffer);
  - one write of the whole MiB.
- **Native ls (19 calls):** the same start, then openat, five getdents64 and close, the TCGETS, and three writes of stdout's 4 KiB buffer.
- **Go (236-269 calls):** the Go runtime's start (threads, signal handlers, its heap), plus the same file calls.

The user-mode gap is the runtime's start. The cat's 1 MiB copy is a single read into the block, which is then printed in place, so its 1,670 instructions are the start, the init and the calls. The ls instructions are getdents64 parsing, sorting 1,000 names (as Go's ReadDir sorts) and the prints.

Rerun: `/tmp/opencode/henlink/prog.sh` in the unit's run (cat.c, ls.c, gocat and gols beside it).
