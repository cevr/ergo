# Rivals

A rival is a program in another language that an Ergo program is measured against. Go is the floor Ergo starts from, so the Go rivals stay when the rest of the repository's Go goes, and they live here only: `benchmarks/rivals/<language>/<bench>/`, one module file per language (`go/go.mod`). `ergo verify hygiene` refuses a `.go` file anywhere else unless `compiler/hygiene/testdata/go-left.txt` names the unit that retires it.

The Rust rivals are one Cargo workspace, `rust/`, with its compiler pinned in `rust/rust-toolchain.toml`: [rust/README.md](rust/README.md) lists them, their build settings beside Go's and Ergo's, and the claims they cover; their numbers are in [rust-rivals.md](../../docs/receipts/rust-rivals.md).

No gate, lander, build or test of the repository builds or runs a rival. `./...` from the repository root does not reach this module. A person or a performance unit runs one.

- A `control` (or `hand`) is the program a person writes in Go for the same job.
- A `floor` is the least work the Go runtime allows for it.

## Run one

A bench's `workload` file (`benchmarks/<bench>/<kind>/workload`, `examples/<name>/workload`) names its rivals (`control`, `floor`), the arguments both programs take (`args`), the input and the two sizes. The cost of one unit is the slope between the sizes, so the start-up cancels out:

```sh
go build -C benchmarks/rivals/go -ldflags=-checklinkname=0 -o /tmp/rival ./kv/control
GOMAXPROCS=1 perf stat -x, -e instructions:u -- /tmp/rival bench fileput 20000
GOMAXPROCS=1 perf stat -x, -e instructions:u -- /tmp/rival bench fileput 120000
```

The Ergo side is the same count of the program `ergo build` makes, or `ergo record` of it. Check that both print the same result before you compare.

## The Go rivals

"None known" means that no document read on 2026-12-21 holds a number for the rival: run it before you claim one.

| Folder in `go/` | Rivals | Measured against | Numbers |
| --- | --- | --- | --- |
| `absence` | control | `benchmarks/absence` | none known |
| `apifirst` | cli/control, mcp/control | `benchmarks/apifirst` | none known |
| `awss3` | control, floor | `benchmarks/awss3` | none known |
| `canvas-scenes` | control | `examples/canvas-scenes` (the MyGo control, a copy of `model.go` on MyGo's widgets, left main with its host at the tag `go-hosts-final`) | none known |
| `collect` | control | `benchmarks/collect` | none known |
| `datafile` | control | `benchmarks/datafile` | [RESULTS.md](../datafile/RESULTS.md) |
| `domain-search` | control | `examples/domain-search` | [README](../../examples/domain-search/README.md) |
| `encdec` | hand | `examples/wtcache`; `bash benchmarks/laws/encdec/count.sh` builds and counts it | none known |
| `events` | control, floor | `examples/events` | [below](#events) |
| `fleet` | netrpc | `examples/fleet`, `fleet callcost` | [README](../../examples/fleet/README.md), Cost |
| `forms` | control | `benchmarks/forms` | none known |
| `frame` | control | `benchmarks/frame` | none known |
| `fstree` | control | `benchmarks/fstree` | none known |
| `hashstream` | control | `benchmarks/hashstream` | none known |
| `image` | control | `examples/thumbnail` over `modules/image/png` | [image-decode.md](../../docs/receipts/image-decode.md), with its commands |
| `jobs` | control, floor | `benchmarks/jobs` | none known |
| `jsonindent` | control | `benchmarks/jsonindent` | none known |
| `jsonloose` | control, floor | `benchmarks/jsonloose` | [stdlib.md](../../docs/spec/stdlib.md), `DecodeLoose` |
| `jsonraw` | control | `benchmarks/jsonraw` | none known |
| `jsonschema` | control, floor | `benchmarks/jsonschema` | none known |
| `kv` | control, floor | `benchmarks/kv` | none known |
| `level` | control | `benchmarks/level` | none known |
| `llm` | control, floor | `benchmarks/llm` | none known |
| `llmask` | control | `benchmarks/llmask` | none known |
| `llmtools` | control, floor | `benchmarks/llmtools` | [stdlib.md](../../docs/spec/stdlib.md), the counted table |
| `lru` | floor | `examples/lru` | [lru.json](../../site/receipts/lru.json) |
| `machines` | control | `benchmarks/machines` ([README](../machines/README.md): `measure.ts`) | none known |
| `mexpr` | control | `benchmarks/mexpr` | none known |
| `namedrow` | control | `benchmarks/namedrow` | none known |
| `nativert` | gobench, gonet | the native runtime's scheduler and reactor | [native-sched.md](../../docs/receipts/native-sched.md), [native-io.md](../../docs/receipts/native-io.md) |
| `nbexp` | control, floor | `benchmarks/nbexp` | none known |
| `overflow-bench` | the package | checked `int64` arithmetic; the kernels only, their runner is gone | [numeric-arithmetic.md](../../docs/research/numeric-arithmetic.md) |
| `park` | control, floor | `benchmarks/park` | none known |
| `process` | control, floor | `benchmarks/process` | none known |
| `ratelimit` | control, floor | `benchmarks/ratelimit` | none known |
| `registry` | control, floor | `benchmarks/server/registry`; `go run ./scripts/servercount` builds and counts them | none known |
| `session` | control, floor | `benchmarks/session` | none known |
| `site-lookup` | the package | `site/examples/checked/lookup/lookup.ergo`, shown beside it; `lookup.go.marks.tsv` and `lookup.go.tokens.json` are its page data | no number |
| `size` | minimal, managed, minimal-floor | the size of a small executable | [2026-10-09.json](../../conformance/size/receipts/2026-10-09.json) |
| `stackvm` | control, floor | `examples/stackvm` | [README](../../examples/stackvm/README.md), Ergo's own; none known for the rivals |
| `station-stats` | floor | `examples/station-stats` | [station-stats.json](../../site/receipts/station-stats.json) |
| `tailcall` | control | `benchmarks/tailcall` | none known |
| `totp` | control, floor | `benchmarks/totp` | none known |
| `triage` | control | `examples/triage` | none known |
| `union-repr-bench` | the package | union forms; the statement of the forms only, the bench is gone | [union-repr.md](../../docs/research/union-repr.md) |
| `url` | control | `benchmarks/url` | none known |
| `vt` | floor | `examples/vt` | none known |
| `where` | comparable | the `where` spike's option (c), a behaviour, not a speed | [go-comparable.txt](../where/runs/go-comparable.txt) |
| `wirereaders` | control | `benchmarks/wirereaders` | none known |
| `wirewriters` | control | `benchmarks/wirewriters` | none known |

## Events

The claim: `events stream` (`examples/events`) reads a JSON array one event at a time for fewer instructions than hand Go with `encoding/json`'s `Decoder`.

| Measured | Ergo, per event | Hand Go, per event | Ratio |
| --- | --- | --- | --- |
| 2026-12-13, Go route, go1.27.4 | 6,039 instructions | 7,435 instructions | 0.812 |

A test of `cmd/ergo` held the ratio under 0.9 until 2026-12-21; the same test still bounds the allocations per event. To measure it again:

```sh
bin/ergo build -o /tmp/events ./examples/events/cmd/events
go build -C benchmarks/rivals/go -o /tmp/events-control ./events/control
for n in 20000 220000; do
  /tmp/events gen $n > /tmp/events-$n.json
  for p in events events-control; do
    GOMAXPROCS=1 perf stat -x, -e instructions:u -- /tmp/$p stream < /tmp/events-$n.json
  done
done
```

Take the median of five rounds per program and size; the cost of one event is the difference between the sizes divided by 200,000.
