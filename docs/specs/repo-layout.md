# Repository layout

The target layout of this repository and how it is reached: one table, one tool, one quiet landing. Owner, 2026-11-30: "Have we not done the reorganization to remove like this/sketch and whatnot? We had a plan for that as well" (the plan of 2026-11-26, REPO-ORG-AND-LINT). Labels: (M) measured at main 8048fd794 in a scratch clone, (S) read in the source.

## The layout

| Before | After | Why |
|---|---|---|
| module `ergo.local/prototype` | `github.com/cevr/ergo` | the repository's address (README clones it); `go install github.com/cevr/ergo/cmd/ergo` resolves only under it |
| `internal/sketch/std` | `std` | the standard library, the one part of the old tree every user and document names; it outlives the Go backend |
| `internal/sketch` | `internal/stage0` | the Go backend, frozen and deleted at NB-7; [units.md](native-backend/units.md) calls it Stage-0. Same depth, so every relative path its tests climb stays right |
| `internal/sketch/sketchtest` | `internal/stage0/fixtures` | its fixtures, named like their Ergo twin |
| `internal/sketchfront` | `internal/stage0front` (package `stage0front`) | the Go CLI's front end, Stage-0 too; `driver` would collide with `compiler/driver` and the glossary's Driver |
| `compiler/sketchfront`, `compiler/cmd/sketchfrontdump` | `compiler/stage0front`, `compiler/cmd/stage0frontdump` | the Ergo twin of the Go front: its only importer is the dump command, whose only reader is the agreement test `internal/selfhostcheck/sketchfront_agree_test.go`; the Ergo command line uses `compiler/front` and `compiler/driver`, so it goes with the Go front |
| `compiler/sketchtest` | `compiler/fixtures` | test fixtures of the language |
| the flat `internal/*` folders | unchanged until NB-7 | most are Go originals of packages already ported under `compiler/` and go at NB-7; what remains is grouped then, once |

## The move

`go run ./scripts/reorg -table scripts/reorg/layout.table` (S):

1. refuses a tree with uncommitted changes, a target folder that exists, and a quoted path opened by a slash (`"/old/...`), a suffix match whose new text could name folders the old did not, unless the table accepts the file (derived files only);
2. computes every rewrite in memory, then moves the folders with `git mv`, an outer folder before the folders inside it;
3. rewrites every reader: Go by its syntax tree (import paths, string literals, comments, runs of literal elements of `filepath.Join`, relative paths that climb out of a folder whose depth changes, package clauses and qualifiers of a renamed package), mutant ledger rows anchored on a renamed qualifier, Ergo import lines and qualifiers, `ergo.mod`, `ergo.work`, `go.mod`, Markdown (climbing links of a moved file recomputed) and every other text file, at path boundaries; links pinned to a commit (`/blob/<sha>/`) and `docs/decisions.md` and changelogs stay as written;
4. runs the derived files' tools in the landing's order (`exportgen`, `linked`, the body table, `stdlaws`, the std snapshot);
5. writes the retired paths to `internal/residue/testdata/retired-paths.txt` and commits.

A second run changes nothing (`TestMoveIsIdempotentAndRewritesEveryReader`). After the move, `TestNoRetiredPathIsNamed` fails on any tracked file that names a retired path outside history.

## A lane with unlanded work

A lane merges a main whose files moved by first making the same move on its own branch, then merging: both sides then hold the same paths and the same rewritten lines, so only the lane's own edits differ.

```
git fetch MAIN main
git show FETCH_HEAD:scripts/reorg/layout.table > /tmp/layout.table   # the table main moved by
go run ./scripts/reorg -table /tmp/layout.table -m "refactor!: the layout move on this lane"
git merge FETCH_HEAD
```

The lane's branch must hold `scripts/reorg` and the root-anchored std markers: it merges the main just before the move first (the tool refuses a tree whose markers are still suffix matches), or takes the tool from a checkout of main and runs it there with `-root LANE`. The derived files conflict after the merge because both sides made them (`std/ergo.laws`, the std snapshot, the linked compiler); make them again, as the tool does, and `git add` them. Measured on two lanes with the repository's merge drivers (`sh scripts/lanework/lanework.sh trial MOVED LANE`): a plain merge left 3 and 13 conflicted files; after the lane's own move, 3 and 10, and on the first lane all three were derived files. What is left is a line the lane edited that the move also rewrote, and a file the lane added as a copy of a moved one, which git's rename detection pairs with the wrong side.
