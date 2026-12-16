#!/bin/sh
# build-ergo.sh [--only-stage0] | --self-test
#
# Builds the ergo binaries from this tree, staged beside their
# destinations and replaced only when the new bytes differ, so an
# unchanged rebuild preserves bin/ergo, bin/ergo-self, bin/unitjudge and
# bin/landreach's mtimes (and everything keyed on them) and a failed build
# leaves the old binaries intact:
#
#   bin/ergo       stage 0, ./cmd/ergo, by Go:
#                  CGO_ENABLED=0 go build -trimpath -buildvcs=false
#   bin/ergo-self  compiler/cmd/ergo, built by the fresh bin/ergo:
#                  (cd compiler && ../bin/ergo build -o OUT ./cmd/ergo)
#   bin/unitjudge  compiler/cmd/unitjudge, the swarm unit judge, built by
#                  the fresh bin/ergo:
#                  (cd compiler && ../bin/ergo build -o OUT ./cmd/unitjudge)
#   bin/landreach  compiler/cmd/landreach, the lander's reach check, built
#                  by the fresh bin/ergo:
#                  (cd compiler && ../bin/ergo build -o OUT ./cmd/landreach)
#
# Each build goes to bin/.ergo.tmp.$$ (resp. bin/.ergo-self.tmp.$$,
# bin/.unitjudge.tmp.$$ and bin/.landreach.tmp.$$) and is moved onto its destination only when the
# destination is absent or cmp -s reports different bytes; otherwise the
# staged file is removed. --only-stage0 builds only bin/ergo.
#
# BUILD_ERGO_ROOT and BUILD_ERGO_GO name the tree and the go command
# (defaults: this script's repository root and "go"); --self-test uses
# them to run the real build paths over stub compilers in a scratch
# tree and proves unchanged-mtime preservation, changed-bytes
# replacement and failed-build preservation. It builds nothing real.
# Run from the repository root.
set -eu

self=$0
case $self in /*) ;; *) self=$(pwd)/$self ;; esac
root_default=$(cd "$(dirname "$0")/.." && pwd -P)

cleanup=
on_exit() {
	[ -n "$cleanup" ] && rm -f -- $cleanup
}
trap on_exit EXIT
trap 'exit 1' HUP INT TERM

# install_staged TMP DEST: replace DEST with TMP only when DEST is
# absent or its bytes differ; otherwise remove TMP, preserving DEST's
# mtime.
install_staged() {
	if [ ! -f "$2" ] || ! cmp -s "$1" "$2"; then mv -f -- "$1" "$2"; else rm -f -- "$1"; fi
}

# build_both ROOT GO ONLY_STAGE0: the staged builds under ROOT.
build_both() {
	broot=$1
	bgo=$2
	mkdir -p "$broot/bin"
	tmp0="$broot/bin/.ergo.tmp.$$"
	tmp1="$broot/bin/.ergo-self.tmp.$$"
	tmp2="$broot/bin/.unitjudge.tmp.$$"
	tmp3="$broot/bin/.landreach.tmp.$$"
	cleanup="$tmp0"
	if [ "$3" = 1 ]; then cleanup="$tmp0"; else cleanup="$tmp0 $tmp1 $tmp2 $tmp3"; fi
	(cd "$broot" && CGO_ENABLED=0 "$bgo" build -trimpath -buildvcs=false -o "$tmp0" ./cmd/ergo)
	install_staged "$tmp0" "$broot/bin/ergo"
	if [ "$3" = 1 ]; then return 0; fi
	(cd "$broot/compiler" && ../bin/ergo build -o "$tmp1" ./cmd/ergo)
	install_staged "$tmp1" "$broot/bin/ergo-self"
	(cd "$broot/compiler" && ../bin/ergo build -o "$tmp2" ./cmd/unitjudge)
	install_staged "$tmp2" "$broot/bin/unitjudge"
	(cd "$broot/compiler" && ../bin/ergo build -o "$tmp3" ./cmd/landreach)
	install_staged "$tmp3" "$broot/bin/landreach"
}

self_test_fail() {
	echo "self-test: $1" >&2
	exit 1
}

self_test() {
	t=$(mktemp -d "${TMPDIR:-/tmp}/build-ergo-self.XXXXXX")
	[ -n "$t" ] && [ -d "$t" ] || self_test_fail 'no scratch directory'
	# Scratch cleanup on any exit from the self-test.
	trap 'rm -rf -- "$t"' EXIT
	fake=$t/root
	stubdir=$t/stub
	mkdir -p "$fake/bin" "$fake/compiler/cmd/ergo" "$stubdir"

	# Stub go: copies the prepared ergo stub to its -o output (so the
	# stage-0 binary installed in fake/bin is itself a stub ergo), or
	# fails when $stubdir/go-fail exists.
	{
		printf '#!/bin/sh\n'
		printf 'if [ -f "%s/go-fail" ]; then echo "stub go: refused" >&2; exit 3; fi\n' "$stubdir"
		printf 'out=\nprev=\nfor a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'cp "%s/ergo-stub" "$out" && chmod +x "$out"\n' "$stubdir"
	} >"$stubdir/go"
	# Stub ergo (what the stub go installs as bin/ergo): on
	# "build -o OUT PKG" writes $stubdir/self-bytes to OUT, or fails
	# when $stubdir/ergo-fail exists.
	{
		printf '#!/bin/sh\n'
		printf 'if [ -f "%s/ergo-fail" ]; then echo "stub ergo: refused" >&2; exit 3; fi\n' "$stubdir"
		printf 'out=\nprev=\nfor a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'cp "%s/self-bytes" "$out" && chmod +x "$out"\n' "$stubdir"
	} >"$stubdir/ergo-stub"
	chmod +x "$stubdir/go" "$stubdir/ergo-stub"
	printf 'self-bytes-v1\n' >"$stubdir/self-bytes"

	run() {
		BUILD_ERGO_ROOT="$fake" BUILD_ERGO_GO="$stubdir/go" sh "$self" "$@" >"$t/run.log" 2>&1
	}
	# expect_ok / expect_fail LABEL: judge the last run.
	expect_ok() {
		r=$?
		[ "$r" = 0 ] || { cat "$t/run.log" >&2; self_test_fail "$1"; }
	}
	expect_fail() {
		r=$?
		[ "$r" != 0 ] || self_test_fail "$1"
	}

	# First build installs all four binaries.
	set +e; run; expect_ok 'first build failed'
	set -e
	[ -f "$fake/bin/ergo" ] && [ -f "$fake/bin/ergo-self" ] && [ -f "$fake/bin/unitjudge" ] && [ -f "$fake/bin/landreach" ] || self_test_fail 'first build did not install all four binaries'
	cmp -s "$fake/bin/ergo" "$stubdir/ergo-stub" || self_test_fail 'bin/ergo is not the stage-0 output'
	cmp -s "$fake/bin/ergo-self" "$stubdir/self-bytes" || self_test_fail 'bin/ergo-self is not the self-hosted output'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'bin/unitjudge is not the unit-judge output'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'bin/landreach is not the reach-check output'

	# Unchanged rebuild: bytes are the same, so mtimes are preserved.
	# Stamp all destinations in 2000, make a newer reference file,
	# rebuild, and require all still older than the reference.
	touch -t 200001010000.00 "$fake/bin/ergo" "$fake/bin/ergo-self" "$fake/bin/unitjudge" "$fake/bin/landreach"
	: >"$t/ref"
	set +e; run; expect_ok 'unchanged rebuild failed'
	set -e
	[ "$fake/bin/ergo" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/ergo (mtime moved)'
	[ "$fake/bin/ergo-self" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/ergo-self (mtime moved)'
	[ "$fake/bin/unitjudge" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/unitjudge (mtime moved)'
	[ "$fake/bin/landreach" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/landreach (mtime moved)'

	# Changed self bytes: bin/ergo-self, bin/unitjudge and bin/landreach are replaced with the new bytes.
	printf 'self-bytes-v2\n' >"$stubdir/self-bytes"
	set +e; run; expect_ok 'changed rebuild failed'
	set -e
	cmp -s "$fake/bin/ergo-self" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/landreach'

	# Failed stage-0 build: the old binaries stay intact.
	: >"$stubdir/go-fail"
	set +e; run; expect_fail 'failing stub go was accepted'
	set -e
	cmp -s "$fake/bin/ergo-self" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/landreach'
	rm -f "$stubdir/go-fail"

	# Failed self-hosted build: bin/ergo-self, bin/unitjudge and bin/landreach stay intact.
	printf 'self-bytes-v3\n' >"$stubdir/self-bytes"
	: >"$stubdir/ergo-fail"
	set +e; run; expect_fail 'failing stub ergo was accepted'
	set -e
	printf 'self-bytes-v2\n' >"$t/want"
	cmp -s "$fake/bin/ergo-self" "$t/want" || self_test_fail 'failed self-hosted build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail 'failed self-hosted build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail 'failed self-hosted build changed bin/landreach'
	rm -f "$stubdir/ergo-fail"

	# --only-stage0 builds bin/ergo and does not touch bin/ergo-self,
	# bin/unitjudge or bin/landreach.
	printf 'self-bytes-v9\n' >"$stubdir/self-bytes"
	set +e; run --only-stage0; expect_ok '--only-stage0 build failed'
	set -e
	cmp -s "$fake/bin/ergo-self" "$t/want" || self_test_fail '--only-stage0 touched bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail '--only-stage0 touched bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail '--only-stage0 touched bin/landreach'

	echo 'self-test: ok'
}

only_stage0=0
for arg in "$@"; do
	case $arg in
	--self-test) self_test; exit 0 ;;
	--only-stage0) only_stage0=1 ;;
	*) echo "build-ergo.sh: unknown argument: $arg" >&2; exit 2 ;;
	esac
done

build_both "${BUILD_ERGO_ROOT:-$root_default}" "${BUILD_ERGO_GO:-go}" "$only_stage0"
