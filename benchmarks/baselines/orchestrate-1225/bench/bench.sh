#!/bin/zsh
# bench.sh BINARY [BEFORE_BINARY]: the whole baseline again, the store copy step included. Never opens the host's store.
#   WORK=<scratch dir>  parts: PARTS="floor start idle calls sequences held cli writes digests explain"  GROW=1 adds 3x, 10x, 100x
#   STORE=<a .db>  measures a given store (a fixture made by the seeded generator) in place of a clone of this host's
# A binary from source: ERGO_GO=system GOPROXY=off GOFLAGS=-mod=mod ergo build -o orch <ergo>/examples/orchestrate/cmd/orchestrate
# Darwin only (cp -c, proc_pid_rusage). About 12 minutes; GROW about 25 more. Removes the store copies at the end (KEEP=1 keeps).
set -eu
here=${0:A:h}; W=${WORK:-${TMPDIR:-/tmp}/orchestrate-bench}; mkdir -p $W/{bin,golden,tmp,results,xdg}
export XDG_STATE_HOME=$W/xdg GOMAXPROCS=3
free=$(df -g $W | awk 'NR==2 {print $4}'); (( free >= 10 )) || { echo "only $free GiB free" >&2; exit 1 }
trap '[[ -n ${KEEP:-} ]] || rm -rf $W/golden $W/tmp $W/xdg $W/checkout' EXIT
cc -O2 -o $W/bin/ru $here/ru.c
cp -c $1 $W/bin/after; bins=after
if [[ -n ${2:-} ]]; then cp -c $2 $W/bin/before; bins=before,after; fi
export ORCH_BINS=${ORCH_BINS:-$bins}
if [[ -n ${STORE:-} ]]; then cp -c $STORE $W/golden/ledger.db; else $here/copy-store.sh $W/golden; fi
sqlite3 $W/golden/ledger.db 'PRAGMA wal_checkpoint(TRUNCATE)' > /dev/null
bun $here/shape.ts $W/golden/ledger.db $W/results/shape.json
bun $here/bench.ts $W ${=PARTS:-floor start idle calls sequences held cli writes digests explain}
if [[ -n ${GROW:-} ]]; then
  # At 100x a command that loads the whole ledger would take about 13 GB of memory: left out there, fitted from 1x, 3x and 10x.
  for f in 3:3 10:10 100:10; do
    only=""; [[ $f != 100:* ]] || only='^(query:|schema|units|table-|batches|sessions-|step-roots|plans|question$|unit-|project-resolve|event|doc-|run-|receipt-record|hand-back)(?!open)'
    s=$W/tmp/grown.db; rm -f $s $s-wal $s-shm; cp -c $W/golden/ledger.db $s
    bun $here/grow.ts $s ${f%:*} ${f#*:}
    ORCH_STORE=$s ORCH_LABEL=${f%:*}x ORCH_CALLS=5 ORCH_N=3 ORCH_ONLY=$only bun $here/bench.ts $W start calls cli
  done
fi
