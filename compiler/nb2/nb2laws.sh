#!/bin/sh
# nb2laws.sh OUT [PKG...]: runs the repository's own top-level laws as a
# Go-free oracle for compiler/nb2. Builds compiler/nb2/cmd/nb2 with the
# tree's bin/ergo, then runs "nb2 laws" on the named packages, printing
# FOUND lines on any unlisted disagree, KNOWN FOUND on rows listed in
# compiler/nb2/testdata/known-found-laws.txt, STALE ROW on any listed row
# that no longer disagrees, refusals by cause, and
# "laws holds H refused R disagree D of N". Exits 1 on any unlisted disagree,
# stale known-found row, or load error.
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
pkgs="$*"
kf_file=${NB2_KNOWN_FOUND_LAWS:-"$root/compiler/nb2/testdata/known-found-laws.txt"}
log="$out/laws.out"
rc=0
"$out/nb2" laws -by-cause -std "$root/std" -native-dir "$out/bin" "$@" >"$log" 2>&1 || rc=$?
if ! grep -q '^laws holds ' "$log"; then
	cat "$log"
	if [ "$rc" -ne 0 ]; then exit "$rc"; fi
	exit 1
fi
awk -v kf_file="$kf_file" -v default_set="$default_set" -v pkgs="$pkgs" '
function pkg_in_targets(pkg,    n, i, t) {
	if (default_set == 1) return 1
	n = split(pkgs, arr, /[[:space:]]+/)
	for (i = 1; i <= n; i++) {
		t = arr[i]
		sub(/^\.\//, "", t)
		if (t == "std/..." && index(pkg, "/") == 0) return 1
		if (t == "std/" pkg) return 1
		if (t == pkg) return 1
		if (sub(/\/\.\.\.$/, "", t) && (pkg == t || index(pkg, t "/") == 1)) return 1
	}
	return 0
}
BEGIN {
	nkeys = 0
	if (kf_file != "") {
		while ((getline line < kf_file) > 0) {
			sub(/^[[:space:]]+/, "", line)
			if (line == "" || substr(line, 1, 1) == "#") continue
			sp1 = index(line, " ")
			if (sp1 == 0) continue
			name = substr(line, 1, sp1 - 1)
			rest = substr(line, sp1 + 1)
			sub(/^[[:space:]]+/, "", rest)
			sp2 = index(rest, " ")
			if (sp2 == 0) continue
			route = substr(rest, 1, sp2 - 1)
			why = substr(rest, sp2 + 1)
			sub(/^[[:space:]]+/, "", why)
			key = name " " route
			if (!(key in kf)) {
				nkeys++
				order[nkeys] = key
			}
			kf[key] = why
			kname[key] = name
			kroute[key] = route
		}
		close(kf_file)
	}
	kfound = 0
	kf_interp = 0
	kf_native = 0
	kf_rc_leak = 0
	kf_rc_crash = 0
	disagree = 0
	ndisagree = 0
	rc_leak = 0
	rc_crash = 0
	stale = 0
}
/^FOUND / {
	name = $2
	route = $3
	sub(/:$/, "", route)
	key = name " " route
	if (key in kf) {
		seen[key] = 1
		kfound++
		if (route == "interp") kf_interp++
		else if (route == "native") kf_native++
		else if (route == "rc-native") {
			if (index($0, "rc native leak:") > 0) kf_rc_leak++
			else kf_rc_crash++
		}
		printf "KNOWN FOUND %s %s (%s)\n", name, route, kf[key]
		next
	}
	print
	next
}
/^laws holds / {
	d = $7 - kf_interp
	if (d < 0) d = 0
	disagree = d
	printf "laws holds %s refused %s disagree %d of %s\n", $3, $5, d, $9
	next
}
/^native laws holds / {
	nd = $8 - kf_native
	if (nd < 0) nd = 0
	ndisagree = nd
	printf "native laws holds %s refused %s disagree %d of %s\n", $4, $6, nd, $10
	next
}
/^rc native laws holds / {
	rl = $7 - kf_rc_leak
	if (rl < 0) rl = 0
	rc_leak = rl
	rcr = $9 - kf_rc_crash
	if (rcr < 0) rcr = 0
	rc_crash = rcr
	printf "rc native laws holds %s leak %s crash %s refused %s of %s\n", $5, $7, $9, $11, $13
	next
}
{ print }
END {
	for (i = 1; i <= nkeys; i++) {
		key = order[i]
		if (seen[key]) continue
		name = kname[key]
		dot = length(name)
		while (dot > 0 && substr(name, dot, 1) != ".") dot--
		pkg = (dot > 1) ? substr(name, 1, dot - 1) : name
		if (pkg_in_targets(pkg)) {
			stale++
			printf "STALE ROW %s %s: listed but no longer disagrees; delete its row\n", name, kroute[key]
		}
	}
	printf "known found %d stale rows %d\n", kfound, stale
	if (disagree > 0 || ndisagree > 0 || rc_leak > 0 || rc_crash > 0 || stale > 0) exit 1
}
' "$log"
