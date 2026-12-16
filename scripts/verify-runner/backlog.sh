#!/bin/sh
# backlog.sh: the runner's owed work between landings (VERIFY-RUNNER), at the lowest priority (nice 19).
#
#   sh backlog.sh next <hash>   run the next item of backlog/items.txt at <hash> (the newest verified main: a list
#                               begun at an older main goes on at the newer one, its done items done); when the file
#                               is missing or empty, first fill it at <hash>. Exit 1 when every item of the current
#                               list is done (the loop then stops until the next landing).
#   sh backlog.sh init <hash>   (re)fill the list at <hash>, in this order (the orchestrator's, 2026-12-03):
#                               1 agree:  whole-corpus agreement, the laws of std/... and compiler/... on nb2
#                                         (compiler/nb2/nb2laws-full.sh); nb2agree and nb2order are steps of every run
#                               2 laws:   the laws sweep, bin/ergo test of each std, modules and examples folder and of
#                                         compiler/...
#                               3 mutants: first "go run ./scripts/mutants -measure" (the coverage store a fresh host
#                                         lacks), then each package ledger: "go run ./scripts/mutants PKG" when a row
#                                         names a .go file, else "bin/ergo-self verify mutants --fresh ./PKG", the
#                                         most recently changed first
#                               4 (the conversion sites, once checked conversion is on main: not yet)
#                               5 floor:, budget: the counted floors (scripts/checkfloor, scripts/dodfloor -measure)
#                                         and the size budgets (internal/sizes/cmd/sizes)
#
# Items run in backlog/src, a shared clone of run.sh's mirror at the list's hash with bin/ergo built, with OUT set
# to a scratch folder of their own (out/backlog/<hash>/scratch/<item>). Each item's log is
# out/backlog/<hash>/logs/<item>.log; results.txt gets "EXIT SECONDSs ITEM: RESULT", where RESULT is the
# mutants tool's judged, killed and survived lines (or the log's last line); done.txt lists finished items.
#
# Each item runs in one scope of the fixed name ERGO_BACKLOG_UNIT (default ergo-verify-backlog, which
# run.sh stops by name when the runner stops), bounded by ERGO_BACKLOG_MEMORY_MAX (default 32G). The
# scope is stopped before and after the item and collected when it ends, so an item that leaves a
# process behind, or is killed for memory, does not refuse the name to the next item.
set -u
# bound.sh (scripts/bound) bounds each command's memory: beside this file where trigger.sh installs it, else in
# the checkout's scripts/bound. Without it nothing runs: no command runs unbounded.
BD=$(cd "$(dirname "$0")" && pwd)
BOUND=$BD/bound.sh
[ -f "$BOUND" ] || BOUND=$BD/../bound/bound.sh
[ -f "$BOUND" ] || { echo "backlog.sh: no bound.sh at $BD/bound.sh or $BD/../bound/bound.sh" >&2; exit 1; }
V=${ERGO_VERIFY_HOME:-$HOME/.cache/ergo-verify}
M="$V/mirror.git"
B="$V/backlog"; ITEMS="$B/items.txt"; SRC="$B/src"
U=${ERGO_BACKLOG_UNIT:-ergo-verify-backlog}
MEM=${ERGO_BACKLOG_MEMORY_MAX:-32G}
stamp() { date -u +%Y-%m-%dT%H:%M:%SZ; }

goenv() {
	unset GOMEMLIMIT
	mkdir -p "$V/tmp" "$V/gocache" "$V/gopath"
	export GOCACHE="$V/gocache" GOPATH="$V/gopath" GOMODCACHE="$V/gopath/pkg/mod" GOTMPDIR="$V/tmp" TMPDIR="$V/tmp" \
		GOTELEMETRY=off GOTOOLCHAIN=local ERGO_FALLBACK=off
	: "${GOMAXPROCS:=16}"; export GOMAXPROCS
	export PATH="/usr/local/go/bin:$HOME/go/bin:$HOME/.bun/bin:/usr/local/bin:/usr/bin:/bin"
}

# checkout <hash>: backlog/src at the hash with bin/ergo built.
checkout() {
	[ "$(git -C "$SRC" rev-parse HEAD 2>/dev/null)" = "$1" ] && [ -x "$SRC/bin/ergo" ] && [ -x "$SRC/bin/ergo-self" ] && return 0
	rm -rf "$SRC"
	git clone -q --shared --no-checkout "$M" "$SRC" && git -C "$SRC" checkout -q --detach "$1" \
		&& (cd "$SRC" && nice -n 19 sh scripts/build-ergo.sh)
}

init() {
	h=$1
	goenv
	mkdir -p "$B"
	checkout "$h" || { echo "backlog: checkout $h failed" >&2; return 2; }
	{
		echo 'agree:nb2laws-full sh compiler/nb2/nb2laws-full.sh "$OUT"'
		for p in "$SRC"/std/*/ "$SRC"/modules/*/ "$SRC"/examples/*/; do
			d=${p#"$SRC"/}
			[ -d "$p" ] && echo "laws:${d%/} bin/ergo test ./${d}..."
		done
		echo "laws:compiler cd compiler && ../bin/ergo test ./..."
		echo "mutants-measure go run ./scripts/mutants -measure"
		for l in $(git -C "$SRC" ls-files '*testdata/mutants.json'); do
			p=${l%/testdata/mutants.json}
			case "$p" in */testdata/*) continue ;; esac
			if grep -Eq '"file"[[:space:]]*:[[:space:]]*"[^"]*\.go"' "$SRC/$l"; then
				echo "$(git -C "$SRC" log -1 --format=%ct "$h" -- "$p") $p go run ./scripts/mutants $p"
			else
				echo "$(git -C "$SRC" log -1 --format=%ct "$h" -- "$p") $p bin/ergo-self verify mutants --fresh ./$p"
			fi
		done | sort -k1,1nr -k2,2 | while read -r _ p cmd; do echo "mutants:$p $cmd"; done
		echo "floor:checkfloor go run ./scripts/checkfloor -rounds 5 -sizes 200,400,800"
		echo "floor:dodfloor go run ./scripts/dodfloor -measure -ergo bin/ergo"
		echo "budget:sizes go run ./internal/sizes/cmd/sizes"
	} > "$ITEMS.new" && mv -f "$ITEMS.new" "$ITEMS"
	echo "$h" > "$B/hash"
	: > "$B/done.txt"
	echo "backlog: $(grep -c . "$ITEMS") items at $h"
}

# stopitem stops the item's bound (bound.sh stop): an item can leave a process behind (even one that
# ignores SIGTERM), which keeps the bound alive after the item's command ends; SIGKILL first, then
# the bound is removed. Quiet when the bound is not there.
stopitem() {
	sh "$BOUND" stop "$U"
}

# startitem runs the item in the bound of the fixed name (bound.sh run -n): a user-manager scope
# reset when it ended failed and collected when it ends, or a child cgroup of the runner's own, so
# a failed item does not refuse the fixed name to the next one.
startitem() {
	sh "$BOUND" run -n "$U" "$MEM" -- \
		nice -n 19 timeout -k 30 ${ERGO_BACKLOG_TIMEOUT:-7200} sh -c "$1"
}

next() {
	goenv
	[ -s "$ITEMS" ] || { [ -f "$B/hash" ] && [ "$(cat "$B/hash")" = "$1" ] && return 1; init "$1" || return 1; }
	if [ "$(cat "$B/hash" 2>/dev/null)" != "$1" ]; then
		echo "$(stamp) backlog: $(grep -c . "$ITEMS") items left move from $(cat "$B/hash" 2>/dev/null) to $1"
		echo "$1" > "$B/hash"
	fi
	h=$1
	line=$(head -1 "$ITEMS")
	item=${line%% *} cmd=${line#* }
	O="$V/out/backlog/$h"; mkdir -p "$O/logs"
	slug=$(echo "$item" | tr -c 'A-Za-z0-9._-' '_')
	log="$O/logs/$slug.log"
	checkout "$h" > "$log" 2>&1 || { echo "backlog: checkout $h failed" >> "$log"; return 1; }
	git -C "$SRC" checkout -q -f --detach "$h"
	echo "$(stamp) $item: $cmd" >> "$log"
	s=$(date +%s)
	mkdir -p "$O/scratch/$slug"
	stopitem
	(cd "$SRC" && OUT="$O/scratch/$slug" startitem "$cmd") < /dev/null >> "$log" 2>&1
	rc=$?
	stopitem
	e=$(( $(date +%s) - s ))
	res=$(grep -Ei 'judged|killed|survived' "$log" | tail -3 | tr '\n' ' ' | cut -c1-400)
	[ -n "$res" ] || res=$(tail -1 "$log" | cut -c1-300)
	[ $rc -eq 124 ] && res="timeout; $res"
	echo "$rc ${e}s $item: $res" >> "$O/results.txt"
	echo "$item" >> "$B/done.txt"
	grep -vxF "$line" "$ITEMS" > "$ITEMS.new"; mv -f "$ITEMS.new" "$ITEMS"
	echo "$(stamp) backlog $item exit $rc ${e}s; $(grep -c . "$ITEMS") left"
	return 0
}

case "${1:-}" in
next) next "${2:?usage: backlog.sh next <hash>}" ;;
init) init "${2:?usage: backlog.sh init <hash>}" ;;
*) echo "usage: sh backlog.sh next <hash> | init <hash>" >&2; exit 2 ;;
esac
