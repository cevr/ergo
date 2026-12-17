#!/bin/sh
# coverage.sh [ROOT]: the runner's coverage audit, in POSIX sh and awk (no Go): every package and test target
# of the checkout at ROOT (default: this file's repository) is accounted for in exactly one place, and the
# step and exclusion lists read. It prints one line per problem and exits 1 when there is one, 0 when none.
#
#   steps.txt       each line "NAME TIMEOUT MEMORY COMMAND" or "@when PATHS NAME TIMEOUT MEMORY COMMAND":
#                   TIMEOUT a positive count of seconds, MEMORY digits then K, M or G, NAME unique.
#   exclusions.txt  each line "<package><TAB><reason>", the package and the reason non-empty, no package twice,
#                   each package one the audit knows (a Go test package, a folder of .ergo files, a
#                   compiler/nativert make target "compiler/nativert:NAME", or compiler/nb2/nb2laws.sh).
#   Go test packages (a folder holding a _test.go file, outside .git, testdata, vendor, node_modules and bin):
#                   the full gate's step ("scripts/gate.sh --full") covers those of the root module, of a module
#                   under modules/ and of tools/provenance whose path has no "_" or "." segment and that its
#                   ERGO_GATE_OMIT does not leave out; every other one has
#                   one exclusions.txt row. A gate-covered package with a row as well is counted twice, unless
#                   the row says "red at main:" or "frozen:" (the gate runs it, not green).
#   compiler/nativert's make test rules (but the "test" aggregate): each is a target of a
#                   "make -C compiler/nativert" step or of an exclusions.txt row "compiler/nativert:NAME" that is
#                   a fact of the host, or reached from one; a "red at main:" or "frozen:" row is refused (a red
#                   target is a red step), and each leaf rule is placed exactly once.
#   compiler/nb2/nb2laws.sh: a step running it ("sh compiler/nb2/nb2laws.sh") or one exclusions.txt row.
#   The Ergo workspace members: one step runs "ergo task gate", which runs every member's check, fmt, lint
#                   and test.
set -u
R=${1:-$(cd "$(dirname "$0")/../.." && pwd)}
VR=$R/scripts/verify-runner
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vr-coverage.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
cd "$R" || exit 2
find . \( -name .git -o -name testdata -o -name vendor -o -name node_modules -o -name bin \) -prune -o \
	-type f -name '*_test.go' -print | sed 's|^\./||; s|/[^/]*$||' | sort -u > "$tmp/go"
find . \( -name .git -o -name node_modules \) -prune -o -type f -name go.mod -print |
	sed 's|^\./||; s|/\{0,1\}go\.mod$||; s|^$|.|' | sort -u > "$tmp/mod"
find . \( -name .git -o -name node_modules -o -name bin \) -prune -o -type f -name '*.ergo' -print |
	sed 's|^\./||; s|/[^/]*$||' | sort -u > "$tmp/ergo"
: > "$tmp/nb2"; [ -f compiler/nb2/nb2laws.sh ] && echo compiler/nb2/nb2laws.sh > "$tmp/nb2"
: > "$tmp/make"; [ -f compiler/nativert/Makefile ] && cp compiler/nativert/Makefile "$tmp/make"
awk -v Q="'" '
function clean(p) { sub(/^[ \t]+/, "", p); sub(/[ \t]+$/, "", p); sub(/^\.\//, "", p); sub(/\/+$/, "", p); return p }
function bad(m) { print m; nbad++ }
function redrow(r) { r = tolower(r); sub(/^[ \t]+/, "", r); return index(r, "red at main:") == 1 || index(r, "frozen:") == 1 }
# expand: the leaf test-* rules reached from rule t (a rule with no test-* prerequisite is a leaf).
# A target of a step or of an exclusions.txt row (where, its place) on rule t places each leaf it reaches.
function expand(t, where,   n, i, d, sub_) {
	if ((where SUBSEP t) in seen) return
	seen[where, t] = 1; invoked[t] = 1
	sub_ = 0
	n = split(deps[t], d, " ")
	for (i = 1; i <= n; i++) if (d[i] ~ /^test-/) { sub_ = 1; expand(d[i], where) }
	if (!sub_) place["compiler/nativert:" t] = place["compiler/nativert:" t] ", " where
}
FILENAME == ARGV[1] { if (match($0, /^test[A-Za-z0-9_-]*:/)) { r = substr($0, 1, RLENGTH - 1); rules[r] = 1; deps[r] = substr($0, RLENGTH + 1) } ; next }
FILENAME == ARGV[2] { gopkg[$0] = 1; next }
FILENAME == ARGV[3] { mod[$0] = 1; next }
FILENAME == ARGV[4] { known[$0] = 1; next }
FILENAME == ARGV[5] { known[$0] = 1; nb2 = $0; next }
FILENAME == ARGV[6] {
	if ($0 ~ /^[ \t]*$/ || $0 ~ /^[ \t]*#/) next
	n = split($0, f, /[ \t]+/); o = 0
	if (f[1] == "@when") o = 2
	name = f[o + 1]; tmo = f[o + 2]; mem = f[o + 3]
	if (n < o + 4 || tmo !~ /^[0-9]+$/ || tmo + 0 <= 0 || mem !~ /^[0-9]+[KMG]$/) { bad("steps.txt:" FNR ": want NAME TIMEOUT MEMORY COMMAND, got " Q $0 Q); next }
	if (name in stepline) { bad("steps.txt:" FNR ": step " name " repeats line " stepline[name]); next }
	stepline[name] = FNR
	full = 0
	for (i = o + 4; i <= n; i++) {
		if (f[i] ~ /scripts\/gate\.sh$/) for (j = i + 1; j <= n; j++) if (f[j] == "--full") full = 1
		if (f[i] ~ /^ERGO_GATE_OMIT=/) { v = f[i]; sub(/^ERGO_GATE_OMIT=/, "", v); m = split(v, om, ","); for (k = 1; k <= m; k++) if (clean(om[k]) != "") omitlist[clean(om[k])] = 1 }
		if (f[i] ~ /(^|\/)ergo(-self)?$/ && f[i + 1] == "task" && f[i + 2] == "gate") taskgate = name
		if (f[i] == "make" && f[i + 1] == "-C" && clean(f[i + 2]) == "compiler/nativert")
			for (j = i + 3; j <= n && f[j] !~ /[;&|]/; j++) if (f[j] !~ /=/ && f[j] !~ /^-/) expand(f[j], "steps.txt:" name)
		if (f[i] == "sh" && f[i + 1] ~ /\.sh$/) place[clean(f[i + 1])] = place[clean(f[i + 1])] ", steps.txt:" name
	}
	if (full) gate = name
	next
}
FILENAME == ARGV[7] {
	if ($0 ~ /^[ \t]*$/ || $0 ~ /^[ \t]*#/) next
	t = index($0, "\t")
	if (!t) { bad("exclusions.txt:" FNR ": want <package>\\t<reason>, got " Q $0 Q); next }
	pkg = clean(substr($0, 1, t - 1)); why = substr($0, t + 1); sub(/^[ \t]+/, "", why); sub(/[ \t]+$/, "", why)
	if (pkg == "") { bad("exclusions.txt:" FNR ": empty package name"); next }
	if (why == "") { bad("exclusions.txt:" FNR ": " pkg " has empty reason"); next }
	if (pkg in exline) { bad("exclusions.txt:" FNR ": " pkg " repeats line " exline[pkg]); next }
	exline[pkg] = FNR; exwhy[pkg] = why
	if (pkg !~ /^compiler\/nativert:/) place[pkg] = place[pkg] ", exclusions.txt:" FNR
	next
}
# rootmod: the nearest go.mod of the Go package p is the root one, and no segment of p starts with _ or .
function rootmod(p,   q) {
	if (p ~ /(^|\/)[_.]/) return 0
	for (q = p; q != ""; ) {
		if (q in mod) return 0
		if (q !~ /\//) break
		sub(/\/[^\/]*$/, "", q)
	}
	return ("." in mod)
}
# gatemod: the full gate runs the Go tests of a module under modules/ and of tools/provenance (scripts/gate).
function gatemod(p,   q) {
	if (p ~ /(^|\/)[_.]/) return 0
	if (p == "tools/provenance" || index(p, "tools/provenance/") == 1) return ("tools/provenance" in mod)
	if (p !~ /^modules\/[^\/]+/) return 0
	q = p; if (match(q, /^modules\/[^\/]+/)) q = substr(q, 1, RLENGTH)
	return (q in mod)
}
function omitted(p,   d) { for (d in omitlist) if (p == d || index(p, d "/") == 1) return 1; return 0 }
END {
	if (taskgate == "") bad("steps.txt: no step runs ergo task gate (the Ergo workspace members go unrun)")
	for (r in rules) { if (r == "test") continue; known["compiler/nativert:" r] = 1 }
	for (p in gopkg) known[p] = 1
	for (p in exline) if (!(p in known)) bad("exclusions.txt:" exline[p] ": unknown or stale package " Q p Q)
	for (p in exline) if (p ~ /^compiler\/nativert:/ && !redrow(exwhy[p])) { r = substr(p, 19); if (r in rules) expand(r, "exclusions.txt:" exline[p]) }
	for (r in rules) {
		if (r == "test" || r in invoked) continue
		k = "compiler/nativert:" r
		if (k in exline && !redrow(exwhy[k])) continue
		if (k in exline) bad("exclusions.txt:" exline[k] ": " k " carries " Q exwhy[k] Q ": a red nativert target is a red step with a void.txt row, never a skip")
		else bad("compiler/nativert" Q "s " r " is not a make target of any step in steps.txt and has no exclusions.txt row")
	}
	for (p in gopkg) if (gate != "" && (rootmod(p) || gatemod(p)) && !omitted(p) && !(p in exline && redrow(exwhy[p]))) place[p] = place[p] ", full-gate"
	for (r in rules) { n = split(deps[r], d, " "); leaf = 1; for (i = 1; i <= n; i++) if (d[i] ~ /^test-/) leaf = 0; if (leaf && r != "test") tgt["compiler/nativert:" r] = 1 }
	for (p in gopkg) tgt[p] = 1
	if (nb2 != "") tgt[nb2] = 1
	for (p in tgt) {
		s = substr(place[p], 3); n = s == "" ? 0 : split(s, pl, ", ")
		if (n == 0) bad(p ": accounted for in none of {full gate, steps.txt, exclusions.txt}")
		else if (n > 1) bad(p ": accounted for in " n " places (" s ")")
	}
	exit (nbad > 0)
}' "$tmp/make" "$tmp/go" "$tmp/mod" "$tmp/ergo" "$tmp/nb2" "$VR/steps.txt" "$VR/exclusions.txt" > "$tmp/out"
rc=$?
sort "$tmp/out"
exit "$rc"
