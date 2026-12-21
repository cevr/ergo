#!/bin/sh
# agree-line.sh N MAIN LOG RC [PINNED] (afterbox, 2026-12-18; the root's ruling 16:2xZ): the AGREE line of an agreement run in a box, and the
# CRITICAL line when it is red, on stdout. The run's own exit RC is judged with PINNED (default agree-host-pinned.txt beside this script):
# the record-tier rows that pin a fact of hel's host a box cannot equal. The run is green-but-for-pinned (exit 0, no CRITICAL) only when RC
# is 1, every counted failure is "FOUND <name> record:" with <name> in PINNED, the interp, native and rc native summaries count no
# disagree, leak or crash, no row is stale, and the record summary's disagree count equals those FOUND lines. The line always says the
# agree counts, the pinned rows red by name, and any pinned row no longer red ("no longer red: remove it"). Anything else keeps RC, with
# CRITICAL when it is not 0, as mq.sh's after() wrote it.
N=$1; M=$2; LOG=$3; RC=$4; PF=${5:-$(cd "$(dirname "$0")" && pwd)/agree-host-pinned.txt}
sums=$(grep -a -E "agree [0-9]+ .*of [0-9]+|oracle wrong" "$LOG" | cut -c1-90 | tr "\n" ";")
pinned=$(grep -v '^#' "$PF" 2> /dev/null | cut -f1 | grep . | sort -u)
found=$(grep -a -E '^FOUND ' "$LOG" | cut -c1-200)
fr=$(printf '%s\n' "$found" | sed -n 's/^FOUND \([^ ]*\) record:.*/\1/p' | sort -u)
other=$(printf '%s\n' "$found" | grep . | while IFS= read -r l; do n=$(printf '%s' "$l" | sed -n 's/^FOUND \([^ ]*\) record:.*/\1/p'); [ -n "$n" ] && printf '%s\n' "$pinned" | grep -q -x -e "$n" && continue; printf '%s\n' "$l"; done)
pr=$(printf '%s\n' "$fr" | grep . | while IFS= read -r n; do printf '%s\n' "$pinned" | grep -q -x -e "$n" && echo "$n"; done)
gone=$(printf '%s\n' "$pinned" | grep . | while IFS= read -r n; do printf '%s\n' "$fr" | grep -q -x -e "$n" || echo "$n"; done)
np=$(printf '%s\n' "$pr" | grep -c .)
bad=$(grep -a -E "^(native |rc native |)agree [0-9]+ " "$LOG" | grep -a -E "(disagree|leak|crash) [1-9]" | head -n 1)
stale=$(grep -a -E "stale rows [1-9]" "$LOG" | head -n 1)
rd=$(grep -a -E "^record agree [0-9]+ disagree [0-9]+" "$LOG" | sed -n 's/^record agree [0-9]* disagree \([0-9]*\).*/\1/p' | head -n 1)
tail=; [ "$np" = 0 ] || tail=" $np host-pinned record rows red by name (agree-host-pinned.txt): $(printf '%s\n' "$pr" | tr '\n' ' ')"
[ -z "$gone" ] || tail="$tail; no longer red: remove it from agree-host-pinned.txt: $(printf '%s\n' "$gone" | tr '\n' ' ')"
if [ "$RC" = 1 ] && [ "$np" -gt 0 ] && [ -z "$other" ] && [ -z "$bad" ] && [ -z "$stale" ] && [ "${rd:-x}" = "$np" ]; then
  printf "%s\n" "AGREE $N exit 0 (in a box; its run exit 1 is the host-pinned rows only): $sums$tail"; exit 0; fi
printf "%s\n" "AGREE $N exit $RC: $sums$tail$( [ -z "$other" ] || echo "; other red: $(printf '%s\n' "$other" | cut -d: -f1 | tr '\n' ';')")"
[ "$RC" = 0 ] || printf "%s\n" "CRITICAL: the agreement run on main $N ($(echo $M | cut -c1-10)) is not green: $(printf '%s\n' "$other" | grep . | head -n 4 | cut -c1-160 | tr '\n' ';')$(grep -a -E "^(NATIVE |RC |)(DISAGREE|LEAK|CRASH)" "$LOG" | head -n 4 | cut -c1-160 | tr '\n' ';')"
