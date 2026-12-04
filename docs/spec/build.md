# Build

Rules for work reuse, pin archives, fingerprints, and workspaces; emission cache and action store are in [tooling](../tooling.md#native-build-path).

## Warm answer

Unchanged requests answer from store without parsing, checking, lowering, compiling, linking, or spawning.

1. **The request key.** Keys on: command (`build`, `run`, `check`, `test`), admitted package folder (`ergo test ./...` walks its folder as one request) and spelled path, options (target, platform, `--locked`, `--json`, `--seed`, `--eval-steps`, `--eval-bytes`, `--states`, `--law`, `--skip-law`, `--run`), `test` law-ledger bytes, `build`/`test` toolchain (`go` path, size, mtime, `GOROOT`, `GOOS`, `GOARCH`, `GOFLAGS`, tags, reference path, strip), compiler identity, answer `GO*`/`CGO_*`/`ERGO_*` vars, and `GOEXPERIMENT` (env or `go env`; selects Go body files, [interop](interop.md#trusted-go) Trusted Go 3). Output path is excluded.
   Env table: answer vars (target, Go flags, toolchain, checker switches) stay keyed; location vars (caches, temp dirs like `GOTMPDIR`, stage report, Ergo cache, budget schedule) stay out; unclassified vars stay keyed (`ergo version` lists them).
   For `check`/`test`, folder and inputs under nearest `ergo.mod` use `@/` + slash path, resolving under caller's module (shared user cache across workspaces); external paths stay absolute, and answers naming module folder (written or link-resolved) are unkept. `build`/`run` stay workspace-local (executables embed paths).
2. **The manifest.** `Root/warm/KEY` lists inputs—files (SHA-256, size: `.ergo`, `ergo.mod`, assets, `go.mod`, `go.sum`, bindings, law ledger), listed folders (name/type digest), probed paths (missing, folder, file)—and answer (blob digest, `check` stdout, or passing `test` output with replay note, [testing](../testing.md)). `ergo test ./...` stores ordered package results plus discovery folders. Only zero-stderr passing runs write manifests.
3. **The warm check.** Reads manifest, lists folders, probes paths, hashes each file once (<=8 concurrent). On full match with blob present, `check` prints stored bytes and `build` links output; else normal path reuses read bytes and writes a manifest.
4. **Content only.** Input mtimes are ignored; bytes are the only evidence (unchanged rewrite or touch hits; changed bytes with same size/mtime miss).
5. **The output is a hard link.** Direct builds hard-link output read-only (`0555`) to blob. Output check verifies "the store has the blob and the output path is that same file" (two `stat`s); missing, replaced, or wrong same-size outputs re-link without rebuild. Cross-filesystem outputs copy and rewrite every run.
6. **What takes the normal path every time.** Single-file programs, `ergo build -work`, `ergo test` (`--count 1`, `--explore`, schedule search, `--receipt`), `ergo test ./...` (`--law`, `--receipt`; replays per-package test cache, [testing](../testing.md)), process-scoped compiler identity, uninstalled managed Go, and `ERGO_BUILD=full` (reads/writes no manifest).
7. **Trim.** Removes manifests unused past age limit with direct-path files; hits mark manifest and blob used.

## Warm answer by tokens, `ergo check DIR/...`

With one shared module load, `ergo check DIR/...` caches answers by read items in law-verdict store (`laws/v1`), not warm manifests.

1. **The package key.** Options, env, compiler (WarmKey sans request folder), import path, module-relative folder (for skipped-obligation replay; no workspace folder in key, manifest paths relative), `main` vs path mode, each file's name and `syntax.CheckText` (tokens, comments with following token and line breaks for `// ergo:`), and local import keys. Reachable edits change it; non-comment layout edits keep it; comment edits miss.
2. **The request's manifest.** Under request folder and same parts, lists non-source bytes (`ergo.mod`, `go.mod`, `go.sum`, law ledger, assets, folder listings, missing paths), reached packages/imports, and package `with` work (`check.WithLimit`: hits require work within current file sizes).
3. **The answer printed again.** Stored envelopes print with current file revisions and obligation sites at current token ordinals (`syntax.TokenSites` in declaring file).
4. **What is not kept.** Failing packages, diagnostics, site-naming reasons (`at FILE.ergo:LINE`), advice, sites not at one token, required-module packages, answers reprinting differently, and verdict-storing runs (next run prints verdict `"cached"`).
5. **All or nothing, then the cutoff.** Hits without loading when manifest holds and printed packages have stored answers. Else shared load rechecks all packages, replaying evaluation when unchanged: source fingerprint (tokens, `// ergo:` markers, check path, env), folder, local imports' export fingerprints ([the fingerprints](#interface-fingerprint) 2), and non-source bytes (plus local imports' implementation fingerprints if obligations exist). Comment edits re-evaluate none; body edits re-evaluate edited package and obligation-holding importers; unreached replay; diagnostic packages evaluate. Cutoff obeys rule 4 and skips verdict-storing runs. `ERGO_BUILD=full` and `ERGO_LAWCACHE=off` bypass.

## Pin archives

Prebuilt pin archives (Go release, IR patch digest `toolchain/ir/lock`, build flags) download on cold builds instead of local compiles.

1. **The sets.** Three kinds per pin and target: `std` (archive/export data of `go list -export -deps std` per target OS/arch/level, host-independent); `runtime` (archives of `runtime/v1`, `runtime/rt`, `runtime/explore`, `runtime/testgen`, keyed like direct-path compiles with set name replacing tool, per target and host); `tools` (patched `compile` per host OS/arch; `link`/`asm` ship with Go, [tooling](../tooling.md#go-toolchain)). Each tag set (none, `ergoexplore` for `ergo test --explore`) has its own `std`/`runtime` sets; Ergo std bodies lower into each program.
2. **The name.** Kind, release, target, level, and 16 hex digest of release, patch digest, flags (`-trimpath`, cgo off, `-shared` if PIC), tags, and host (for `runtime`). Distinct keys yield distinct names.
3. **The lock.** `toolchain/pin/lock` lists release, patch digest, and each set tar SHA-256. Tars hold `index` (`NAME DIGEST EXPORT`) and SHA-256-named entries sorted with fixed headers, served as `NAME.tar.gz` (compressor outside digest). `go run ./scripts/pinsets -o DIR -lock` builds sets and updates lock.
4. **The fetch.** Installs under `toolchain/pins/NAME`. Missing locked sets fetch from `ERGO_PIN_URL/NAME.tar.gz` (`http`, `https`, `file`) if set, expand into `tmp-*`, verify entries and tar SHA-256, and atomically rename.
5. **The use.** Direct-path plans read `std` archives (`go list -deps`, no compile); action-store misses for runtime packages read `runtime` archives and record actions; `ergo build` uses `tools` patched `compile`. Cold builds with sets compile only program packages.
6. **The fallback.** Missing sets, unset `ERGO_PIN_URL`, or unlisted sets fall back quietly. Fetch/hash failures or missing packages warn on stderr (`ergo: pin archives NAME refused: …; building … once instead`, or `… NAME lack PKG; …`) and compile locally into plan/action store, yielding identical bytes.

## Interface fingerprint

Three fingerprints per package decide reusability. Checking runs every package because snapshots reference imported objects by global ID.

1. **Source fingerprint.** Hash of import path, check path (`main` for root), env (module name, platform, `go.mod`, `go.sum`, read bindings, embedded assets), and ordered file names, `syntax.TokenText` (kinds/literals), and `syntax.MarkerText` (`// ergo:`). Other comments and layout keep it unchanged. Unparseable files leave it empty (matches nothing).
2. **Export fingerprint** (`Fingerprint.Interface`). Hash of importer-visible surface: tokens/markers minus non-generic function and test bodies, plus assigned package lets, cell conversions, and imports' export fingerprints. Covers signatures, written rows, type definitions with `where`, operation types with laws, top-level laws, generic constraints, lets with initializers, generic function bodies, and declaration facts ([facts](facts.md) `gives`, `keeps`, invariants). Unchecked or diagnostic packages have none.
3. **Why it includes the imports'.** Imported types flow through middle packages (lets, results, fields: `let Sig = a.Sig`), and imported laws run in the least package seeing law and provider; import export changes thus change all importers above.
4. **Implementation fingerprint.** Hash of source fingerprint and imports' implementation fingerprints (matches iff import closure sources match); evaluation keys on it.
5. **The decision** (`fingerprint.Reusable`). Reusable bottom-up from leaves when previously clean, source fingerprint matches, and imports' non-empty export fingerprints match (keeping its own export fingerprint unchanged).

## Workspace

A workspace is the modules below a root folder. `DIR/...` commands (`check`, `test`, `fmt`, `lint`, `graph export`) walk the workspace at `DIR` if `DIR` holds `ergo.work` or lies outside any module; inside a module they walk its packages below `DIR`. One rule (`stage0front.AdmitFolder`) governs all walks (`check`, `test`, `fmt`, `lint`, task members, gate key—which hashes root `ergo.bind` files): excluding `testdata`, hidden (`.`), `_`, `node_modules`, `vendor`, and `ergo.bind` ([interop](interop.md#go-modules) 2); directly named packages (`ergo check app/vendor/x`) still check.

- **Members.** Folders holding `ergo.mod` at or below root are members (nested modules are separate). Discovery uses `AdmitFolder` and skips `ergo.work`-skipped folders and directory symlinks.
- **Edges.** Local dependency exists when a member's `go.mod` `replace` names another's folder (`./x`, `../x`, or absolute); remote replacements and non-members create none.
- **Divergences.** Requiring another member in `go.mod` without `replace` builds against module cache. `ergo lint DIR/...` at root reports `workspace-divergent-require` at the `require` line naming both members, version, and fix (`replace PATH => ../member`), exiting 1.
- **Once each.** `DIR/...` visits each member's packages once after locally required members (cycles keep folder order), loading each member as its own module.

### ergo.work

Optional config file (`//` line comments; blank lines ignored):

```
file    = version { key } .
version = "version" N .          // the first line; N = 1, 2, ...
key     = "skip" FOLDER          // version 1 knows this key only
        | "gen" NAME WORD { WORD }      // version 2 (Generators)
        | "reads" NAME PATH { PATH }    // version 2 (Generators)
        | "task" NAME STEP              // version 3 (Tasks)
        | "after" NAME TASK { TASK }    // version 3 (Tasks)
        | "env" NAME VAR { VAR } .      // version 3 (Tasks)
```

`FOLDER` is a clean slash-separated existing folder below root (no `.` or `..`); discovery skips its subtree. Unknown keys for the version or newer versions fail naming the line (never ignored); newer versions only add keys, preserving `skip`.

### Generators

A **generator** writes checked-in tree files. Version 2 of `ergo.work` declares one with:

- `gen NAME COMMAND...`: `NAME` (`[a-z][a-z0-9-]*`, unique per file) and command (`go run ./DIR ARGS...` or `go test ARGS... ./DIR ARGS...` with one `./DIR` arg), split on whitespace without a shell; others fail.
- `reads NAME PATH...`: extra files/folders read outside Go build (`PATH` like `FOLDER`, existing or not) after its `gen` line; folders include descendants (0+ lines).

Outputs are observed and Go env is keyed (no output/env keys). `ergo task gen [--check] [--fresh] [NAME...] [DIR]` runs generators at `DIR` (default `.`); `ergo task --list [--json] [DIR]` prints generators, edges, and order.

Member `ergo gen` packages form an implicit `MEMBER:gen` generator (`derived` class): packages below `MEMBER` (outside nested members) with `ergo.gen` (kind and `subject PATH.NAME` lines; [api.md](api.md)) regenerate in-process via `ergo gen KIND` from parent contract. Inputs: files/folders under `MEMBER` and transitive required members plus `ergo` binary identity. Initial order follows workspace edges, then read/write edges. `ergo.gen` naming external contracts belongs to no member and must come from a generator's last run (else `ergo task gen` fails naming it; `--list` names writer).

- **Inputs.** Go build (`go list -deps`, `-test` for `go test`) files below root (Go, asm, headers, embedded), `go.mod`/`go.sum`, package/embedded folders by entry names, `reads` paths by content and folders by names, and Go env (`GOVERSION`, `GOOS`, `GOARCH`, `GOFLAGS`, `CGO_ENABLED`, `GOEXPERIMENT`, `GOAMD64`, `GOARM64`).
- **Outputs.** Files with changed stat (size, times, inode) plus existing last-run outputs; generators rewrite all outputs each run (even same bytes) to keep edges visible.
- **Order.** Runs after generators writing any read file or listed folder (from last runs; unrun generators trigger re-evaluation passes until none runs). Once all run, each runs <=1 time; ties follow `gen` order. Cycles run in `gen` order until quiescence (`--list` names cycles), failing if unsettled after `k+1` active passes (`k` = largest cycle size, or 1 without cycles).
- **Hits.** Stored in law-verdict store under generator identity by post-run inputs and output digests (last run per tree; results shared by content). Hits skip when key and output hashes match (`vouched: declared reads`). Failures never store. Misses print first reason (no last run, env, input, or output mismatch).
- **`--check`** writes nothing to tree: on first miss, copies tree (sharing blocks if supported) and runs missing generators in copy, failing and naming differing outputs.
- **`--list --affected BASE [--why]`** prints without running generators that may run vs `BASE` (Git without checkout; ignored files count present on both): changed last-run inputs/folders, changed outputs, no last run, and dependents. `--why` prints first moved input.
- **`--fresh`** ignores hits on pass 1; if a prior hit writes different output, its `reads` lines are incomplete and the run fails naming it.
- **Budget.** Under `$ERGO_BUDGET`, acquires `--jobs` cores (default 4; free if lent by `ergo budget`) once and passes `GOMAXPROCS` and lent grant to each generator.

`work.toml` `derived` lines set `by` to `ergo task gen NAME` for generator outputs.

### Tasks

A **task** is a step list run by `ergo task NAME [DIR]` (default `.`; no `ergo gate` command exists). Version 3 of `ergo.work` declares:

- `task NAME STEP`: appends step (`check`, `fmt --check`, `lint`, `test`, `gen --check`, a `gen` name, `gen` for all, or another task name). No task may be named `gen` or share a `gen` name.
- `after NAME TASK...`: starts `NAME` after each `TASK` passes.
- `env NAME VAR...`: host vars read by `NAME`'s steps (keyed in steps and passed to generator children).

Unknown keys/steps/vars, cyclic waits, and `after`/`env` for missing tasks fail naming the line. Default `gate` is `check`, `fmt --check`, `lint`, `test`, `gen --check` (replaced by explicit `task gate`). Member edges come only from `go.mod` `replace`.

- **Plan.** Runs `after` prerequisites then steps in order (expanding tasks; each runs once). Built-ins except `gen --check` run per member in workspace order; `gen --check` and generators run per workspace. Shared steps run once and report per task; failed prerequisites skip dependents naming blocker. `ergo task --list [--json]` prints plans.
- **Keys.** `check`, `lint`, `test` read member and transitive `replace` files, post-run law ledger, toolchain, options, `GO*`/`CGO_*`/`ERGO_*`, and task `env` vars. `fmt --check` reads formatter identity and names/bytes of member `.ergo` files outside generated trees with current markers. Passes replay from law-verdict store (`internal/task` identity); failed/flaky never store. Verdicts also store under post-run tree key when only law ledger moved (`test` writes; `check`/`lint` read). `gen --check` uses generator store. Misses name first moved input (`--why` prints it).
- **`--affected BASE`** runs steps whose inputs match `git diff --name-only BASE` or untracked non-ignored paths (key folders match descendants; `fmt --check` covers `.ergo` files, marker paths, and marker-covered files); others print `unaffected` and pass. Selected steps still check keys.
- **`--fresh`** ignores stored verdicts; a stored pass failing fresh is a contradiction and fails run.
- **Flaky.** Failing `test` steps retry once; retry passes are `flaky` (never stored; appended to `task/flaky.txt` in cache with failing seed and log). Plain runs pass and list flaky steps; `--fresh` fails them.
- **The child's environment.** Children (`go`, `go list`, `go env`, `git`) start via one helper with only host `GO*`/`CGO_*`, `PATH`, `HOME`, `TMPDIR`, task `env` vars, and budget `GOMAXPROCS` + lent grant (generator keys include these; grant by presence). Unlisted vars never pass. Lookup uses host `PATH` (repeated in stated `PATH`) until child-`PATH` lookup replaces it. Built-ins run in-process.
- **Output.** Logs go to cache `task/logs`. Text prints one line per failed (`FAIL check app: <first diagnostic>`) or flaky step and `gate: 118 passed (97 replayed, 21 unaffected), 1 failed, 1 flaky`. `--json` prints per-step `{"task", "step", "member", "verdict": "pass|fail|flaky|unaffected", "replay": "hit|miss", "why", "class", "ms", "log", "seed", "first"}` and `{"summary": {"verdict", "passed", "failed", "flaky", "replayed", "unaffected"}}` (`failed`/`flaky` carry seed and log).
- **Exit.** 0 if all pass (including flaky unless `--fresh`); 1 on failure or contradicted pass; 2 on invalid invocation or unreadable `ergo.work`.
