#!/bin/sh
# run.sh: the Linux verification runner (VERIFY-RUNNER). Lives at ~/.cache/ergo-verify/bin/run.sh on the
# runner box; trigger.sh sends a fresh copy (with backlog.sh, steps.txt and void.txt) on every call.
#
#   sh run.sh enqueue <hash>               put the hash in the one queue slot (a newer hash replaces a queued
#                                          one, never the running one) and start the runner unit; returns at once
#   sh run.sh loop                         the runner: one run at a time; takes the queued hash, runs it, repeats;
#                                          with nothing queued, runs one backlog item (backlog.sh) and looks again
#   sh run.sh run <hash> [STEPS] [NAME]    run one hash now, in the foreground: results in out/NAME (default the hash)
#   sh run.sh trim                         bound what the runner keeps (every run's end does it too): empty tmp/,
#                                          and clean the Go build cache when it is over ERGO_VERIFY_GOCACHE_MAX_KB
#   sh run.sh --self-test                  run every self_test_*.sh beside it (shell tests, no Go needed)
#
# Everything stays under ~/.cache/ergo-verify: a mirror of origin (mirror.git, fetched from GitHub), a fresh
# shared clone of it at the hash per run (src/), Go caches, scratch. A run executes every step of STEPS (default:
# bin/steps.txt, which trigger.sh installs, else the hash's scripts/verify-runner/steps.txt) in its own systemd scope with the step's memory
# bound and timeout, tracked files restored before each. A step line "@tests PKG TIMEOUT MEMORY" becomes one step per
# test of PKG ("PKG:TestName"), run from the test binary SCRATCH/tests/<pkg>.test that an earlier step builds. A step
# line "@when PATHS NAME TIMEOUT MEMORY COMMAND" runs only when a file under one of PATHS (comma-separated) changed
# since the last verified main, or no main was verified yet; else its result is "skipped", never green.
#
# out/NAME: steps.txt ("STATUS SECONDSs NAME COMMAND"; STATUS the exit code, "void" for a step a void.txt
# row names at a hash that lacks the row's fix, or "skipped" for a @when step whose inputs did not change),
# skipped.txt (the skipped steps and why), counts.txt ("NAME exit E fail F panic P", F and P counted
# from the step's own log: lines starting "--- FAIL" and "panic:"), load.txt, host.txt, logs/NN-NAME.log,
# fails.txt (every "--- FAIL", "panic:" and "FAILED" line of each red step's log), void.txt (the void steps
# and why) and, only once every step has ended, summary.txt ("steps N green G red R void V skipped S").
# A run its runner did not outlive holds "cut" (written by the signal trap, or by the next enqueue or loop
# after a power loss) and never a summary; the hash is requeued and the rerun keeps it as out/NAME.cut-<time>.
# A STOP file in ~/.cache/ergo-verify stops the loop between runs.
set -u
# bound.sh (scripts/bound) bounds each command's memory: beside this file where trigger.sh installs it, else in
# the checkout's scripts/bound. Without it nothing runs: no command runs unbounded.
BD=$(cd "$(dirname "$0")" && pwd)
BOUND=$BD/bound.sh
[ -f "$BOUND" ] || BOUND=$BD/../bound/bound.sh
[ -f "$BOUND" ] || { echo "run.sh: no bound.sh at $BD/bound.sh or $BD/../bound/bound.sh" >&2; exit 1; }
V=${ERGO_VERIFY_HOME:-$HOME/.cache/ergo-verify}
ORIGIN=${ERGO_VERIFY_ORIGIN:-https://github.com/cevr/ergo.git}
M="$V/mirror.git"
UNIT=ergo-verify-runner
Q="$V/queue"; RUNNING="$V/running"; RL="$V/runner.lock"
stamp() { date -u +%Y-%m-%dT%H:%M:%SZ; }
alive() { [ -n "$1" ] && kill -0 "$1" 2>/dev/null; }
ishash() { echo "$1" | grep -Eq '^[0-9a-f]{40}$'; }

goenv() {
	unset GOMEMLIMIT
	mkdir -p "$V/tmp" "$V/gocache" "$V/gopath" "$V/gate"
	export GOCACHE="$V/gocache" GOPATH="$V/gopath" GOMODCACHE="$V/gopath/pkg/mod" GOTMPDIR="$V/tmp" TMPDIR="$V/tmp" \
		ERGO_GATE_CACHE="$V/gate" GOTELEMETRY=off GOTOOLCHAIN=local ERGO_FALLBACK=off
	: "${GOMAXPROCS:=16}"; export GOMAXPROCS
	export PATH="/usr/local/go/bin:$HOME/go/bin:$HOME/.bun/bin:/usr/local/bin:/usr/bin:/bin"
}

# voidwhy NAME: the reason a void.txt row gives for NAME at $H, when $H lacks the row's fix ("none": no fix yet).
voidwhy() {
	[ -f "$VOIDS" ] || return 1
	while IFS= read -r v; do
		case "$v" in '' | '#'*) continue ;; esac
		pat=${v%% *}; rest=${v#* }; fix=${rest%% *}; why=${rest#* }
		case "$1" in $pat) ;; *) continue ;; esac
		if [ "$fix" != none ] && git -C "$SRC" merge-base --is-ancestor "$fix" "$H" 2>/dev/null; then continue; fi
		echo "$why (fix: $fix)"; return 0
	done < "$VOIDS"
	return 1
}

# unchanged PATHS: say why a "@when PATHS" step is skipped at $H: no file under any of PATHS (comma-separated)
# changed since the last verified main. Fails (the step runs) when no main was verified yet, that main is not in
# the mirror, or a path changed.
unchanged() {
	last=$(cat "$V/last-verified" 2>/dev/null) || return 1
	ishash "$last" && [ "$last" != "$H" ] || return 1
	git -C "$SRC" cat-file -e "$last^{commit}" 2>/dev/null || return 1
	# shellcheck disable=SC2046
	git -C "$SRC" diff --quiet "$last" "$H" -- $(echo "$1" | tr ',' ' ') || return 1
	echo "inputs unchanged: nothing under $1 changed since the last verified main $last"
}

# step NN NAME TIMEOUT MEMORY COMMAND [DIR]: one bounded step in a bound of a unique name (bound.sh).
step() {
	n=$1 name=$2 tmo=$3 mem=$4 cmd=$5 dir=${6:-$SRC}
	slug=$(echo "$name" | tr -c 'A-Za-z0-9._\n-' '_')
	log="$O/logs/$n-$slug.log"; s=$(date +%s)
	echo "$(stamp) $name: $cmd" > "$log"
	git -C "$SRC" checkout -q -f --detach "$H" >> "$log" 2>&1
	STEP="${ERGO_VERIFY_STEP_PREFIX:-ergo-verify-step}-$$-$n-$(date +%s%N)"
	(cd "$dir" && SCRATCH="$SCR" HASH="$H" exec sh "$BOUND" run -n "$STEP" "$mem" -- \
		nice -n "${ERGO_VERIFY_NICE:-10}" timeout -k 30 "$tmo" sh -c "$cmd") < /dev/null >> "$log" 2>&1 &
	# wait returns at once on a trapped signal, so a stopped runner cuts the run here.
	wait $!
	rc=$?
	sh "$BOUND" stop "$STEP"
	STEP=
	e=$(( $(date +%s) - s ))
	[ $rc -eq 124 ] && [ $e -ge "$tmo" ] && echo "run.sh: timeout $tmo s passed" >> "$log"
	f=$(tail -n +2 "$log" | grep -c '^--- FAIL'); p=$(tail -n +2 "$log" | grep -c '^panic:')
	echo "$name exit $rc fail $f panic $p" >> "$O/counts.txt"
	st=$rc
	if why=$(voidwhy "$name"); then st=void; echo "$name void: $why" >> "$O/void.txt"; fi
	echo "$st ${e}s $name $cmd" >> "$O/steps.txt"
	echo "$name $(cut -d' ' -f1-3 /proc/loadavg)" >> "$O/load.txt"
	if [ $rc -ne 0 ] && [ "$st" != void ]; then
		{
			echo "--- $name (exit $rc, ${e}s, fail $f panic $p) log logs/$n-$slug.log"
			# The log's first line is the step's own command: not a finding.
			if tail -n +2 "$log" | grep -Eq -- '--- FAIL|panic:|FAILED'; then
				tail -n +2 "$log" | grep -E -- '--- FAIL|panic:|FAILED' | cut -c1-400
			else
				echo "(no --- FAIL, panic: or FAILED line; the log's last 25 lines)"
				tail -25 "$log" | cut -c1-400
			fi
		} >> "$O/fails.txt"
	fi
}

# record NAME RC SECONDS: a runner-side step (fetch, checkout) in the same files.
record() {
	echo "$2 $3s $1" >> "$O/steps.txt"
	[ "$2" -ne 0 ] && { echo "--- $1 (exit $2)"; tail -25 "$O/logs/00-$1.log" | cut -c1-400; } >> "$O/fails.txt"
	return "$2"
}

# cutrun WHY: the signal trap; the run ends without a summary, the step's scope is stopped, the hash requeued.
cutrun() {
	[ -n "${STEP:-}" ] && sh "$BOUND" stop "$STEP"
	# The gate puts its checks in scopes of its own: stop those whose processes run in this checkout.
	for u in $(systemctl --user list-units --no-legend --plain 'ergo-gate-*.scope' 2>/dev/null | cut -d' ' -f1); do
		cg=$(systemctl --user show -p ControlGroup --value "$u")
		for p in $(cat /sys/fs/cgroup$cg/cgroup.procs /sys/fs/cgroup$cg/*/cgroup.procs 2>/dev/null); do
			case "$(readlink /proc/$p/cwd)" in "$SRC"*) systemctl --user stop "$u"; break ;; esac
		done
	done
	echo "cut: $1 at $(stamp); steps ended: $(grep -c . "$O/steps.txt" 2>/dev/null)" > "$O/cut"
	echo "$(stamp) cut $H: $1" >> "$V/runner.out"
	if [ "$NAME" = "$H" ] && [ ! -f "$Q" ]; then printf '%s\n' "$H" > "$Q.$$" && mv -f "$Q.$$" "$Q"; fi
	rm -f "$RUNNING"; rm -rf "$RL"
	exit 143
}

run_hash() {
	H=$1 STEPS=${2:-} NAME=${3:-$1}
	O="$V/out/$NAME" SRC="$V/src/$NAME" SCR="$V/scratch/$NAME" STEP=
	goenv
	[ -f "$O/cut" ] && mv "$O" "$O.cut-$(date -u +%Y%m%dT%H%M%SZ)"
	rm -rf "$O" "$SRC" "$SCR"
	mkdir -p "$O/logs" "$SCR/tests" "$V/src"
	: > "$O/steps.txt"; : > "$O/fails.txt"; : > "$O/load.txt"; : > "$O/counts.txt"
	trap 'cutrun "signal TERM"' TERM; trap 'cutrun "signal INT"' INT; trap 'cutrun "signal HUP"' HUP
	{ echo "head $H"; echo "start $(stamp)"; uname -srm; go version; gcc --version | head -1; ld --version | head -1
	  echo "nproc $(nproc) GOMAXPROCS $GOMAXPROCS load $(cat /proc/loadavg)"; } > "$O/host.txt" 2>&1
	s=$(date +%s)
	{
		[ -d "$M" ] || git clone -q --mirror "$ORIGIN" "$M"
		git -C "$M" cat-file -e "$H^{commit}" 2>/dev/null || timeout 600 git -C "$M" fetch -q --prune origin
		git -C "$M" cat-file -e "$H^{commit}"
	} > "$O/logs/00-fetch.log" 2>&1
	record fetch $? $(( $(date +%s) - s )) || { finish; return; }
	s=$(date +%s)
	{ git clone -q --shared --no-checkout "$M" "$SRC" && git -C "$SRC" checkout -q --detach "$H"; } > "$O/logs/00-checkout.log" 2>&1
	record checkout $? $(( $(date +%s) - s )) || { finish; return; }
	# The installed list (trigger.sh puts the hash's own there, or --from REV's) rules; a box with none takes the hash's.
	[ -n "$STEPS" ] || { STEPS="$V/bin/steps.txt"; [ -f "$STEPS" ] || STEPS="$SRC/scripts/verify-runner/steps.txt"; }
	VOIDS="$(dirname "$STEPS")/void.txt"; [ -f "$VOIDS" ] || VOIDS="$V/bin/void.txt"
	echo "steps $STEPS voids $VOIDS" >> "$O/host.txt"
	i=0
	# The step list is read on fd 3, so a step never reads it.
	while IFS= read -r line <&3; do
		case "$line" in '' | '#'*) continue ;; esac
		set -f; set -- $line; set +f
		if [ "$1" = @tests ]; then
			pkg=$2 ttmo=$3 tmem=$4 bin="$SCR/tests/$(echo "$2" | tr -c 'A-Za-z0-9\n' '_').test"
			if [ ! -x "$bin" ]; then
				i=$(( i + 1 ))
				step "$(printf %03d $i)" "$pkg:build" 1800 8G "go test -c -o '$bin' $pkg"
			fi
			for t in $(cd "$SRC/$pkg" && "$bin" -test.list '.*' 2>/dev/null | grep '^Test'); do
				i=$(( i + 1 ))
				step "$(printf %03d $i)" "$pkg:$t" "$ttmo" "$tmem" \
					"ERGO_TEST_CLI=$SRC/bin/ergo ERGO_TEST_SELF_CLI=$SCR/ergo-self '$bin' -test.count=1 -test.timeout ${ttmo}s -test.v -test.run '^$t\$'" "$SRC/$pkg"
			done
			continue
		fi
		i=$(( i + 1 ))
		if [ "$1" = @when ]; then
			paths=$2
			line=${line#"$1 $2 "}
			set -f; set -- $line; set +f
			if why=$(unchanged "$paths"); then
				echo "skipped 0s $1 ${line#"$1 $2 $3 "}" >> "$O/steps.txt"
				echo "$1 skipped: $why" >> "$O/skipped.txt"
				continue
			fi
		fi
		name=$1 tmo=$2 mem=$3
		cmd=${line#"$1 $2 $3 "}
		step "$(printf %03d $i)" "$name" "$tmo" "$mem" "$cmd"
	done 3< "$STEPS"
	finish
}

finish() {
	trap - TERM INT HUP
	t=$(grep -c . "$O/steps.txt"); g=$(grep -c '^0 ' "$O/steps.txt"); vd=$(grep -c '^void ' "$O/steps.txt")
	sk=$(grep -c '^skipped ' "$O/steps.txt")
	echo "end $(stamp) load $(cat /proc/loadavg)" >> "$O/host.txt"
	echo "steps $t green $g red $(( t - g - vd - sk )) void $vd skipped $sk" > "$O/summary.txt"
	stamp > "$O/done"
	# The checkouts of other ended runs go; a run still going (no done file) keeps its own.
	for d in "$V"/src/* "$V"/scratch/*; do
		[ -d "$d" ] && [ "${d##*/}" != "$NAME" ] && [ -f "$V/out/${d##*/}/done" ] && rm -rf "$d"
	done
	trim
	return 0
}

# trim: what the runner keeps stays bounded. Every child of $V/tmp goes (the folder stays), and the Go build cache
# is cleaned with go clean -cache when du puts it over ERGO_VERIFY_GOCACHE_MAX_KB (default 83886080, 80 GiB).
# Nothing goes while another runner holds the lock: its steps use both. finish calls it once a run is done; a cut
# run's leftovers go at the next run's end. Refuses a V that is not an absolute path below /.
trim() {
	case "$V" in /*[!/]*) ;; *) echo "trim: refused: the runner's home must be an absolute path below / (it is '$V')" >&2; return 2 ;; esac
	lp=$(cat "$RL/pid" 2>/dev/null) && [ "$lp" != $$ ] && alive "$lp" && { echo "trim: skipped: runner $lp holds $RL"; return 0; }
	goenv
	find "$V/tmp" -mindepth 1 -maxdepth 1 -exec rm -rf {} + 2>/dev/null
	# A test can leave a read-only tree (a module cache) that rm cannot enter: make it writable, then again.
	if [ -n "$(ls -A "$V/tmp")" ]; then
		find "$V/tmp" -mindepth 1 -maxdepth 1 -exec chmod -R u+w {} +
		find "$V/tmp" -mindepth 1 -maxdepth 1 -exec rm -rf {} +
	fi
	max=${ERGO_VERIFY_GOCACHE_MAX_KB:-83886080}
	kb=$(du -sk "$V/gocache" | cut -f1)
	if [ "$kb" -gt "$max" ]; then
		(cd "$V" && go clean -cache) && echo "$(stamp) trim: gocache was $kb KB (cap $max KB): cleaned"
	fi
	return 0
}

# recover: a run whose runner is gone without its trap (a power loss, a kill -9) is marked cut, never green or
# red, and the hash goes back in the queue slot unless a newer one waits there.
recover() {
	rh=$(cat "$RUNNING" 2>/dev/null) || return 0
	alive "$(cat "$RL/pid" 2>/dev/null)" && return 0
	[ -f "$V/out/$rh/summary.txt" ] || [ -f "$V/out/$rh/cut" ] || {
		echo "cut: the runner ended before the run did (found $(stamp)); steps ended: $(grep -c . "$V/out/$rh/steps.txt" 2>/dev/null)" > "$V/out/$rh/cut"
		echo "$(stamp) cut $rh: requeued" >> "$V/runner.out"
		[ -f "$Q" ] || { printf '%s\n' "$rh" > "$Q.$$" && mv -f "$Q.$$" "$Q"; }
	}
	rm -f "$RUNNING"; rm -rf "$RL"
}

take_lock() {
	if mkdir "$RL" 2>/dev/null; then echo $$ > "$RL/pid"; return 0; fi
	alive "$(cat "$RL/pid" 2>/dev/null)" && return 1
	rm -rf "$RL"; mkdir "$RL" 2>/dev/null || return 1; echo $$ > "$RL/pid"
}

loop() {
	recover
	take_lock || exit 0
	while :; do
		[ -f "$V/STOP" ] && { echo "$(stamp) STOP present: runner exits, queue kept"; break; }
		if mv -f "$Q" "$RUNNING" 2>/dev/null; then
			h=$(cat "$RUNNING")
			echo "$(stamp) start $h"
			run_hash "$h"
			echo "$(stamp) done $h: $(cat "$V/out/$h/summary.txt")"
			echo "$h" > "$V/last-verified"
			rm -f "$RUNNING"
			continue
		fi
		[ -f "$V/last-verified" ] || break
		# A stopped runner stops the backlog item's scope too; the item stays first in the list.
		trap 'sh "$BOUND" stop ergo-verify-backlog; rm -rf "$RL"; exit 143' TERM INT HUP
		sh "$V/bin/backlog.sh" next "$(cat "$V/last-verified")" &
		wait $!
		brc=$?
		trap - TERM INT HUP
		[ $brc -eq 0 ] || break
	done
	rm -rf "$RL"
}

enqueue() {
	h=$1
	recover
	[ "$(cat "$RUNNING" 2>/dev/null)" = "$h" ] && alive "$(cat "$RL/pid" 2>/dev/null)" && { echo "hel: $h is running"; return 0; }
	[ -f "$V/out/$h/done" ] && { echo "hel: $h verified already ($(cat "$V/out/$h/summary.txt"))"; return 0; }
	old=$(cat "$Q" 2>/dev/null || true)
	printf '%s\n' "$h" > "$Q.$$" && mv -f "$Q.$$" "$Q"
	[ -n "$old" ] && [ "$old" != "$h" ] && echo "$(stamp) queue: $h replaces queued $old" >> "$V/runner.out"
	if systemctl --user is-active -q "$UNIT"; then
		echo "hel: queued $h (running: $(cat "$RUNNING" 2>/dev/null || echo backlog))"
	else
		systemctl --user reset-failed "$UNIT" 2>/dev/null
		systemd-run --user -q --unit="$UNIT" --collect -p KillMode=mixed -p StandardOutput="append:$V/runner.out" \
			-p StandardError="append:$V/runner.out" sh "$V/bin/run.sh" loop && echo "hel: started $h (unit $UNIT)"
	fi
}

mkdir -p "$V/bin" "$V/out"
case "${1:-}" in
enqueue) ishash "${2:-}" || { echo "usage: sh run.sh enqueue <40-hex hash>" >&2; exit 2; }; enqueue "$2" ;;
loop) loop ;;
run) ishash "${2:-}" || { echo "usage: sh run.sh run <40-hex hash> [STEPS] [NAME]" >&2; exit 2; }; run_hash "$2" "${3:-}" "${4:-}"; cat "$O/summary.txt" ;;
trim) trim ;;
--self-test)
	rc=0
	for s in "$BD"/self_test_*.sh; do
		[ -f "$s" ] || continue
		sh "$s" || { echo "run.sh: self-test failed: ${s##*/}" >&2; rc=1; }
	done
	exit "$rc"
	;;
*) echo "usage: sh run.sh enqueue <hash> | loop | run <hash> [STEPS] [NAME] | trim | --self-test" >&2; exit 2 ;;
esac
