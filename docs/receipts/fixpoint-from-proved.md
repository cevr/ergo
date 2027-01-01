# The fixpoint from the last proved native image (2027-01-01)

Two real runs of `compiler/nb2/nb2fixpoint.sh --from-proved` on one tree, one after the other, on `hel` (linux/amd64) under shared load (load average 39 to 45 when read), in one scope with `MemoryMax=24G` and `GOMAXPROCS=8`. `NB2FIXPOINT_STORE` was an empty folder of the lane. The flag's contract is in [tooling.md](../tooling.md#bootstrap-and-release); the decision is in [decisions.md](../decisions.md#decided-by-the-orchestrator-2026-12-31).

- Head: `501df3aa1744ae7aec6b2184684ae6b775340023`.
- First builder of run 1: the stage 2 image of batch 1230f's fixpoint, sha256 `8e87367b75118e69296c25581d0df28b47ae6fd22c2975b7f6e1ffc19c74f3d7`, named by `NB2FIXPOINT_ERGO`.
- First builder of run 2: the image that run 1 kept.

## Results

Seconds under shared load are not comparable across runs. Every stage checked 111 packages and took none from a store.

| First builder | Stage 1 | Stage 2 | Stage 3 | Sum |
| --- | --- | --- | --- | --- |
| `bin/ergo`, the Go route's (batch 1230f's gate line, 2026-12-31, its own tree) | 559 s | 6,437 s | 438 s | 7,434 s |
| run 1: named, the image of batch 1230f | 416 s | 441 s | 455 s | 1,312 s |
| run 2: proved, the image of run 1 | 474 s | 444 s | 529 s | 1,447 s |

Both runs reached the same image, byte for byte (`cmp`), 143,946,304 bytes. It differs from batch 1230f's because the trees differ. This lane did not run the start from `bin/ergo`, so the first row is another tree's.

Run 1, with its store shown as `STORE`:

```text
builder: named /workspaces/.cache/ergo-proved/1230f/s2
every stage cold: --from-proved
stage 1: cold, 111 packages checked, 0 taken from the store, 416 s
stage 2: cold, 111 packages checked, 0 taken from the store, 441 s
stage 3: cold, 111 packages checked, 0 taken from the store, 455 s
proved: kept f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc STORE/images/f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc
fixpoint: ok (stage2 == stage3, 143946304 bytes)
fixpoint: stage 2 equals stage 3 (sha256 f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc); last stage cold
```

Run 2:

```text
builder: proved f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc STORE/images/f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc
every stage cold: --from-proved
stage 1: cold, 111 packages checked, 0 taken from the store, 474 s
stage 2: cold, 111 packages checked, 0 taken from the store, 444 s
stage 3: cold, 111 packages checked, 0 taken from the store, 529 s
proved: kept f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc STORE/images/f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc
fixpoint: ok (stage2 == stage3, 143946304 bytes)
fixpoint: stage 2 equals stage 3 (sha256 f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc); last stage cold
```

The record after run 2:

```text
sha256 f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc
commit 501df3aa1744ae7aec6b2184684ae6b775340023
tree 73940832a7d5681a9b360fdb5dc4c008166483a7
changed no
seed 31b2f17e8193eee5767f4924f93602249f4497ef57974f493dc58a04498adebc
platform linux/amd64
package compiler/cmd/ergo-nb2
builder proved f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc STORE/images/f75c7d0695d1c971b7ac363309e3186e23558e3d4f77ede75768b4c7e43b34dc
time 2027-01-01T01:38:18Z
```

## The locked seed

The seed of `toolchain/seed.lock` (`seed-1`, source `608ae8e50d`) still builds this tree: one cold stage 1, run by hand with a stage's environment, exited 0 in 1,303 s and wrote 152,910,200 bytes. It came from ergo's cache; nothing was downloaded. A whole fixpoint from the seed was not run.
