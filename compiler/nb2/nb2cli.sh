#!/bin/sh
# nb2cli.sh OUT: the natively built ergo gives the Go-built ergo-self's
# answers on the repository's own commands. Builds compiler/cmd/ergo by both
# routes, OUT/go-built by the tree's bin/ergo (the Go route) and OUT/native by
# OUT/go-built (whose build command is the direct backend), then runs every
# line of compiler/nb2/testdata/cli-commands.txt with each and requires the
# same exit status, stdout, stderr and files written.
#
# A list line is a shell line, run from the root of a copy of the tree with
# "ergo" the binary under test; blank lines and lines starting with # are
# skipped. Each side has its own copy of the tree (the files git knows or
# would add, committed to a repository of its own: verify hygiene asks git for
# the files) and its own ERGO_CACHE, HOME and TMPDIR, kept for the whole list.
# While a side runs, its folder is moved to OUT/run, so both see the same
# paths and nothing they print or write needs rewriting before the comparison.
# The environment is empty but for those, PATH=/usr/bin:/bin (no Go tool) and
# the caller's GOMAXPROCS. After each command the two copies are compared
# whole but for .git: names, kinds, modes, link targets and bytes.
#
# Prints one row per command: the verdict, the exit status, both times in
# seconds and the line. A differing command prints "nb2cli: differs in WHAT:
# LINE" and the first differing line of each side; the rest of the list still
# runs. A status of 124 or more (the hang bound, a command that could not
# start, a signal) is no answer, even when both sides give it. The last line
# is "nb2cli: ok (N commands agree)", exit 0, or "nb2cli: M of N commands
# differ", exit 1. A build that fails or writes no image, and a native image
# with the Go-built one's bytes, exit 1 with one line naming it.
#
# NB2CLI_TIMEOUT (seconds, 3600) only stops a hung command. NB2CLI_BUILT names
# a folder that holds go-built and native from an earlier run of this tree and
# skips the two builds (44 minutes on 8 cores, 2026-12-22). NB2CLI_ERGO,
# NB2CLI_ROOT and NB2CLI_LIST name another first compiler, tree and list;
# --self-test uses them to prove each outcome on stub programs, and builds
# nothing real. OUT must be absent or empty. Run from the repository root.
set -eu
self=$0
case $self in /*) ;; *) self=$(pwd)/$self ;; esac

self_test() {
	t=$(mktemp -d "${TMPDIR:-/tmp}/nb2cli-self.XXXXXX")
	[ -n "$t" ] && [ -d "$t" ] || { echo 'self-test: no scratch directory'; exit 1; }
	trap 'rm -rf -- "$t"' EXIT
	mkdir -p "$t/tree/compiler"
	git -C "$t/tree" init -q
	echo kept >"$t/tree/kept.txt"
	# The stub builds as "STUB build -o OUT PKG": the first compiler writes
	# the stub go-built, and go-built the stub native, by the case's MODE.
	# Any other call answers for the side the image says it is.
	cat >"$t/stub" <<'STUB'
#!/bin/sh
side=first
mode=MODE
if [ "$1" = build ]; then
	case $side in first) next=go-built ;; *) next=native ;; esac
	[ "$mode" = "refuse-$next" ] && { echo "stub: refused"; exit 3; }
	[ "$mode" = "empty-$next" ] && { : >"$3"; exit 0; }
	[ "$mode" = "same-image" ] && [ "$next" = native ] && { cp "$0" "$3"; exit 0; }
	sed "s/^side=.*/side=$next/" "$0" >"$3"
	chmod +x "$3"
	exit 0
fi
git rev-parse -q --verify HEAD:kept.txt >/dev/null || exit 125
[ "$2" = plain ] || mode=same
[ "$side" = native ] || case $mode in signal) ;; *) mode=same ;; esac
echo "at $(pwd) $0 $ERGO_CACHE"
echo line two >&2
echo written >"out-$2.txt"
echo "$2" >>"$ERGO_CACHE/seen"
wc -l <"$ERGO_CACHE/seen"
case $mode in
status) exit 1 ;;
stdout) echo one more ;;
stderr) echo one more >&2 ;;
missing) rm "out-$2.txt" ;;
deleted) rm kept.txt ;;
bytes) echo other >"out-$2.txt" ;;
mode) chmod +x "out-$2.txt" ;;
signal) kill -SEGV $$ ;;
esac
exit 0
STUB
	printf '# a comment\n\nergo cmd first\nergo cmd plain\nergo cmd last\n' >"$t/list"
	printf '# only a comment\n' >"$t/none"
	bad=0
	while IFS='|' read -r mode want pat; do
		sed "s/^mode=MODE/mode=$mode/" "$t/stub" >"$t/first"
		chmod +x "$t/first"
		list=$t/list
		[ "$mode" = no-commands ] && list=$t/none
		got=0
		NB2CLI_ERGO="$t/first" NB2CLI_ROOT="$t/tree" NB2CLI_LIST="$list" sh "$self" "$t/out-$mode" >"$t/log" 2>&1 || got=$?
		rm -rf -- "$t/out-$mode"
		if [ "$got" != "$want" ] || ! grep -q "$pat" "$t/log"; then
			echo "self-test: $mode: exit $got, want $want and a line matching: $pat"
			sed 's/^/  /' "$t/log"
			bad=1
		fi
	done <<'CASES'
same|0|^nb2cli: ok (3 commands agree)$
status|1|^nb2cli: differs in exit status: ergo cmd plain$
stdout|1|^nb2cli: differs in stdout: ergo cmd plain$
stderr|1|^nb2cli: differs in stderr: ergo cmd plain$
missing|1|^nb2cli: differs in files: ergo cmd plain$
deleted|1|^nb2cli: differs in files: ergo cmd plain$
bytes|1|^nb2cli: differs in files: ergo cmd plain$
mode|1|^nb2cli: differs in files: ergo cmd plain$
signal|1|^nb2cli: no answer (go-built exit 139, native exit 139): ergo cmd plain$
stdout|1|^nb2cli: 1 of 3 commands differ$
stdout|1|^  > one more$
refuse-go-built|1|^nb2cli: go-built: build exit 3$
refuse-native|1|^nb2cli: native: build exit 3$
empty-native|1|^nb2cli: native: the build wrote no image$
same-image|1|^nb2cli: the native image has the Go-built image's bytes$
no-commands|1|^nb2cli: no command in 
CASES
	[ "$bad" = 0 ] && echo 'self-test: ok'
	exit "$bad"
}

[ "${1:-}" = --self-test ] && self_test

out=${1:?usage: nb2cli.sh OUT | --self-test}
root=$(cd "${NB2CLI_ROOT:-.}" && pwd -P)
first=${NB2CLI_ERGO:-$root/bin/ergo}
list=${NB2CLI_LIST:-$root/compiler/nb2/testdata/cli-commands.txt}
secs=${NB2CLI_TIMEOUT:-3600}
mkdir -p "$out"
out=$(cd "$out" && pwd -P)
[ -z "$(ls -A "$out")" ] || { echo "nb2cli: $out is not empty"; exit 1; }
grep -v '^#' "$list" | grep -v '^[[:space:]]*$' >"$out/commands" || { echo "nb2cli: no command in $list"; exit 1; }

# build NAME COMPILER CACHE: OUT/NAME, compiler/cmd/ergo built by COMPILER
# over the store CACHE. The Go route takes the caller's store, which holds its
# Go toolchain (an empty one downloads it); the native build takes an empty one.
build() {
	s=$(date +%s)
	rc=0
	(cd "$root/compiler" && ERGO_CACHE="$3" "$2" build -o "$out/$1" ./cmd/ergo) >"$out/$1.log" 2>&1 </dev/null || rc=$?
	if [ "$rc" != 0 ]; then
		echo "nb2cli: $1: build exit $rc"
		head -n 5 "$out/$1.log"
		exit 1
	fi
	[ -s "$out/$1" ] || { echo "nb2cli: $1: the build wrote no image"; exit 1; }
	echo "nb2cli: built $1 in $(($(date +%s) - s)) s"
}

if [ -n "${NB2CLI_BUILT:-}" ]; then
	cp "$NB2CLI_BUILT/go-built" "$NB2CLI_BUILT/native" "$out/"
	echo "nb2cli: not built here: the images of $NB2CLI_BUILT"
else
	build go-built "$first" "${ERGO_CACHE:-}"
	build native "$out/go-built" "$out/build.cache"
	rm -rf -- "$out/build.cache"
fi
! cmp -s "$out/go-built" "$out/native" || { echo "nb2cli: the native image has the Go-built image's bytes"; exit 1; }

for side in go-built native; do
	mkdir -p "$out/$side.side/tree" "$out/$side.side/bin" "$out/$side.side/cache" "$out/$side.side/home" "$out/$side.side/tmp"
	ln "$out/$side" "$out/$side.side/bin/ergo"
done
(cd "$root" && git ls-files -z --cached --others --exclude-standard | tar --null --ignore-failed-read -cf - -T -) 2>/dev/null | tar -xf - -C "$out/go-built.side/tree"
(
	cd "$out/go-built.side/tree"
	git init -q
	git add -f -A
	git -c user.name=nb2cli -c user.email=nb2cli@ergo.invalid -c commit.gpgsign=false commit -q --no-verify -m tree
)
cp -a "$out/go-built.side/tree/." "$out/native.side/tree/"

# run SIDE LINE: LINE in SIDE's copy; its answer in OUT/SIDE.{stdout,stderr,rc,secs}.
run() {
	mv "$out/$1.side" "$out/run"
	s=$(date +%s)
	rc=0
	(cd "$out/run/tree" && exec timeout "$secs" env -i PATH="$out/run/bin:/usr/bin:/bin" HOME="$out/run/home" \
		TMPDIR="$out/run/tmp" ERGO_CACHE="$out/run/cache" GOMAXPROCS="${GOMAXPROCS:-$(nproc)}" \
		sh -c "$2") >"$out/$1.stdout" 2>"$out/$1.stderr" </dev/null || rc=$?
	echo "$rc" >"$out/$1.rc"
	echo $(($(date +%s) - s)) >"$out/$1.secs"
	mv "$out/run" "$out/$1.side"
}

# first_difference A B: the place and the first line of each side's in it.
first_difference() {
	diff -a "$1" "$2" | awk 'NR == 1 { print "  at " $0; next } /^[0-9]/ { exit } /^</ && !l { l = 1; print "  " $0 } /^>/ && !r { r = 1; print "  " $0 }' | cut -c1-400
}

# files: how the two copies differ, one line each, in OUT/files.now.
files() {
	for side in go-built native; do
		(cd "$out/$side.side/tree" && find . -path ./.git -prune -o -printf '%p %y %m %l\n' | LC_ALL=C sort) >"$out/$side.names"
	done
	{
		diff -a "$out/go-built.names" "$out/native.names" | grep '^[<>]' || :
		(cd "$out" && LC_ALL=C diff -rq --no-dereference -x .git go-built.side/tree native.side/tree) || :
	} >"$out/files.now"
}

n=0
bad=0
: >"$out/files.seen"
while IFS= read -r line <&3; do
	n=$((n + 1))
	run go-built "$line"
	run native "$line"
	a=$(cat "$out/go-built.rc")
	b=$(cat "$out/native.rc")
	same=yes
	if [ "$a" -ge 124 ] || [ "$b" -ge 124 ]; then
		same=no
		echo "nb2cli: no answer (go-built exit $a, native exit $b): $line"
		tail -n 3 "$out/go-built.stderr" "$out/native.stderr"
	elif [ "$a" != "$b" ]; then
		same=no
		echo "nb2cli: differs in exit status: $line"
		echo "  < $a"
		echo "  > $b"
	fi
	for f in stdout stderr; do
		cmp -s "$out/go-built.$f" "$out/native.$f" && continue
		same=no
		echo "nb2cli: differs in $f: $line"
		first_difference "$out/go-built.$f" "$out/native.$f"
	done
	# A difference an earlier command left is that command's alone.
	files
	if grep -vxFf "$out/files.seen" "$out/files.now" >"$out/files.new"; then
		same=no
		echo "nb2cli: differs in files: $line"
		head -n 3 "$out/files.new" | sed 's/^/  /'
	fi
	mv "$out/files.now" "$out/files.seen"
	[ "$same" = yes ] || bad=$((bad + 1))
	echo "nb2cli: $([ "$same" = yes ] && echo same || echo DIFFERS) exit $b go-built $(cat "$out/go-built.secs") s native $(cat "$out/native.secs") s: $line"
done 3<"$out/commands"

if [ "$bad" != 0 ]; then
	echo "nb2cli: $bad of $n commands differ"
	exit 1
fi
echo "nb2cli: ok ($n commands agree)"
