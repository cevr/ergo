# Ergo Native Backend Architecture

This document defines Ergo's end-to-end native execution architecture following the [2026-11-27 Native Backend Pivot](../../decisions.md#native-backend-pivot-elfmach-o-perceusarenas-c--bun-ffi-2026-11-27) and [NORTH_STAR.md](../../../NORTH_STAR.md).

Ergo replaces Go as its product runtime and object format with direct native code generation (ELF64 on Linux, Mach-O64 on macOS, `.wasm` on browser/edge) over zero-GC deterministic memory management (Perceus RC + compile-time `own` unique reuse, scoped O(1) bump arenas, and BEAM/OTP per-actor bounded heaps) and standard platform C ABI interoperability. Go remains **Stage-0 bootstrap only** until self-hosted Ergo passes identical `Stage-1 -> Stage-2` native bootstrap in [`NB-7`](units.md#nb-7-stage-1---stage-2-native-bootstrap--stage-0-go-deletion).

Related documents:
- [units.md](units.md) — ordered vertical implementation slices (`NB-1` through `NB-12` and their lettered sub-units), owned paths, and verification gates
- [Budgets and settled forks](#budgets-and-settled-forks-2026-11-27) — compile-time, store, actor-density and RC budgets, each with the unit whose gate carries it
- [NORTH_STAR.md](../../../NORTH_STAR.md) — pillars, tiebreaks, and native performance floor
- [docs/decisions.md](../../decisions.md#native-backend-pivot-elfmach-o-perceusarenas-c--bun-ffi-2026-11-27) — recorded pivot decisions and superseded Go-only priors
- [docs/spec/types.md](../../spec/types.md) — value semantics, `own`/`mut`, flat unions, and laws
- [docs/spec/runtime.md](../../spec/runtime.md) — tasks, I1/I2 interruption/masks, actors, and deterministic explore schedules

---

## Compilation Pipeline

Every target shares one frontend, one typed IR, and one check-time evaluator:

```text
  .ergo source + ergo.mod + content mappers
        |
        v
  [compiler/syntax] -> [compiler/check/*] (SoA dense tables, facts, footprints)
        |
        +-------------------------------+-------------------------------+
        |                               |                               |
        v                               v                               v
  [compiler/eval]                 [compiler/ir]                   [compiler/tsffi]
  In-process VM                   Typed SoA/SSA IR                Checked contracts ->
  <50ms incremental               + compiler/ir/handoff           bun:ffi / N-API / .d.ts
  tests, laws, mutants            |                               (for --lib & .wasm)
                                  +-------------------+
                                  |                   |
                                  v                   v
                      Dev / Test Tier             Release Tier
                      [compiler/nativelower]      Optimizing SSA Backend
                      Perceus RC + Arenas +       (Cranelift/QBE/LLVM or
                      x86_64/arm64 baseline       native SSA + SIMD + LTO;
                                                  decided: Ergo's own)
                                  |                   |
                                  v                   +----------+
                      [compiler/objfmt]               |          |
                      Direct ELF64 / Mach-O64         v          v
                      .o / .a / exe / .so / .dylib  ELF64/Mach-O64  .wasm
                                  |                   |          |
                                  +---------+---------+          |
                                            |                    |
                                            v                    v
                                    [compiler/nativert]   [runtime/wasm]
                                    Perceus + Arenas +    Linear-memory RC +
                                    Actor Heaps +         Host event bridge
                                    io_uring / kqueue
```

### Existing Foundation vs. Native Pivot Packages

| Layer | Existing on `main` | Native Backend Disposition |
| --- | --- | --- |
| Frontend & Check | `compiler/syntax`, `compiler/format`, `compiler/front`, `compiler/check/*`, `compiler/contentmap`, `compiler/lawcache`, `compiler/lawledger` | Retained and extended with static `own`/escape/arena facts; zero Go dependency |
| Check-time VM | [`compiler/eval/vm.ergo`](../../../compiler/eval/vm.ergo) (`compiler/eval/*`) | Retained as primary `<50ms` incremental runner for pure tests, laws, and mutants |
| Typed IR | [`compiler/ir/ir.ergo`](../../../compiler/ir/ir.ergo), [`compiler/ir/handoff.ergo`](../../../compiler/ir/handoff.ergo) | Evolves from Stage-0 Go-IR JSON/EIR handoff into target-neutral typed SSA + ownership/arena annotations |
| Baseline Object Emission | [`compiler/nativeobj/amd64.ergo`](../../../compiler/nativeobj/amd64.ergo), `compiler/nativeobj/*` | `amd64` instruction encoder and buffer layout seed `compiler/objfmt/` (ELF64/Mach-O64); `goobj.ergo` (`\x00go120ld`), Go stack-maps, and `R14` register conventions freeze in Stage-0 and delete in `NB-7` |
| Native Lowering | `compiler/lower/`, `compiler/native/` | `compiler/nativelower/` adds Perceus RC insertion, `own` unique reuse, arena lowering, reduction checkpoints, and C-ABI calling conventions |
| C FFI Generator | [`compiler/bindc/abi.ergo`](../../../compiler/bindc/abi.ergo), `compiler/bindc/*` | Retains C11 header/contract parser and SysV/AAPCS64 classifier; emits direct native C-ABI calls instead of `purego` Go trampolines |
| TS / RPC Interop | `internal/tsproj`, `cmd/ergo/tsmap.go`, `tools/ts/` | `tsproj` remains for network/IPC RPC; `compiler/tsffi/` adds in-process `bun:ffi`, Node N-API, `.d.ts`, and `.wasm` glue |
| Driver & CLI | `compiler/driver/`, `compiler/cmd/ergo/` | Eliminates `GOCACHE`, `go tool compile`, `go tool link`, and Go pin management after Stage-1 cutover |

### Two-Tier Execution Model

1. **Dev / Test Tier (Default during development):**
   - Pure tests, laws, and mutant suites with no foreign OS/FFI dependencies execute immediately inside [`compiler/eval`](../../../compiler/eval/vm.ergo) (`<50ms` incremental loop, zero backend compile or link).
   - Native tests (`--native`/FFI/actor/I/O) and `ergo run` / `ergo build` lower through `compiler/nativelower/` directly into `compiler/objfmt/`, emitting standard ELF64 (`.o`/executable/`.so`) or Mach-O64 (`.o`/executable/`.dylib`) bytes in memory with **zero `goobj`, zero Go stack-maps (`PCDATA`/`FUNCDATA`), zero write barriers, zero `GOCACHE`, and zero `toolchain/ir` patched Go compiler**.
   - Emits standard DWARF `.debug_line` / `__debug_line` and `.eh_frame` / `__unwind_info` tables so `lldb`, `gdb`, `perf`, and crash backtraces resolve directly to `.ergo` file:line:col spans.
2. **Release Optimizing Tier (`ergo build --release` and `--platform wasm32`):**
   - Consumes the identical typed SSA IR and checked optimization facts (`given`/`gives`/`keeps`, `own` uniqueness, proved laws, loop fusion) through Ergo's own optimizing SSA backend, `compiler/ssaopt` ([decided 2026-11-27](#release-optimizer-ergos-own-compilerssaopt)), with register allocation, instruction scheduling, SIMD auto-vectorization/kernels, dead-code elimination, and LTO.
   - Targets `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, and `wasm32`.
   - Every optimization preserves identical semantics to Dev Tier and `compiler/eval`, enforced by seeded cross-tier agreement suites.

---

## Binary ABI and Value Representation

The binary contract between compiler codegen (`compiler/nativeabi/`) and the C runtime (`compiler/nativert/ergo_rt.h`) uses standard platform C ABIs with zero custom runtime register reservations.

### Platform Calling Conventions

- **Linux x86_64:** System V AMD64 ABI (`RDI, RSI, RDX, RCX, R8, R9` for integer/pointer arguments; `XMM0..XMM7` for float/SIMD; `RAX, RDX` / `XMM0, XMM1` returns; 16-byte stack alignment at call). No `R14` goroutine pointer; no Go stack split prologue.
- **Linux & macOS arm64:** AAPCS64 (`X0..X7`, `V0..V7`, Homogeneous Floating-point Aggregates in `V0..V3`, Darwin variadic stack spill rules — matching the classification already modeled in [`compiler/bindc/abi.ergo`](../../../compiler/bindc/abi.ergo)).
- **Effect & Task Context:**
  - Pure Ergo functions (`needs` empty, no `fails`) have **exact C ABI signatures** matching external C functions and `ergo build --lib` exports directly.
  - Between lowered Ergo functions on x86-64 the internal convention of [`compiler/nativeabi/internal.ergo`](../../../compiler/nativeabi/internal.ergo) applies (NB-6C r2): an argument of any kind whose words fit the argument registers goes in them, and up to five result words come back in `RAX, RDX, RCX, RSI, RDI` (more through an sret pointer). It agrees with System V for one- and two-word arguments and results, so the C entry calls `main` directly; a function whose address the runtime takes (a scope or task body) must be one the two pass alike, or the lowering refuses it. Calls into the C runtime keep the C ABI.
  - Effectful functions (`needs R` / fiber-capable) take an explicit hidden first argument `ErgoFiber *fiber` (carrying current actor heap, scoped arena pointer, step/reduction counter, and mask/cancel word).
  - Error-returning functions (`fails E`) return a compact tagged result struct in registers `(uint64_t err_tag, payload)` (or sret pointer for >16B payloads): `err_tag == 0` is success, `err_tag != 0` is a typed failure of `E`. Normal `fails`/`try`/`catch` uses a single register test and branch with **zero DWARF stack unwinding**.

### 16-Byte Perceus Reference-Counted Header (`ErgoHdr`)

Every heap-allocated dynamically sized buffer, shared record box, or escaping closure is preceded by a 16-byte `ErgoHdr` (payload at `hdr + 16`, maintaining 16-byte alignment when slab/arena allocations are 16-byte aligned):

```c
// compiler/nativert/ergo_rt.h (exact 16-byte ABI layout)
enum ErgoHdrFlags {
    ERGO_F_IMMORTAL   = 1 << 0, // static .rodata literal: rc ops are no-ops
    ERGO_F_ARENA      = 1 << 1, // scoped arena backed: drop is a no-op; O(1) bulk reset
    ERGO_F_ACTOR_HEAP = 1 << 2, // owned by current actor's ErgoActorHeap
    ERGO_F_SHARED     = 1 << 3, // cross-actor immutable/shared: uses atomic rc
    ERGO_F_HAS_DROP   = 1 << 4, // payload holds nested RC fields (consult type_id drop fn)
};

typedef struct ErgoHdr {
    uint32_t rc;          // refcount (>= 1 live; 0xFFFFFFFF if ERGO_F_IMMORTAL)
    uint16_t type_id;     // index into .rodata ErgoTypeDesc table (0 = raw POD/bytes)
    uint16_t flags;       // ErgoHdrFlags bitmask
    uint64_t alloc_bytes; // total allocation size incl. 16B header (for Limits.Bytes & reuse)
} ErgoHdr;

_Static_assert(sizeof(ErgoHdr) == 16, "ErgoHdr must be 16 bytes");
```

**Fast-path semantics:**
- **Static literals (`ERGO_F_IMMORTAL`) & Arena allocations (`ERGO_F_ARENA`):** `ergo_dup` / `ergo_drop` branch once (or are statically omitted when `owner == NULL` / arena-proven) with zero atomic operations and zero heap mutations.
- **Actor-local values (`ERGO_F_ACTOR_HEAP`, `!ERGO_F_SHARED`):** `rc++` and `--rc` are plain non-atomic `ADD`/`SUB` instructions because each actor owns an isolated heap with single-writer execution.
- **Shared immutable values (`ERGO_F_SHARED`):** use `LOCK XADD` / `LDADDAL`/`STADDL` atomic refcounting.

### Core Aggregate Layouts

| Ergo Type | C ABI Struct (`compiler/nativert/ergo_rt.h`) | Size | Key Invariants |
| --- | --- | --- | --- |
| `bool`, `int8..64`, `uint8..64`, `float32/64`, `duration` | Native C integer/float (`duration` = `int64_t` ns) | 1–8 B | Passed in GP/FP registers; zero heap header |
| `string` (`ErgoStr`) | `{ const uint8_t *ptr; uint64_t len; ErgoHdr *owner; }` | 24 B | Static `.rodata` strings set `owner = NULL` (zero RC); substrings `s[a:b]` slice `ptr`/`len` and share `owner` zero-copy; `(ptr, len)` passes straight to C FFI |
| `[]byte` (`ErgoBytes`) | `{ uint8_t *ptr; uint64_t len; uint64_t cap; ErgoHdr *owner; }` | 32 B | Same layout as `ErgoSlice` with element size 1 |
| `[]T` (`ErgoSlice`) | `{ void *ptr; uint64_t len; uint64_t cap; ErgoHdr *owner; }` | 32 B | Interior reslice `xs[a:b]` shares `owner`; `Append` mutates backing buffer in-place when `owner != NULL && owner->rc == 1 && ptr == (uint8_t*)owner + 16` |
| `Map[K, V]` | `{ void *table; ErgoHdr *owner; }` (or header-inline Swiss/open-addressing table) | 16 B | Value semantics: `Put`/`Delete` mutate in place when `rc == 1` (`own` or dead local), else copy-on-write |
| Closed union (`type U = A \| B{...}`) | `{ uint32_t tag; ...shared typed slots... }` | Variable | Follows [docs/spec/types.md](../../spec/types.md#unions) rule 6 flat shared-slot packing; boxed under `ErgoHdr` only if recursive or exceeding inline slot threshold (128 B) |
| Niche `Option[P]` | `void *ptr` (`NULL` = `None`, non-null = `Some`) | 8 B | Zero tag overhead when payload is a non-null pointer, `ErgoHdr*`, or opaque C handle |
| `fails E` return | `{ uint32_t err_tag; uint32_t pad; payload_or_err; }` | 16 B+ | `err_tag == 0` means success (`payload`), `err_tag == i` names variant `i` of closed failure row `E` |
| `func(...)` (`ErgoClosure`) | `{ void *fn_ptr; ErgoHdr *env; }` | 16 B | Non-capturing functions set `env = NULL` (zero allocation, zero RC); escaping closures store captures under `ErgoHdr` |

### `own` Unique-Reuse Rules (Perceus)

Following Ergo's value semantics ([docs/spec/types.md](../../spec/types.md#bindings)) and Perceus reuse analysis:

1. **Deterministic last-use drops:** `compiler/nativelower/` tracks every binding's liveness across control flow (including early `return`, `try` failure edges, and loop exits). No `dup` is emitted on move/last use; `drop` is inserted immediately after the last read, never deferred to function exit unless held by a live borrow.
2. **Statically guaranteed reuse (`own` parameter / dead fresh local):** When a value is `own`-qualified or provably unshared (`rc == 1` by construction), mutating constructs (`xs = xs.Append(v)`, `T{..r, f: e}`, `m = m.Put(k, v)`, `match` arm reconstruction) rewrite the backing buffer or heap slot **in place** with zero `rc` branch and zero allocator round-trip.
3. **Dynamic uniqueness fallback (`rc == 1` check):** Where static uniqueness is unknown across branches or aliases, codegen emits:
   ```c
   if (hdr != NULL && !(hdr->flags & (ERGO_F_IMMORTAL | ERGO_F_ARENA)) && hdr->rc == 1) {
       // reuse hdr storage directly (zero malloc/free)
   } else {
       // allocate replacement (or realloc) and drop old reference
   }
   ```
   When `hdr->alloc_bytes` matches or exceeds the target record/slice capacity, the allocation is reused in place with zero allocator round-trip.

*Prior art:* Koka's Perceus algebraic reference counting and Lean 4's `rc == 1` in-place constructor/array reuse (without tracing GC); Swift's ARC copy-on-write uniqueness checks (`isKnownUniquelyReferenced`). Unlike Swift and Objective-C, Ergo values cannot form arbitrary cyclic RC graphs because mutability follows value semantics and explicit graph structures use generational handles in [`std/arena`](../../../std/arena/arena.ergo).

---

## Memory Tiers

Ergo partitions memory across four explicit tiers so normal code pays zero GC pause, zero write barriers, and predictable cache-local layouts:

| Tier | Mechanism | Typical Use | Reclamation Cost |
| --- | --- | --- | --- |
| **1. Stack & DoD Dense Tables** | Registers, stack frames, flat unions, [`std/dense`](../../../std/dense/dense.ergo) SoA columns (`[]uint32`, `[]uint8`) | Compiler AST/type stores, numeric kernels, state machines, small records | O(1) stack unwind / single contiguous buffer drop (`ERGO_F_HAS_DROP == 0`) |
| **2. Perceus RC + `own` Reuse** | `ErgoHdr` 16B header + compile-time last-use `drop` + `rc == 1` in-place reuse | Strings, slices, `Map`, closures, boxed recursive ADTs, `--lib` exported values | Deterministic at last use; zero allocator cost on `own` reuse |
| **3. Scoped O(1) Bump Arenas** | `ErgoArena` slab bump pointer (`cur += aligned_size`) | Request-scoped HTTP/RPC parsing, compiler pass scratch, non-escaping frame temporaries | Single O(1) cursor reset on scope exit; zero per-object `drop` |
| **4. Per-Actor Bounded Heaps** | `ErgoActorHeap` isolated slab allocator per `actor` / `process.Run` | Long-lived actor state, bounded actor execution, isolated untrusted/plugin sub-tasks | Exact `Limits.Bytes` accounting; **O(1) whole-heap slab reclamation** on `die`/`OverBytes`/`OverSteps` |

### Scoped O(1) Bump Arenas

- When `compiler/nativelower/` proves an allocation cannot escape a lexical scope, request handler, or function frame (by `escaping`/`own` rules and `compiler/check/facts`), it lowers the allocation to `ergo_arena_alloc(&arena, size, align)` instead of `ergo_heap_alloc`.
- Arena allocations carry `ERGO_F_ARENA` in `ErgoHdr.flags` (or omit `ErgoHdr` altogether when non-escaping and never converted to a dynamic slice/closure).
- Exiting the scope resets the arena cursor in O(1) (`arena->cur = saved_mark`) and runs destructors only for registered `Closer` OS handles (`fd`, sockets) if any, never scanning pure data.

### Per-Actor Bounded Heaps (`Limits.Bytes`) & `die` Isolation

Extending [`std/process`](../../../std/process/process.ergo) (`Limits{Time, Steps}` -> adding `Bytes int` and failure `OverBytes { Limit int }`) and `std/actor`:

1. **Isolated slab allocator:** Every `actor` and `process.Run` owns an `ErgoActorHeap` backed by 64 KiB–2 MiB OS slabs (`mmap`/`VirtualAlloc`/pool slabs), after a 256 B first chunk from a shared size-classed pool ([actor density](#fiber-stacks-and-actor-density)). No two actors share mutable heap slabs.
2. **Exact accounting:** Every allocation on `heap` increments `heap->live_bytes += hdr->alloc_bytes` and verifies `heap->live_bytes <= heap->limit_bytes` (when `limit_bytes > 0`). Every freed `ErgoHdr` decrements `heap->live_bytes -= hdr->alloc_bytes`.
3. **`OverBytes` enforcement:** If an allocation exceeds `limit_bytes`, the actor does not abort the host process. The runtime trips an actor-local fault (`OverBytes{Limit}`), executes masked exit cleanup (`Closer` OS handles) with a bounded cleanup reserve, and delivers `OverBytes` cleanly to the supervisor or `process.Run` caller.
4. **O(1) crash reclamation:** On any actor termination — normal `Done`, `die`/defect (`Unreachable`, assertion fault), `OverBytes`, or `OverSteps` — the scheduler returns every slab in `actor->heap` to the OS/slab pool in O(1) time without walking individual objects.
5. **Cross-actor message passing:** Sending a message (`Send`, `Ask`, `Reply`) across actor boundaries either transfers a uniquely owned (`own` / detached `rc == 1`) slab-independent buffer or deep-copies the payload into the receiver's `ErgoActorHeap` (or shares static `.rodata` / `ERGO_F_SHARED` immutable handles), preserving strict heap isolation and zero cross-actor pauses.

*Prior art:* Erlang/OTP BEAM's per-process isolated heap and O(1) process exit reclamation (extended with explicit `Limits.Bytes` hard caps and Perceus `own` transfer instead of tracing per-process minor GC).

---

## Fiber and Actor Scheduler (`compiler/nativert/`)

Ergo maps structured concurrency (`task.Go`), actors (`std/actor`), and bounded processes (`std/process`) onto a cooperative M:N fiber scheduler:

- **Worker Pool & Fibers:**
  - `N` OS worker threads (defaulting to available physical/cgroup cores, configurable via runtime flags) execute `M` lightweight fibers (`ErgoFiber`).
  - Each `ErgoFiber` holds: a pooled, contiguous, fixed-reserve stack held only while a task or turn is parked mid-function ([decided 2026-11-27](#fiber-stacks-and-actor-density)), saved callee-saved registers (`x86_64` SysV / `arm64` AAPCS64), `int64_t steps_remaining`, `ErgoActorHeap *heap`, `ErgoArena *arena`, cancellation/mask state (I1/I2), and a local lock-free Chase-Lev work-stealing deque.
- **OS Event Reactors:**
  - **Linux:** **`io_uring`** (`io_uring_enter` batched SQE/CQE ring) handling non-blocking TCP/Unix sockets (including `SCM_RIGHTS` FD passing), timers (`IORING_OP_TIMEOUT`), files, pipes, signals (`signalfd`), and cross-thread `eventfd` wakes.
  - **macOS:** **`kqueue`** (`kevent64`) handling BSD sockets, pipes, `EVFILT_TIMER`, `EVFILT_SIGNAL`, and `EVFILT_USER` wakes.
  - **WASM (`wasm32`):** Single-threaded cooperative trampoline bridged to JS Promises / WASI `poll_oneoff`.
- **Native Reduction Counting (`Limits.Steps`):**
  - Each fiber decrements `fiber->steps_remaining` at non-leaf function prologues and loop back-edges (a single register/TLS decrement + `js`/`jle` slow-path call, costing ~1 cycle when non-zero).
  - **Cooperative preemption:** A fiber starts each scheduler slice with a cooperative quantum (e.g., `2000` reductions). When `steps_remaining <= 0` and no `Limits.Steps` cap is exhausted, the slow path yields to the worker deque and reschedules fairly so tight compute loops never starve peer actors or I/O completions. A fiber inside an `extern c` call is not interrupted; its worker's queue is handed to another thread ([Preemption and blocking foreign calls](#preemption-and-blocking-foreign-calls)).
  - **Exact `Limits.Steps` budget:** Inside a budgeted `process.Run` (`Limits{Steps: N}`), reaching `0` total reductions triggers `OverSteps{Limit}`, runs masked exit cleanup (I2), and returns `OverSteps` to the parent without disturbing peer actors.
- **Deterministic Exploration (`--explore`):**
  - `ergo test --explore [dfs|pct|random]` swaps the scheduler's ready-queue pick and event-settle hooks through a test-build scheduler vtable (`ErgoSchedHooks`), preserving full deterministic schedule replay and token reproduction (`--schedule TOKEN`) on native binaries.

---

## FFI and Interop Symmetry

Ergo provides one symmetric, zero-GC FFI boundary in both directions, plus RPC for network seams:

```text
  Outbound (Ergo -> C / Rust / Zig / OS)        Inbound (Bun / Node / Swift / Go / Browser -> Ergo)
  ---------------------------------------        ---------------------------------------------------
  C header + contract.json                       Checked Ergo package (compiler/check/summary)
           |                                              |
           v                                              +--------------------+--------------------+
  [compiler/bindc]                                        |                    |                    |
  (ergo bind c HEADER CONTRACT)                           v                    v                    v
           |                                     ergo build --lib      --platform wasm32     ergo tsmap /
           v                                     (.so/.dylib + .h)     (.wasm + ESM glue)    std/rpc
  extern c declarations                                   |                                         |
  -> direct SysV/AAPCS64 CALL                    [compiler/tsffi]                            [internal/tsproj]
  (zero purego trampoline)                       -> bun:ffi bindings                         HTTP/NDJSON/WS
                                                 -> Node N-API addon                         network RPC
                                                 -> strict .d.ts
```

### Outbound: `extern c` via `compiler/bindc/`

- Existing [`compiler/bindc/`](../../../compiler/bindc/abi.ergo) parses the strict C11 header subset, evaluates constant macros on LP64 rules, verifies struct offsets/alignments, and classifies pointer ownership (`Value`, `InBuffer`, `OutBuffer`, `Handle`, `Callback`) via `CONTRACT` JSON.
- In native builds, `compiler/nativelower/` lowers `extern c` calls **directly to standard C ABI calls** (`SysV AMD64` / `AAPCS64` / `wasm32`) — eliminating the Stage-0 `purego` Go reflection/trampoline layer (`internal/bindc/emitgo.go`) entirely.
- `ErgoStr` and `ErgoBytes`/`ErgoSlice` pass `(ptr, len)` straight into C buffers with zero copy when annotated `reads` / `in_buffer`.
- Enables zero-overhead native linking to SQLite, DuckDB, `libvips`, OpenTUI, BoringSSL/`rustls`, OS syscalls, and C-ABI libraries written in Rust or Zig.

### Inbound: `ergo build --lib` + `compiler/tsffi/` + `.wasm`

- **Shared/Static Native Libraries (`ergo build --lib -o DIR`):**
  - Emits compact `.so` (Linux), `.dylib` (macOS), or `.a` static library exposing flat C ABI symbols (`ergo_<pkg>_<fn>`) alongside a generated C header (`.h`).
  - **Zero runtime conflicts:** Contains no Go runtime, no background GC threads, and no `SIGURG`/`SIGSEGV` signal handlers — safe to `dlopen` inside Bun, Node, Swift, Python, Rust, C++, or Go binaries.
  - Exposes `ergo_rt_free` / `ergo_str_drop` / `ergo_slice_drop` helpers in the header so foreign callers can release owned return buffers deterministically, or accepts caller-provided output buffers.
- **Auto-Generated TypeScript Bindings (`compiler/tsffi/`):**
  - Reads checked Ergo signatures, records, closed unions, nominal types, and `fails` rows from `compiler/check/summary`.
  - Emits:
    1. **`bun:ffi` wrapper (`*.bun.ts`):** zero-copy `ptr`/`CString` marshaling of strings and `Uint8Array` views, decoding closed failure tags directly into discriminated TS result unions (`{ ok: true, value } | { ok: false, error }`).
    2. **Node N-API bridge (`*_napi.c` + `*.node.ts`):** builds or loads a thin N-API wrapper matching the identical TypeScript API surface.
    3. **Strict `.d.ts` declarations:** preserves closed discriminated unions, branded/nominal wrappers, and `Option` without `any` escape hatches.
- **Browser & Edge `.wasm` (`ergo build --platform wasm32`):**
  - Emits compact `.wasm` binaries (linear memory + Perceus RC + bump arena; no Go runtime megabytes) plus typed `.d.ts` + ESM loader glue for browser and edge front-ends.
  - Differs from the 64-bit targets: linear memory is 32-bit, so a string or slice there stays under 4 GiB by the platform and a block keeps only the small RC header form (the wide form, `ERGO_RC_FLAG_WIDE`, is the 64-bit targets').
- **Network / IPC Boundaries (`tsproj`):**
  - `internal/tsproj` (`ergo tsmap` / `std/rpc`) stays the contract-driven HTTP/NDJSON/WebSocket RPC generator whenever the boundary crosses a network or OS process boundary rather than in-process memory.

### Stage-0 Go Interop Disposition

- `import go`, `extern go`, `internal/gobind/`, `std/gostd/`, and `go.Ref`/`go.New`/`go.Zero`/`go.Any` remain **Stage-0 bootstrap only**.
- No new language features, runtime shims, or std packages depend on Go packages that cannot be expressed in pure Ergo + `extern c` once `NB-5` lands.

---

## Native Floor Optimizations & Boundary Policies

Five compiler and runtime levers lower the native floor without weakening contracts (`NB-8`–`NB-10` in [units.md](units.md)):

1. **Law-Driven Optimization (`NB-8`):** Verified `given`/`gives`/`keeps` invariants (`0 <= i && i < xs.Len()`, equal-length columns) eliminate bounds checks and unlock auto-SIMD cleanly; proved `Associative`/`Identity`/`Fuse` interface laws fuse chained pipelines and SIMD-tree-reduce associative folds; pure (`needs` empty) calls hoist and parallelize safely.
2. **Whole-Region Provider Devirtualization & Verified ISA Providers (`NB-9`):** Lexical `with context` regions specialize/devirtualize and inline the concrete provider across entire call trees (zero vtable overhead at runtime while preserving clean mockability); SIMD kernels (`AVX-512`/`AVX2`/`NEON`/scalar) implement one checked provider interface and are verified bit-identical to the pure scalar model via Ergo laws.
3. **Transparent `AoS -> SoA` Packing (`NB-10`):** Because Ergo's value semantics never hand out interior element or field pointers, `SoA[T]`/`DenseTable[T]` containers store fields in contiguous cache-line columns with stride-1 vector scans and hot/cold field splitting under ordinary record syntax.
4. **Actor-Turn Reset Arenas & Zero-Copy `own` Teleports (`NB-10`):** `Send(own buf)` transfers an `ErgoHdr` slab allocation between `ErgoActorHeap` owners in O(1) (decrementing sender `live_bytes`, crediting receiver `live_bytes`, zero copy, zero lock); actor `Step` handlers execute inside a per-turn scratch arena reset with one pointer write on exit.
5. **Static `noalloc` Floor Proofs & Compute Providers (`NB-8`, `NB-9`):** Static Perceus/escape facts enforce `noalloc` / `own`-reuse checks on marked hot loops at compile time; pure functions (`needs` empty) plus proved `Associative` laws run interchangeably in `compiler/eval`, local SIMD worker pools, or sharded workers via a `Compute` provider.

### Companion Policy & Specialization Rules

- **Boundary-scoped memory policy providers:** Ordinary functions take no `mem.Alloc` capability and have zero GC knobs; boundaries (handlers, parsers, tests) enter explicit scoped bump arenas, enforce `Limits.Bytes`, inject deterministic alloc faults / zero-alloc checks, or bind opt-in backing pools (`std/arena`, `io_uring` registered buffers, `mmap`).
- **Zero-annotation `--explore-faults`:** Replays test executions across compiler-known `needs` failure edges (`fails` rows, `OverBytes`, I1/I2 stop) to verify cleanup without manual failpoint hooks in production code.
- **Typed static specialization (no Zig-style `comptime`):** Closed-union subsets compose upward from standalone nominal variant types; conditional code uses typed `const` dead-code elimination (disabled branches still typecheck); platform backends bind via `needs` + `under <platform>`; compile-time tables use pure `const` eval and `derive`.

---

## Budgets and Settled Forks (2026-11-27)

The owner's goal, verbatim (2026-11-27): "what I really desire is basically fast a very fast language as fast as possible to the floor a language with guarantees, you know, whether it be memory, whether it be types and safety like that we're doing with Ergo with a kind of like beam/OTP inspired architecture and et cetera, all the things that we've planned and fast compile times, like very fast compile times, sub-second minimum, ideally, you know, sub millisecond and no huge caches, you know, having a like the kind of the shared native work tree binaries that we're doing, not having to have like a hundred or two hundred gigabytes like Rust, like two orders of magnitude below that, you know, even three if we can".

This section turns that goal into budgets that a unit's gate carries, and settles the forks the sections above left open. Every budget is a count (user-mode instructions of the process tree, counted work, or bytes), never wall time ([AGENTS.md](../../../AGENTS.md), Tests). The decision record with its evidence is [docs/decisions.md](../../decisions.md#native-backend-budgets-and-settled-forks-2026-11-27); the carrying units are in [units.md](units.md#budget-and-fork-units-2026-11-27).

**Conventions.**

- **The subject** is the self-hosted compiler: the package closure of `compiler/cmd/ergo`. Measured at `2c72383f6`: 453 `.ergo` files under `compiler/`, 247,872 lines and 7,861,324 bytes without tests, about 8,600 top-level functions.
- **One second is 3,000 M `instructions:u`; one millisecond is 3 M.** This is the recorded conversion of the owner's times into the repository's unit (one core at 3 GHz and one instruction per cycle, the conservative end). A budget is the whole process tree's total, so more cores never hide work. A warm `ergo` process start alone is 2.9 to 3.0 M ([compile-speed receipt](../../receipts/compile-speed.md), "Process start"): the millisecond budget can only be met inside a resident process.
- **A target** is the owner's number. **A first step** is what the carrying unit's gate enforces when it lands. Between them the measured value is a ratchet: a landing may not raise it.

### Build budgets

| Budget | Target (owner) | First enforceable step | Gate |
| --- | --- | --- | --- |
| Cold `ergo build` of the subject, Dev tier, empty store | tree total <= 3,000 M instr: front (parse, check, IR) <= 1,950 M, backend (`compiler/perceus`, `compiler/nativelower`, `compiler/objfmt` encode) <= 800 M, link and write <= 250 M | Counted work at small sizes: each IR instruction is visited at most 3 times by the backend (`lower.visits <= 3 * ir.insts`), every function is encoded once, no stage reads a file twice. The tree total and the three cells are recorded and ratcheted. | `NB-4` (counted work), `NB-7` (the instruction ceilings, on `ergo-stage2`) |
| Rebuild after a one-function body edit, in the resident compiler | <= 3 M instr on the daemon for the request (one millisecond) | Counted work: 1 file read, 1 declaration checked, 1 function lowered, 1 function's bytes patched, 0 other functions touched, 0 processes started. | `NB-11` (counted work), `NB-7` (the 3 M ceiling) |
| Link of the subject | cold <= 250 M instr; after a one-function edit: bytes written <= the function's new code plus its relocations and line-table rows | In-process link (0 processes started), work linear in relocations; the patched executable runs the same as a fresh one. | `NB-1` (in-process link), `NB-11` (patch) |

- **The dev tier links in process.** `compiler/objfmt` lays out and writes the executable itself; `ld.lld` and `ld64` stay for `--release`, for `--lib` where a platform demands it, and as a cross-check. A linker process cannot meet the budget: wild and mold each spend about 600 M instructions linking ripgrep ([wild BENCHMARKING.md](https://github.com/davidlattimore/wild/blob/main/BENCHMARKING.md): 596.8 M and 638.4 M), twice the whole link cell, and neither links incrementally (mold's author rejected it; wild plans it).
- **Two layouts.** A dev build leaves padding after each function and calls through stable addresses so that an edit rewrites one function in place (Zig's incremental design: its self-hosted backends exist "because we can dramatically outperform LLVM at compilation speed", and incremental compilation "will allow small changes to rebuild in milliseconds", [Zig devlog 2025-06-08 and 2025-06-14](https://ziglang.org/devlog/2025/)). `ergo build --fresh` and every `--release` build write the canonical dense layout; the byte-identical fixpoint of `NB-7` is stated on the canonical layout only.
- **Reference point.** Zig builds its own compiler with its own x86-64 backend in 191 G instructions and 10 s (same devlog); the Ergo target is 64 times fewer instructions for a compiler a fraction of the size. Stage 0 today: the first build of a ten-package program is 18,777 M instr and a body edit 6,409 M ([compile-speed receipt](../../receipts/compile-speed.md)).

### Store and artefact budget

Measured today (2026-11-27, `du -sh` of the cache root's folders on the workbox): `go` 60 G, `modules` 30 G, `toolchain` 21 G, `std` 14 G, `irc` 2.5 G, `gomod-examples` 557 M, `laws` 106 M, the rest under 50 M: about 128 GB, which is the size the owner names for Rust.

| Budget | Target (owner) | First enforceable step | Gate |
| --- | --- | --- | --- |
| Every Ergo artefact on one machine, all repositories and work trees | <= 10 GiB by default (owner, 2026-11-27: "Larger: 10 GiB"; settable with `ERGO_CACHE_MAX`); the store refuses to grow past its cap and evicts the least recently used entries at write time | The cap law on the native artefact classes as they appear (objects, function code, checked tables, linked images): bytes in the store <= cap at every quiescent point of a seeded sequence of builds and trims; an entry a running build holds is never evicted. | `NB-12` |
| The subject's scenario: cold build, `ergo test` of its packages, then ten workspaces each with one body edit and a rebuild | cache root <= 200 MiB (three orders below the 200 GB the owner names; derived from that figure, not from the machine cap, so the 10 GiB answer does not loosen it) | The scenario's bytes are recorded per class and ratcheted; a second workspace adds only the bytes of what differs (content-addressed, function-granular). | `NB-12` (scenario), `NB-7` (the ceiling, once the Go classes are deleted) |
| Inside a work tree | 0 bytes of Ergo artefacts other than the outputs the command names; an output is a clone of the store's image where the file system clones | Counted: files written in the work tree per build = the named outputs. | `NB-12` |

The Go classes (`go`, `toolchain`, `modules`, `std`, `irc`: 127.5 of the 128 GB) are Stage-0 and are deleted in `NB-7`; no native unit may add a class that is not content-addressed in the one store.

### The resident compiler

The compiler is a service: `ergo dev`, the daemon that exists ([tooling](../../tooling.md), "ergo dev": one per workspace and release, socket and lock under `dev/` in the cache root, lifecycle model `models/dev`). Today it answers only a warm check from memory and holds no checked program. `NB-11` makes it hold the checked tables, each function's semantic hash and each function's machine code, recompile only the functions whose hash changed, and patch the dev-layout output in place. `ergo build`, `ergo run` and `ergo test` start it by themselves (owner, 2026-11-27: "Yes, start it automatically"); `ERGO_DEV=off` refuses. It is the same daemon, never a second one (the model's first invariant), and the CLI stays its client with the in-process answer as the fallback. Its laws: the daemon's answer equals the cold in-process answer for every seeded edit sequence, and the counted work of the build-budget table.

### Release optimizer: Ergo's own (`compiler/ssaopt`)

Decided: the Release tier is an SSA optimizer written in Ergo. Cranelift and QBE are rejected; LLVM is a measuring control (`clang -O2` on the matched C kernel), never a linked dependency and never on the bootstrap path.

| Criterion | LLVM | Cranelift | QBE | Ergo's own |
| --- | --- | --- | --- | --- |
| Carries `given`/`gives`/`keeps`, `own`, proved laws | Partly, by translation to `llvm.assume`, `noalias`, range metadata; a law-driven fusion or a tree reduction must be done before it | No such input | No such input | Native: the facts are on the IR it reads |
| Build time | Zig measured `hello` at 8.50 G instr through LLVM against 3.21 G through its own backend, and its compiler at 75 s against 20 s | "approximately an order of magnitude faster than" LLVM (its README) | "super quick" | Ours to budget and ratchet |
| Dependency weight | A C++ toolchain in the compiler and in the bootstrap | A Rust toolchain in the bootstrap | C, 10% of the code of an industrial backend, but it writes assembly text: needs an assembler process | None: self-hosted, under Ergo's own laws and mutants |
| Code quality | The reference | "~14% slower than" LLVM on Wasm workloads (its README, citing arXiv 2011.13127); built for JIT compile speed | Aims at "70% of the performance of industrial optimizing compilers"; no SIMD, no inlining | To be measured: `NB-6C` |

The guarantee that rules out a linked external backend is the `NB-7` fixpoint with no foreign toolchain, and the owner's cache and compile-time goal. What stays open is measured, not asked: `NB-6C` builds the optimizer's first passes and counts instructions against `clang -O2` on the repository's matched kernels. Its acceptance is a ratio per kernel class (<= 1.10 of the control); a class that loses names the missing pass as a unit. Only if a class still loses by more than 1.25 after its named passes land does an optional emitter of LLVM IR text for an external `clang` open, outside the bootstrap.

### Inlining (`ssaopt.Inlined`)

Status: **built** (NB-INLINE round 1, 2026-11-30). The pass is `ssaopt.Inlined` (compiler/ssaopt/inline.ergo). It runs on the nativeobj IR of one package after `nativelower.Dispatched` and before coalescing, promotion, the reference plan (PlanRC), bounds-check elimination and the register allocator, on both routes: `nativelower` (amd64, two call sites in irfront.ergo and lower.ergo) and `wasmlower`. It replaced `compiler/nativelower/inline.ergo`, which inlined only straight-line callees of at most 16 ops.

The owner's rule binds it (q311, 2026-11-22): "nothing should be slower … if it's something slower, then it's a bug". A call stays a call wherever inlining was measured to cost more than the call; each such rule is named below with its law and the measurement behind it.

#### The rule

- **Which calls.** A `Call` whose target is a function of the same package.
- **No recursion.** Functions are inlined bottom-up over the strongly connected components of the package's call graph (Tarjan). A function becomes a callee only once its whole component is done, so a function is never copied into a member of its own component.
- **Budget.** A callee may be inlined when its cost, counted after its own calls are inlined, is at most `InlineBudget` = 80. The cost is its number of ops, labels excluded. Loops are allowed.
- **Never inlined.** A closure body (`ClosureEnv` first); a function that opens a scope or starts a task (a call of `ergo_scope_*` or `ergo_task_*`: their ABI keeps the caller's frame); a function whose `Return` arity differs from its results; a function with results that can fall off its end. An empty function with no results (the task's poll) inlines to nothing.
- **Capability rows.** The spec's "a capability row the caller lacks" cannot occur on the IR: the checker has already proved that each caller provides the callee's row, so the IR inliner has no row to compare.
- **Cost rules: where a call is cheaper.**
  - `loopsOverCounted` (law InlineKeepsCountedFrames): a looping callee that the call gives a pointer to a counted slot of the caller. The reference plan then copies that slot twice and drops it at each exit of the caller (sc2's task body). A counted slot the callee gets by value is left to promotion: genb's pick inlined into main costs 80.8M instructions, against 94.1M when it was left a call.
  - `ownsCounted` (law InlineLeavesCountedOwners): a callee that keeps a counted reference in an address-taken slot of its own.
  - **WASM only.** `Inlined(p, promotes)` names whether the route promotes address-taken slots to registers: the native route does (Landing 241), the WASM route does not, since an address-taken slot there lives in linear memory. On WASM two more rules apply.
    - `pinsArgument` (law InlineKeepsRegisterParameters): a looping callee that reads a parameter whose argument the caller holds in an address-taken slot. Inlined, the loop would read it from memory on every turn: shapesloop under Node cost 6.143G instructions, against 5.477G with the call kept. On the native route promotion keeps the slot in registers, and there the rule only cost: genb 94.1M kept, 80.8M inlined.
    - `mergesResults` (law InlineLeavesMergedResults): a callee that returns from two or more `Return`s. Its paths would join in the caller's result slots: shapesloop's pick under Node cost 5.477G inlined, 5.453G kept; strloop's pick (a string from either arm) cost 5.81G inlined, 5.17G kept. On the native route the register allocator takes the join as it takes a call's results: native strl costs 273M with the merge inlined, 287M with it kept. This replaces an earlier `mergesCounted`, which kept counted merges on both routes.
  - **Unreached callees emit no code** (law UnreachedIsNamedByNoEntry). After inlining, a package-private function (a plain identifier starting lower-case, not `main` nor an init) that no `Call`, `MakeClosure` or `FuncAddr` of a reached function names is left out of the object by `nativelower` (`ssaopt.Unreached`). Its definition row stays, so `debug.InlineFrames` still names the frames of its inlined copies (the `inlined` and `called` defect-frame fixtures, whose callees are unreached). Without it every inlined callee is lowered twice, as itself and in its callers, and the corpus compile goes over its budget.
  - The **written-form fallback** (law InlineFallsBackToTheWrittenBody). When a callee's inlined form is refused (over budget, or by a cost rule), its body as written is inlined instead, if that fits. Its own calls then stay calls: work's loop stays a call while the closure around it is inlined.
- **The splice.**
  - A parameter is the argument slot itself, unless the body writes it or takes its address, the types differ, or a pointer to the argument leaves the caller's own loads and stores (`addressLeaves`). In those cases it is a `Convert` copy.
  - A returned slot lands in the call's result slot directly (`resultsInto`, law InlineResultsLandInPlace), unless an argument the body reads or a pointer of the caller reaches that slot.
  - Every other slot is a new slot of the caller. Slots the body may read before writing are zeroed at entry (law InlineZeroesWhatTheBodyReadsFirst), because a frame starts at zero.
  - Labels are renumbered. Each `Return` copies into the call's results and jumps past the body. Results that land in each other's slots go through temporaries (law InlineCopiesCrossedResults).

The laws InlineAgreesWithCalls and InlinedCallsLeaveNoCall run seeded IR packages (branches, loops, returns, recursion) through the reference interpreter. The interpreter is `interp` in inline.ergo; it counts work, keeps a trace digest, counts calls and records frames. InlineAgreesWithCalls requires the same results, defects and frames with inlining on and off. InlinedCallsLeaveNoCall requires that no call remains to a callee within budget. InlineBudgetIsTheBound holds the budget edge.

#### The inline record: why the file-tag form

An inlined op keeps its own line and column. Its file is a name in the package's file table, `FILE#ergo-inline-SITE>SITE…`, holding the call sites from the outermost one inward (`debug.InlineTag`; each site is `FILE@LINE.COL`).

- **Why this form.** The line table is the one table that every reader already resolves a pc through: the defect walk (`debug.DefectFrames` through `debug.FramesAt`) and the profiler (`compiler/obs` `frameLocs`).
- **Fewer formats to keep in step.** The Go route and this pass write the same form, so one decoder (`debug.InlineFrames`) expands it into the frames the calls would have had. A separate inline tree (Go's pclntab funcdata, DWARF `DW_TAG_inlined_subroutine`) would be a second table with its own encoder and decoder, and the line table already names the leaf.
- **Laws.** Defect frames with inlining on equal those with inlining off: InlineAgreesWithCalls over seeds, the fixtures in internal/selfhostcheck/native_frames_test.go, and InlineFramesReadTheSites in objfmt/debug. A sample in an inlined body is attributed to the callee: InlinedSamplesCountForTheCallee in compiler/obs.

#### Recompilation rule

Editing function f recompiles f's package. f's body is copied into each caller it is inlined into, so the edit recompiles those callers as well, and all of them are in f's own package: the pass inlines only within a package. With k inlining sites, the extra work is at most k × InlineBudget ops of lowering and allocation on top of the package's own. A package that calls f through another package's export recompiles only if the export's signature changed, because inlining never crosses packages.

#### Numbers

Instructions (perf `instructions:u`) on the exe workbox, 2026-12-01. "main" is main 0dd55a4e6 (the old 16-op straight-line inliner, with promotion and NB-6C's coalescing); "head" is this pass at budget 80 with unreached callees left out; "off" is the head with `InlineBudget = -1`. sc2 is the median of six runs; the others are single runs, since their counts repeat to within 0.01%.

| program (native) | off | main | head | Go route |
| --- | --- | --- | --- | --- |
| genb | 107.1M | 86.1M | 78.8M | 59.2M |
| cap | 43.0M | 17.0M | 17.0M | 47.9M |
| five | 213.2K | 198.2K | 188.9K | ~1.0M |
| fb2 | 120.9M | 120.9M | 103.7M | 76.3M |
| floop | 57.0M | 57.0M | 44.0M | 19.8M |
| strl (strloop on amd64) | 313.0M | 287.0M | 273.0M | 252.4M |
| shp (shapesloop on amd64) | 601.3M | 366.7M | 329.3M | 164.9M |
| sc2 | 35.9M | 35.1M | 35.1M | 78.5M |

five's leaves (add, sumTo, max2, mix, divmod: 4, 9, 6, 14 and 32 instructions on main) are inlined into main and emit no code of their own at the head.

The budget curve (measured before unreached callees were left out, which changes no run count): genb 80.8M, cap 17.0M, five 187.9K, floop 45.0M, strl 287.0M and sc2 35.1–35.2M at each of 40, 80 and 160. The curve is flat on these programs: every callee they inline costs under 40 ops, and none they leave is refused by the budget.

Compile cost: the corpus (`nativeagree corpus`, three runs each, at the default GOMAXPROCS, as it is built) is 2,930M at the head against main's 2,916M and 2,837M with inlining off (budget 3,000M). With GOMAXPROCS=1 it is 2,907M, 2,866M and 2,799M. perf counts every thread of the process, and at the default GOMAXPROCS the Go runtime's parallel GC workers and idle processors looking for work add instructions (in the profile: runtime.stealWork, lock2, unlock2; inferred). Before unreached callees were left out, the head was 2,976M at GOMAXPROCS=1 and 3,017–3,043M at the default: each inlined callee was lowered twice, as itself and in its callers. Inlined itself costs about 20M of that (measured by running it and lowering the package as it was).

Binary size, main → head (bytes): genb 20,568 → 20,360; cap 20,288 → 20,208; five 20,008 → 19,168; fb2 18,824 → 18,632; shp 21,968 → 21,560; native-hello 21,640 → 21,512.

WASM (benchone.sh, mean of five runs, Node then Bun; the bar is NB-6B's round 6):

| module | bar | main | head |
| --- | --- | --- | --- |
| shapes, Node | 5.453G | 5.454G | 5.453–5.455G |
| shapes, Bun | 1.430G | 1.438G | 1.423–1.433G |
| strings, Node | 5.238G | 5.238G | 5.238G |
| strings, Bun | 2.864G | 2.840–2.853G | 2.841–2.892G |

The head's strings module is byte-identical across rounds, and Bun's runs of it ranged 2.841G to 2.892G; the head's shapes module differs from main's only in debug bytes. With inlining off, strings costs 5.166G on Node: main and the head both inline join and size there.

#### Differs from Go on purpose

| Rule | Go (cmd/compile/internal/inline) | Here | Why | Law | Cost |
| --- | --- | --- | --- | --- | --- |
| Budget unit | 80 nodes of the AST, a call costs 57 + its arguments | 80 IR ops, labels excluded, a call costs 1 | The IR is the form every later pass sees, so an op is the unit its cost is paid in. A call costs one op because the inlined callee's calls are already counted inside it: the cost is taken after bottom-up inlining. | InlineBudgetIsTheBound | the 40/80/160 curve below |
| Big-function cutoff | the budget drops to 20 in a caller over 5000 nodes | none | No caller in the corpus comes near it; compile cost is held by the corpus budget instead | none | measured below |
| Cost rules | none: Go has no reference counts to plan, and promotes on every target | loopsOverCounted, ownsCounted; on WASM also pinsArgument, mergesResults | The reference plan copies and drops more in these inlined shapes than across a call, and WASM keeps address-taken slots in linear memory, so the call is cheaper there | their laws, above | each removed when the pass behind it handles the slot |
| Written-form fallback | none (Go inlines the already-inlined body or nothing) | an inlined form that does not fit falls back to the body as written | keeps the call around a loop going when the loop itself must stay a call | InlineFallsBackToTheWrittenBody | one extra callee form, built once for each changed function |
| Inline record | pclntab inline tree, DWARF `inlined_subroutine` | a file tag in the line table | one table, one decoder, the same form on both routes | InlineFramesReadTheSites, InlineAgreesWithCalls | one file-table entry per inlined site chain |

### Fiber stacks and actor density

Decided, against a stated capacity: **1,000,000 live actors on one node, 100,000 of them parked in the middle of a turn.**

- **An idle actor has no stack.** An actor between turns is its state, its mailbox and its heap. A turn borrows a stack from its worker's pool and gives it back when the turn returns. Only a task or a turn that parks mid-function keeps its stack.
- **Stacks are pooled, contiguous and fixed in reserve.** A stack is carved from a large mapped region, 256 KiB of address space by default, PROVISIONAL until `NB-5D` measures real programs (owner, 2026-11-27: "fixed but should mwasure with real programs"; a spawn may state another reserve), committed by the kernel only as pages are touched, and handed back to the pool with its pages released. Overflow is caught by a limit compare in the prologue of a non-leaf function, next to the reduction decrement, so no stack needs its own guard mapping: a guard page per stack is two mappings per stack, and 100,000 parked fibers would pass Linux's default `vm.max_map_count` of 65,530. Past its reserve a task ends with the `StackOverflow` defect, which ends that actor only.
- **Main's stack is one mapped region too:** 1 GiB of address space (Go's limit, rounded up), or a quarter of RLIMIT_AS when that is smaller, with the limit compare's limit 64 KiB above its low end; below 8 MiB Main stays on the kernel's stack (NB2-MAIN-STACK).
- **Not segmented, not copied.** Segmented stacks pay at every hot boundary crossing. Growing by copying needs a map of every pointer into the stack, and this backend has no stack maps and passes pointers to stack slots into C.
- **`extern c` runs on the worker's own thread stack**, which is large and guard-paged by the OS, so the fiber reserve never has to fit a C library's frames.
- **Actor heaps start small.** The first chunk of an `ErgoActorHeap` is 256 B from a shared size-classed pool and grows geometrically to the 64 KiB to 2 MiB slabs named above; teardown stays O(1) in the number of chunks, which is logarithmic in the heap's size. (A 64 KiB first slab would cost 64 GB at the stated count.)

| Budget | Number | Reference | Gate |
| --- | --- | --- | --- |
| Runtime-owned bytes per idle actor (struct, mailbox header, first heap chunk; not the user's state past it) | <= 512 B, at 1,000,000 actors | BEAM: 2,616 B (327 words) for a new process ([Erlang efficiency guide, Processes](https://www.erlang.org/doc/system/eff_guide_processes.html)) | `NB-5D` |
| Stack bytes held by an idle actor | 0 | | `NB-5D` |
| Committed bytes per fiber parked at depth 1 | <= one page (4 KiB; 16 KiB on Apple arm64) + 256 B | | `NB-5D` |
| Mappings | <= 64 for 100,000 parked fibers | `vm.max_map_count` 65,530 | `NB-5D` |

### Preemption and blocking foreign calls

- **Ergo code is preempted by count.** The reduction decrement at prologues and back-edges is compiler-inserted, so a loop in Ergo cannot hold a worker past its quantum. No signal is used: `--lib` promises a library with no signal handlers, which rules out Go's signal-based asynchronous preemption.
- **A foreign call cannot be interrupted; its worker is handed off instead.** Every `extern c` call is bracketed by two stores that mark the worker "in foreign code since reduction tick T". A monitor thread that finds a worker past its quantum in foreign code moves that worker's run queue and reactor ring to a spare thread, which continues the queued fibers. When the C function returns, its thread finds it no longer owns a worker, queues its fiber as ready and joins the spare pool. This is Go's syscall and cgo hand-off (an M "can be blocked or in a syscall w/o an associated P", [runtime/proc.go](https://github.com/golang/go/blob/master/src/runtime/proc.go)), chosen over BEAM's dirty schedulers because BEAM's guarantee rests on the author's flag: an unflagged long NIF "degrades responsiveness of the VM" and a misclassified one lets "dirty I/O schedulers ... starve ordinary schedulers" ([erl_nif](https://www.erlang.org/doc/apps/erts/erl_nif.html)). Here the guarantee holds for every foreign call, declared or not.
- **A declaration only saves the wait.** A `CONTRACT` entry may mark a function `blocking`; such a call goes straight to the blocking pool (Tokio's `spawn_blocking`, BEAM's dirty I/O), so its peers do not wait one quantum for the monitor. A contract may also name an `interrupt` function (as `sqlite3_interrupt`) that the runtime calls when the fiber is stopped (I1).
- **Hand-off keeps non-atomic RC sound.** The fibers that move are all parked; their actors move whole, heap and all, with the queue (the agreed core-affine design: whole-actor migration when parked).
- **A foreign call that never returns** holds one thread and its one fiber, nothing else. Killing it is the job of `process.Child` (an OS process with `KillAlwaysLands`), not of the scheduler.

Law (`NB-5C`): with one worker configured, fiber A calls a C function that blocks reading a pipe; fibers B1..Bk are queued behind it and the last writes the pipe. The test passes when A returns, which can only happen if the queue ran while A was blocked; without hand-off it never finishes (a deadline names the hang, nothing is timed). Counted: hand-offs = 1, threads created <= 1; and over 1,000,000 short foreign calls hand-offs = 0 and the bracket costs <= 4 instructions a call. The hand-off's interleavings (the C function returns exactly as the monitor moves the queue) are an explored model, `models/handoff`.

### Perceus RC cost

Assumed until now, measured from `NB-4E` on. The workloads are named: **W1**, `compiler/syntax` and `compiler/format` run natively over every `.ergo` file under `compiler/` (available at the `NB-4` gate); **W2**, `ergo-stage2` building the subject (`NB-7`).

| Count | Acceptable | Why this number | Gate |
| --- | --- | --- | --- |
| Atomic RC operations executed on a single-actor workload | 0 | By construction (`NB-4C`). Koka measured 5% to 59% slowdown from atomic counts alone ([Perceus, PLDI 2021](https://www.microsoft.com/en-us/research/wp-content/uploads/2021/06/perceus-pldi21.pdf), section 4). | `NB-4E` |
| Instructions spent in `dup` and `drop` that write memory, as a share of the run's `instructions:u` | <= 2% | The matched control (C or Rust with ownership) spends 0; 2% is the declared loss ceiling and anything above it is a bug with a named `compiler/perceus` follow-up (the floor rule). | `NB-4E` |
| Reuse sites that take the in-place path at run time | >= 95% of the statically paired sites; 100% of `own` sites (no count test is emitted) | Koka without reuse analysis is more than 2 times slower on `rbtree` (same paper). | `NB-4E` |
| RC operations removed: Perceus `dup` + `drop` emitted against the scoped baseline (a `dup` at every copy, a `drop` at every scope exit), over the subject's IR | Reported and ratcheted from the first receipt | No prior number transfers to Ergo's DoD-heavy code; the first receipt sets it. | `NB-4E` |

The receipt is `docs/receipts/rc-cost.md` (written by `NB-4E`); the static counts come from `compiler/perceus`'s `TransformStats`, the dynamic ones from counters in a stats build of `compiler/nativert`.

### The Go route as the compliance oracle

Owner, 2026-11-27: "use the Go backend as a sort of compliance test so that we can write our own backend code against the Go compiler since we know the Go compiler works pretty much everywhere".

Decided: until `NB-7`, the Stage-0 Go route is the differential oracle of the native route. The same checked program is built both ways and run on the same cases, and the observable results must be equal.

- **Compared:** standard output and standard error bytes; the exit code; each typed failure (its variant and payload) and each defect (its kind and `.ergo` position); every law's verdict and counterexample; and, under `ergo test --explore --schedule TOKEN`, the sequence of observable events for the same token. The last one binds `NB-5`: choice points are numbered by [the runtime spec](../../spec/runtime.md), not by a runtime, so one token means one schedule on both.
- **Never compared:** memory, allocation counts, addresses, timing, reduction counts, the bytes of the two executables, or any order the spec leaves open.
- **Three oracles while Go lives.** Where `compiler/eval` can run the program (pure code, laws), eval, the Go route and the native route must all agree, and two against one names the faulty one. Where eval cannot (I/O, tasks, actors, `extern c`, the std suites, the examples), the Go route is the oracle alone.
- **Not observed: the leak count at a defect exit**, on both routes. A defect ends the process where it stands: the native route's defect routine exits before any drop, as Go's unrecovered panic does, so every frame's values are still live on both routes and no count of live blocks then is a leak. The native leak check (`NAME.leak`) is judged at a defect only by its defect: the same first line the program's own run ends with (`TestNativeAgreesWithGoRoute`, `nativeLeak`).
- **A known Stage-0 fault** is a listed divergence with its reason, in a sites file written by the tool (as `check_agree.sites`); nothing is skipped silently and the list may only shrink.
- **What replaces it.** `NB-7` deletes Go only at a head where this differential is green over the whole corpus. From then the oracles are `compiler/eval` for pure code; the cross-tier agreement suites (eval, Dev tier, Release tier, `wasm32`: independent lowerings of one IR); agreement of the same suites across `linux/amd64`, `linux/arm64` and `darwin/arm64` (the portability the Go compiler gave); and, for effectful and concurrent behaviour, the std law suites, the explored models and schedule replay.

### The IR contract: the IR file and its head

Owner direction through the orchestrator, 2026-11-29 (NB-4, route B): the native route reads the IR file the Go IR builder writes (`ergoir.json`, one per package) as well as the IR `compiler/lower` builds, so a program the self-hosted lowering does not reach yet ("with context", capability calls through a provider) still has a native build. The file stays self-describing: its functions' bodies, and an additive `head` object that says what those bodies name. The Go compiler's IR decoder ignores the head, and the Go text and the plans stay byte for byte what they were (the Go files' digest line keys the IR without its head).

- **Writer:** `internal/stage0/lower/ir_head.go`, from the package's emitted Go files and the builder's own records.
- **Reader:** `compiler/ir` (`read.ergo`: `Read`; `head.ergo`: `ReadHead`, `ReadProgram`, `WriteHead`). The laws `ReadUndoesWrite` and `HeadRoundTrips` are its encode/decode laws. The native route opens each IR file once (`ir.Open`, then `ir.ProgramOf`), in either form: this JSON form or [the binary form](#the-ir-files-binary-form) (columns and one string table, `ir.WriteBinary`, `irpack pack`), picked by the file's magic in `ir.Open` alone.
- **Coverage:** the builder-agreement test (`TestCompilerIRAgreesWithBuilder`) holds the head of every IR file over the corpus to agree with the functions it reaches: a signature for each function and each body it adds; every local a body names is within its signature's receiver, parameters and locals; a call of a signed function passes one argument per parameter; every type a signature names is built in, declared, a type parameter or import-qualified; and the entry takes a pointer to its environment, returns an error exactly when it fails, and its environment holds the task in the field the head names.
- **What the head holds:**
  - `imports`: the Go files' imports.
  - `types`: each declared type, as a struct (`fields`), an interface (`methods`), an alias or a defined type (`of`), with a generic type's `params`. A record whose text the program writes has `text`: its fields in the text's order, the record's declaration order, each its Ergo `label` and the struct `field` that holds it (the Go struct lays its fields out in another order).
  - `funcs`: each function's signature, a method named `T.M` with its `recv`, a generic function with its `tparams`. A body's formal slots are its receiver's and its parameters', in that order; the IR wire has no formals.
  - `vars`: the typed package variables.
  - `bodies`: the IR of functions the Go text writes and the IR has no body for. Today these are an operation adapter's forwarding methods, written when the forward is a return or a plain call of a non-generic function. A table function that takes the environment is given the one the Go text computes: the adapter's, or a copy of it with the caller's task when it is nil or runs another task (`headEnvPrelude`). Any other adapter has no body, and the native route refuses it.
  - `task`: the running task's role: its type, the environment's field that holds it, and the method that polls it (an interruption point).
  - `scope`: when the program holds a row (InForce, rows.md), the role of the environment's field that holds the scope of the innermost owning `with` in force (`with`, a pointer to runtime/v1's frame scope): its type and the field.
  - `entry`: in the package that holds Go's `main` (the package whose functions hold the builder's own entry function, never a comparison of the names `main` or `init`): the function `main` calls, the environment type it passes, whether it returns the program's failure, and the capabilities the host provides. A failing entry has `exit`, main's exit cause (runtime.md, Exit causes): the Go type runtime/v1's exit report treats as the exit (`v1.Exit`, read by reflect) and its fields that hold the status and the message; the head declares that type and its fields' defined types.
- **No recognition by names:** a reader learns what a thing is only from the head (the task's poll, an alias the `assert` names). It never compares Go-mangled names.
- **How source reaches a native binary on this route:** `ergo build -work -o BIN DIR` runs the Go front, inside the `ergo` process, and prints `WORK=` (the module directory that holds `ergoir.json`). A program that imports std is built with `ERGO_LOWER=single` (the package split's one-package reference, docs/tooling.md): one `ergoir.json` holds every function it reaches, std's included. Then `nativeagree ir -o OUT NAME=PATH` lowers the file with `compiler/nativelower.BuildIR`, and `nativeagree link` links it with `compiler/nativert`. No new flag is involved. `nativeagree forms PATH` lists each function of an IR file, its source file and why the native route does not lower it (`RefusalsOfIR`).
- **What the native route does with it:**
  - It allocates the zeroed environment the entry names on `main`'s stack and passes its address. Only the functions a run of the entry can reach are lowered (`Reached`, `compiler/nativelower/reach.ergo`: by name, and an interface call by every method of its name).
  - An extern (a body's `pcall` of a Go package's function) is lowered through one table, `compiler/nativert`'s `Externs`: the extern's IR identity (its Go package path and name) gives the runtime symbol and its ABI (parameters and results). Today it holds runtime/v1's `IOPrint` (`ergo_io_print`). An extern the table does not hold is refused by name (`extern PATH.NAME`) before any link. A capability the host provides to the entry (the head's `host`) has an environment field that stays zero unless a call goes through its interface, which is refused.
  - Standard output is held as runtime/v1 holds it (stdlib.md io 11): direct on a terminal, else in one buffer of 4096 bytes that reaches the host when full, before any other write, and when `main` returns. The leak check's executable also counts its writes against that buffer and exits 4 when they are more (`WriteStatus`).
  - A failing entry's failure of the head's exit-cause type ends the program with its `Code` as the status, after its `Message` and a newline on standard error when the message is not empty. Its code is refined to 1..125 and 129..192 (`os.Code`), so runtime/v1's out-of-range report is not reached from a checked program. Any other failure of a record prints `error: Name{label:value ...}` in the text's order and ends with status 1, byte for byte as the Go route does. No package path or type name is compared.
  - The task is a record of no words, and its poll is a function that does no work. One task runs, and nothing interrupts it until NB-5's scheduler.
  - **The environment record** (NB-4 r7): the program's `Env` struct, laid out as any record: the task word (nil), the scope word when the head states the scope role (a pointer to a record the native route does not look into, nil until an owning `with` sets it: ergo.Scope's form), then one field per capability. A capability field is its Go type's layout: an operation type's interface is two words (the provider's type word, then its box), a record provider its fields. An interface is two words whatever its methods are: a method whose types do not lower is left out of the interface (`native.Lowerable`), and only a call of it is refused, at the call, naming the type that does not lower. The host's capabilities (io's Stdin and Stdout, os's Process, fs's Files) are such interfaces, so an environment that holds them lowers; a call of a host method lowers when its extern is in the table.
  - **A capability call** is `CallIface` on the field's interface: the compare chain over the methods of that name, then a direct call of the provider's adapter, which forwards (a return of a call that gives all its results forwards them as they are). Where the provider is known, the adapter's call is direct and inlines, and so does the task's poll: `Counter.Next` in a loop is 41.0 instructions per call against the Go route's 47.9, with Stdin, Stdout, Process and Files in the same environment (measured, `perf stat -e instructions:u`, 10^6 calls: 41,001,597 against 47,870,095).
  - **Only what the entry reaches must lower:** a record or an interface method of the program that does not lower is left out of the unit, and a reached function that names it is refused by it.
  - An interface method call is a compare chain of type words over the package's methods of that name (`compiler/nativelower/dispatch.ergo`).
  - A reference-counted value read through a pointer is duplicated. A store through a pointer drops the value it replaces and moves the new one in. A slot whose address goes further than the ops that read and write through it is memory the frame owns. It starts zeroed and is dropped when the function returns.
  - The frame's addresses stay in the frame. A function literal does not capture its context's capabilities, because its row is checked at its call. A task started inside `with` is not lowered. The environment's address therefore never needs to outlive its `with`. `Escaped` (`compiler/nativelower/escape.ergo`) proves this for each program, by a summary per function iterated to a fixpoint. A frame address that reaches a result, a global, a slice, a closure, an interface or closure call, a call outside the package, or a store through a pointer that is not the frame's is refused (`escape stack address`) with the construct's name. It is never lowered as a pointer that can dangle.
  - The IR file carries a constant as its decimal text (`"v":"5000000000"`), never as a JSON number. Every JSON number in it is an id, an offset, a count, the version or a signed 32-bit field, so the reader holds each as 32 bits and refuses one outside them.

### The IR file's binary form

The native route reads an IR file in one of two forms: the JSON form (`ergoir.json`, which the Go IR builder writes; it goes away with Go at `NB-7`) and the binary form described here. In the binary form, the rows' columns are packed little-endian words and the texts sit in one string table. Reading it copies each column once and checks it. No text is scanned, and nothing is interned.

- **Writer:** `compiler/ir`'s `WriteBinary(file, head)`. It takes the program as `ReadProgram` gives it: the file's functions, then the head's bodies, each with its formals. A producer that builds rows with `ir.Builder` (the Ergo-written lowering front, once it replaces the Go builder) calls it directly, with no JSON in between. `irpack pack IN OUT` (`compiler/cmd/irpack`) is its first caller: it writes the binary form of an IR file of either form.
- **Reader:**
  - `ReadBinary(text, extra, extraSigs)` is `ReadProgram` for this form.
  - `ReadBinaryHead(text)` is `ReadHead` for it.
  - `ir.Open(text)` picks the form, and it is the one place that does: a text that starts with the magic is the binary form, anything else the JSON form. `ir.ProgramOf` then reads the program from the opened file.
  - `compiler/nativelower`'s `unitOf` opens each IR file once and reads its head and program from that one opening. Every `nativeagree` path (`ir`, `ops`, `forms`) therefore reads either form.
- **Input:** the reader takes the file's text as a string. That is what `IRSource.Text` already is. Its strings are substrings of that text, so no string is copied.

#### Layout (version 1)

All words are little-endian.

**Header** (32 bytes):

| Bytes | Field |
| --- | --- |
| 0-7 | magic `ERGOIRCF` |
| 8-11 | byte-order mark `0x01020304` (on disk `04 03 02 01`) |
| 12-15 | version, 3 (`BinaryVersion`) |
| 16-19 | the file's size in bytes |
| 20-23 | the column count, 37 |
| 24-27 | CRC-32 (IEEE) of the columns (bytes from the end of the directory to the end of the file) |
| 28-31 | CRC-32 of bytes 0-27 and the directory |

**Directory:** 3 words per column: its byte offset, its count and its width (1, 2 or 4 bytes). The columns follow the directory in order and are contiguous. Each column starts where the one before it ends, and the last one ends at the file's size.

**Columns:** two blocks of 17 columns each. Block 0 is the program's `File`; block 1 is the head's `Bodies`. After the blocks come three more columns: `ends`, `blob` and `head`. A word column is written at the width of its largest word.

| # in block | Column | Words |
| --- | --- | --- |
| 0 | meta | V's low and high words, FilesNil, FuncsNil, the count of Strs, identity |
| 1, 2 | files, shared | string-table ids |
| 3 | strs | string-table ids of Strs (empty when identity: Strs are the table's first entries) |
| 4 | fname | each function's name (a Strs index) |
| 5 | fpos | each function's Pos and End, 6 words |
| 6 | fcount | each function's formals, locals, rows, extra words, Roots: 5 words |
| 7, 8 | segbase, segbits | for each function, for each of the 8 segmented columns: its base and its width in bits |
| 9-16 | kind, a, b, file, line, col, extra, locals | segmented: bytes |

**Segmented columns:** each function's words in a segmented column form one segment. A segment has its own base (its least word) and width in bits (0 to 32: the bits of its largest word minus the base). Each word is stored as the word minus the base, packed least significant bit first into `(count * bits + 7) / 8` bytes. With this layout:

- one function with large words widens only its own segment, never the file;
- a column that holds one value across a function costs no bytes (its rows' `file`);
- a function's 3 MB of extra pool (offsets above 2^16) take 18 bits a word, not 32.

`locals` holds 5 words per formal and local, in function order: name, type, file, line, col.

**String table:** `ends` holds n+1 end offsets (the first is 0) into `blob`, which is the texts' bytes. Block 0's Strs are the table's first entries, in their order. Every other text (Files, Shared, block 1's Strs, the head's texts) is interned after them.

**Head** (`head`, words): the counts and string ids of the head's fields, in `headWords`' order:

1. imports;
2. types: each one's name, kind, params, fields, methods, of and text;
3. funcs, as signatures: name, recv, tparams, params, results;
4. vars;
5. task, scope and entry: each is 0, or 1 followed by its words;
6. reads: each one's func and var.

#### How a reader refuses a file

A refused file is never read. The reader never crashes on it either. The checks run in this order:

1. The text is shorter than the magic and is a prefix of it: `Truncated`. It is not a prefix of the magic, or its first 8 bytes are not the magic: `NotBinary`.
2. The text is shorter than 32 bytes: `Truncated`.
3. The mark is `01 02 03 04`: `WrongEndian`. Any other wrong mark: `Corrupt`.
4. The version is not 1: `WrongVersion`. Nothing else of the layout is read first, so a later version is always named as one.
5. The size field is larger than the text: `Truncated`. Smaller (trailing bytes): `Corrupt`.
6. The column count is not 37, or the header checksum fails: `Corrupt`. The directory reaches past the text: `Truncated`.
7. A column does not start where the one before it ends, or its width is not 1, 2 or 4: `Corrupt`. A column ends past the size: `Truncated`.
8. The payload checksum fails: `Corrupt`.
9. Every word is checked against what it refers to, as it is copied (`bodyFault`, which `WriteBinary` also runs before it writes). A failure is `Corrupt`. The checks are:
   - a kind is in the table;
   - a text id is below Strs' count;
   - a row id is at most the function's rows;
   - a position or list lies inside the extra pool, and a list's elements are rows or texts;
   - a wide kind's slots lie inside the extra pool;
   - each segment and each function's counts lie inside their columns;
   - no column has bytes or rows that no function holds.

   So a file that passes the checksums but was written wrong is still refused before a consumer indexes past a column.

`ir.Open` turns each of these failures into `Malformed`, which names it, so that the native route's existing refusal (`nativeplan.Refuse("ir", …)`) reports it.

`ReadBinary` refuses an added signature (`extraSigs`) that names a function the file holds with other formals (`Malformed`). The binary form fixed those formals when it was written. No reader adds such a signature: the native route adds only the task's poll, which no IR function is named after.

#### Laws (`compiler/ir/binary.ergo`, `head.ergo`)

- `ReadUndoesWriteBinary` covers seeded programs, built by the Builder or read from the JSON form. These hold every kind, every slot kind, nil and empty lists, negative and wide words, formals, and a head with bodies. Reading the binary form back gives the program word for word, and writing it again gives the same bytes.
- `BinaryAgreesWithJSON`: the JSON form read back and the binary form read back are equal, with and without an added function and signature (a role's poll). `Open` and `ProgramOf` give the same result for either form. `irpack agree JSON BIN` checks the same equality over real IR files.
- `BinaryRefusesDamage` checks three kinds of damage, and each is refused with a typed failure:
  - every header and directory word changed: a big-endian mark gives `WrongEndian`, a changed version gives `WrongVersion`;
  - a cut at every boundary of the header, the directory and each column gives `Truncated`;
  - a seeded byte flip anywhere in the file is refused.
- `OpenScansOnce`: an opened JSON file is scanned once, and its head is `ReadHead`'s.

#### Measured (2026-11-30, `perf stat -e instructions:u`, `/usr/bin/time` maxrss)

The receipt is in IR-FILE-COLUMNS' request. Summary:

- **Size:** 10.0 to 13.6 bytes per row on disk, against 48 to 80 bytes for the JSON form.
- **Read cost:** 25 to 33 times fewer instructions to read. For example, 702 instructions per row against 19,970.
- **Peak memory:** the read's peak is the process's own, 10.9 MB, against 30 MB to 1.0 GB for the JSON read.

#### Differs from Go on purpose

None. This is a file format. The Go route neither reads nor writes it.

---

## Stage-0 -> Stage-1 -> Stage-2 Bootstrap & Go Deletion Criteria

| Stage | Compiler Host | Backend Used | Purpose & Exit Criteria |
| --- | --- | --- | --- |
| **Stage-0 (Current Frozen Bridge)** | Go-compiled `bin/ergo` | Go toolchain + `toolchain/ir` + `runtime/v1` + `runtime/rt` | Keeps CI/tests running while `NB-1`..`NB-6` are built; Go text path and runtime shims are frozen |
| **Stage-1 (First Native Compiler)** | Stage-0 `bin/ergo` compiles `compiler/cmd/ergo` via `NB-1..NB-6` | Native ELF64/Mach-O64 (`compiler/nativelower` + `compiler/objfmt`) + `compiler/nativert` | Produces standalone native binary `ergo-stage1` linking zero Go runtime (`ldd`/`otool` shows libc/libSystem only) |
| **Stage-2 (Self-Hosted Fixpoint)** | `ergo-stage1` compiles `compiler/cmd/ergo` natively | Native ELF64/Mach-O64 (`compiler/nativelower` + `compiler/objfmt`) + `compiler/nativert` | Produces `ergo-stage2`; **`ergo-stage2` builds `ergo-stage3` byte-identically** (`sha256(stage2) == sha256(stage3)`, and `sha256(stage1) == sha256(stage2)` when Stage-0 drives identical linked native emission) with **zero Go toolchain on `PATH`** |

### Go Deletion Criteria (`NB-7`)

The Stage-0 Go backend and Go-interop surface are deleted **in full** once all of the following hold simultaneously:

1. **Identical native bootstrap:** `ergo-stage1 -> ergo-stage2 -> ergo-stage3` completes natively on both Linux (`amd64`/`arm64`) and macOS (`arm64`) with deterministic byte-identical binaries and zero Go toolchain invocation.
2. **Full suite parity under `ERGO_FALLBACK=off`:** Every std package law suite (`std/*`), every example program (`examples/*`), the conformance suite, `modules/*`, and `--mutants` passes on the native runtime (`compiler/nativert/`).
3. **Deleted Stage-0 trees (`NB-7`):** Remove `toolchain/ir/`, `internal/gobind/`, `std/gostd/`, `internal/stage0/lower/`, `runtime/v1/`, `runtime/rt/`, `internal/linked/`, `compiler/nativeobj/goobj.ergo`, and Go-specific CLI/language forms (`import go`, `extern go`, `go.Ref`, `go.New`, `go.Zero`, `go.Any`, `go.Error`, `go.Foreign`).
4. **Core spec budget (`<250 KB`):** Remove retired Go-interop sections from `docs/spec/` (primarily `docs/spec/interop.md` Go rules and Go-runtime internals across `docs/spec/*.md`) and land surface-diet units so total byte size of `docs/spec/*.md` excluding `docs/spec/stdlib.md` is **`< 250 KB`** (`< 256,000` bytes).
