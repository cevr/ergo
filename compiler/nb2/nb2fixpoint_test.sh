#!/bin/sh
# nb2fixpoint_test.sh: which stages of nb2fixpoint.sh take from a kept store
# and which start from an empty one. It runs the script over a tree of its
# own whose bin/ergo is a stub builder, so it builds nothing real. Each case
# that holds prints "ok nb2fixpoint: CASE"; it exits 1 when one does not.
# Run from anywhere.
set -eu
unset NB2FIXPOINT_ERGO NB2FIXPOINT_STORE NB2FIXPOINT_DIR NB2FIXPOINT_PKG ERGO_BUILD
script=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)/nb2fixpoint.sh
t=$(mktemp -d "${TMPDIR:-/tmp}/nb2fixpoint-test.XXXXXX")
[ -n "$t" ] && [ -d "$t" ] || { echo 'nb2fixpoint_test.sh: no scratch directory'; exit 1; }
trap 'chmod -R u+w "$t"; rm -rf -- "$t"' EXIT
trap 'exit 1' HUP INT TERM

tree=$t/tree
mkdir -p "$tree/bin" "$tree/compiler" "$tree/std" "$tree/toolchain"
ERGO_CACHE=$t/cache
STUB_CALLS=$t/calls
export ERGO_CACHE STUB_CALLS
kept=$ERGO_CACHE/fixpoint

# The stub is every stage's compiler: called as "STUB build -o OUT PKG" it
# records "STAGE STORE empty|filled" and writes itself. Its store holds one
# entry a package (a, b), as pkgcache's does, and an image; an image it finds
# in the store is its answer, as a build taken whole from the store is.
cat >"$tree/bin/ergo" <<'STUB'
#!/bin/sh
[ "$1" = build ] && [ "$2" = -o ] && [ -n "$3" ] || exit 2
pkgs=$ERGO_CACHE/nb2/pkgs
state=empty
[ -z "$(find "$ERGO_CACHE" -type f)" ] || state=filled
echo "$(basename "$3") $ERGO_CACHE $state" >>"$STUB_CALLS"
mkdir -p "$pkgs"
if [ -f "$pkgs/build-x" ]; then
	cp "$pkgs/build-x" "$3"
else
	cp "$0" "$3"
	cp "$0" "$pkgs/build-x"
fi
: >"$pkgs/a"
: >"$pkgs/b"
chmod +x "$3"
STUB
chmod +x "$tree/bin/ergo"

# lock DIGIT: the native seed's digest is DIGIT 64 times, on every host; the
# Go-built seed's stanza stays.
lock() {
	digest=$(printf '%064d' 0 | tr 0 "$1")
	{
		printf 'seed seed-0\nsource 0\n'
		for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do echo "sha256 $p $(printf '%064d' 0)"; done
		printf 'seed seed-1\nsource 1\nbuilt-by native\n'
		for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do echo "sha256 $p $digest"; done
	} >"$tree/toolchain/seed.lock"
}

failures=0
case_ok=1
bad() {
	case_ok=0
	failures=$((failures + 1))
	echo "FAIL nb2fixpoint: $1; the run said:"
	cat "$t/run.log"
	echo 'the stages were given:'
	cat "$STUB_CALLS"
}
# run WANT ARGS...: the script over the tree, which must exit WANT.
run() {
	want=$1
	shift
	: >"$STUB_CALLS"
	rm -rf -- "$t/out"
	if (cd "$tree" && sh "$script" "$@" "$t/out") >"$t/run.log" 2>&1; then rc=0; else rc=$?; fi
	[ "$rc" = "$want" ] || bad "exit $rc, want $want"
}
says() { grep -q -- "$1" "$t/run.log" || bad "no line matches $1"; }
first() { sed -n 1p "$t/run.log" | grep -q -- "$1" || bad "the first line does not match $1"; }
# given STATES: whether the store of stages 1, 2 and 3 was empty or filled.
given() {
	got=$(cut -d ' ' -f 1,3 "$STUB_CALLS" | tr '\n' ' ')
	[ "$got" = "$1 " ] || bad "the stages' stores were: $got; want $1"
}
# folder K: the store stage K was given.
folder() { sed -n "s/^s$1 \(.*\) [a-z]*$/\1/p" "$STUB_CALLS"; }
# under K DIR: stage K's store is in DIR, a pattern.
under() { case $(folder "$1") in $2) ;; *) bad "stage $1's store is $(folder "$1"), want $2" ;; esac; }
passed() {
	[ "$case_ok" = 0 ] || echo "ok nb2fixpoint: $1"
	case_ok=1
}
all_cold='s1 empty s2 empty s3 empty'
landing='s1 filled s2 filled s3 empty'

# A seed no run has proved: all cold, and the stores are kept. The next seed
# bump finds none of its own, whatever another seed left.
lock 1
seed1=$digest
run 0
given "$all_cold"
first "^every stage cold: no store of seed $seed1 in "
lock 2
run 0
given "$all_cold"
first "^every stage cold: no store of seed $digest in "
for k in 1 2; do under $k "$kept/$digest.??????/s$k"; done
says '^stage 1: cold, 2 packages checked, 0 taken from the store, [0-9]* s$'
passed 'a seed bump builds every stage from an empty store'

run 0
for k in 1 2; do under $k "$kept/$digest.??????/s$k"; done
lock 1
run 0
for k in 1 2; do under $k "$kept/$seed1.??????/s$k"; done
passed 'a kept store of another seed is never given to a stage'

run 0
given "$landing"
first "^stages: 1\.\.2 warm from $kept/$seed1\.[A-Za-z0-9]*, 3 cold$"
under 3 "$t/out/s3.cache"
[ ! -e "$t/out/s3.cache" ] || bad 'the last store was not removed'
says '^stage 1: warm, 0 packages checked, 2 taken from the store, [0-9]* s$'
says '^stage 2: warm, 0 packages checked, 2 taken from the store, [0-9]* s$'
says '^stage 3: cold, 2 packages checked, 0 taken from the store, [0-9]* s$'
tail -n 1 "$t/run.log" | grep -q '^fixpoint: stage 2 equals stage 3 (sha256 [0-9a-f]\{64\}); last stage cold$' || bad 'the last line is not the equality'
passed 'a landing builds its last stage from an empty store'

run 0 --cold
given "$all_cold"
first '^every stage cold: --cold$'
passed '--cold builds every stage from an empty store'

NB2FIXPOINT_ERGO=$tree/bin/ergo
export NB2FIXPOINT_ERGO
run 0
given "$all_cold"
first '^every stage cold: NB2FIXPOINT_ERGO names a builder and no NB2FIXPOINT_STORE$'
NB2FIXPOINT_STORE=$kept
export NB2FIXPOINT_STORE
run 0
given "$landing"
NB2FIXPOINT_STORE=$t/other
run 0
given "$all_cold"
first "^every stage cold: no store of seed $seed1 in $t/other$"
unset NB2FIXPOINT_ERGO NB2FIXPOINT_STORE
passed 'a builder of the caller is cold unless it names a store'

# A stale entry in stage 2's store: other bytes, a compiler that still builds
# what the tree says.
run 0
stale=$(folder 2)/nb2/pkgs/build-x
sed "s|cp \"\$0\"|cp \"$tree/bin/ergo\"|" "$tree/bin/ergo" >"$stale"
cmp -s "$tree/bin/ergo" "$stale" && bad 'the stale entry was not planted'
run 1
given "$landing"
two=$(sha256sum <"$t/out/s2" 2>/dev/null || shasum -a 256 <"$t/out/s2")
three=$(sha256sum <"$t/out/s3" 2>/dev/null || shasum -a 256 <"$t/out/s3")
says "^fixpoint: stage 2 differs from stage 3: sha256 ${two%% *} and ${three%% *}: "
passed 'a stale entry fails the fixpoint with both digests'
run 0
given "$all_cold"
run 0
given "$landing"
passed 'a failed fixpoint removes the stores it read'

# A cold run that fails keeps nothing: the retry of a bump is cold too.
lock 3
cp "$tree/bin/ergo" "$t/good"
sed 's|cp "$0" "$3"|{ cat "$0"; echo "# grown"; } >"$3"|' "$t/good" >"$tree/bin/ergo"
run 1
given "$all_cold"
[ -z "$(ls "$kept" | grep "^$digest")" ] || bad 'a red run kept its stores'
cp "$t/good" "$tree/bin/ergo"
run 0
given "$all_cold"
passed 'a cold run that fails keeps no store'

# A builder that keeps no store is never counted as 0.
printf '#!/bin/sh\ncp "$0" "$3"\nchmod +x "$3"\n' >"$tree/bin/ergo"
lock 4
run 0
says '^stage 1: cold, uncounted: the builder keeps no store, [0-9]* s$'
passed 'a builder with no store is uncounted'

[ "$failures" = 0 ] || exit 1
echo 'nb2fixpoint_test.sh: ok'
