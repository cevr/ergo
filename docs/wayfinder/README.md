# Wayfinder authoring snapshots

The canonical hosted map is [Effra language, runtimes, and interoperability map](https://github.com/cevr/effra/issues/1). Its currently verified hosted children are [Checked machines and machine-backed actors](https://github.com/cevr/effra/issues/2), [Runtime-independent machine plans and userland provider contract](https://github.com/cevr/effra/issues/3), [Machine execution across independent userland runtime providers](https://github.com/cevr/effra/issues/4), and [Generalized run sequencing and checked userland binding](https://github.com/cevr/effra/issues/73). These five identities are recorded in [`hosted-identities.json`](hosted-identities.json); the provider and research tickets also have local snapshots so their hosted bodies and local graph can be reconciled without inventing new identities.

The Markdown files under `issues/` are the checked-in local questions, metadata, authored acceptance context, and historical resolution records. They remain the authoring and archival snapshot while hosted identities are being reconciled. They are not a claim that every local issue has been published, closed, assigned, or synchronized on GitHub. In particular, `scripts/wayfinder.py frontier` reports the local frontier only; it never queries GitHub and must not be read as a hosted frontier.

## Local tracker format

Issues live in `issues/*.md`. The first line of each file contains immutable JSON metadata: `id`, `title`, `status` (`open`/`closed`), `labels`, `parent`, `assignee`, and `blocked_by` local issue IDs. A question or acceptance body stays in the issue snapshot. Historical answers and resolution records are kept under their authored headings and are separate migration comments in the prepared payloads.

The map is the local issue labelled `wayfinder:map`; its body is the local index and its child issues carry the detail. Parent and blocker relationships are local graph data until each endpoint has an actual hosted identity. `python3 scripts/wayfinder.py check` validates local identities, references, and cycles. `list` and `frontier` read only these snapshots.

## Read-only hosted migration

Run the preparer from the repository root:

```sh
python3 scripts/wayfinder_migration.py --write
python3 scripts/wayfinder_migration.py --check
```

The preparer performs no network access and never invokes `gh`. It deterministically writes [`hosted-identities.json`](hosted-identities.json) and the payloads in [`migration/`](migration/):

- `issues.json` contains one payload for each local issue. It preserves the local status, labels, parent and blocker IDs, historical assignee metadata, exact source path and source-byte hash, and question/body text. Existing hosted identities are marked `preserve-existing`; pending identities are marked `create`. Historical assignees are not sent as hosted assignees.
- `resolution-comments.json` contains the separate comments for closed issue records. The original section headings and text are retained, including review and integration history. Open issues have no generated resolution comments.
- `edges.json` contains parent and `blocked-by` edges. An edge is `ready-to-publish` only when both endpoints have verified hosted identities; otherwise it carries local endpoints and an explicit pending status, never a guessed issue URL. Endpoint readiness does not assert that the relationship already exists on the hosted tracker: each edge is `relationshipStatus: unverified` until a separate native edge read receipt is retained.
- `unresolved-references.json` records local issue links that still need a hosted identity and repository links whose target is absent from the historical link revision. Known repository files become exact GitHub `blob`/`tree` links only after their Git object is found at that revision; new or otherwise unpublished targets remain `local-reference:` links with an explicit unresolved reason.
- `input-manifest.json` records the complete non-generated input snapshot: every issue's exact path, source-byte hash and parsed metadata, the preparer hash, and the canonical hosted mapping hash. Its content hash is independent of generated payloads.
- `manifest.json` records the historical link revision separately from the input snapshot hash, output hashes, and counts. `sourceCommit` is deliberately not used as a catch-all field.

The identity mapping has four verified hosted entries and explicit pending entries for every other local issue. A later publication pass may fill in actual numbers, issue IDs, URLs, titles, states, and body hashes in the mapping as a separate reviewed change. It must preserve local IDs and rerun `--check`; no number or URL is inferred from ordering.

Labels retain their local type distinctions. Issues with an `implementation:*` label also receive `wayfinder:task`; `research:needed` also receives `wayfinder:research`; existing labels remain. A local `cevr` or worker assignee is historical provenance in the payload, not an instruction to assign a hosted user.

For example, `issues/001.md` is narrowly closed from the owner's recorded reaction to the public prototype; its question, prototype assets and separate resolution record remain in the snapshot. This does not close the backend, lifecycle or cost questions. `issues/formatter.md` remains a historical closed implementation task, gains `wayfinder:task`, and keeps its original resolution record in a separate comment payload; its source receipts do not become a performance claim.

## Research and spike acceptance

Every new spike or comparison record must carry the same compact evidence packet: immutable primary-source URLs or repository pins with the exact inspected paths; the mechanism observed; the Effra choice and ordinary Go idiom; a TypeScript/Effect contrast when that target is relevant; named North Star fit and tradeoff; alternatives rejected; counterevidence or limits that could overturn the choice; and finite execution with two unrelated callers plus causal negative controls before a support claim. A spike is design/source evidence until those executions, receipts and independent review exist. Historical notes and current executable evidence remain separate.

For a zero-cost abstraction record, the evidence packet must additionally name
semantically equivalent explicit Go and TypeScript/Effect baselines with the
same validation, ownership, cancellation and completed cleanup. State whether
the abstraction is erased, directly lowered or retained, and measure residual
allocation, dispatch, checks, retained modules, executable bytes and runtime
cost under matched source/toolchain conditions. Do not trade away a guardrail or
turn one benchmark into a universal claim; these measurements join the
benchmark-last ledger.

The native Go baseline is optimized idiomatic Go with the same contract, and a
native result below that baseline remains unresolved. The JS packet records the
pinned Effect-compatible ABI/userland version and every material measured
lowering or specialization candidate, including static `match` dispatch and a
generated effect runtime when applicable. Machine-written generated code is
allowed as an implementation detail; it must preserve typed errors, service
rows, ownership, cancellation, scopes and completed cleanup. A possible
many-times speedup is an ambition to measure, not a current claim or universal
multiplier. The packet records cold/warm engine evidence and rejected or losing
alternatives.

Current durable records: [portable i64 arithmetic](../research/numeric-arithmetic.md), [user-defined JSX pragmas and target-qualified host views](../research/jsx-pragmas-and-runtime-selection.md), [the lawful runtime contract and evidence categories](../research/lawful-runtime-contract.md), and [generalized `run` binding](../research/generalized-run-binding.md) with its [GET-backed hosted reconciliation](hosted-run-reconciliation.json).
