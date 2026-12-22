#!/bin/sh
# nb2fixpoint.sh OUT: NB-7a's fixpoint (docs/decisions.md, "the compiler
# builds itself natively on linux/amd64 and stage 2 equals stage 3"). Builds
# compiler/cmd/ergo-nb2 three times, every stage in compiler/ with ERGO_STD
# set to the tree's std: OUT/s1 by the tree's bin/ergo (the Go route; or
# NB2FIXPOINT_ERGO), OUT/s2 by OUT/s1 (native) and OUT/s3 by OUT/s2 (native),
# each stage's output in OUT/sK.log. Prints "fixpoint: ok (stage2 == stage3,
# N bytes)" and exits 0 only when s2 and s3 are the same bytes and not empty;
# otherwise exits 1 with one line naming the cause: "fixpoint: stage K build
# exit R" (then the stage's first 5 lines), "fixpoint: stage K wrote no
# image", or "fixpoint: stage 2 differs from stage 3: " and cmp's line. No
# timeout and no retry: the caller bounds the run. NB2FIXPOINT_DIR and
# NB2FIXPOINT_PKG name the directory the stages build in and the package
# (compiler, ./cmd/ergo-nb2), the same for all three stages, so no path in an
# image can differ between them. Each stage builds with its own empty cache
# directory under OUT (OUT/sK.cache) through the variables the CLI's stores
# read: ERGO_CACHE, XDG_CACHE_HOME and HOME (the store root of
# compiler/cmd/ergo's checkstore.ergo, build_cmd.ergo and warm store),
# ERGO_IRC (the shared IR compiler root), and ERGO_BUILD=full (the warm
# store's reference path); ERGO_CACHE_MAX only caps the store and names no
# location. It also passes --fresh when the tool's own `build --help` names
# it, so a stage answers from no store an earlier stage left.
# NB2FIXPOINT_STAGES=2 ends the run after stage 2 and compares nothing:
# scripts/build-ergo.sh builds bin/ergo-self so, with the native seed as
# NB2FIXPOINT_ERGO, and leaves it out for --check-fixpoint.
# "nb2fixpoint.sh --self-test" proves the five outcomes on stub compilers
# and builds nothing real. Run from the repository root.
set -e
root=$(pwd)
self=$0
case $self in /*) ;; *) self=$root/$self ;; esac

self_test() {
	t=$(mktemp -d "${TMPDIR:-/tmp}/nb2fixpoint-self.XXXXXX")
	[ -n "$t" ] && [ -d "$t" ] || { echo 'self-test: no scratch directory'; exit 1; }
	# Each stub is called as "STUB build -o OUT PATH" and writes OUT.
	printf '#!/bin/sh\ncp "$0" "$3"\nchmod +x "$3"\n' >"$t/same"
	printf '#!/bin/sh\n{ cat "$0"; echo "# one more generation"; } >"$3"\nchmod +x "$3"\n' >"$t/grow"
	printf '#!/bin/sh\necho "stub: refused"\nexit 3\n' >"$t/fail"
	printf '#!/bin/sh\n: >"$3"\n' >"$t/empty"
	cat >"$t/stub-reads-a-kept-store" <<'STUB'
#!/bin/sh
# Probes (`build --help`) and malformed calls write nothing.
[ "$1" = build ] && [ "$2" = -o ] && [ -n "$3" ] || exit 2
kept="${ERGO_CACHE:-}/kept"
if [ -n "${ERGO_CACHE:-}" ] && [ -f "$kept" ]; then
	cp "$kept" "$3"
	chmod +x "$3"
	exit 0
fi
{ cat "$0"; echo "# one more generation"; } >"$3"
chmod +x "$3"
if [ -n "${ERGO_CACHE:-}" ]; then
	mkdir -p "$ERGO_CACHE"
	cp "$3" "$kept"
fi
STUB
	chmod +x "$t/same" "$t/grow" "$t/fail" "$t/empty" "$t/stub-reads-a-kept-store"
	bad=0
	for c in "same 0 ^fixpoint: ok (stage2 == stage3, [1-9][0-9]* bytes)$" \
		"grow 1 ^fixpoint: stage 2 differs from stage 3: " \
		"stub-reads-a-kept-store 1 ^fixpoint: stage 2 differs from stage 3: " \
		"fail 1 ^fixpoint: stage 1 build exit 3$" \
		"empty 1 ^fixpoint: stage 1 wrote no image$"; do
		stub=${c%% *}
		rest=${c#* }
		want=${rest%% *}
		pat=${rest#* }
		set +e
		got=$(NB2FIXPOINT_ERGO="$t/$stub" NB2FIXPOINT_DIR="$t" NB2FIXPOINT_PKG=./pkg sh "$self" "$t/out-$stub" 2>&1)
		r=$?
		set -e
		if [ "$r" != "$want" ] || ! printf '%s\n' "$got" | grep -q -- "$pat"; then
			echo "self-test: $stub: exit $r, want $want and a line matching $pat; got:"
			printf '%s\n' "$got"
			bad=1
		fi
	done
	rm -rf "$t"
	[ "$bad" = 0 ] || exit 1
	echo 'self-test: ok'
	exit 0
}

[ "$1" != --self-test ] || self_test

out=${1:?usage: nb2fixpoint.sh OUT | nb2fixpoint.sh --self-test}
case $out in /*) ;; *) out=$root/$out ;; esac
dir=${NB2FIXPOINT_DIR:-$root/compiler}
pkg=${NB2FIXPOINT_PKG:-./cmd/ergo-nb2}
stages=${NB2FIXPOINT_STAGES:-3}
case $stages in 2 | 3) ;; *) echo "fixpoint: NB2FIXPOINT_STAGES is 2 or 3, not $stages"; exit 1 ;; esac
mkdir -p "$out"

# The stage caches are scratch: remove them on every exit, making the IR
# compiler's read-only entries writable first, so they leave no files the
# caller's cleanup cannot remove.
cleanup() {
	for k in 1 2 3; do
		c=$out/s$k.cache
		[ -d "$c" ] || continue
		chmod -R u+w "$c" 2>/dev/null || true
		rm -rf "$c" 2>/dev/null || true
	done
}
trap cleanup 0

# stage K TOOL: TOOL builds pkg into OUT/sK; any failure ends the run.
stage() {
	k=$1
	tool=$2
	img=$out/s$k
	cache=$out/s$k.cache
	rm -f "$img"
	rm -rf "$cache"
	mkdir -p "$cache/xdg" "$cache/home" "$cache/irc"
	set +e
	fresh=$(ERGO_CACHE= "$tool" build --help 2>&1)
	case $fresh in
	*--fresh*) fresh=--fresh ;;
	*) fresh= ;;
	esac
	(cd "$dir" && ERGO_STD="$root/std" ERGO_CACHE="$cache" XDG_CACHE_HOME="$cache/xdg" HOME="$cache/home" ERGO_IRC="$cache/irc" ERGO_BUILD=full "$tool" build -o "$img" "$pkg" $fresh) >"$out/s$k.log" 2>&1
	r=$?
	set -e
	if [ "$r" != 0 ]; then
		echo "fixpoint: stage $k build exit $r"
		head -n 5 "$out/s$k.log"
		exit 1
	fi
	[ -s "$img" ] || { echo "fixpoint: stage $k wrote no image"; exit 1; }
}

stage 1 "${NB2FIXPOINT_ERGO:-$root/bin/ergo}"
stage 2 "$out/s1"
if [ "$stages" = 2 ]; then
	echo "fixpoint: stage 2 built, stage 3 not asked for (NB2FIXPOINT_STAGES=2)"
	exit 0
fi
stage 3 "$out/s2"
set +e
d=$(cmp "$out/s2" "$out/s3" 2>&1)
r=$?
set -e
if [ "$r" != 0 ]; then
	echo "fixpoint: stage 2 differs from stage 3: $d"
	exit 1
fi
n=$(wc -c <"$out/s3" | tr -d ' ')
echo "fixpoint: ok (stage2 == stage3, $n bytes)"
