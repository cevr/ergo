#!/bin/sh
# nb2asserts.sh OUT [FILE]: compares compiler/nb2's failing-assert reports
# ("nb2 asserts", via interp.Run) line-for-line against the Go route's
# "ergo test --fresh" FAIL lines. Each test body also runs natively
# (-native-dir): it must end as the interpreter's run did, a failed assert
# with "panic: " and the same report on standard error and exit status 2
# (nativert's ergo_assert_failed); a difference is a DISAGREE line.
# Defaults to compiler/nb2/testdata/asserts.ergo.
# Prints REFUSED/DISAGREE lines, then "asserts agree A refused R disagree D of N".
# Exits 1 on any disagree, missing input, or empty test run; 0 otherwise.
# Run from the repository root.
set -eu
out=${1:?usage: nb2asserts.sh OUT [FILE]}
shift
case "$out" in
  /*) ;;
  *) out="$(pwd)/$out" ;;
esac
root=$(pwd)
src=${1:-"$root/compiler/nb2/testdata/asserts.ergo"}
case "$src" in
  /*) ;;
  *) src="$root/$src" ;;
esac
if [ ! -f "$src" ]; then
	echo "nb2asserts.sh: input not found: $src" >&2
	exit 1
fi
rm -rf "$out/pkg"
mkdir -p "$out/pkg"
printf 'module asserts\n' >"$out/ergo.mod"
base=$(basename "$src")
cp "$src" "$out/pkg/$base"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)

# Run Go route oracle ("ergo test --fresh"). Expect exit 1 on failing asserts.
(cd "$out" && "$root/bin/ergo" test --fresh ./pkg) >"$out/go.out" 2>"$out/go.err" || true
# Canonicalize Go route lines: keep "ok NAME" and "FAIL NAME: MSG", stripping
# any trailing " (evaluated)" marker and skipping summary "FAIL (X of Y tests)".
awk '
/^FAIL \([0-9]+ of [0-9]+ tests\)$/ { next }
/^FAIL [^ ]+: / {
	sub(/ \(evaluated\)$/, "")
	print
	next
}
/^ok [^ ]+/ {
	name = $2
	print "ok " name
	next
}
' "$out/go.out" >"$out/go.canon"

if [ ! -s "$out/go.canon" ]; then
	echo "nb2asserts.sh: ergo test produced no test verdicts" >&2
	cat "$out/go.out" >&2
	cat "$out/go.err" >&2
	exit 1
fi

"$out/nb2" asserts -std "$root/std" -native-dir "$out/bin" "$out/pkg" >"$out/nb2.out" 2>"$out/nb2.err" || true
if [ ! -s "$out/nb2.out" ]; then
	cat "$out/nb2.err" >&2
	exit 1
fi

awk '
function test_name(line,    s) {
	if (index(line, "FAIL ") == 1) {
		s = substr(line, 6)
		sub(/:.*/, "", s)
		return s
	}
	if (index(line, "ok ") == 1) {
		s = substr(line, 4)
		sub(/[[:space:]].*/, "", s)
		return s
	}
	if (index(line, "REFUSED ") == 1) {
		s = substr(line, 9)
		sub(/:.*/, "", s)
		return s
	}
	if (index(line, "DISAGREE ") == 1) {
		s = substr(line, 10)
		sub(/:.*/, "", s)
		return s
	}
	return ""
}
NR == FNR {
	nm = test_name($0)
	if (nm != "") {
		n++
		order[n] = nm
		go_line[nm] = $0
	}
	next
}
{
	nm = test_name($0)
	if (nm != "") {
		nb_line[nm] = $0
		nb_seen[nm] = 1
	}
}
END {
	agree = 0
	refused = 0
	disagree = 0
	for (i = 1; i <= n; i++) {
		nm = order[i]
		g = go_line[nm]
		if (!(nm in nb_seen)) {
			disagree++
			printf "DISAGREE %s: nb2 [missing] go [%s]\n", nm, g
			continue
		}
		nb = nb_line[nm]
		if (index(nb, "REFUSED ") == 1) {
			refused++
			print nb
		} else if (nb == g) {
			agree++
		} else {
			disagree++
			printf "DISAGREE %s: nb2 [%s] go [%s]\n", nm, nb, g
		}
	}
	printf "asserts agree %d refused %d disagree %d of %d\n", agree, refused, disagree, n
	if (n == 0 || disagree > 0) exit 1
}
' "$out/go.canon" "$out/nb2.out"
