#!/bin/sh
# nb2fixpoint_test.sh: which stages of nb2fixpoint.sh take from a kept store
# and which start from an empty one, and who builds stage 1 under
# --from-proved. It runs the script over a tree of its own whose bin/ergo,
# proved images and seed are stub builders, so it builds nothing real. Each case
# that holds prints "ok nb2fixpoint: CASE"; it exits 1 when one does not.
# Run from anywhere.
set -eu
unset NB2FIXPOINT_ERGO NB2FIXPOINT_STORE NB2FIXPOINT_DIR NB2FIXPOINT_PKG ERGO_BUILD ERGO_SEED_FILE
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
script=$here/nb2fixpoint.sh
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
# records "STAGE STORE empty|filled", and "STAGE BUILDER" in a second file,
# and writes itself. Its store holds one
# entry a package (a, b), as pkgcache's does, and an image; an image it finds
# in the store is its answer, as a build taken whole from the store is.
cat >"$tree/bin/ergo" <<'STUB'
#!/bin/sh
[ "$1" = build ] && [ "$2" = -o ] && [ -n "$3" ] || exit 2
pkgs=$ERGO_CACHE/nb2/pkgs
state=empty
[ -z "$(find "$ERGO_CACHE" -type f)" ] || state=filled
echo "$(basename "$3") $ERGO_CACHE $state" >>"$STUB_CALLS"
echo "$(basename "$3") $0" >>"$STUB_CALLS.by"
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
lock() { lock_digest "$(printf '%064d' 0 | tr 0 "$1")"; }
# lock_digest HEX: the native seed's digest is HEX, on every host.
lock_digest() {
	digest=$1
	{
		printf 'seed seed-0\nsource 0\n'
		for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do echo "sha256 $p $(printf '%064d' 0)"; done
		printf 'seed seed-1\nsource %040d\npackage ./compiler/cmd/ergo\nbuilt-by native\n' 1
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
# run WANT ARGS...: the script over the tree, which must exit WANT. left names
# a file an earlier run left in stage 3's store, "" for none.
left=
run() {
	want=$1
	shift
	: >"$STUB_CALLS"
	: >"$STUB_CALLS.by"
	rm -rf -- "$t/out"
	if [ -n "$left" ]; then
		mkdir -p "$t/out/s3.cache"
		echo left >"$t/out/s3.cache/$left"
	fi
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

# --from-proved: stage 1's builder is the last proved image, else the locked
# seed, else bin/ergo. Every builder here is the stub with a last line of its
# own, so its bytes, and those of each image it leads to, name it.
images=$kept/images
mkdir -p "$images" "$tree/scripts" "$ERGO_CACHE/seed"
cp "$here/../../scripts/build-ergo.sh" "$tree/scripts/build-ergo.sh"
cp "$t/good" "$tree/bin/ergo"
sum_of() { { sha256sum <"$1" 2>/dev/null || shasum -a 256 <"$1"; } | cut -d ' ' -f 1; }
goos=$(uname -s | tr '[:upper:]' '[:lower:]')
goarch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
# stub NAME: a builder that writes itself, in $t/NAME.
stub() {
	{ cat "$t/good"; echo "# $1"; } >"$t/$1"
	chmod +x "$t/$1"
}
# prove FILE TIME: FILE is a proved image of the store, kept at TIME, alone
# until the next one; proved_sum and proved_at name it.
prove() {
	proved_sum=$(sum_of "$1")
	proved_at=$images/$proved_sum
	cp "$1" "$proved_at"
	printf 'sha256 %s\nplatform %s\npackage compiler/cmd/ergo-nb2\ntime %s\n' "$proved_sum" "$goos/$goarch" "$2" >"$proved_at.record"
}
no_proved() { rm -rf -- "$images"; mkdir -p "$images"; }
# built_by FILE: stage 1's builder was FILE and no other builder was asked.
built_by() {
	got=$(sed -n 's/^s1 //p' "$STUB_CALLS.by" | tr '\n' ' ')
	[ "$got" = "$1 " ] || bad "stage 1 was built by $got; want $1"
}
stub seed
stub older
stub newer
seed_sum=$(sum_of "$t/seed")
seed_at=$ERGO_CACHE/seed/$seed_sum
cp "$t/seed" "$seed_at"
lock_digest "$seed_sum"

prove "$t/newer" 2026-02-02T00:00:00Z
newer_at=$proved_at
newer_sum=$proved_sum
prove "$t/older" 2026-01-01T00:00:00Z
run 0 --from-proved
built_by "$newer_at"
first "^builder: proved $newer_sum $newer_at$"
passed from-proved-builds-stage-1

no_proved
prove "$t/newer" 2026-02-02T00:00:00Z
rm -f -- "$proved_at.record"
run 0 --from-proved
built_by "$seed_at"
says "^refused: proved image $proved_at: it has no record$"
says "^builder: seed $seed_sum $seed_at$"
passed from-proved-no-record-refused

no_proved
prove "$t/newer" 2026-02-02T00:00:00Z
echo '# altered' >>"$proved_at"
run 0 --from-proved
built_by "$seed_at"
says "^refused: proved image $proved_at: its sha256 is $(sum_of "$proved_at"), its record says $proved_sum$"
for field in platform package; do
	no_proved
	prove "$t/newer" 2026-02-02T00:00:00Z
	sed "s|^$field .*|$field other|" "$proved_at.record" >"$t/record"
	cp "$t/record" "$proved_at.record"
	run 0 --from-proved
	built_by "$seed_at"
	says "^refused: proved image $proved_at: its $field is other, not "
done
passed from-proved-digest-differs-refused

# An image older than a construct the tree now uses.
no_proved
printf '#!/bin/sh\necho "stub: unknown construct"\necho "stub: line 7"\nexit 3\n' >"$t/cannot"
chmod +x "$t/cannot"
prove "$t/cannot" 2026-02-02T00:00:00Z
run 0 --from-proved
built_by "$seed_at"
first "^builder: proved $proved_sum $proved_at$"
says "^passed over: proved $proved_sum $proved_at: stage 1 build exit 3: stub: unknown construct | stub: line 7$"
says "^builder: seed $seed_sum $seed_at$"
passed from-proved-cannot-build-falls-to-the-seed

no_proved
sed "s|^sha256 $goos/$goarch $seed_sum$||" "$tree/toolchain/seed.lock" >"$t/lock"
cp "$t/lock" "$tree/toolchain/seed.lock"
run 0 --from-proved
built_by "$tree/bin/ergo"
says "^passed over: seed: .*toolchain/seed.lock has no seed-1 for $goos/$goarch"
says "^builder: bin/ergo $tree/bin/ergo$"
# The last builder's failure is the run's. The pass before kept an image.
no_proved
cp "$t/cannot" "$tree/bin/ergo"
run 1 --from-proved
says '^fixpoint: stage 1 build exit 3$'
cp "$t/good" "$tree/bin/ergo"
passed from-proved-no-seed-falls-to-bin-ergo

# A run without the flag keeps no image. A pass with it does, whoever built
# stage 1, and the two newest stay.
lock_digest "$seed_sum"
no_proved
run 0
[ -z "$(ls "$images")" ] || bad 'a run without --from-proved kept an image'
prove "$t/older" 2026-01-01T00:00:00Z
older_at=$proved_at
prove "$t/newer" 2026-02-02T00:00:00Z
stub named
named_sum=$(sum_of "$t/named")
NB2FIXPOINT_ERGO=$t/named
export NB2FIXPOINT_ERGO
run 0 --from-proved
unset NB2FIXPOINT_ERGO
first "^builder: named $t/named$"
built_by "$t/named"
cmp -s "$t/out/s3" "$images/$named_sum" || bad 'the kept image is not stage 3'
grep -q "^sha256 $named_sum$" "$images/$named_sum.record" || bad 'the record does not hold the digest of stage 3'
for key in commit tree seed platform package builder time; do
	grep -q "^$key ." "$images/$named_sum.record" || bad "the record has no $key"
done
[ -f "$proved_at" ] && [ ! -e "$older_at" ] && [ ! -e "$older_at.record" ] || bad 'the store does not hold the two newest images'
run 0 --from-proved
first "^builder: proved $named_sum "
passed from-proved-pass-keeps-stage-3

# A proved image whose compilers never reach a fixpoint.
no_proved
sed 's|cp "$0" "$3"|{ cat "$0"; echo "# grown"; } >"$3"|' "$t/good" >"$t/grows"
chmod +x "$t/grows"
prove "$t/grows" 2026-02-02T00:00:00Z
cp "$proved_at" "$t/before"
cp "$proved_at.record" "$t/before.record"
run 1 --from-proved
built_by "$proved_at"
says '^fixpoint: stage 2 differs from stage 3: '
cmp -s "$proved_at" "$t/before" && cmp -s "$proved_at.record" "$t/before.record" || bad 'a red run changed the proved image'
[ "$(ls -A "$images" | wc -l | tr -d ' ')" = 2 ] || bad 'a red run added an image'
passed from-proved-fail-keeps-nothing

# The stores a landing kept, and one left in OUT, are there; no stage reads
# them.
no_proved
prove "$t/newer" 2026-02-02T00:00:00Z
run 0
run 0
given "$landing"
left=entry
run 0 --from-proved
left=
given "$all_cold"
says '^every stage cold: --from-proved$'
under 3 "$t/out/s3.cache"
[ ! -e "$t/out/s3.cache" ] || bad 'the last store was not removed'
passed from-proved-last-stage-cold

[ "$failures" = 0 ] || exit 1
echo 'nb2fixpoint_test.sh: ok'
