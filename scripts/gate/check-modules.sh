#!/bin/sh
# Checks every folder of modules/ that holds an ergo.mod with bin/ergo-self,
# each folder alone, from the repository root (ergo.work's task
# gate-check-modules). A new module needs no line here.
#
# A folder's errors must be exactly the ones known names for it, as FILE CODE
# lines, one line per error, and no lines for a clean folder. An error known
# does not name fails the step, and so does a line whose error is gone.
# Warnings and hints are advice and count for nothing. CI is set so check
# reports what it would rewrite. The task runner shows a failed step's first
# line, so every line printed names its folder.

known() {
	case $1 in
	atlas)
		# 41:2: held is dropped at the end of its scope, and a generic body
		# does not release a value of its type parameter yet (#197 Gap 42).
		echo 'serve/daemon_tree.ergo S108'
		;;
	board)
		# 56:1: unused suppression for rule duplicate-func on line 57. The
		# twin is in models/warmstamp, which a check of this folder does not
		# see; ergo lint ./... from the root uses the suppression.
		echo 'models/syncflow/syncflow.ergo L001'
		;;
	orchestrate)
		# 255:1 and 268:1: the same, with the twins in modules/atlas/memory.
		echo 'orchestrate/types.ergo L001'
		echo 'orchestrate/types.ergo L001'
		;;
	esac
}

# errors is each error line of check's output on standard input, as
# "FILE CODE LINE".
errors() {
	sed -n \
		-e 's/^\([^ :]*\):[0-9]*:[0-9]*: error \([A-Z0-9]*\).*/\1 \2 &/p' \
		-e 's/^\([^ :]*\):[0-9]*:[0-9]*: FMT: .*/\1 FMT &/p'
}

root=$PWD
bad=0
for mod in modules/*/ergo.mod; do
	dir=${mod%/ergo.mod}
	name=${dir#modules/}
	out=$(cd "$dir" && CI=1 "$root/bin/ergo-self" check ./... 2>&1)
	code=$?
	found=$(printf '%s\n' "$out" | errors)
	differs=$({
		known "$name" | sed 's/^/known /'
		printf '%s\n' "$found" | sed -n 's/^./found &/p'
	} | awk -v dir="$dir" '
		{ pair = $2 " " $3 }
		$1 == "known" { known[pair]++ }
		$1 == "found" { found[pair]++; line = $0; sub(/^found [^ ]* [^ ]* /, "", line); lines[pair] = lines[pair] dir "/" line "\n" }
		END {
			for (pair in found) if (found[pair] > known[pair]) {
				printf "%s", lines[pair]
				if (known[pair]) print dir ": " pair ": " found[pair] " errors, " known[pair] " known"
			}
			for (pair in known) if (known[pair] > found[pair]) print dir ": remove " pair " from gate-check-modules (scripts/gate/check-modules.sh): " found[pair] + 0 " errors, " known[pair] " known"
		}')
	if [ -n "$differs" ]; then
		printf '%s\n' "$differs"
		bad=1
	fi
	# check exits 1 exactly when it reports an error; anything else is check
	# failing to give an answer.
	want=0
	[ -n "$found" ] && want=1
	if [ "$code" != "$want" ]; then
		echo "$dir: check ended with exit $code:"
		printf '%s\n' "$out" | tail -n 5
		bad=1
	fi
done
exit $bad
