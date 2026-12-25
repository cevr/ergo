#!/bin/zsh
# copy-store.sh DEST: a consistent clone of the host's ledger (db, -wal) taken while no write is in flight.
# Reads the real files with cp -c and shasum only; never opens them with SQLite.
# The -shm is copied too, then dropped: SQLite rebuilds it from the -wal, and a live one names foreign locks.
set -eu
src=${ORCH_SRC:-$HOME/.local/state/orchestrate/ledger.db}; dest=$1; mkdir -p $dest
sums() { shasum -a 256 $1 $1-wal | awk '{print $1}' | tr '\n' ' '; }
for try in {1..20}; do
  a=$(sums $src)
  for x in '' -wal -shm; do rm -f $dest/ledger.db$x; cp -c $src$x $dest/ledger.db$x; done
  b=$(sums $src); c=$(sums $dest/ledger.db); sleep 0.5; d=$(sums $src)
  if [[ $a == $b && $b == $c && $c == $d ]]; then echo "stable on try $try"; rm -f $dest/ledger.db-shm; ls -l $dest; exit 0; fi
done
echo "no quiet moment in 20 tries" >&2; exit 1
