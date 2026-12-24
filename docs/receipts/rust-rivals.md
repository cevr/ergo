# Rust rivals: Ergo's std against Go's and Rust's, in counted instructions and allocations

Written by `sh benchmarks/rivals/rust/count.sh` (`rival-runner`, [README](../../benchmarks/rivals/rust/README.md)). Do not edit by hand: run it again.

Measured head: `2201eff3f7650686c3e85b99a6a73bd15e73ce90` (clean). Rounds: 5, the three sides interleaved in each.

## Method

- The cases are the ones of [std-count](std-count.md) whose package has a Rust rival under `benchmarks/rivals/rust/`. The **Ergo** and **Go** forms are the programs `go run ./scripts/stdcount -check` writes and builds from `scripts/stdcount/cases.go`; the **Rust** form is the same loop over the same 64 seeded inputs, written as a Rust programmer writes it (std first; a crate only where Go uses its standard library for the job).
- Before any count, every form of a case prints the same checksum at n = 1000: Go is the oracle of the result.
- **Instructions**: user-space instructions retired by the process and its threads (`perf_event_open`, kernel excluded, inherited, enabled at exec). **Allocations**: Go's `runtime.MemStats` `Mallocs` and `TotalAlloc`; Rust's calls of the global allocator's `alloc`, `alloc_zeroed` and `realloc`, and their bytes.
- **Per operation** = (count at N - count at N/4) / (3N/4): start-up and set-up cancel. Median of the rounds; *spread* is (max - min) / median of a form's instruction slopes. A ratio whose distance from 1 is inside the wider spread of the two forms is reported as no difference. `GOMAXPROCS=1`, `GODEBUG=asyncpreemptoff=1`.
- **Code generation**: Go, and Ergo on its Go route, build for `GOAMD64=v1`, the default; Rust builds `--release` (opt-level 3, no LTO) for its default `x86-64` target CPU, with no `target-cpu=native`. Each side's CRC-32 picks carry-less multiply at run time, as its library does.

Machine: AMD EPYC, the unit VM: 8 vCPUs, 15 GB, 6.18.60-instabox. Toolchains: go version go1.27.4 linux/amd64; rustc 1.99.0 (b940084d7 2026-09-28); cargo 1.99.0 (5f94df478 2026-08-27). Load average 0.01 0.10 0.09 at the start and 0.09 0.11 0.09 at the end.

## Counts

Per operation. A ratio above 1.00 means the Ergo form does more work than the rival.

| Package | Case | Ergo instr | Go instr | Rust instr | Ergo/Go | Ergo/Rust | Against Rust | Hand Go instr | Ergo allocs (B) | Go allocs (B) | Rust allocs (B) | Spread (Ergo, Go, Rust) | Note |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `prelude` | Map Get (string key) | 131 | 132 | 233 | 0.99x | 0.56x | Ergo wins | — | 0 (0) | 0 (0) | 0 (0) | 3.3 %, 6.7 %, 0.1 % | half the lookups miss. Different work: Rust's std map hashes with SipHash-1-3 (DoS-resistant); Go's and Ergo's map with the runtime's AES hash |
| `prelude` | Map Put (string key, present) | 164 | 163 | 278 | 1.00x | 0.59x | Ergo wins | — | 0 (0) | 0 (0) | 0 (0) | 1.3 %, 0.9 %, 0.1 % | every key is present, an update in place. Different work: SipHash-1-3 against the AES hash, as above |
| `prelude` | Map build (16 small-int keys) | 3576 | 9369 | 3835 | 0.38x | 0.93x | Ergo wins | 231 | 3 (1344) | 5 (936) | 1 (560) | 4.1 %, 0.4 %, 0.0 % | a new map of 16 inserts per op. Different work: Rust's map is made with_capacity(16), as a Rust programmer sizes it, where the Go and Ergo forms start empty and grow; SipHash-1-3 against the AES hash |
| `prelude` | Map Get (small-int key) | 50.0 | 104 | 185 | 0.48x | 0.27x | Ergo wins | 23.0 | 0 (0) | 0 (0) | 0 (0) | 0.3 %, 1.1 %, 0.2 % | every lookup hits. Different work: SipHash-1-3 against the AES hash |
| `base64` | Encode (1 KiB) | 11456 | 15963 | 8790 | 0.72x | 1.30x | Ergo loses | — | 1 (1408) | 2 (2816) | 1 (1368) | 1.5 %, 0.4 %, 0.0 % | Rust: the base64 crate 0.22.1, a scalar encoder as Go's and Ergo's are. Different work: the Rust input is bytes, so it makes no copy where Go's []byte(x) does; Ergo's body checks its slice bounds, the crate's loop mostly does not |
| `crc32` | Checksum (1 KiB) | 12317 | 1205 | 533 | 10.22x | 23.11x | Ergo loses | — | 0 (0) | 1 (1024) | 0 (0) | 0.0 %, 4.0 %, 0.0 % | Different work: Rust's crc32fast 1.4.2 and Go's hash/crc32 both fold with carry-less multiply (PCLMULQDQ, picked at run time); Ergo's std body is a scalar loop over a 256-entry table, one byte a step, with a bounds check on each read. Rust makes no copy of the input; Go and Ergo copy the string to bytes |
| `bits` | RotateLeft32 | 34.0 | 28.0 | 25.0 | 1.21x | 1.36x | Ergo loses | — | 0 (0) | 0 (0) | 0 (0) | 0.1 %, 0.2 %, 0.0 % | Different work: Ergo checks the narrowing conversion uint32(...) of the case's own expression for overflow, Go and Rust (overflow checks off in release) do not; the rotate is one ROL instruction on all three |
| `cmp` | Compare (int) | 14.0 | 14.0 | 10.0 | 1.00x | 1.40x | Ergo loses | — | 0 (0) | 0 (0) | 0 (0) | 0.7 %, 0.2 %, 0.0 % | the same work; Rust's loop is LLVM's, Go's and Ergo's the Go compiler's |
