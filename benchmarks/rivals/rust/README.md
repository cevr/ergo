# The Rust rivals

Go is the floor Ergo starts from and its first oracle; Rust is the next floor down. A Rust rival does the same work as a Go rival on the same input, written as a Rust programmer writes it: std first, and a crate only where the Go side uses its standard library for the same job. The receipt puts its number beside Go's and Ergo's: [rust-rivals.md](../../../docs/receipts/rust-rivals.md). No gate, lander, build or test of the repository builds or runs a rival ([../README.md](../README.md)).

## Layout

One Cargo workspace, `benchmarks/rivals/rust/`:

| Folder | What it is |
| --- | --- |
| `rust-toolchain.toml` | the pinned compiler: Rust 1.99.0 |
| `Cargo.toml`, `Cargo.lock` | the workspace and its release profile; the lock pins each crate's version |
| `common/mod.rs` | the 64 seeded inputs of `scripts/stdcount/inputs.go` (same generator, same order of draws) and the `ALLOCS` line the Go and Ergo programs print at exit |
| `prelude/` | `Map` get, put, build and small-int get: `std::collections::HashMap` |
| `base64/` | `Encode` of 1 KiB: the `base64` crate 0.22.1 (Rust's std has no base64; Go's side is `encoding/base64`) |
| `crc32/` | `Checksum` of 1 KiB: the `crc32fast` crate 1.4.2 (Rust's std has no CRC; Go's side is `hash/crc32`) |
| `bits/` | `RotateLeft32`: `u32::rotate_left` |
| `cmp/` | `Compare` on ints: `Ord::cmp` |
| `runner/` | `rival-runner`: counts the three sides in one run and writes the receipt (`libc` 0.2 for `perf_event_open`) |
| `count.sh` | builds the Ergo and Go forms with `scripts/stdcount`, builds this workspace, runs `rival-runner` |

Each rival is a binary that takes `CASE N`, runs the case's loop `N` times over input `i mod 64`, prints the checksum on stdout and `ALLOCS mallocs=… bytes=… syscw=…` on stderr, as the stdcount programs do.

## Build settings, side by side

| Side | Compiler | Settings |
| --- | --- | --- |
| Rust | rustc 1.99.0 (pinned) | `cargo build --release`: opt-level 3, no LTO, 16 codegen units, overflow checks off, panic unwind; target CPU the default `x86-64`; no `target-cpu=native` |
| Go | go1.27.4 (`benchmarks/rivals/go/go.mod`) | `go build`, `GOAMD64=v1` (the default), `-ldflags=-checklinkname=0` for the exit hook |
| Ergo | `bin/ergo` from the checkout, Go route | `ergo build` and then Go as above |

None of the three is built for the machine's own CPU. Each side's CRC-32 picks the carry-less multiply instruction at run time, as its library does; nothing else picks an instruction set at run time.

## Run

From the repository root, with `bin/ergo` built, on Linux with `kernel.perf_event_paranoid` 2 or lower:

```sh
sh benchmarks/rivals/rust/count.sh 5 "where it ran"
```

It builds the Ergo and Go forms of the cases with `go run ./scripts/stdcount -check` (which checks that the two agree), builds this workspace, checks that the Rust form prints the same checksum at n = 1000, then counts the three interleaved for 5 rounds and writes `docs/receipts/rust-rivals.md`. The cost of one operation is the slope between N/4 and N, so start-up cancels. A ratio whose distance from 1 is inside the wider spread of the two sides is reported as no difference.

The tests (`cargo test --release --locked`) hold each rival to its algorithm's vectors (RFC 4648, the CRC-32 check value, the rotate) and the input generator to its shape.

## Coverage

| Claim (spec or receipt) | Go rival | Rust rival |
| --- | --- | --- |
| `docs/spec/stdlib.md`, counted: `prelude`, `base64`, `bits`, `cmp`, `crc32` | `scripts/stdcount` Go form | here |
| counted: `filepath`, `hex`, `io`, `maps`, `math`, `rand`, `sha256`, `slices`, `strconv`, `strings`, `time`, `utf8` | `scripts/stdcount` Go form | not yet |
| `events stream` ([../README.md](../README.md#events)) | `go/events/control` | not yet |
| `docs/receipts/image-decode.md` | `go/image/control` | not yet |
| the other folders of `go/` with a number | see [../README.md](../README.md) | not yet |
