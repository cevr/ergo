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
#   sh after-landing.sh trim                 bound what the runner keeps (every run's end does it too): empty tmp/,
#                                            keep newest 3 bin/ergo-self-*, remove copied out/<hash> older than 10,
#                                            and clean gocache when over ERGO_VERIFY_GOCACHE_MAX_KB (default 4 GiB).
# Everything stays in ~/.cache/ergo-verify. A STOP file there (see how.md) stops it between phases; the hash goes back in
# the slot unless a newer one is there.
set -u
V="${HOME:+${HOME%/}}/.cache/ergo-verify"
Q="$V/queue"; RUNNING="$V/running"; RL="$V/runner.lock"
BOX="${ERGO_VERIFY_BOX:-bite-workbox}"
DEST="${ERGO_VERIFY_DEST:-/home/exedev/.cache/baton/wf10/verdict-debt/mac}"
SELF="$V/bin/after-landing.sh"
export PATH="/opt/homebrew/bin:${HOME:-}/.bun/bin:/usr/local/go/bin:/usr/bin:/bin:/usr/sbin:/sbin${PATH:+:$PATH}"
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

# trim: bound what the runner keeps. Empties $V/tmp (folder stays); keeps the newest 3 bin/ergo-self-* by
# modification time (touching nothing else in bin/); of out/<hash> older than the newest 10, removes those
# carrying after-landing.copied along with quick-<hash>.out and bin-ergo-<hash>; cleans gocache when over
# ERGO_VERIFY_GOCACHE_MAX_KB (default 4194304, 4 GiB). Skips while another live runner holds runner.lock.
trim() {
	case "$V" in
	*/..|*/../*|*/) echo "trim: refused: the runner's home must be an absolute path below a user's .cache (it is '$V')" >&2; return 2 ;;
	/[!/]*/.cache/[!/]*) ;;
	*) echo "trim: refused: the runner's home must be an absolute path below a user's .cache (it is '$V')" >&2; return 2 ;;
	esac
	lp=$(runner_pid)
	if [ -n "$lp" ] && [ "$lp" != "$$" ] && alive "$lp"; then
		echo "trim: skipped: runner $lp holds $RL"
		return 0
	fi
	max=${ERGO_VERIFY_GOCACHE_MAX_KB:-4194304}
	case "$max" in ''|*[!0-9]*) echo "trim: refused: ERGO_VERIFY_GOCACHE_MAX_KB must be non-negative integer (got '$max')" >&2; return 2 ;; esac
	before_kb=0
	if [ -d "$V" ]; then
		before_kb=$(du -sk "$V" 2>/dev/null | awk 'NR==1{print $1}')
		case "$before_kb" in ''|*[!0-9]*) before_kb=0 ;; esac
	fi
	if [ -d "$V/bin" ]; then
		(
			cd "$V/bin" || exit 0
			n=0
			ls -1t 2>/dev/null | while IFS= read -r f; do
				case "$f" in ergo-self-*) ;; *) continue ;; esac
				case "$f" in */*) continue ;; esac
				n=$(( n + 1 ))
				if [ "$n" -gt 3 ]; then
					rm -rf "$V/bin/$f"
				fi
			done
		)
	fi
	if [ -d "$V/out" ]; then
		(
			cd "$V/out" || exit 0
			n=0
			ls -1t 2>/dev/null | while IFS= read -r h; do
				case "$h" in ''|.|..|*/*) continue ;; esac
				[ -d "$V/out/$h" ] || continue
				n=$(( n + 1 ))
				if [ "$n" -gt 10 ] && [ -f "$V/out/$h/after-landing.copied" ]; then
					rm -rf "$V/out/$h" "$V/quick-$h.out" "$V/bin-ergo-$h"
					if [ -d "$V/out/$h" ]; then
						chmod -R u+w "$V/out/$h" 2>/dev/null || true
						rm -rf "$V/out/$h"
					fi
				fi
			done
		)
	fi
	gc_note=""
	if [ -d "$V/gocache" ]; then
		kb=$(du -sk "$V/gocache" 2>/dev/null | awk 'NR==1{print $1}')
		case "$kb" in ''|*[!0-9]*) kb=0 ;; esac
		if [ "$kb" -gt "$max" ]; then
			if (
				unset GOMEMLIMIT
				export HOME="$V/home" GOPATH="$V/gopath" GOMODCACHE="$V/gopath/pkg/mod" GOCACHE="$V/gocache" \
					TMPDIR="$V/tmp" GOTMPDIR="$V/tmp" GOTELEMETRY=off GOTOOLCHAIN=local
				mkdir -p "$V/home" "$V/gopath" "$V/tmp"
				cd "$V" && go clean -cache
			); then
				gc_note=" (gocache cleaned: was $kb KB, cap $max KB)"
			else
				gc_note=" (gocache clean failed: was $kb KB, cap $max KB)"
			fi
		fi
	fi
	if [ -d "$V/tmp" ]; then
		find "$V/tmp" -mindepth 1 -maxdepth 1 -exec rm -rf {} + 2>/dev/null || true
		if [ -n "$(ls -A "$V/tmp" 2>/dev/null)" ]; then
			find "$V/tmp" -mindepth 1 -maxdepth 1 -exec chmod -R u+w {} + 2>/dev/null || true
			find "$V/tmp" -mindepth 1 -maxdepth 1 -exec rm -rf {} + 2>/dev/null || true
		fi
	fi
	after_kb=0
	if [ -d "$V" ]; then
		after_kb=$(du -sk "$V" 2>/dev/null | awk 'NR==1{print $1}')
		case "$after_kb" in ''|*[!0-9]*) after_kb=0 ;; esac
	fi
	before_mib=$(( before_kb / 1024 ))
	after_mib=$(( after_kb / 1024 ))
	echo "$(stamp) trim: ${before_mib} MiB (${before_kb} KB) -> ${after_mib} MiB (${after_kb} KB)${gc_note}"
	return 0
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
		if copy_back "$H"; then
			date -u +%Y-%m-%dT%H:%M:%SZ > "$V/out/$H/after-landing.copied"
		else
			echo "$(stamp) copy back $H failed"
		fi
		date -u +%Y-%m-%dT%H:%M:%SZ > "$V/out/$H/after-landing.done"
		echo "$(stamp) done $H: $(cat "$V/out/$H/summary.txt")"
		rm -f "$RUNNING"
		trim
	done
	rm -rf "$RL"
}

case "${1:-}" in
enqueue)
	echo "${2:-}" | grep -Eq '^[0-9a-f]{40}$' || { echo "usage: sh after-landing.sh enqueue <full 40-hex hash>" >&2; exit 2; }
	mkdir -p "$V/bin"; enqueue "$2" ;;
run) run ;;
trim) trim ;;
*) echo "usage: sh after-landing.sh enqueue <hash> | run | trim" >&2; exit 2 ;;
esac
