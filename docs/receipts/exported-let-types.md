# Exported package-level `let`s and `context`s by form

Census of every exported package-level `let` declaration (`^let (mut )?[A-Z]`) across the five top folders (`std`, `examples`, `modules`, `compiler`, `models`), measured by `git grep -a` on the checked tip `f27452ab8f` (identical to lane base `22aec91516`: 0 top-level `let` changes between them). No build and no new tool.

Carbon guessed 100 to 300 unannotated exported `let`s and `context`s across `std/` and `examples/`. Across all five folders (3,988 exported `let`s in all tracked `.ergo` files):

- **67** lets sit outside the drafted exempt forms (all 67 in compiled packages; 0 in `testdata/`; 0 of a private type).
- **25** named contexts exist (21 in compiled packages, 4 in `testdata/`), of which **2** embed another context (`examples/lookup/cmd/lookup/main.ergo:11` embeds `Memory`, and `compiler/nb2/testdata/contextinclude.ergo:49` embeds `Base`).
- **0** exported declarations write `let Name Context[R] = context { ... }`; by `docs/spec/rows.md` (Context 9 and 10), that form constructs a once-built `Context[R]` value rather than annotating a named context recipe.
- **0** package-level `let mut` declarations exist in the five folders (package-level `let mut` is forbidden by `docs/spec/grammar.md`, Declarations 10; the only match in the repository is the negative fixture `conformance/check/accept/check/v1/D1-let-mut.neg.ergo:6`). `extern go ... let Name T` declarations always state their type syntactically and do not start with `^let`.

## Summary lines

```text
std: 108 exported, 0 typed, 101 exempt, 5 to state, 2 contexts
examples: 472 exported, 3 typed, 413 exempt, 39 to state, 17 contexts
modules: 350 exported, 8 typed, 336 exempt, 4 to state, 2 contexts
compiler: 2508 exported, 499 typed, 1986 exempt, 19 to state, 4 contexts
models: 550 exported, 0 typed, 550 exempt, 0 to state, 0 contexts
```

## Counts by top folder and form

Exempt forms under the drafted "trivial" rule: **literal**, **conversion to a predeclared type**, and **composite literal that writes its type**. Non-exempt ("to state") forms: **conversion to another named type**, **constant expression**, **call**, and **name**.

| Folder | Exported | Typed | Literal | Conv (predeclared) | Composite literal | Exempt total | Conv (named) | Const expr | Call | Name | To state | Contexts |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `std` | 108 | 0 | 67 | 9 | 25 | 101 | 2 | 2 | 1 | 0 | 5 | 2 |
| `examples` | 472 | 3 | 297 | 7 | 109 | 413 | 5 | 3 | 30 | 1 | 39 | 17 |
| `modules` | 350 | 8 | 196 | 106 | 34 | 336 | 0 | 2 | 2 | 0 | 4 | 2 |
| `compiler` | 2508 | 499 | 347 | 1622 | 17 | 1986 | 0 | 8 | 3 | 8 | 19 | 4 |
| `models` | 550 | 0 | 546 | 0 | 4 | 550 | 0 | 0 | 0 | 0 | 0 | 0 |
| **Total (5 folders)** | **3988** | **510** | **1453** | **1744** | **189** | **3386** | **7** | **15** | **36** | **9** | **67** | **25** |

Breakdown of the 1,453 literals: 970 integer, 29 float, 23 duration (`ms`/`s`/`m`), 1 bool, 382 plain double-quoted string, 48 double-quoted string with escapes, 0 raw backtick string, 0 rune. Breakdown of the 1,744 predeclared-type conversions: 877 `uint8`, 572 `uint32`, 183 `byte`, 86 `uint16`, 12 `uint64`, 10 `int64`, 2 `float32`, 1 `duration` (`duration(int64(8333333))`), 1 `rune`.

## Cost under each wording of Rule 2

| Wording choice (roadmap notes) | Lets to edit (5 folders) | Contexts to edit (5 folders) | Delta vs drafted |
| --- | ---: | ---: | --- |
| Drafted (Choice 16): literals, predeclared conversions, typed composite literals exempt; contexts unchanged | 67 | 0 | baseline |
| Choice 16 alternative: literals only exempt | 2000 | 0 | +1,933 (+1,744 predeclared conv, +189 composite lit) |
| Choice 17 alternative: also exempt named conversions (7) and constant expressions (15) | 45 | 0 | -22 (-7 named conv, -15 const expr) |
| Choice 17 partial: also exempt constant expressions only | 52 | 0 | -15 |
| Choice 17 partial: also exempt named conversions only | 60 | 0 | -7 |
| Choice 18 alternative: contexts write `context binds A \| B { ... }` | 67 | 25 (21 compiled, 4 `testdata/`) | +25 in 5 folders (+364 in other top folders) |
| Choice 19 check: exported lets of a private type among the 67 to state | 0 | — | 0 of 67 have an unexported type |

### Reconciliation with the drafter's preliminary grep

The drafter's rough grep outside tests and `testdata/` reported 62 lets to state (`std` 5, `examples` 39, `modules` 2, `compiler` 16) and 19 contexts (`std` 2, `examples` 16, `compiler` 1). Three exact causes account for the difference to 67 lets and 25 contexts:

1. **+4 constant expressions starting with predeclared conversions** that an unanchored conversion pattern matched as predeclared conversions: `compiler/cases/runner.ergo:16` (`uint64(2) << 30`), `compiler/nativeabi/abi.ergo:264` (`uint64(9223372036854775807) - uint64(32)`), `compiler/obs/hostview.ergo:13` (`uint64(10) << 30`), and `modules/render/rig/track.ergo:16` (`int64(1) << 16`). Excluding `*_test.ergo` and `testdata/`, the count is 66 lets and 19 contexts.
2. **+1 let and +2 contexts in `*_test.ergo` files**, which Ergo compiles as ordinary package files (`docs/spec/grammar.md`, Source files 1; `docs/spec/rows.md`, Test's ambient 3 — Ergo has no `_test.ergo` exclusion): `modules/tn1/vectors_test.ergo:10` (`embed.File[embed.FS]`), `modules/board/serve/steps_test.ergo:13`, and `modules/board/sqlite/steps_test.ergo:21`. Across compiled packages (excluding `testdata/`), the count is 67 lets and 21 contexts (1 embedding).
3. **+4 contexts in `testdata/` fixtures**: `examples/lintpack/testdata/provider_boundary.ergo:22`, `compiler/nb2/testdata/contextinclude.ergo:47,49` (1 embedding), and `compiler/nb2/testdata/localctx.ergo:14`. Including `testdata/`, the five-folder total is 67 lets and 25 contexts (2 embedding).

## Method and exact commands

Every count comes from `git grep -a -nE '^let (mut )?[A-Z]'` over tracked `.ergo` files and POSIX ERE patterns (`grep -E`). Passing `-a` is required because `compiler/nb2/laws/laws.ergo` contains one NUL byte (offset 89,535) and reads as binary to `grep`; it holds 6 integer-literal exported `let`s (lines 30–34 and 37). Predeclared types are the 20 names of `compiler/check/types/resolve.ergo:441-447`: `bool`, `string`, `int`, `int8`, `int16`, `int32`, `int64`, `uint`, `uint8`, `uint16`, `uint32`, `uint64`, `uintptr`, `float32`, `float64`, `complex64`, `complex128`, `duration`, `byte`, `rune`.

The four untyped-form patterns (`RE_CTX`, `RE_LIT`, `RE_PRECONV`, `RE_COMPLIT`) are mutually disjoint across all 4,568 repository matches (0 overlaps). Among the 67 remaining (`to state`) lines, `RE_CEXPR` selects binary constant expressions, `RE_NAME` selects bare or qualified identifiers, and the remaining call-shaped lines split into **conversion to another named type** (7 sites: `Length` / `ui.Length` from `type Length float64` in `std/ui/node.ergo:21`, and `Color` from `type Color int` in `examples/vt/vt/screen.ergo:187`) versus **call** (36 sites, all verified against `func` declarations).

```sh
P='^[^:]+:[0-9]+:let (mut )?[A-Z][A-Za-z0-9_]*'
RE_UNTYPED="$P = "
RE_CTX="$P"' = context([[:space:]]|\{)'
RE_LIT="$P"' = (-?(0[xX][0-9a-fA-F_]+|0[bB][01_]+|0[oO][0-7_]+|[0-9][0-9_]*)|-?([0-9][0-9_]*\.[0-9_]*([eE][+-]?[0-9_]+)?|[0-9][0-9_]*[eE][+-]?[0-9_]+|\.[0-9][0-9_]*([eE][+-]?[0-9_]+)?)|-?([0-9]+(\.[0-9]+)?(ns|us|µs|μs|ms|s|m|h))+|true|false|"([^"\\]|\\.)*"|`[^`]*`|'\''([^'\''\\]|\\.)+'\'')([[:space:]]*//.*)?$'
PRE='(bool|string|int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|uintptr|float32|float64|complex64|complex128|duration|byte|rune)'
RE_PRECONV="$P"' = '"$PRE"'\(([^()]*|\([^()]*\))*\)([[:space:]]*//.*)?$'
RE_COMPLIT="$P"' = ((\[[0-9A-Za-z_]*\])+([A-Za-z_][A-Za-z0-9_]*\.)?[A-Za-z_][A-Za-z0-9_]*(\[[^]]+\])?|Map\[[^]]+\]|([A-Za-z_][A-Za-z0-9_]*\.)?[A-Z][A-Za-z0-9_]*(\[[^]]+\])?)\{'
RE_CEXPR="$P"' = [A-Za-z0-9_.()]+([[:space:]]+(<<|>>|\+|-|\*|/|\||&|\^)[[:space:]]+[A-Za-z0-9_.()]+)+([[:space:]]*//.*)?$'
RE_NAME="$P"' = [A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?([[:space:]]*//.*)?$'
RE_NAMEDCONV="$P"' = (ui\.)?(Length|Color)\('
RE_CALLISH="$P"' = ([A-Za-z_][A-Za-z0-9_]*\.)?[A-Za-z_][A-Za-z0-9_]*(\[[^()]*\])?\('

for k in std examples modules compiler models; do
  all=$(git grep -a -nE '^let (mut )?[A-Z]' -- "$k/*.ergo" || true)
  tot=$(printf '%s\n' "$all" | grep -c . || true)
  typed=$(printf '%s\n' "$all" | grep -vcE "$RE_UNTYPED" || true)
  untyped=$(printf '%s\n' "$all" | grep -E "$RE_UNTYPED" || true)
  ctx=$(printf '%s\n' "$untyped" | grep -cE "$RE_CTX" || true)
  lit=$(printf '%s\n' "$untyped" | grep -cE "$RE_LIT" || true)
  pre=$(printf '%s\n' "$untyped" | grep -cE "$RE_PRECONV" || true)
  comp=$(printf '%s\n' "$untyped" | grep -cE "$RE_COMPLIT" || true)
  rem=$(printf '%s\n' "$untyped" | grep -vE "$RE_CTX" | grep -vE "$RE_LIT" | grep -vE "$RE_PRECONV" | grep -vE "$RE_COMPLIT" || true)
  tostate=$(printf '%s\n' "$rem" | grep -c . || true)
  cexpr=$(printf '%s\n' "$rem" | grep -cE "$RE_CEXPR" || true)
  name=$(printf '%s\n' "$rem" | grep -vE "$RE_CEXPR" | grep -cE "$RE_NAME" || true)
  nconv=$(printf '%s\n' "$rem" | grep -vE "$RE_CEXPR" | grep -cE "$RE_NAMEDCONV" || true)
  call=$(printf '%s\n' "$rem" | grep -vE "$RE_CEXPR" | grep -vE "$RE_NAME" | grep -vE "$RE_NAMEDCONV" | grep -cE "$RE_CALLISH" || true)
  printf '%s: %d exported, %d typed, %d exempt, %d to state, %d contexts (lit=%d pre=%d comp=%d | nconv=%d cexpr=%d call=%d name=%d)\n' \
    "$k" "$tot" "$typed" "$((lit + pre + comp))" "$tostate" "$ctx" "$lit" "$pre" "$comp" "$nconv" "$cexpr" "$call" "$name"
done
```

Type-declaration check separating named conversions from calls:

```sh
git grep -nE '^(type|func) (Length|Color|ReadTable)\b' -- std/ui examples/vt
```

## Lets outside the exempt forms (67 sites)

```text
site std/lint/protocol.ergo:18 const-expr | let MaxRequestBytes = 256 << 20
site std/lint/respond.ergo:22 const-expr | let MaxEditTextBytes = 64 << 10
site std/pace/pace.ergo:276 call | let MaxSpan = maxSpan()
site std/ui/zone.ergo:422 conv-named | let EdgeBand = Length(32.0)
site std/ui/zone.ergo:423 conv-named | let EdgeStep = Length(16.0)
site examples/dash-gui/synth/synth.ergo:15 const-expr | let Burst = feed.Capacity + 8
site examples/domain-search/domains/catalog.ergo:85 call | let Catalog = catalog()
site examples/domain-search/server/origin.ergo:14 call | let Recorded = embed.File[embed.FS]("recorded")
site examples/echo-chat/screen/screen.ergo:34 conv-named | let RowHeight = ui.Length(56.0)
site examples/echo-chat/script/script.ergo:53 conv-named | let Height = ui.Length(600.0)
site examples/editor-gui/screen/view.ergo:15 conv-named | let PageWidth = ui.Length(640.0)
site examples/forge/cmd/forge/main.ergo:16 call | let Brief = flag.Bool("brief", false, "print only the last line")
site examples/forge/cmd/forge/main.ergo:17 call | let Stock = flag.Int("stock", 2, "how many of each item the machine holds")
site examples/jobq/cmd/jobq/main.ergo:23 call | let Workers = flag.Int("workers", 2, "how many jobs run at once")
site examples/jobq/cmd/jobq/main.ergo:24 call | let Attempts = flag.Int("attempts", 3, "how many times a job is tried")
site examples/jobq/cmd/jobq/main.ergo:25 call | let BackoffMs = flag.Int("backoff-ms", 100, "the wait in `ms` after a first failed try; it doubles after each")
site examples/jobq/cmd/jobq/main.ergo:26 call | let MaxMs = flag.Int("max-ms", 1000, "the longest wait in `ms` between tries")
site examples/jobq/cmd/jobq/main.ergo:27 call | let Burst = flag.Int("burst", 2, "how many jobs may start at once")
site examples/jobq/cmd/jobq/main.ergo:28 call | let EveryMs = flag.Int("every-ms", 100, "the `ms` between starts after a burst; 0 for no limit")
site examples/jobq/cmd/jobq/main.ergo:29 call | let Live = flag.Bool("live", false, "run the jobs on real tasks on the host's clock")
site examples/jobs/api/body.ergo:38 const-expr | let MaxBody = 1 << 16
site examples/jsonparse/agree/deep/deep.ergo:14 call | let Suite = embed.File[embed.FS]("JSONTestSuite-1ef36fa0")
site examples/logstat/access/parse.ergo:33 name | let Layout = civil.CommonLogTimestamp
site examples/orchestrate/surface/surface.ergo:18 call | let Pinned = embed.File[string]("surface.pin")
site examples/particles/cmd/particles/main.ergo:21 call | let Seed = flag.Int("seed", 7, "the `seed` of the first particles")
site examples/particles/cmd/particles/main.ergo:22 call | let Count = flag.Int("n", 12, "the number of particles")
site examples/particles/cmd/particles/main.ergo:23 call | let Width = flag.Int("width", 24, "the columns of the box")
site examples/particles/cmd/particles/main.ergo:24 call | let Height = flag.Int("height", 8, "the rows of the box")
site examples/particles/cmd/particles/main.ergo:25 call | let Loss = flag.Int("loss", 0, "the speed a particle loses at a wall")
site examples/particles/cmd/particles/main.ergo:26 call | let Frames = flag.Int("frames", 6, "the number of frames to show")
site examples/particles/cmd/particles/main.ergo:27 call | let Keys = flag.String("keys", "", "the `keys` of each frame: p pauses, r resumes, q quits")
site examples/particles/cmd/particles/main.ergo:28 call | let Live = flag.Bool("live", false, "pace the frames on the host's clock")
site examples/particles/world/world.ergo:33 const-expr | let MinSide = MaxSpeed + 1
site examples/quota/cmd/quota/main.ergo:19 call | let Journal = flag.String("journal", "", "keep the quota in the journal `file`; without it the quota lives in memory for one run")
site examples/respd/store/engine.ergo:215 call | let Epoch = time.Unix(1700000000, 0)
site examples/router/cmd/router/main.ergo:26 call | let Assets = embed.File[embed.FS]("help")
site examples/router/cmd/router/main.ergo:27 call | let HelpText = embed.File[string]("help/usage.txt")
site examples/router/cmd/router/main.ergo:28 call | let HelpBytes = embed.File[[]byte]("help/usage.txt")
site examples/stars-gui/screen/view.ergo:6 conv-named | let RowHeight = ui.Length(20.0)
site examples/sudoku/board/rules.ergo:7 call | let Units = units()
site examples/sudoku/board/rules.ergo:10 call | let Peers = peers()
site examples/vt/reference/table.ergo:31 call | let Reference = ReadTable(tableText)
site examples/vt/vt/screen.ergo:190 conv-named | let Rgb = Color(0x1000000)
site examples/work/cmd/work/main.ergo:47 call | let BuildStamp = embed.File[string]("version.txt")
site modules/atlas/cache/cache.ergo:12 call | let RulesText = embed.File[string]("RULES.md")
site modules/atlas/stateimage/images.ergo:6 const-expr | let MaxImage = 1 << 32
site modules/render/rig/track.ergo:16 const-expr | let Q16One = int64(1) << 16
site modules/tn1/vectors_test.ergo:10 call [compiled *_test.ergo] | let Vectors = embed.File[embed.FS]("testdata/vectors")
site compiler/budget/workload.ergo:24 call | let Hook = strings.Join([]string{
site compiler/budget/workload.ergo:78 call | let ProfileHook = strings.Join([]string{
site compiler/build/toolchain.ergo:30 name [unit-type value] | let ReleaseProfile = ProfileRelease
site compiler/build/toolchain.ergo:33 name [unit-type value] | let DevProfile = ProfileDev
site compiler/cases/runner.ergo:10 const-expr | let OutputCap = 1 << 20
site compiler/cases/runner.ergo:16 const-expr | let DefaultMemoryLimit = uint64(2) << 30
site compiler/check/store/ids.ergo:28 name | let KindPkgName = kPkgName
site compiler/lint/copystore/copystore.ergo:74 const-expr | let ChunkBytes = 1 << 22
site compiler/nativeabi/abi.ergo:264 const-expr | let RCMaxPayload = uint64(9223372036854775807) - uint64(32)
site compiler/nativeabi/thread.ergo:102 name | let HostedLinuxSchedStepsOff = SchedTLSStepsOff
site compiler/nativeabi/thread.ergo:106 name | let HostedLinuxSchedStackLimitOff = SchedTLSStackLimitOff
site compiler/nativert/nativert.ergo:13 call | let Header = embed.File[[]byte]("ergo_rt.h")
site compiler/nativert/nativert.ergo:369 name | let SymbolPrefix = externs.SymbolPrefix
site compiler/nativert/nativert.ergo:374 name | let ExternsFile = externs.File
site compiler/nb2/interp/fiber.ergo:75 name | let HostDepth = DepthBound
site compiler/obs/hostview.ergo:13 const-expr | let DefaultCap = uint64(10) << 30
site compiler/producer/identity.ergo:9 const-expr | let MaxImageBytes = 256 * 1024 * 1024
site compiler/producer/identity.ergo:18 const-expr | let MemoBytes = 16 * 1024
site compiler/toolchain/toolchain.ergo:14 const-expr | let MaxZip = 500 * 1024 * 1024
```

## Named contexts (25 sites; 2 embed another context)

An embedding entry in `ContextBody` (`docs/spec/grammar.md`, Declarations) is a bare or qualified context name with no `:`. Every context below was read in full across all lines of its body: **2** embed another context (`examples/lookup/cmd/lookup/main.ergo:11` embeds `Memory`; `compiler/nb2/testdata/contextinclude.ergo:49` embeds `Base`), and the other **23** have own entries only.

```text
site std/code/fs.ergo:277 context [no embed] | let OnTestHost = context needs os.TestAmbient { Files: HostFilesOf(fs.NewTestHost(), "") }
site std/fs/mapped/mapped.ergo:101 context [no embed] | let OnTestHost = context needs os.TestAmbient { Maps: NewTestHost() }
site examples/binframe/cmd/binframe/main.ergo:22 context [no embed] | let Live = context { frame.Source: memory.Default() }
site examples/deploys/cmd/deploys/main.ergo:18 context [no embed] | let Memory = context { deploys.Store: memory.NewTable() }
site examples/editions/sketch/main.ergo:21 context [no embed] | let Live = context {
site examples/idle-timer/cmd/idle-timer/main.ergo:18 context [no embed] | let Live = context { display.Policies: memory.Fixed }
site examples/keypad/cmd/keypad/main.ergo:14 context [no embed] | let Live = context { keypad.Forms: memory.Fixed }
site examples/kvstore/cmd/kvstore/main.ergo:54 context [no embed] | let Memory = context { kv.Store: memory.NewTable() }
site examples/lintpack/testdata/provider_boundary.ergo:22 context [no embed; testdata] | let Live = context {
site examples/lookup/cmd/lookup/main.ergo:10 context [no embed] | let Memory = context { time.Scheduler: time.NewManual(0), hosts.Resolver: memory.Static }
site examples/lookup/cmd/lookup/main.ergo:11 context [embeds Memory] | let Missing = context { Memory, replace hosts.Resolver: memory.Empty }
site examples/quiz/cmd/quiz/main.ergo:14 context [no embed] | let Live = context { quiz.Sets: memory.Shelf }
site examples/regex/cmd/regex/main.ergo:20 context [no embed] | let Fast = context { engine.Engine: nfa.Engine }
site examples/regex/cmd/regex/main.ergo:21 context [no embed] | let Reference = context { engine.Engine: backtrack.Engine }
site examples/search/cmd/search/main.ergo:16 context [no embed] | let Live = context { search.Index: memory.Listing }
site examples/signup-form/cmd/signup-form/main.ergo:19 context [no embed] | let Subscribers = context { subscribe.Subscribers: memory.List }
site examples/sudoku/cmd/sudoku/main.ergo:17 context [no embed] | let Fast = context { board.Solver: propagate.Solver }
site examples/sudoku/cmd/sudoku/main.ergo:18 context [no embed] | let Reference = context { board.Solver: naive.Solver }
site examples/tidewalk-replay/cmd/tidewalk-replay/main.ergo:13 context [no embed] | let Live = context { walk.Library: memory.Fixed }
site modules/board/serve/steps_test.ergo:13 context [no embed; compiled *_test.ergo] | let OnMemory = context { StepsFixture: memoryStepsOf(board.SamplePrincipals()) }
site modules/board/sqlite/steps_test.ergo:21 context [no embed; compiled *_test.ergo] | let OnSqlite = context needs go.Foreign { serve.StepsFixture: sqliteStepsOf(board.SamplePrincipals()) }
site compiler/build/store_cap.ergo:517 context [no embed] | let LawContext = context {
site compiler/nb2/testdata/contextinclude.ergo:47 context [no embed; testdata] | let Base = context needs io.Stdout { CapA: mkA("base", 1), CapB: mkB("base", 2) }
site compiler/nb2/testdata/contextinclude.ergo:49 context [embeds Base; testdata] | let NamedOver = context needs io.Stdout { Base, replace CapA: mkA("named", 30) }
site compiler/nb2/testdata/localctx.ergo:14 context [no embed; testdata] | let Live = context { Clock: Fixed{Base: 7} }
```

## Outside the five folders (580 exported lets; repository total 4,568)

The same `git grep -a` patterns applied to the remaining seven top folders account for the rest of the 4,568 `^let (mut )?[A-Z]` matches across the repository:

| Folder | Exported | Typed | Literal | Conv (predeclared) | Composite literal | To state | Contexts |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `conformance` | 386 | 9 | 7 | 0 | 3 | 10 | 357 |
| `docs` | 172 | 0 | 172 | 0 | 0 | 0 | 0 |
| `cmd` | 7 | 1 | 0 | 0 | 0 | 0 | 6 |
| `benchmarks` | 7 | 0 | 3 | 0 | 2 | 2 | 0 |
| `scripts` | 4 | 0 | 0 | 0 | 0 | 4 | 0 |
| `site` | 3 | 0 | 2 | 0 | 1 | 0 | 0 |
| `internal` | 1 | 0 | 0 | 0 | 0 | 0 | 1 |
| **Other 7 total** | **580** | **10** | **184** | **0** | **6** | **16** | **364** |
| **Whole repository** | **4568** | **520** | **1637** | **1744** | **195** | **83** | **389** |
