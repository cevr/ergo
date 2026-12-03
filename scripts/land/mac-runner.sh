#!/bin/sh
# 2026-12-02: the whole runner is niced and bounded (the Mac hit load 90 to 125 on 12 cores during a run).
renice -n 15 $$ >/dev/null 2>&1 || true
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-p=4"
: "${GOMAXPROCS:=4}"; export GOMAXPROCS
# The MacBook side of mac-after-landing.sh (MAC-WIRE). Lives at ~/.cache/ergo-verify/bin/after-landing.sh;
# the workbox sends a fresh copy on every call (source: scripts/land/mac-runner.sh), its first lines naming the workbox:
# ERGO_VERIFY_BOX (ssh name), ERGO_VERIFY_DEST (results folder there), ERGO_VERIFY_HUB (its main checkout).
#
#   sh after-landing.sh enqueue <full hash>   put the hash in the one queue slot (a newer hash replaces a
#                                            queued one, never the running one) and start the runner; returns at once
#   sh after-landing.sh run                  the runner: one at a time (runner.lock), takes the queued hash, fetches it,
#                                            runs bin/mac-quick.sh on it, then scripts/linked/background.sh in a scratch
#                                            copy, records that as one more line of out/<hash>/steps.txt, copies back; repeats
#                                            while a hash is queued.
# Everything stays in ~/.cache/ergo-verify. A STOP file there (see how.md) stops it between phases; the hash goes back in
# the slot unless a newer one is there.
set -u
V="$HOME/.cache/ergo-verify"
Q="$V/queue"; RUNNING="$V/running"; RL="$V/runner.lock"
BOX="${ERGO_VERIFY_BOX:-bite-workbox}"
DEST="${ERGO_VERIFY_DEST:-/home/exedev/.cache/baton/wf10/verdict-debt/mac}"
SELF="$V/bin/after-landing.sh"
export PATH="/opt/homebrew/bin:$HOME/.bun/bin:/usr/local/go/bin:/usr/bin:/bin:/usr/sbin:/sbin"
stamp() { date -u +%Y-%m-%dT%H:%M:%SZ; }
alive() { [ -n "$1" ] && kill -0 "$1" 2>/dev/null; }

runner_pid() { cat "$RL/pid" 2>/dev/null; }

take_runner_lock() {
	if mkdir "$RL" 2>/dev/null; then echo $$ > "$RL/pid"; return 0; fi
	p=$(runner_pid)
	if alive "$p"; then return 1; fi
	rm -rf "$RL"
	mkdir "$RL" 2>/dev/null || return 1
	echo $$ > "$RL/pid"
}

enqueue() {
	H=$1
	if [ "$(cat "$RUNNING" 2>/dev/null)" = "$H" ] && alive "$(runner_pid)"; then echo "mac: $H is running already"; return 0; fi
	if [ -f "$V/out/$H/after-landing.done" ]; then echo "mac: $H was verified already ($(cat "$V/out/$H/summary.txt" 2>/dev/null))"; return 0; fi
	old=$(cat "$Q" 2>/dev/null || true)
	printf '%s\n' "$H" > "$Q.$$" && mv -f "$Q.$$" "$Q"
	[ -n "$old" ] && [ "$old" != "$H" ] && echo "$(stamp) queue: $H replaces queued $old" >> "$V/runner.out"
	if alive "$(runner_pid)"; then
		echo "mac: queued $H (running: $(cat "$RUNNING" 2>/dev/null))"
	else
		nohup sh "$SELF" run >> "$V/runner.out" 2>&1 < /dev/null &
		echo "mac: started $H (runner pid $!)"
	fi
}

# bounded <seconds> <cmd...>: runs cmd in its own process group, stops the group past the bound (macOS has no timeout).
bounded() {
	perl -e '$t=shift; $p=fork; if(!$p){setpgrp(0,0); exec @ARGV or exit 127} $SIG{ALRM}=sub{print STDERR "bounded: $t s passed, stopping the group\n"; kill "TERM",-$p; sleep 15; kill "KILL",-$p}; alarm $t; while (waitpid($p,0) == -1 && $!{EINTR}) {} exit(($? & 127) ? 143 : ($? >> 8))' "$@"
}

stopped() { [ -f "$V/STOP" ]; }
requeue() { [ -f "$Q" ] || { printf '%s\n' "$1" > "$Q.$$" && mv -f "$Q.$$" "$Q"; }; }

copy_back() {
	ssh -o BatchMode=yes -o ConnectTimeout=10 "$BOX" "mkdir -p $DEST/$1" && rsync -a --timeout=120 --exclude mutants "$V/out/$1/" "$BOX:$DEST/$1/"
}

# The background regeneration check (STAGE0-FREEZE landing-steps.md section 3), in a scratch copy, with the Go
# caches, temp and HOME of mac-verify.ts (all inside ~/.cache/ergo-verify). It holds mac-verify's run.lock and
# quick-wants, so a mutants run yields to it as it does to quick.
background() {
	H=$1; O="$V/out/$H"; title="sh scripts/linked/background.sh (scratch copy at $H)"
	mkdir -p "$O/logs"; touch "$O/steps.txt" "$O/fails.txt"
	if grep -qF " $title" "$O/steps.txt"; then return 0; fi
	echo $$ > "$V/quick-wants"
	while :; do
		if stopped; then rm -f "$V/quick-wants"; return 3; fi
		if mkdir "$V/run.lock" 2>/dev/null; then printf '%s' $$ > "$V/run.lock/pid"; break; fi
		p=$(cat "$V/run.lock/pid" 2>/dev/null)
		alive "$p" || rm -rf "$V/run.lock"
		sleep 5
	done
	BG="$V/bg/$H"; rm -rf "$BG"; mkdir -p "$V/bg"
	log="$O/logs/background.log"; s=$(date +%s)
	{ git clone -q --shared "$V/ergo" "$BG" && git -C "$BG" checkout -q --detach "$H"; } > "$log" 2>&1
	rc=$?
	if [ $rc -eq 0 ]; then
		n=$(sysctl -n hw.ncpu); g=$(( n > 8 ? 4 : 2 ))
		(cd "$BG" && unset GOMEMLIMIT && export HOME="$V/home" GOPATH="$V/gopath" GOMODCACHE="$V/gopath/pkg/mod" GOCACHE="$V/gocache" \
			TMPDIR="$V/tmp" GOTMPDIR="$V/tmp" GOMAXPROCS=$g GOTELEMETRY=off GOTOOLCHAIN=local ERGO_FALLBACK=off \
			&& bounded 5400 sh scripts/linked/background.sh) >> "$log" 2>&1
		rc=$?
	fi
	e=$(( $(date +%s) - s ))
	echo "$rc ${e}s $title" >> "$O/steps.txt"
	[ $rc -ne 0 ] && { echo "--- $title (exit $rc)"; tail -25 "$log" | cut -c1-300; } >> "$O/fails.txt"
	rm -rf "$BG" "$V/run.lock"; rm -f "$V/quick-wants"
	t=$(grep -c . "$O/steps.txt"); gr=$(grep -c '^0 ' "$O/steps.txt")
	echo "steps $t green $gr red $(( t - gr ))" > "$O/summary.txt"
	return 0
}

run() {
	take_runner_lock || exit 0
	while :; do
		if stopped; then echo "$(stamp) STOP present: runner exits, queue kept"; break; fi
		if ! mv -f "$Q" "$RUNNING" 2>/dev/null; then
			rm -rf "$RL"
			# A hash queued between the check and the unlock: take it now.
			[ -f "$Q" ] && take_runner_lock && continue
			exit 0
		fi
		H=$(cat "$RUNNING")
		echo "$(stamp) start $H"
		git -C "$V/ergo" cat-file -e "$H^{commit}" 2>/dev/null || git -C "$V/ergo" fetch -q origin "$H" \
			|| git -C "$V/ergo" fetch -q "$BOX:${ERGO_VERIFY_HUB:-/home/exedev/Developer/personal/ergo}" "$H" || echo "$(stamp) fetch $H failed (quick records it)"
		zsh "$V/bin/mac-quick.sh" "$H" > "$V/quick-$H.out" 2>&1 < /dev/null
		qrc=$?
		echo "$(stamp) quick $H exit $qrc: $(cat "$V/out/$H/summary.txt" 2>/dev/null)"
		if [ $qrc -eq 3 ] || stopped; then requeue "$H"; rm -f "$RUNNING"; continue; fi
		background "$H"
		if [ $? -eq 3 ]; then requeue "$H"; rm -f "$RUNNING"; continue; fi
		copy_back "$H" || echo "$(stamp) copy back $H failed"
		date -u +%Y-%m-%dT%H:%M:%SZ > "$V/out/$H/after-landing.done"
		echo "$(stamp) done $H: $(cat "$V/out/$H/summary.txt")"
		rm -f "$RUNNING"
	done
	rm -rf "$RL"
}

case "${1:-}" in
enqueue)
	echo "${2:-}" | grep -Eq '^[0-9a-f]{40}$' || { echo "usage: sh after-landing.sh enqueue <full 40-hex hash>" >&2; exit 2; }
	mkdir -p "$V/bin"; enqueue "$2" ;;
run) run ;;
*) echo "usage: sh after-landing.sh enqueue <hash> | run" >&2; exit 2 ;;
esac
