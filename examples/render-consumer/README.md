# render-consumer

A project that uses `modules/render` as any other project would: by its module path, never by a folder. It asks the module's Api one question (which node paints pixel 6, 6 of a button cut by its card) in three ways, prints each Outcome, and says whether they agree.

```text
$ render-consumer
import {"_tag":"Done","reply":{"_tag":"HitTestReply",…}}
cli {"_tag":"Done","reply":{"_tag":"HitTestReply",…}}
mcp {"_tag":"Done","reply":{"_tag":"HitTestReply",…}}
agree: import cli mcp
```

When an Outcome differs from the first, the last line is `differ:` and the legs that do, and the status is 1.

## What it shows

- **One Api, three ways in.** The same `apiapi.Request` is answered by the hub's `Call` in process, by a command line (`apicli.Print` writes the arguments, `apicli.Read` the answer), and by one `tools/call` on an MCP server's standard input (`apimcp.Arguments`, `apimcp.ReadAnswer`). The consumer writes no format of its own but the JSON-RPC envelope.
- **A transport is a few lines to host.** `cmd/consumer-cli` and `cmd/consumer-mcp` are **this project's own** binaries, not render's: each binds the provider and hands the generated package its arguments or its streams. That is one way to use the CLI and the MCP server of a module today; render's own binaries are in `examples/render/cmd`.
- **The comparison is a law.** `agree.EachLegIsItsOwnProgramsAnswer`: whatever the two programs answer, each leg is its own program's answer, and the verdict is `agree` only when all three are equal.

It proves that the surfaces agree on one Request. It does not prove that a stranger can install a binary, or fetch the module with the self-hosted compiler: neither works yet (below).

## Layout

- `agree/`: `Ask` (the three legs), `Compare` (the report) and the law. It needs `api.Api` and `exec.Runner`, and chooses neither.
- `cmd/render-consumer`: the question, the provider (`Engine` over `CpuRef`), and the two hosts, which it looks for beside its own executable (the examples runner builds every `cmd/` into one folder).
- `cmd/consumer-cli`, `cmd/consumer-mcp`: the hosts.
- `go.mod`: requires `modules/render` and replaces it with this tree's folder, as every example does, because the runner reads no network. A project outside this repository has a pinned version there, which `ergo get` writes.

## What an outside project can do today

Measured on 2026-12-21 by [`testdata/measure.sh`](testdata/measure.sh), with a Git repository on disk standing in for `https://github.com/cevr/ergo`. To run it again, from the repository's root:

```sh
CGO_ENABLED=0 go build -o bin/ergo ./cmd/ergo
sh examples/render-consumer/testdata/measure.sh
```

| Step | Answer |
| --- | --- |
| **a. Import, with `ergo` (the Go route)** | **Works**, with no version tag. `ergo get github.com/cevr/ergo/modules/render` writes a `go.mod` with `require github.com/cevr/ergo/modules/render v0.0.0-DATE-COMMIT` and a `go.sum` with its two hashes; `ergo.mod` does not change. A program that imports `render/api`, `apicli` and `raster` builds and answers a `hit-test`. |
| **b. Import, with `ergo-self`** | **Does not work.** With no tag, `get` exits 1: "its repository https://github.com/cevr/ergo has no version tag". With a tag `modules/render/v0.1.0` it writes `ergo.lock`, but `check` and `build` still say S104 `unknown package "github.com/cevr/ergo/modules/render/api"`: nothing reads `ergo.lock` yet ([packages](../../docs/specs/packages.md#implementation-units) row 9). |
| **c. The module's binaries** | **No way to install them.** `ergo build github.com/cevr/ergo/examples/render/cmd/render` says "source file must have .ergo extension"; `ergo-self build` says "target does not exist"; neither has `install`. A clone works: `ergo build ./cmd/render` in `examples/render`. |
| **d. What needs `modules/image`** | **Does not work today; one tag would do.** render's `go.mod` names `modules/image v0.0.0` and replaces it with `../image`, and a `replace` counts only in the module being built. So the source of render's own command line, which imports `modules/image`, does not build in an outside project, and `ergo get github.com/cevr/ergo/modules/image` is refused there too. With a tag `modules/image/v0.0.0` both modules are required and it builds. Building inside the fetched copy of render still fails: there the `replace` counts, and `../image` is not in the module cache. |
