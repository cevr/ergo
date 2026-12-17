#!/bin/sh
# nb2laws.sh OUT [PKG...]: runs the repository's own top-level laws as a
# Go-free oracle for compiler/nb2. Builds compiler/nb2/cmd/nb2 with the
# tree's bin/ergo, then runs "nb2 laws" on the named packages and has
# "nb2 judge -laws" (scripts/agreejudge in Ergo) judge its failures against
# compiler/nb2/testdata/known-found-laws.txt (rows "PKG.LAW TIERS KIND TEXT
# -- REASON", the format of known-found.txt: a row excuses only the tier,
# kind and text it names). Prints refusals by cause, a FOUND line per
# failure no row excuses, KNOWN FOUND per excused law, STALE ROW per named
# tier of a covered law that no longer fails, then "laws holds H refused R
# disagree D of N", "native laws holds H refused R disagree D of N", "rc
# native laws holds H leak L crash C refused R of N" (D, L and C count the
# failures no row excuses) and "known found K stale rows S". Exits 1 on any
# such failure, stale row, or load error.
# With no PKG arguments, runs the clean fast oracle set (compiler/syntax,
# compiler/check/facts, and the std packages unaffected by open CORE
# fromcheck bugs in found.md); pass ./std/... explicitly to sweep all std.
# Run from the repository root.
set -eu
out=${1:?usage: nb2laws.sh OUT [PKG...]}
shift
case "$out" in
  /*) ;;
  *) out="$(pwd)/$out" ;;
esac
root=$(pwd)
mkdir -p "$out/bin"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
default_set=0
if [ "$#" -eq 0 ]; then
	default_set=1
	set -- ./compiler/syntax ./compiler/check/facts \
		./std/api ./std/bits ./std/cmp ./std/color ./std/core \
		./std/graph ./std/json ./std/math ./std/semver ./std/strings \
		./std/tasks ./std/time ./std/utf8
fi
kf_file=${NB2_KNOWN_FOUND_LAWS:-"$root/compiler/nb2/testdata/known-found-laws.txt"}
log="$out/laws.out"
rc=0
"$out/nb2" laws -by-cause -std "$root/std" -native-dir "$out/bin" "$@" >"$log" 2>&1 || rc=$?
if ! grep -q '^laws holds ' "$log"; then
	cat "$log"
	if [ "$rc" -ne 0 ]; then exit "$rc"; fi
	exit 1
fi
# The judge (nb2 judge, scripts/agreejudge's command in Ergo): one line per
# failing (law, tier) in scripts/agreejudge's form,
# "PKG.LAW TIER KIND DETAIL" (rc-native's "rc native leak:" lines are kind
# leak, its other lines kind crash), the targets as "@scope" lines and each
# tier's "@count TIER HOLDS REFUSED TOTAL".
outcomes="$out/outcomes.txt"
{
	if [ "$default_set" = 1 ]; then
		echo "@scope all"
	else
		for p in "$@"; do echo "@scope $p"; done
	fi
	sed -n -e 's/^FOUND \([^ ]*\) interp: /\1 interp disagree /p' \
		-e 's/^FOUND \([^ ]*\) native: /\1 native disagree /p' \
		-e 's/^FOUND \([^ ]*\) rc-native: \(rc native leak:\)/\1 rcnative leak \2/p' \
		-e 's/^FOUND \([^ ]*\) rc-native: /\1 rcnative crash /p' "$log"
	awk '/^laws holds / { print "@count interp", $3, $5, $9 }
		/^native laws holds / { print "@count native", $4, $6, $10 }
		/^rc native laws holds / { print "@count rcnative", $5, $11, $13 }' "$log"
} >"$outcomes"
grep -v -e '^FOUND ' -e '^laws holds ' -e '^native laws holds ' -e '^rc native laws holds ' "$log" || true
exec "$out/nb2" judge -laws -outcomes "$outcomes" -known "$kf_file"
