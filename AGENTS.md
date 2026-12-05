# Ergo

The owner's goal (2026-12-05): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

Principles: NORTH_STAR.md. Decisions: docs/decisions.md. Definitions: GLOSSARY.md. Sources: PRIOR_ART.md.

- `.ergo` source is authoritative: CLI and MCP share one semantic model.
- Make isolated repository changes in a lane: one writer, via `scripts/lanework/lanework.sh`. Implementers never push; the orchestrator lands; other publishing needs the owner's request.
- `./scripts/gate.sh` (fast tier) before handoff; `--full` and `--merge` at the land. Performance claims need measurements.
- Wayfinder runs are authorized; close no HITL ticket without the owner's feedback.
- Every verify has a prior-art section (owner, 2026-10-07: "remember to look at lang prior arts as well as part of the review, gleam, rescript, elixir - they all compile downto another language, what optimizations and paths have they used?").
- `examples/` holds non-trivial programs, one per folder (2026-11-03: "as kind of a verification round as well"; "in an example within the repo"), with machines, laws, `match` (2026-11-04: "let's make sure we use machines, laws, matching"), rows and typed failures. A gap one finds becomes a unit; a unit that builds a construct upgrades them. Go layout (2026-11-04: "more go idiomatic layout but with more effect domain modeling"): a package per responsibility, files named by concept, not kind; the domain declares operation types with laws; implementations sit in packages named for their dependency; only `cmd/<name>` binds them.

## Tests

- A new test names the mutant only it kills, in the package ledger and the request, or is not added.
- Prefer a law, then a seeded property against a reference model, then an example; a concrete row only for a diagnostic's text or position, or a named bug's repro.
- Check in process (checker, lowered Go, `go/types`). A test building Go says why, uses the one-binary helper, calls `needsBuild` and runs under a kernel memory bound.
- No pinned counts or digests of a generated corpus; no golden of lowered Go unless the shape is the spec (then check that one fact).
- When a rule change flips rows a law or property now covers, delete them, never rewrite.
- A unit that deletes tests runs `go run ./scripts/mutants <pkg>`: every mutant stays killed.
