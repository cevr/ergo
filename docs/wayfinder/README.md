# Wayfinder authoring snapshots

The canonical hosted map is [Effra language, runtimes, and interoperability map](https://github.com/cevr/effra/issues/1). Its currently verified hosted children are [Checked machines and machine-backed actors](https://github.com/cevr/effra/issues/2), [Runtime-independent machine plans and userland provider contract](https://github.com/cevr/effra/issues/3), and [Machine execution across independent userland runtime providers](https://github.com/cevr/effra/issues/4). These four identities are recorded in [`hosted-identities.json`](hosted-identities.json); the provider tickets also have local snapshots so their hosted bodies and local graph can be reconciled without inventing new identities.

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

- `issues.json` contains one payload for each local issue. It preserves the local status, labels, parent and blocker IDs, historical assignee metadata, source hash, and question/body text. Existing hosted identities are marked `preserve-existing`; pending identities are marked `create`. Historical assignees are not sent as hosted assignees.
- `resolution-comments.json` contains the separate comments for closed issue records. The original section headings and text are retained, including review and integration history. Open issues have no generated resolution comments.
- `edges.json` contains parent and `blocked-by` edges. An edge is `ready-to-publish` only when both endpoints have verified hosted identities; otherwise it carries local endpoints and an explicit pending status, never a guessed issue URL. Endpoint readiness does not assert that the relationship already exists on the hosted tracker; a separate native edge read receipt is required for that claim.
- `unresolved-references.json` records local issue links that still need a hosted identity. Known repository files become exact GitHub `blob` links at the accepted source commit; unresolved issue links use the visible `local-wayfinder://<id>` marker.
- `manifest.json` records source identity, output hashes, and counts.

The identity mapping has four verified hosted entries and explicit pending entries for every other local issue. A later publication pass may fill in actual numbers, issue IDs, URLs, titles, states, and body hashes in the mapping as a separate reviewed change. It must preserve local IDs and rerun `--check`; no number or URL is inferred from ordering.

Labels retain their local type distinctions. Issues with an `implementation:*` label also receive `wayfinder:task`; `research:needed` also receives `wayfinder:research`; existing labels remain. A local `cevr` or worker assignee is historical provenance in the payload, not an instruction to assign a hosted user.

For example, `issues/001.md` remains an open `wayfinder:prototype` issue with its question and prototype assets, even though the artifact has a local receipt. The preparer does not close it from agent inference. `issues/formatter.md` remains a historical closed implementation task, gains `wayfinder:task`, and keeps its original resolution record in a separate comment payload; its source receipts do not become a performance claim.
