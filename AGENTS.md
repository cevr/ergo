# Ergo

Read NORTH_STAR.md. Terms are in GLOSSARY.md, language rules in `docs/spec/`, the design in `docs/design.md`, the tools in `docs/tooling.md`, comparisons in PRIOR_ART.md. The code is the source of truth.

## Work

- Work in a lane: a copy-on-write workspace of `work`, made and handed back with `scripts/lanework/lanework.sh`, from a base that `work init` made (on the workbox, `/workspaces/ergo`). Check that `work list` names a workspace before cleanup.
- Implementers never push. The orchestrator merges accepted, gated heads into local `main` and may fast-forward `origin/main`. Other publishing needs an explicit request; an upstream issue may be opened once a minimal repro is confirmed at the pinned and the latest upstream commit.
- A unit hands back on focused checks: its red-first check, its mutants and the affected tests. `./scripts/gate.sh` (the fast tier) and the affected tests run on each merge; the full tier (`--full`), `--merge` and the macOS check run in the verification that closes v1.
- A verifier comes from the other model family. It proves the change does what its spec says and follows the written rules, and it adds a prior-art section: how Gleam, ReScript, Elixir and the other languages of PRIOR_ART.md solve the same problem, and which lowering paths they use. Machines compare against XState v6.
- Decide an open choice by NORTH_STAR.md and record which principle decided it. Questions go to the orchestrator; only an irreversible or publishing step waits for a person. A human-in-the-loop ticket stays open until a person answers it.
- Fix the cause. An allow row, exception or workaround names the unit that removes it.
- A performance claim carries its command and counted numbers (instructions, allocations): the ratio to hand-written Go and to the floor, and the unit for any ratio over 1.0. A cache or other reuse starts with a count of how often the work repeats.
- A command starts as an Api: operations with typed inputs, outputs and failures in the domain package. CLI, MCP and HTTP are transports projected from it in `cmd/<name>`.
- The language surface is counted (`scripts/surface`); a change that grows it says why.
- A change that adds or moves a use of `unsafe` adds its line to `internal/residue/testdata/unsafe.txt`.
- Protocol and design models are Ergo models checked by the explorer.
- A gap a port finds becomes an Ergo unit, never a route back to the old implementation.

## Documents

- No new document unless a spec names it. Every `.md` has its row in `internal/residue/testdata/docs.txt`.
- A document states rules as they stand: no dates, attributions, question numbers, run words or unit ids. History is in git.

## Examples

Each folder under `examples/` holds one non-trivial program in a neutral domain (a router, a job pipeline, a cache, a game), named for what it does. Nothing of a private application enters the repository. Examples show what makes Ergo different: machines, laws, exhaustive `match`, rows and typed failures. They model their domain as the effect and alchemy-domain skills do, and use and grow std (queues, streams, schedules, transactions) rather than hand-roll it. Layout is Go's: a package per responsibility, files named by concept. A law lives with the declaration it is about, never in a laws file, and its helpers sit beside it, unexported (the checker's S115; `ergo fix` moves a misplaced law). The domain package declares the contracts it needs as operation types with laws; implementations live in packages named for their dependency (`memory`, a file store, a server); each binary's `cmd/<name>/main.ergo` binds them in a context and is the only place that chooses them. A gap a program finds becomes a unit, and the unit that builds a construct upgrades the examples that need it.

## Tests

Before you add a test, name the mutant it catches that no existing law, property, example or test catches, and put that mutant in the package's mutant ledger and in the request. If you cannot, do not add the test.

- Prefer, in order: a law on an operation type or machine; a seeded property against a reference model (a failing seed prints the Ergo source, both outputs and the replay command); an example program. Write a concrete row only for a diagnostic's text or position, or as the smallest repro of a fixed bug (name the bug).
- Tests are written in Ergo; a Go test is deleted once its Ergo port agrees, and a slower port gets a unit that makes it faster. Our tests, laws and examples call no Go: what Ergo lacks is added to Ergo.
- Check in process: the checker's result, the lowered Go text, or `go/types` on the lowered Go (`typecheckGo`). A test that builds or runs a Go binary states in its doc comment why the in-process check is not enough, builds with the one-binary helper, calls `needsBuild(t)` (full tier only), and runs each program under a memory bound the kernel enforces.
- Wait for an event, a channel or a process exit, never for time to pass, real or virtual, unless time is the input under test; a deadline only stops a hung test and names it. No wall-clock bounds or ratios.
- No pinned counts or digests of generated corpora; the split harness checks that the parts run every case once.
- No golden of the lowered Go's shape, unless the shape is the spec; then check the one promised fact.
- When a rule change flips old rows, delete the rows that only restated the old rule if a property or law covers the new rule.
- A growth or complexity guard counts work (a counter the code exposes) at small sizes; it never times.
- A unit that deletes tests runs the package's mutant ledger (`go run ./scripts/mutants <pkg>`): every mutant is still killed. A change that rewrites code a mutant row edits moves that row in the same change (`TestLedgerEditsApplyOnce`).

`internal/residue` checks the rules it can read from the source. The helpers are in `internal/sketch/lower`: `typecheckGo`, the one-binary helper `buildAll(…, true)` with `buildDispatch`, and `needsBuild`.
