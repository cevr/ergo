#!/bin/sh
# run.sh: the Linux verification runner (VERIFY-RUNNER). Lives at ~/.cache/ergo-verify/bin/run.sh on the
# runner box; trigger.sh sends a fresh copy (with backlog.sh and steps.txt) on every call.
#
#   sh run.sh enqueue <hash>               put the hash in the one queue slot (a newer hash replaces a queued
#                                          one, never the running one) and start the runner unit; returns at once
#   sh run.sh loop                         the runner: one run at a time; takes the queued hash, runs it, repeats;
#                                          with nothing queued, runs one backlog item (backlog.sh) and looks again
#   sh run.sh run <hash> [STEPS] [NAME]    run one hash now, in the foreground: results in out/NAME (default the hash)
#
# A run: fetch origin in the clone, a fresh shared clone of it at the hash under src/, bin/ergo built by the
# build-ergo step, then every step of STEPS (default: the hash's scripts/verify-runner/steps.txt, else bin/steps.txt)
# in its own systemd scope with the step's memory bound and timeout, tracked files restored before each.
# out/NAME holds steps.txt ("EXIT SECONDSs NAME COMMAND" per step), load.txt, host.txt, logs/NN-NAME.log,
# fails.txt (every "--- FAIL", "panic:" and "FAILED" line of each red step's log) and, only once every step
# has ended, summary.txt ("steps N green G red R"). A run its runner did not outlive holds "cut" instead, is requeued,
# and its folder is kept as out/<hash>.cut-<time> when the rerun starts. A STOP file in ~/.cache/ergo-verify stops the loop between runs.
set -u
V=${ERGO_VERIFY_HOME:-$HOME/.cache/ergo-verify}
REPO=${ERGO_VERIFY_REPO:-$HOME/Developer/personal/ergo}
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

# step NN NAME TIMEOUT MEMORY COMMAND: one bounded step; appends to steps.txt, load.txt and fails.txt.
step() {
	n=$1 name=$2 tmo=$3 mem=$4 cmd=$5
	log="$O/logs/$n-$name.log"; s=$(date +%s)
	echo "$(stamp) $name: $cmd" > "$log"
	git -C "$SRC" checkout -q -f --detach "$H" >> "$log" 2>&1
	(cd "$SRC" && SCRATCH="$SCR" HASH="$H" systemd-run --user --scope -q -p MemoryMax="$mem" -p MemorySwapMax=0 -- \
		nice -n "${ERGO_VERIFY_NICE:-10}" timeout -k 30 "$tmo" sh -c "$cmd") < /dev/null >> "$log" 2>&1
	rc=$?
	e=$(( $(date +%s) - s ))
	[ $rc -eq 124 ] && echo "run.sh: timeout $tmo s passed" >> "$log"
	echo "$rc ${e}s $name $cmd" >> "$O/steps.txt"
	echo "$name $(cut -d' ' -f1-3 /proc/loadavg)" >> "$O/load.txt"
	if [ $rc -ne 0 ]; then
		{
			echo "--- $name (exit $rc, ${e}s) log logs/$n-$name.log"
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

run_hash() {
	H=$1 STEPS=${2:-} NAME=${3:-$1}
	O="$V/out/$NAME" SRC="$V/src/$NAME" SCR="$V/scratch/$NAME"
	goenv
	# A cut run's folder stays, renamed, beside the rerun.
	[ -f "$O/cut" ] && mv "$O" "$O.cut-$(date -u +%Y%m%dT%H%M%SZ)"
	rm -rf "$O" "$SRC" "$SCR"
	mkdir -p "$O/logs" "$SCR" "$V/src"
	: > "$O/steps.txt"; : > "$O/fails.txt"; : > "$O/load.txt"
	{ echo "head $H"; echo "start $(stamp)"; uname -srm; go version; echo "nproc $(nproc) GOMAXPROCS $GOMAXPROCS load $(cat /proc/loadavg)"; } > "$O/host.txt"
	s=$(date +%s)
	{ git -C "$REPO" cat-file -e "$H^{commit}" 2>/dev/null || timeout 600 git -C "$REPO" fetch -q origin; } > "$O/logs/00-fetch.log" 2>&1
	git -C "$REPO" cat-file -e "$H^{commit}" >> "$O/logs/00-fetch.log" 2>&1
	record fetch $? $(( $(date +%s) - s )) || { finish; return; }
	s=$(date +%s)
	{ git clone -q --shared --no-checkout "$REPO" "$SRC" && git -C "$SRC" checkout -q --detach "$H"; } > "$O/logs/00-checkout.log" 2>&1
	record checkout $? $(( $(date +%s) - s )) || { finish; return; }
	[ -n "$STEPS" ] || { STEPS="$SRC/scripts/verify-runner/steps.txt"; [ -f "$STEPS" ] || STEPS="$V/bin/steps.txt"; }
	echo "steps $STEPS" >> "$O/host.txt"
	i=0
	# The step list is read on fd 3, so a step never reads it.
	while IFS= read -r line <&3; do
		case "$line" in '' | '#'*) continue ;; esac
		i=$(( i + 1 ))
		set -f; set -- $line; set +f
		name=$1 tmo=$2 mem=$3
		cmd=${line#"$1 $2 $3 "}
		step "$(printf %02d $i)" "$name" "$tmo" "$mem" "$cmd"
	done 3< "$STEPS"
	finish
}

finish() {
	t=$(grep -c . "$O/steps.txt"); g=$(grep -c '^0 ' "$O/steps.txt")
	echo "end $(stamp) load $(cat /proc/loadavg)" >> "$O/host.txt"
	echo "steps $t green $g red $(( t - g ))" > "$O/summary.txt"
	stamp > "$O/done"
	# Only the newest checkout stays (the backlog keeps its own).
	for d in "$V"/src/* "$V"/scratch/*; do [ -d "$d" ] && [ "${d##*/}" != "$NAME" ] && rm -rf "$d"; done
	return 0
}

# recover: a run whose runner is gone (a reboot, a kill) is marked cut, never green or red: out/<hash>/cut
# names when it was found, and the hash goes back in the queue slot unless a newer one waits there.
recover() {
	h=$(cat "$RUNNING" 2>/dev/null) || return 0
	alive "$(cat "$RL/pid" 2>/dev/null)" && return 0
	[ -f "$V/out/$h/summary.txt" ] || {
		echo "cut: the runner ended before the run did (found $(stamp)); steps ended: $(grep -c . "$V/out/$h/steps.txt" 2>/dev/null)" > "$V/out/$h/cut"
		echo "$(stamp) cut $h: requeued" >> "$V/runner.out"
		[ -f "$Q" ] || { printf '%s\n' "$h" > "$Q.$$" && mv -f "$Q.$$" "$Q"; }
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
		sh "$V/bin/backlog.sh" next "$(cat "$V/last-verified")" || break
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
		systemd-run --user -q --unit="$UNIT" --collect -p StandardOutput="append:$V/runner.out" \
			-p StandardError="append:$V/runner.out" sh "$V/bin/run.sh" loop && echo "hel: started $h (unit $UNIT)"
	fi
}

mkdir -p "$V/bin" "$V/out"
case "${1:-}" in
enqueue) ishash "${2:-}" || { echo "usage: sh run.sh enqueue <40-hex hash>" >&2; exit 2; }; enqueue "$2" ;;
loop) loop ;;
run) ishash "${2:-}" || { echo "usage: sh run.sh run <40-hex hash> [STEPS] [NAME]" >&2; exit 2; }; run_hash "$2" "${3:-}" "${4:-}"; cat "$O/summary.txt" ;;
*) echo "usage: sh run.sh enqueue <hash> | loop | run <hash> [STEPS] [NAME]" >&2; exit 2 ;;
esac
