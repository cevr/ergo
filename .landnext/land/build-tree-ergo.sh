#!/bin/sh
# build-tree-ergo.sh [--only-stage0]: builds the ergo binaries of the tree in the working folder by THAT tree's scripts/build-ergo.sh, the one
# place that knows how bin/ergo is made. Every queue, lane, VM and box script calls this and holds no go build line of its own
# (QUEUE-SCRIPTS-BUILD-ERGO-BY-THE-TREES-ONE-SCRIPT, 2026-12-22). --only-stage0: bin/ergo alone; without it bin/ergo-self, bin/unitjudge
# and bin/landreach too. The caller sets the scope, the thread share and the log. Exits with the build's code.
if [ -f scripts/build-ergo.sh ]; then exec sh scripts/build-ergo.sh "$@"; fi
# A tree older than the script (a base check of an old commit) is built as it was then. Deleted by the row
# CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI: after it no tree a queue judges is older than the script.
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit
[ "$1" = --only-stage0 ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
