# bounded.sh: one bounded run of a command, for native-green.sh and
# test-agree.sh, which read it with ".". The reader sets hang, the whole
# seconds a run may take, and calls end_watchdog from its EXIT trap.

br_dog=""

# end_tree PID kills PID and every process under it. Each one is stopped before
# its children are listed, so none starts another unseen, and PID is killed
# last. It needs only what POSIX gives ps, awk and kill: macOS has no setsid,
# and dash has no "set -m" without a terminal. A process whose parent already
# ended is under no PID and is not found.
end_tree() {
	et_all=$1
	et_new=$1
	while [ -n "$et_new" ]; do
		kill -STOP $et_new 2>/dev/null || :
		et_new=$(ps -A -o pid= -o ppid= | awk -v all="$et_all" '
			BEGIN { n = split(all, a, " "); for (i = 1; i <= n; i++) tree[a[i]] = 1 }
			($2 in tree) && !($1 in tree) { printf "%s ", $1 }')
		et_all="$et_new$et_all"
	done
	kill -KILL $et_all 2>/dev/null || :
}

# end_watchdog ends the watchdog of a run the script no longer waits for.
end_watchdog() {
	if [ -n "$br_dog" ]; then
		end_tree "$br_dog"
		br_dog=""
	fi
}

# bounded_run WORK IN OUT ERR COMMAND [ARG...] runs COMMAND in WORK and sets
# br_end to "exit" (br_rc is its exit code), "hung" (still running after $hang
# seconds, killed with the processes under it) or "lost" (it never started).
# When ERR is OUT, stdout and stderr share that one file in the order written.
# The inner sh writes down its process id and becomes COMMAND. It is still
# there to mark the run lost only when that failed (dash then runs its EXIT
# trap; bash goes on to the next line under execfail), which tells a command
# that never started from a program whose own exit code is 126 or 127.
bounded_run() {
	br_work=$1
	br_in=$2
	br_out=$3
	br_err=$4
	shift 4
	rm -f "$br_out.pid" "$br_out.hung" "$br_out.lost"
	(
		sleep "$hang"
		while [ ! -s "$br_out.pid" ] && [ -d "${br_out%/*}" ]; do sleep 1; done
		br_pid=$(cat "$br_out.pid") || exit 0
		: >"$br_out.hung"
		end_tree "$br_pid"
	) </dev/null >/dev/null 2>&1 &
	br_dog=$!
	{
		sh -c '
			br_out=$1
			br_work=$2
			br_err=$3
			shift 3
			if [ "$br_err" = "$br_out" ]; then exec 2>&1; else exec 2>"$br_err"; fi
			printf "%s\n" "$$" >"$br_out.pid"
			trap ": >\"\$br_out.lost\"" EXIT
			[ -z "${BASH_VERSION:-}" ] || shopt -s execfail
			cd "$br_work" && exec "$@"
			br_rc=$?
			: >"$br_out.lost"
			exit "$br_rc"
		' sh "$br_out" "$br_work" "$br_err" "$@" <"$br_in" >"$br_out"
	} 2>/dev/null
	br_rc=$?
	br_end="exit"
	if [ -e "$br_out.hung" ]; then
		br_end="hung"
		wait "$br_dog" 2>/dev/null
		br_dog=""
	else
		br_dog_ended=$br_dog
		end_watchdog
		wait "$br_dog_ended" 2>/dev/null
	fi
	if [ -e "$br_out.lost" ]; then
		br_end="lost"
	fi
}
