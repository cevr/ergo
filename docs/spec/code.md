# Code: questions about a workspace's code

Status: **partly implemented**: the fact tables (SEMTOOLS SEM0), `Reader` (`Describe`, `Symbols`, `Symbol`, `References`), its providers `Index` and `Scan`, and `ergo code` (SEM1); `Planner`, `Writer` and the `Checker` and `Files` seams with their memory providers `Model` and `Disk` (SEM4a); `Rename` with the proof `Alpha` and the refusals `NameTaken`, `OutsideWorkspace` and `Capture`, over `Model` (SEM5's core); `Calls` and `Api`, a plan's contract impact, `ergo code calls|api`, and `ergo inspect api` as a view of `Api` (SEM2a); `Reach` and `MachineOf`, `ergo code reach|machine-of`, and `ergo inspect machine` as a view of `MachineOf` (SEM2b); `Reach` of a failure and of a provider, and `ergo inspect machine --json` (SEM2c, SEM2d, SEM2e). The server on `ergo dev`, MCP and HTTP (SEM3), the product `Checker` and `Files`, `ergo code plan|apply` and `ergo fix` on plans (SEM4b, after README Gap 17; with them rename covers parameters, locals, variants, laws and tests), patterns (SEM6) and rewrites (SEM7) are designed (`semtools/plan.md` of the wf10 run).

Std `code` queries per-package **fact tables** ([GLOSSARY](../../GLOSSARY.md), Fact table); tools neither walk typed trees nor regex-scan source.

## The fact tables

1. **Built from the check.** `internal/stage0/facts` builds one package's tables from `check.Info` in one walk: symbols (declarations, resolved names), sites (name, kind, enclosing declaration), and relations (union->variant, caller->callee, operation->provider function at conversion, function->derived capabilities/failures, call->brought or `with`-discharged capability, provider->`with`-bound capability at call, call->raised or `catch`-handled failure, machine graphs). Equal programs encode identically (`facts.Encode`, v3).
2. **Handles.** Declarations: `path.Name`; `path.Type.Member` (field, variant field, operation, member law); `path.Func.param` (parameter, type parameter); `path.Func.local` (single-bound local). Overloaded functions (types.md, Methods) or functions sharing a name with a package type prepend first param type: `path.Type.Name`. Prelude aliases (`// ergo:alias`) and exported builtins (`codec.Decode` for `decode`) use the exporting package (`time.Scheduler`, `codec.WireWrongKind`, `codec.Decode`), with no prelude handle. Laws end `#law`; tests end `#test`. Root uses its module path, not `main`. Multi-bound locals use source position as address and handle.
3. **Kinds.** Symbol: `package`, `func`, `type`, `variant`, `field`, `operation`, `machine`, `law`, `test`, `context`, `let`, `param`, `typeparam`, `local`. Site: `def`, `read`, `write`, `call`, `typeuse`, `construct`, `match`, `import`, `needs`, `fails`, `provides`, `binds`, `handles`.
4. **A package that does not check** emits resolved rows with `complete: false`; `Describe` counts errors. Importers of a broken package are unchecked with no rows; resolved-name counts depend on error location and are unmeasured.

## Reader

```
type Reader {
	Describe() Summary,
	Symbols(q SymbolQuery) SymbolPage,
	Symbol(a string) Decl fails NoSymbol | Ambiguous,
	References(q RefQuery) SitePage fails NoSymbol | Ambiguous,
	Calls(q CallQuery) CallPage fails NoSymbol | Ambiguous | NotCallable,
	Api(q ApiQuery) ApiView fails NoPackage,
	Reach(q ReachQuery) ReachPage fails NoSymbol | Ambiguous,
	MachineOf(a string) MachineView fails NoSymbol | Ambiguous | NotMachine,
	law HandleRoundTrips(pick int) { … },
	law ReferencesAreSound(pick int, kinds []string) { … },
	law ReferencesAreComplete() { … },
	law PagesPartition(pick int, size int) { … },
	law CallsAreSteps(pick int, depth int, inbound bool) { … },
	law ReachChainsAreCalls(pick int) { … },
	law MachineArmsStopAtAWholeArm(pick int) { … },
}
```

1. **Addresses.** `Symbol` and `References` accept a handle, `file:line:column` (diagnostic file spelling; first site there), or short name without package (`Parse`, `Token.Kind`). Unique matches resolve; multiple fail `Ambiguous{Address, Candidates}` in table order; none fails `NoSymbol{Address}`.
2. **Queries.** `Symbols` filters by exact name, `prefix`, or `part`, kind, and package (all `SymbolQuery` fields optional). `References` returns sites of one declaration filtered by `kinds` (all if empty).
3. **Calls and Api.** `Calls` follows call sites between caller and callee (function, operation, or function-valued parameter/local). `Direction` defaults to `out` (or `in`), `Depth` to 1 (max 16). Hops list by depth then prior discovery order, visiting each declaration once. Non-callables (type, type parameter, field, variant, package) fail `NotCallable{Address, Kind}`. `Api` returns exported function contracts of one package (root default; `NoPackage` if absent): signature, row, takes, copies (`ergo inspect api` format). `ApiDiff(old, new)` marks resource-caller breaks (newly taking a parameter/`self`, or newly copying a type parameter); `ApiText` and `ApiDiffText` format them.
4. **Reach and machines.** `Reach` takes a capability (operation type), failure, or predeclared provider (e.g. `time.Scheduler`) handle and returns `Kind`. For capabilities/failures, it pages every function whose derived row holds it, with one shortest call chain (calls inside prior callee, propagating target without enclosing `with` discharge or `catch` handler—total `catch`, matching failure/union, or name/`_`-only record pattern; field-testing record patterns partially catch so the call both raises and lists as caught—ending at a leaf: operation, function value, written row, self-failing, or first cycle back-edge), plus every `with`-discharging or `catch`-handling call. For providers, it lists functions and calls whose capability innermost `with` binds to that provider (no chain). Function-literal calls charge to the enclosing declaration; providers resolve in the context's package. `MachineOf` returns the machine graph (states, signals, initial state, arms with variants/decisions, timers, work, unsure states) and reachable `(state, signal)` pairs with stepping arms; non-machines fail `NotMachine{Address, Kind}` (named `MachineOf` to avoid clashing with prelude `Machine`). `MachineText` renders `ergo inspect machine`.
5. **Pages.** Table order: `Offset` (default 0), `Limit` (default 100, max 1000), `Total`, `Next` (`-1` after last). Pages at one revision partition rows once (`PagesPartition`).
6. **Revision.** Answers carry a digest of program file names and texts.
7. **Laws.** `HandleRoundTrips`: handle lookup returns declaration. `ReferencesAreSound`: sites match target and requested kinds. `ReferencesAreComplete`: summed declaration sites equal all sites. `PagesPartition`: above. `CallsAreSteps`: depth `d+1` extends `d` with `d+1` hops; depth 1 matches direct calls. `ReachChainsAreCalls`: chains link caller->callee, propagate target, cross no discharge, end at leaf or cycle. `MachineArmsStopAtAWholeArm`: pair arms match in order with only the last total. `IndexIsScan` holds `Index` to `Scan` on generated tables across `Calls` (BFS vs round scan), `Api`, `Reach`, and `MachineOf` (state BFS vs round scan). `ApiDiffOfItselfIsEmpty` and `ApiDiffBreaksOnANewTake` hold `ApiDiff`.
8. **Providers.** `Index` (`IndexOf(t)`) indexes by handle, position, short name; `Scan` (`ScanOf(t)`) scans every row as reference. `NewIndex(seed)` and `NewScan(seed)` build over `Generated(seed)`. `Reader` is read-only.
9. **Semantic diff.** `Diff(old, new)` (pure, `diff.ergo`) is the semantic diff of two revisions' tables: `SemanticDiff{Declarations, Contracts, LawsAffected, WorkCompared}`. `Declarations` is a closed union (`Added | Removed | Renamed | Moved | BodyChanged | MachineChanged`) by handle join, with shape pairing among the unmatched (a shape is the declaration's token digest with its own name blanked: a rename keeps shape and package, a move keeps shape and name); positions never diff, and a position-handled declaration (a local) is not diffed. `Contracts` diffs needs/fails rows and takes/own marks per declaration, with `ApiDiff`'s resource-caller break and one witness call chain per added capability or failure. `LawsAffected` is every law of the new tables reaching a changed declaration over call, uses and law-of edges, with its chain. An empty digest means not computed, never equal. Packages whose signature (declarations, contracts, rows, machine keys) did not move are not compared; `WorkCompared` counts the compared declarations. `ergo code diff BASE [HEAD]` prints it (`DiffText`, or JSON). Laws: `DiffOfSameIsEmpty` (itself and position shifts change nothing; blank digests are not equal), `RenameIsOneRow`, `RowChangeHasAChain`, `AffectedLawsMatchGraphReach`.

## Plans and apply

`Planner.Plan` computes edits, checks the overlay, and stores the plan by id without writing; `Writer.Apply` is the only writer in `code`.

```
type Planner {
	Plan(c Change) Planned fails BadChange | NameTaken | OutsideWorkspace | Capture,
	PlanOf(id string) Planned fails NoPlan,
	law PlanIsDeterministic(pick int, word int) { … },
	law PlanOfIsThePlan(pick int, word int) { … },
}

type Writer {
	Apply(id string) Receipt fails NoPlan | NotReady | Stale | Busy | IOFailed,
	Recover() Recovered fails Busy | IOFailed,
	law UnknownPlanIsNoPlan(id string) { … },
}

type Change = Replace{Of string, Text string} | Insert{After string, Text string}
	| Delete{Of string} | Fixes{Rules []string} | Script{Steps []Change}
	| Rename{Of string, To string}
type Proof = Alpha{} | SameCode{} | Checked{}
type Verdict = Ready{Proof Proof} | Blocked{Diagnostics []Diagnostic}
```

1. **Changes.** `Replace` substitutes formatted `Text` for `Of`. `Insert` appends `Text` after `After`. `Delete` removes `Of`, refused if referenced outside. `Fixes` applies diagnostic fixes matching `Rules` (all if empty), re-checks, and repeats until fixed point; equal edits deduplicate, same-place inserts stay ordered, other overlaps fail; revisiting prior sources or `> MaxFixRounds` (1024) fails `BadChange` (`ergo fix` clause pass uses `fixes []`). `Script` chains `Steps`. Addresses resolve via `Reader.Symbol` (missing/ambiguous -> `BadChange`).
2. **Edits.** Edits replace declaration-extent byte ranges. Overlapping edits or multiple inserts at one offset fail (`BadChange` names both) and never merge.
3. **Formatting.** Only modified text formats; untouched declarations keep bytes (`UntouchedKeepsBytes`), canonical files stay canonical (`CanonicalStaysCanonical`).
4. **The overlay check.** Modified sources check via `Checker`.
   - New diagnostics absent from base (by code and message) yield `Blocked` (`OverlayDiagnosticBlocks`), which `Apply` refuses with `NotReady`.
   - Else `Ready`: `SameCode` if base checked and lowered output matches (`ReformatIsSameCode`); `Checked` if code changed or base failed; `Alpha` for renames ([Rename](#rename)).
5. **The plan.** Holds:
   - `id`: digest of change and read revisions (`PlanIsDeterministic`);
   - read files with revisions;
   - changed files with before/after revisions and new text;
   - per-file line diff;
   - verdict;
   - contract impact: public contracts altered, added, or removed per `ergo inspect api --diff`, keyed by package and name (`ImpactIsTheChangedContracts`).
   Store keeps latest 64 plans. `Planner` holds no `Files` (`PlanWritesNothing`).
6. **Apply.** Follows `models/apply` (`ergo test models/apply`):
   - Takes lock (`Busy` if held), recovers any leftover journal.
   - Reads all read files; mismatch fails `Stale` with no writes (`StaleChangesNothing`, `SecondApplyIsStale`).
   - Writes `intent` journal (changed file revisions) and one temp file per changed file in its directory.
   - Atomically **exchanges** each temp file with its target, then **verifies** temp holds the read revision (else restores and fails `Stale`).
   - Writes `committed` journal, removes temps and journal (`AppliedIsPlanned`, `PlanOfAppliedIsEmpty`).
7. **Recovery.** `Recover` (and `Apply` before writing) reads only journal and disk:
   - None: no-op.
   - `committed`: deletes leftover temps and journal.
   - `intent`: per temp—if new text, delete; if old text, exchange back if target holds new text else delete; if other text, exchange back to keep outside write.
   Restart-idempotent. `ApplyIsSafe` injects stops, single-call errors, and outside writes: no outside write lost, other files all-new or all-old, read-only files unchanged, no temp/journal/lock left.
8. **Seams.** `Checker` (`Check`, `Format`) and `Files` (`Read`, `Write`, `Exchange`, `Remove`, `Exists`, `Lock`, `Unlock`) are law-checked operation types.
   - Memory: `Model` (small language with checker, formatter, fixable diagnostics) and `Disk` (fault/outside-write injection).
   - Product `Files`: `HostFiles` (`HostFilesOf(host, root)`) over `fs.Host`. `Exchange` uses atomic `fs.Exchange` (stdlib.md, fs 4c: `renameat2(RENAME_EXCHANGE)` / `renamex_np(RENAME_SWAP)`), failing `IOFailed` without fallback. `Write` uses `fs.WriteFile` (mkdirs); lock uses `fs.LockFile` at `.ergo/apply.lock`. `Exchange` copies target permissions before swap (`IOFailed` if unwritable). State folder: workspace `.ergo` (`HostFilesOf`) or custom (`HostFilesIn(host, root, state)`); laws run under `OnTestHost`. `ergo fix` writes via `code.Rewritten` as `Ready{Checked}` with cache state `ergo/fix/<hash>`, preserving modes and failing `Stale` on concurrent edits.
   - Product `Checker`: wraps Go checker and formatter via `go.Foreign` in `ergo code`'s tool.
9. **Out of scope**: concurrent outside writes to one file during one apply; open writer flushing later; power loss.

## Rename

`Rename{Of, To}` renames `Of` and every site to `To`, planned with proof `Alpha`.

```
Plan(c Change) Planned fails BadChange | NameTaken | OutsideWorkspace | Capture

type NameTaken { Handle string, To string, By string }
type OutsideWorkspace { Handle string }
type Capture { Handle string, To string, Rows []string }
```

1. **The family.** Operations rename with every implementing type's function linked by `Provides` (`Report.Binds`).
2. **Refusals.**
   - Invalid identifier `To`: `BadChange`.
   - Family member or site outside `Report.Workspace`: `OutsideWorkspace`.
   - `To` declared in a family member's scope (package, or type for field/operation/method): `NameTaken` naming the colliding declaration.
3. **Edits.** Only table site name bytes change; qualifiers, import aliases, and comments keep bytes. Record-literal field keys are renamed.
4. **The proof.** Re-checked sources must match prior tables under the name map (renamed handles + child handles, columns shifted by prior same-line edit deltas). Differing rows fail `Capture`; else `Ready{Alpha}` (or `Blocked` on new diagnostic code).
5. **The law.** `RenameIsAlpha` compares plans against a reference over `Program(seed)` (dependency operation, two packages with operations/providers, field reads/record literals, import alias, locals, unbound words, symbol-mentioning comments). Matching outcomes and bytes kill all 6 mutants: unrenamed field key, operation without providers, accepted capture, rewritten import alias, changed comment, missing `NameTaken`.
6. **The product's rows.** On `ergo code plan`, parameters/locals use `path.Func.param`, laws/tests keep `#law`/`#test`, parameter/local unexportedness and test exportedness hold, and unique-name providers use `path.Name` while remaining in their operation's family.
7. **Gaps.** `Model` lacks parameters, locals, variants, laws, tests; function locals share one scope (`NameTaken` across arms). Round-trip identity follows from `RenameIsAlpha`.

## ergo code

`ergo code [--in DIR] [--json] COMMAND [ARGS...]` checks `DIR` (default `.`), builds tables, and runs one `Reader` command via `ergo gen cli` ([rpc.md](rpc.md), ergo gen cli): `describe`, `symbols [--name N] [--match M] [--kind K] [--package P] [--offset O] [--limit L]`, `symbol ADDRESS`, `references --of ADDRESS [--kinds K]... [--offset O] [--limit L]`, `calls --of ADDRESS [--direction in|out] [--depth N] [--offset O] [--limit L]`, `api [--package P]`, `reach --of ADDRESS [--offset O] [--limit L]`, `machine-of ADDRESS`, `diff BASE [HEAD]` (the semantic diff of §9, BASE a git revision or folder, HEAD a folder defaulting to DIR). Records print JSON; typed failures print `Tag: <JSON>` on stderr (status 1), or tagged JSON on stdout with `--json` (e.g. `Ambiguous: {"_tag":"Ambiguous","address":"Total","candidates":["shop/cart.Total","shop/stock.Total"]}`).

Std `code` and generated `codecli` (`internal/linked/code/ergo`) link as checked-in Go (docs/tooling.md, Linked Ergo packages), taking `code.Tables` JSON from the Go checker (`ergo query`, `ergo type`, `ergo graph` removed). `ergo inspect api [--json] [--diff OLD NEW]` prints root `ApiText`/`ApiDiff`/`ApiDiffText` (`internal/stage0/api` contracts; `--json` emits `api.Function`/`api.Change`, byte-equal to Go view). `ergo inspect machine FILE|DIR` prints `MachineOf` via `MachineText` (byte-equal to Go view); `--json` emits `MachineView`.
