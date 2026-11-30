# Receipt: what the native runtime's start costs every program (NB-5A r7)

NB-5A round 7, 2026-11-30. Since this round, an executable that `nativelower.LinkProgram` links starts through `objfmt.RuntimeStartX64`. That start calls `ergo_rt_init(argc, argv, envp)` before `main`. The init points `%fs` at thread 0's block (`compiler/nativeabi/thread.ergo`) and keeps argv and envp. Every program pays for it, whether or not it uses the scheduler, the thread block or its arguments.

Instructions are counted with `instructions:u` (perf 6.12.115, user mode only) and never timed. The counts are for the whole process, from the first instruction to the exit. Kernel 6.12.115 on x86_64.

## The numbers

Each program is one C `main` linked statically with the runtime's freestanding objects (`nativert.Freestanding`, the flags of `nativert.FreestandingFlags`).
- Base: 913b81ae3, before the thread block, with `objfmt.DevStartX64`'s code.
- Head: with `RuntimeStartX64`'s code.

Both are linked by gcc and ld with the objects LinkProgram takes. LinkProgram keeps every object whole too, so the sizes compare like for like. "hello" makes a lowered hello's calls: one `ergo_io_print`, then the exit's `ergo_stdout_flush`.

| program | instructions:u, base → head | file bytes, base → head | .text | .bss |
| --- | ---: | ---: | ---: | ---: |
| hello | 126 → 179 (+53) | 24,160 → 30,144 (+5,984) | 7,432 → 11,215 | 4,488 → 4,648 |
| never allocates (`return 0`) | 13 → 53 (+40) | 24,160 → 30,144 | 7,400 → 11,183 | 4,488 → 4,648 |
| one ergo_alloc + ergo_free | 206 → 267 (+61) | 24,160 → 30,144 | 7,432 → 11,215 | 4,488 → 4,648 |

## Where they go

- **40 instructions: the init.** One `arch_prctl(ARCH_SET_FS)` system call, and thread 0's static block registered on the list of every block (under the block lock, uncontended). Plus the start's six register moves that keep argc, argv and envp across the call.
- **13 more for hello: the output lock.** `ergo_io_print` and `ergo_stdout_flush` each take and release `ergo_io.c`'s lock (one CAS, one release decrement, uncontended). Workers share the buffer under it.
- **The 5,984 bytes:**
  - about 3,800 B of .text: `ergo_thread.c` (the init, the thread block pool, futex locks, clone threads and the system-call wrappers the scheduler uses), `ergo_sys.c`'s `ergo_sys_call6`, the allocator's per-thread heap and remote-free path in `ergo_alloc.c`, and `ergo_io.c`'s lock;
  - 160 B of .bss: thread 0's block grew by the heap's pending stack and the block-list words;
  - the rest: ELF layout (section alignment, the symbol table).

## What a program could skip

A program that uses no scheduler, no thread block and no arguments needs none of the init:
- no fiber, scope or actor;
- no allocation, which reads the block's heap;
- no `ergo_rt_argc`/`argv`/`envp`;
- no getenv.

Skipping it is a decision of the lowering: start through `DevStartX64` when the linked objects never reach the block. That saves the 40 instructions, not the bytes. The bytes would also need objfmt's linker to drop unreferenced sections (it keeps every object's .text whole today). Follow-up for the lowering lane, not built here.

Rerun: `sh rtinit-r7.sh` in the NB-5A unit directory (base sources from `git show 913b81ae3:compiler/nativert/...`, head from the tree).
