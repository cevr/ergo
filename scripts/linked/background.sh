#!/bin/sh
# The background check of the pinned stage0 (docs/specs/stage0-bump.md):
# regenerate internal/linked from this tree's compiler and std, then hold
# the regenerated compiler to stage0 Go (the self-hosted agreement tests)
# and to the DoD floors. Run it at the root of a scratch copy of a main
# head: it rewrites internal/linked there. Exit 0: a bump at this head
# would land green on these checks; else the first failing step is named.
set -u
step() {
	echo "== $*"
	"$@" || { echo "FAILED: $*"; exit 1; }
}
step go run ./scripts/linked
step go build ./...
step go test -count=1 ./internal/selfhostcheck ./internal/stage0/syntax
step go test -count=1 -run '^TestLinkedGoIsFresh$' ./cmd/ergo
step go run ./scripts/dodfloor -check
echo "OK: the tree's compiler regenerates and agrees"
