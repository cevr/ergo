# Wayfinder authoring snapshots

The canonical hosted map is [Effra language, runtimes, and interoperability map](https://github.com/cevr/effra/issues/1). The earlier checked-in mapping in [`hosted-identities.json`](hosted-identities.json) retains five verified identities, including [Checked machines and machine-backed actors](https://github.com/cevr/effra/issues/2), [Runtime-independent machine plans and userland provider contract](https://github.com/cevr/effra/issues/3), [Machine execution across independent userland runtime providers](https://github.com/cevr/effra/issues/4), and [Generalized run sequencing and checked userland binding](https://github.com/cevr/effra/issues/73). It is a retained authoring mapping, not the current 74-identity intake below.

The Markdown files under `issues/` are the checked-in local questions, metadata, authored acceptance context, and historical resolution records. They are the local authoring snapshot; captured hosted bodies and hosted state are separately bound by the dated intake and its mapping. Local issue status, assignee, and relationship records do not assert that hosted issues are assigned, closed, or linked. In particular, `scripts/wayfinder.py frontier` reports the local frontier only; it never queries GitHub and must not be read as a hosted frontier.

## Local tracker format

Issues live in `issues/*.md`. The first line of each file contains immutable JSON metadata: `id`, `title`, `status` (`open`/`closed`), `labels`, `parent`, `assignee`, and `blocked_by` local issue IDs. A question or acceptance body stays in the issue snapshot. Historical answers and resolution records are kept under their authored headings and are separate migration comments in the prepared payloads.

The map is the local issue labelled `wayfinder:map`; its body is the local index and its child issues carry the detail. Parent and blocker relationships are local graph data until each endpoint has an actual hosted identity. `python3 scripts/wayfinder.py check` validates local identities, references, and cycles. `list` and `frontier` read only these snapshots.

## Read-only hosted migration

Run the preparer from the repository root. The current captured intake, selected mapping, and generated output each have explicit identities:

```sh
python3 scripts/wayfinder_migration.py --current-identity-intake github-wayfinder-current-intake-2026-10-08 --mapping docs/wayfinder/migration/current-hosted-identities-2026-10-09-source-reconciled.json --write --output-snapshot current-wayfinder-map-2026-10-09-source-reconciled
python3 scripts/wayfinder_migration.py --current-identity-intake github-wayfinder-current-intake-2026-10-08 --mapping docs/wayfinder/migration/current-hosted-identities-2026-10-09-source-reconciled.json --check --output-snapshot current-wayfinder-map-2026-10-09-source-reconciled
```

The preparer performs no network access and never invokes `gh`. Current-state outputs live under `migration/snapshots/<identity>/outputs/`; they do not replace the live identity mapping or the historical migration files. Reusing an output identity with different bytes is rejected. `python3 scripts/wayfinder.py check` continues to validate the live issue metadata and graph.

The checked-in hosted migration is a separate historical input snapshot. Its gate selects the immutable `hosted-run-binding-2026-10-08` bundle explicitly:

```sh
python3 scripts/wayfinder_migration.py --input-snapshot hosted-run-binding-2026-10-08 --check
```

That bundle carries the exact 72 issue files, hosted mapping, preparer bytes, and research record used for the historical hosted evidence. It preserves the original 71-issue/183-edge wave from commit `4627f414414cc964840b53894b7161482687de69` separately from the later `run-binding` extension to 72 issues/184 edges. The historical checker never falls back to live issue, mapping, preparer, or research-record bytes. The descriptor binds the archive to the retained `input-manifest.json` identity and binds the research record separately; the original manifest remains byte-identical. Raw receipt and response bytes remain in [`receipts/`](receipts/).

The preparer deterministically builds payloads in the selected output snapshot:

- `issues.json` contains one payload for each local issue. It preserves the local status, labels, parent and blocker IDs, historical assignee metadata, exact source path and source-byte hash, and question/body text. Existing hosted identities are marked `preserve-existing`; pending identities are marked `create`. Historical assignees are not sent as hosted assignees.
- `resolution-comments.json` contains the separate comments for closed issue records. The original section headings and text are retained, including review and integration history. Open issues have no generated resolution comments.
- `edges.json` contains parent and `blocked-by` edges. An edge is `ready-to-publish` only when both endpoints have verified hosted identities; otherwise it carries local endpoints and an explicit pending status, never a guessed issue URL. Endpoint readiness does not assert that the relationship already exists on the hosted tracker: each edge is `relationshipStatus: unverified` until a separate native edge read receipt is retained.
- `unresolved-references.json` records local issue links that still need a hosted identity and repository links whose target is absent from the historical link revision. Known repository files become exact GitHub `blob`/`tree` links only after their Git object is found at that revision; new or otherwise unpublished targets remain `local-reference:` links with an explicit unresolved reason.
- `input-manifest.json` records the migration preparer's non-generated inputs: every issue's exact path, source-byte hash and parsed metadata, the preparer hash, and the canonical hosted mapping hash. Its content hash is independent of generated payloads. The historical snapshot descriptor separately binds the research record used by hosted validation.
- `manifest.json` records the historical link revision separately from the input snapshot hash, output hashes, and counts. `sourceCommit` is deliberately not used as a catch-all field.

The historical authoring mapping in [`hosted-identities.json`](hosted-identities.json) recorded five verified hosted identities and explicit pending entries for every other local issue; those counts apply only to that retained snapshot. The selected current mapping [`current-hosted-identities-2026-10-09-source-reconciled.json`](migration/current-hosted-identities-2026-10-09-source-reconciled.json) binds 74 captured hosted identities as verified identity entries and has zero pending identity entries. These entries reflect the captured hosted identity intake, not publication or relationship verification. The later publication-pass note applies only to the historical mapping, and no number or URL is inferred from ordering.

Labels retain their local type distinctions. Issues with an `implementation:*` label also receive `wayfinder:task`; `research:needed` also receives `wayfinder:research`; existing labels remain. A local `cevr` or worker assignee is historical provenance in the payload, not an instruction to assign a hosted user.

For example, `issues/001.md` is narrowly closed from the owner's recorded reaction to the public prototype; its question, prototype assets and separate resolution record remain in the snapshot. This does not close the backend, lifecycle or cost questions. `issues/formatter.md` remains a historical closed implementation task, gains `wayfinder:task`, and keeps its original resolution record in a separate comment payload; its source receipts do not become a performance claim.

## Current captured identities and source baseline (2026-10-09)

The current identity intake is the immutable 2026-10-08 capture `github-wayfinder-current-intake-2026-10-08`: 75 issue rows, 74 canonical identities, with only the closed duplicate #63 excluded as a duplicate of #62. The legitimate issue #5 remains local ID `001`. A separate read-only refresh on 2026-10-09 matched the captured raw response byte-for-byte. The captured issue status and body hashes are hosted observations; local status, assignee, resolution text, and relationship state remain separate.

The mapping [`current-hosted-identities-2026-10-09-source-reconciled.json`](migration/current-hosted-identities-2026-10-09-source-reconciled.json) binds those hosted identities to the current local issue-source hashes. `hostedBodySha256` remains bound to the captured hosted body, while `localSourceSha256` reflects the dated local source. In particular, [`native-execution-lowering.md`](issues/native-execution-lowering.md) and [`numeric-arithmetic.md`](issues/numeric-arithmetic.md) carry local source interpretations pinned to compiler commit `07d861f0296a216b78cd0c9e0a1ba2896a0d06d9`; neither note changes the captured hosted body or claims that the hosted issue was updated. The regenerated output uses the distinct identity `current-wayfinder-map-2026-10-09-source-reconciled`, so the prior `current-wayfinder-map-2026-10-09` outputs remain unchanged. Generated relationship status remains `unverified` until a separate relationship update is included in a new reviewed output.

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
