implementor lc-spec-release-pipeline-and-governance r1: ready /Users/cvr/.local/state/opencode-ember/scratch-lc-spec-release-pipeline-and-governance/REPORT.md
Digest: new docs/specs/release-and-governance.md decides the Go-free seed chain (a released native ergo fetched by sha256 from GitHub Releases, stages 1-3 with stage2==stage3, a seed that rebuilds its own source to its own bytes, chain back to a last Go-built seed, cross-host agreement), release archives in the prefix layout with SHA256SUMS signed Ed25519 by the owner offline, ergo upgrade, hosted GitHub Actions CI with Go refused on the runner, the 1.0 promise, and 14 implementation units (first: seed reproducibility on linux/amd64).
Head: 4a445157843f955789a1828702f65e4d61dfca64
Checks: Done line (exit 0); go run ./scripts/specrefs (exit 1); go run ./scripts/residue (exit 0)
Left: none

## Outside the writable path (one write)
internal/residue/testdata/docs.txt: one row for the new doc, in its own commit 4a44515784 (orchestrator ruling q3). Required by: "DocsAreListed: docs/specs/release-and-governance.md: a document with no row in testdata/docs.txt: run go run ./scripts/residue -fix to add it, then write its job". Drop the commit if the root rules otherwise (residue then fails that rule).

## Commits (branch ember/lc-spec-release-pipeline-and-governance, base 9b8f5d9084)
- 7ddebeb5f2 docs(specs): release pipeline and governance for a Go-free ergo
- 06befc3f28 docs(specs): word the prebuilt tables' clang step without a row (RowResidue: "needs clang, w" read as a needs row)
- 4a44515784 chore(residue): list docs/specs/release-and-governance.md

## Done (the law)
- Base 9b8f5d9084: exit 1, no output (test -f fails).
- Head 4a445157843f955789a1828702f65e4d61dfca64: exit 0, no output.

## Also green
1. Done line: exit 0.
2. `go run ./scripts/specrefs`: exit 1, last lines "usage: specrefs [-root DIR] [-move FROM=TO,...] DOC SECTION" / "exit status 2". The bare command needs DOC SECTION, so it exits so at the base too (independent of this doc). With arguments, `go run ./scripts/specrefs release-and-governance.md "Native Seed Bootstrap Chain"`: exit 0.
3. `go run ./scripts/residue`: exit 0, no output (after the docs.txt row; before it: 2 of 53 rules, DocsAreListed and RowResidue).

## Ledger row
None: a spec document, no test added, so no mutant.

## Assumed (marked in the doc on their own lines "Assumed, awaiting the root's ruling")
- Seed fetched by sha256 digest from GitHub Releases of cevr/ergo, digest in toolchain/seed.lock, never checked in.
- Releases published as GitHub Releases of the origin repository; publishing is the owner's act, the CI makes drafts only.
Spec's own choices (each with its reason in the doc): POSIX sh driver scripts/seed/seed.sh; `kind native` lock key; seed self-reproduction check; cross-host agreement via --platform; darwin/amd64 dropped (no prebuilt runtime table); Ed25519 over SHA256SUMS with owner-held key, keys in toolchain/release-keys, verified by std/ed25519; draft-then-owner-rebuild-sign release flow; `ergo 1.N` line in ergo.mod as the only post-1.0 meaning change.

## Files not as the brief says
- tmp/orchestrate/wf10/research/LANG-COMPLETE-1209/ (units.json, planner.md) and tmp/orchestrate/wf10/roadmap/ROADMAP.md do not exist at this base; went by the brief's quotes of them.
- README.md has no install section; its "Try it" (line 161) builds with Go.
- An existing Go seed chain is already specified in docs/tooling.md "Bootstrap and release" and toolchain/seed.lock (seed-0, Go-built, linux/amd64 + darwin/arm64); the new doc extends it, not replaces its Go era.

## Prior art
- Gleam: one Rust-built binary per platform attached to the GitHub release by CI, with sha256 files.
- ReScript: prebuilt per-platform binaries in npm packages selected by os/cpu at install.
- Elixir: requires an installed Erlang/OTP; ships precompiled BEAM archives per OTP major.
Shape chosen: Go/Rust (released earlier compiler pinned by digest + self-rebuild), since nativert's runtime objects are prebuilt tables in source and a build needs no C toolchain, so Zig's wasm/C seed would add a translator for nothing.
