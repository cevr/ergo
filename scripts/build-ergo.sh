#!/bin/sh
# build-ergo.sh [--only-stage0 | --check-fixpoint] | --seed | --verify-seed | --self-test
#
# Builds the ergo binaries from this tree, staged beside their
# destinations and replaced only when the new bytes differ, so an
# unchanged rebuild preserves bin/ergo, bin/ergo-self, bin/unitjudge and
# bin/landreach's mtimes (and everything keyed on them) and a failed build
# leaves the old binaries intact:
#
#   bin/ergo       stage 0, ./cmd/ergo, by Go:
#                  CGO_ENABLED=0 go build -trimpath -buildvcs=false
#   bin/ergo-self  compiler/cmd/ergo, built with no Go: the native seed
#                  (--seed below) builds stage 1 from this tree, stage 1
#                  builds stage 2 from this tree, and stage 2 is kept, so
#                  the tree's own compiler built it. The stages are
#                  compiler/nb2/nb2fixpoint.sh's, with empty caches
#   bin/unitjudge  compiler/cmd/unitjudge, the swarm unit judge, built by
#                  the fresh bin/ergo:
#                  (cd compiler && ../bin/ergo build -o OUT ./cmd/unitjudge)
#   bin/landreach  compiler/cmd/landreach, the lander's reach check, built
#                  by the fresh bin/ergo:
#                  (cd compiler && ../bin/ergo build -o OUT ./cmd/landreach)
#
# Each build goes to bin/.ergo.tmp.$$ (resp. bin/.unitjudge.tmp.$$,
# bin/.landreach.tmp.$$ and s2 in the folder bin/.ergo-self.tmp.XXXXXX) and is moved onto its destination only when the
# destination is absent or cmp -s reports different bytes; otherwise the
# staged file is removed. --only-stage0 builds only bin/ergo and reads no
# seed. --check-fixpoint builds everything, and stage 3 with stage 2, and
# fails, keeping the old bin/ergo-self, when stage 3 is not stage 2.
#
# With no native seed for this host the script refuses before it builds
# anything: it never falls back to building bin/ergo-self by Go.
#
# BUILD_ERGO_ROOT and BUILD_ERGO_GO name the tree and the go command
# (defaults: this script's repository root and "go"); --self-test uses
# them to run the real build paths over stub compilers in a scratch
# tree and proves unchanged-mtime preservation, changed-bytes
# replacement and failed-build preservation. It builds nothing real.
#
# --seed prints the path of the verified native seed: the ergo that the
# `built-by native` stanza of toolchain/seed.lock names for this host. It
# takes the seed from ergo's cache (<cache>/seed/<sha256>), else from the
# file ERGO_SEED_FILE names, else from the lock's url with curl
# (BUILD_ERGO_CURL names another curl), and refuses any file whose sha256
# is not the lock's. It needs no Go and rebuilds nothing from source.
#
# --verify-seed reproduces the seed: the seed builds stage 1 of the CLI
# from a clean export of the lock's source commit, stage 1 builds stage 2,
# and the sha256 of stage 2 must be the lock's. Each stage starts with
# empty caches, as in compiler/nb2/nb2fixpoint.sh.
# Run from the repository root.
set -eu

self=$0
case $self in /*) ;; *) self=$(pwd)/$self ;; esac
root_default=$(cd "$(dirname "$0")/.." && pwd -P)

cleanup=
scratch=
on_exit() {
	[ -z "$cleanup" ] || rm -f -- $cleanup
	[ -z "$scratch" ] || remove_scratch
}

# remove_scratch: the IR compiler leaves read-only entries in a stage's
# cache, so they are made writable first.
remove_scratch() {
	chmod -R u+w "$scratch" 2>/dev/null || true
	rm -rf -- "$scratch"
	scratch=
}
trap on_exit EXIT
trap 'exit 1' HUP INT TERM

# install_staged TMP DEST: replace DEST with TMP only when DEST is
# absent or its bytes differ; otherwise remove TMP, preserving DEST's
# mtime.
install_staged() {
	if [ ! -f "$2" ] || ! cmp -s "$1" "$2"; then mv -f -- "$1" "$2"; else rm -f -- "$1"; fi
}

# build_self STAGES: $broot/bin/ergo-self is stage 2 of the seed's build of
# the tree at $broot; with STAGES 3, stage 3 must be the same bytes.
build_self() {
	scratch=$(mktemp -d "$broot/bin/.ergo-self.tmp.XXXXXX")
	(cd "$broot" && NB2FIXPOINT_ERGO="$seed_path" NB2FIXPOINT_DIR="$broot/compiler" NB2FIXPOINT_PKG=./cmd/ergo NB2FIXPOINT_STAGES="$1" sh compiler/nb2/nb2fixpoint.sh "$scratch")
	install_staged "$scratch/s2" "$broot/bin/ergo-self"
	remove_scratch
}

# build_both ROOT GO ONLY_STAGE0 STAGES: the staged builds under ROOT.
build_both() {
	broot=$(cd "$1" && pwd -P)
	bgo=$2
	if [ "$3" != 1 ]; then ensure_seed "$broot"; fi
	mkdir -p "$broot/bin"
	tmp0="$broot/bin/.ergo.tmp.$$"
	tmp2="$broot/bin/.unitjudge.tmp.$$"
	tmp3="$broot/bin/.landreach.tmp.$$"
	cleanup="$tmp0"
	if [ "$3" = 1 ]; then cleanup="$tmp0"; else cleanup="$tmp0 $tmp2 $tmp3"; fi
	(cd "$broot" && CGO_ENABLED=0 "$bgo" build -trimpath -buildvcs=false -o "$tmp0" ./cmd/ergo)
	install_staged "$tmp0" "$broot/bin/ergo"
	if [ "$3" = 1 ]; then return 0; fi
	build_self "$4"
	(cd "$broot/compiler" && ../bin/ergo build -o "$tmp2" ./cmd/unitjudge)
	install_staged "$tmp2" "$broot/bin/unitjudge"
	(cd "$broot/compiler" && ../bin/ergo build -o "$tmp3" ./cmd/landreach)
	install_staged "$tmp3" "$broot/bin/landreach"
}

seed_fail() {
	echo "build-ergo.sh: $1" >&2
	exit 1
}

# sha256_of FILE: its digest, by sha256sum or macOS's shasum.
sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum <"$1" | cut -d ' ' -f 1
	else
		shasum -a 256 <"$1" | cut -d ' ' -f 1
	fi
}

# host_platform: this host as the lock names it, GOOS/GOARCH.
host_platform() {
	hos=$(uname -s)
	harch=$(uname -m)
	case $hos in Linux) hos=linux ;; Darwin) hos=darwin ;; esac
	case $harch in x86_64) harch=amd64 ;; aarch64) harch=arm64 ;; esac
	echo "$hos/$harch"
}

# read_native_lock ROOT PLATFORM: the lock's native stanza as the variables
# seed_name, seed_source, seed_package, seed_url (expanded for PLATFORM; ""
# when the lock has none) and seed_sum ("" when it names no digest for
# PLATFORM). A stanza starts at its `seed` line; the native one holds
# `built-by native`. The other stanza is the Go-built seed's, which
# scripts/bootstrap reads. Every value is checked against a pattern
# without shell syntax before eval reads it.
read_native_lock() {
	[ -f "$1/toolchain/seed.lock" ] || seed_fail "no toolchain/seed.lock in $1"
	fields=$(awk -v platform="$2" '
		function refuse(why) { print "toolchain/seed.lock line " FNR ": " why ": " $0 >"/dev/stderr"; failed = 1; exit 1 }
		NF == 0 || $1 ~ /^#/ { next }
		NR == FNR { if ($1 == "seed") n++; if ($1 == "built-by") { native = n; natives++ }; next }
		$1 == "seed" { m++ }
		m != native || natives == 0 { next }
		$1 == "sha256" {
			if (NF != 3 || $2 !~ /^[a-z0-9]+\/[a-z0-9]+$/) refuse("want sha256 GOOS/GOARCH HEX")
			if (length($3) != 64 || $3 ~ /[^0-9a-f]/) refuse("digest is not 64 lowercase hex digits")
			if ($2 in sums) refuse("platform named twice")
			sums[$2] = $3
			next
		}
		NF != 2 { refuse("want KEY VALUE") }
		$1 in value { refuse("key named twice") }
		$1 == "seed" && $2 !~ /^[A-Za-z0-9][A-Za-z0-9._-]*$/ { refuse("not a seed name") }
		$1 == "source" && (length($2) != 40 || $2 ~ /[^0-9a-f]/) { refuse("source is not a full commit hash") }
		$1 == "package" && $2 !~ /^\.\/compiler\/[A-Za-z0-9_\/-]+$/ { refuse("package is not below ./compiler/") }
		$1 == "built-by" && $2 != "native" { refuse("built-by is not native") }
		$1 == "url" && ($2 !~ /^https:\/\/[A-Za-z0-9._~\/{}:%-]+$/ || !index($2, "{goos}") || !index($2, "{goarch}")) { refuse("url is not an https template with {goos} and {goarch}") }
		$1 !~ /^(seed|source|package|built-by|url)$/ { refuse("unknown key") }
		{ value[$1] = $2 }
		END {
			if (failed) exit 1
			if (natives == 0) { print "toolchain/seed.lock names 0 native seeds, want 1: no stanza with \"built-by native\" and a \"sha256 " platform "\" line, so nothing builds bin/ergo-self on " platform "; bin/ergo alone needs no seed: sh scripts/build-ergo.sh --only-stage0" >"/dev/stderr"; exit 1 }
			if (natives != 1) { print "toolchain/seed.lock names " natives + 0 " native seeds, want 1 (a stanza with \"built-by native\")" >"/dev/stderr"; exit 1 }
			if (!("source" in value) || !("package" in value)) { print "toolchain/seed.lock: the native stanza lacks its source or package line" >"/dev/stderr"; exit 1 }
			split(platform, p, "/")
			url = value["url"]
			gsub(/\{seed\}/, value["seed"], url); gsub(/\{goos\}/, p[1], url); gsub(/\{goarch\}/, p[2], url)
			print "seed_name=\"" value["seed"] "\" seed_source=" value["source"] " seed_package=\"" value["package"] "\" seed_url=\"" url "\" seed_sum=" sums[platform]
		}' "$1/toolchain/seed.lock" "$1/toolchain/seed.lock") || exit 1
	eval "$fields"
}

# seed_cache_dir: <ergo cache>/seed, resolved as compiler/obs/host's Root.
seed_cache_dir() {
	case ${ERGO_CACHE:-} in
	/*) echo "$ERGO_CACHE/seed"; return ;;
	?*) seed_fail "ERGO_CACHE is not an absolute path: $ERGO_CACHE" ;;
	esac
	case ${XDG_CACHE_HOME:-} in /*) echo "$XDG_CACHE_HOME/ergo/seed"; return ;; esac
	case ${HOME:-} in /*) ;; *) seed_fail 'no cache folder: set ERGO_CACHE or HOME' ;; esac
	case $(uname -s) in
	Darwin) echo "$HOME/Library/Caches/ergo/seed" ;;
	*) echo "$HOME/.cache/ergo/seed" ;;
	esac
}

# keep_seed FILE FROM: move FILE, taken from FROM, into the cache as
# seed_path, or refuse it when its digest is not the lock's.
keep_seed() {
	got=$(sha256_of "$1")
	[ "$got" = "$seed_sum" ] || seed_fail "$2: refused: its sha256 is $got, but toolchain/seed.lock says $seed_name for $platform is $seed_sum"
	chmod 755 "$1"
	mv -f -- "$1" "$seed_path"
}

# ensure_seed ROOT: read the lock's native stanza and set seed_path to a
# file with its digest for this host.
ensure_seed() {
	platform=$(host_platform)
	read_native_lock "$1" "$platform"
	[ -n "$seed_sum" ] || seed_fail "toolchain/seed.lock has no $seed_name for $platform: its \"built-by native\" stanza has no \"sha256 $platform\" line, so nothing builds bin/ergo-self on $platform; bin/ergo alone needs no seed: sh scripts/build-ergo.sh --only-stage0"
	seed_dir=$(seed_cache_dir) || exit 1
	seed_path=$seed_dir/$seed_sum
	if [ -f "$seed_path" ] && [ "$(sha256_of "$seed_path")" = "$seed_sum" ]; then return 0; fi
	mkdir -p "$seed_dir"
	cleanup=$(mktemp "$seed_dir/tmp.XXXXXX")
	if [ -n "${ERGO_SEED_FILE:-}" ]; then
		cp -- "$ERGO_SEED_FILE" "$cleanup" || seed_fail "cannot read ERGO_SEED_FILE=$ERGO_SEED_FILE"
		keep_seed "$cleanup" "$ERGO_SEED_FILE"
		return 0
	fi
	why='toolchain/seed.lock has no url'
	if [ -n "$seed_url" ]; then
		# At most 512 MiB, and https after every redirect.
		if "${BUILD_ERGO_CURL:-curl}" -fsSL --proto '=https' --max-filesize 536870912 -o "$cleanup" "$seed_url"; then
			keep_seed "$cleanup" "$seed_url"
			return 0
		fi
		why="cannot download $seed_url"
	fi
	seed_fail "$why; with a copy of $seed_name for $platform (sha256 $seed_sum), run: ERGO_SEED_FILE=/path/to/ergo-$(echo "$platform" | tr / -) sh scripts/build-ergo.sh --seed"
}

# seed_stage K TOOL: TOOL builds the exported source's CLI into
# $scratch/sK with empty caches (nb2fixpoint.sh's environment of a stage).
seed_stage() {
	stage_cache=$scratch/s$1.cache
	mkdir -p "$stage_cache/xdg" "$stage_cache/home" "$stage_cache/irc"
	if ! (cd "$scratch/src/compiler" && ERGO_STD="$scratch/src/std" ERGO_CACHE="$stage_cache" XDG_CACHE_HOME="$stage_cache/xdg" HOME="$stage_cache/home" ERGO_IRC="$stage_cache/irc" ERGO_BUILD=full "$2" build -o "$scratch/s$1" "./${seed_package#./compiler/}" --fresh) >"$scratch/s$1.log" 2>&1; then
		head -n 20 "$scratch/s$1.log" >&2
		seed_fail "stage $1 of $seed_name does not build from $seed_source"
	fi
	[ -s "$scratch/s$1" ] || seed_fail "stage $1 of $seed_name wrote no image"
	chmod -R u+w "$stage_cache"
	rm -rf -- "$stage_cache"
	echo "stage $1: sha256 $(sha256_of "$scratch/s$1")"
}

# verify_seed ROOT: the seed builds itself from its source commit.
verify_seed() {
	ensure_seed "$1"
	git -C "$1" rev-parse --verify --quiet "$seed_source^{commit}" >/dev/null || seed_fail "the source of $seed_name, $seed_source, is not a commit of $1; fetch it (tag $seed_name)"
	if tagged=$(git -C "$1" rev-parse --verify --quiet "refs/tags/$seed_name^{commit}") && [ "$tagged" != "$seed_source" ]; then
		seed_fail "tag $seed_name names $tagged, but toolchain/seed.lock says its source is $seed_source"
	fi
	scratch=$(mktemp -d "${TMPDIR:-/tmp}/ergo-verify-seed.XXXXXX")
	mkdir "$scratch/src"
	git -C "$1" archive -o "$scratch/src.tar" "$seed_source"
	tar -x -f "$scratch/src.tar" -C "$scratch/src"
	seed_stage 1 "$seed_path"
	seed_stage 2 "$scratch/s1"
	got=$(sha256_of "$scratch/s2")
	[ "$got" = "$seed_sum" ] || seed_fail "$seed_name does not reproduce: stage 2 from $seed_source has sha256 $got, but toolchain/seed.lock says $seed_sum"
	echo "verify-seed: ok ($seed_name for $platform builds itself from $seed_source: sha256 $seed_sum)"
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
	mkdir -p "$fake/bin" "$fake/compiler/cmd/ergo" "$fake/compiler/nb2" "$fake/std" "$fake/toolchain" "$stubdir"
	cp "$root_default/compiler/nb2/nb2fixpoint.sh" "$fake/compiler/nb2/"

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
	# when $stubdir/ergo-fail exists. It refuses ./cmd/ergo: the Go route
	# builds no bin/ergo-self.
	{
		printf '#!/bin/sh\n'
		printf 'case " $* " in *" ./cmd/ergo "*) echo "stub ergo: asked for ./cmd/ergo" >&2; exit 4 ;; esac\n'
		printf 'if [ -f "%s/ergo-fail" ]; then echo "stub ergo: refused" >&2; exit 3; fi\n' "$stubdir"
		printf 'out=\nprev=\nfor a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'cp "%s/self-bytes" "$out" && chmod +x "$out"\n' "$stubdir"
	} >"$stubdir/ergo-stub"
	chmod +x "$stubdir/go" "$stubdir/ergo-stub"
	printf 'self-bytes-v1\n' >"$stubdir/self-bytes"

	# Stub native compilers: an image names the source it was built from
	# (made) and its builder's source (by). "build -o OUT ./cmd/ergo" writes
	# the image of $stubdir/self-bytes; with $stubdir/drift, by grows at
	# every stage, so no stage is a fixpoint; with $stubdir/ergo-fail it
	# fails. The seed is the image of the source "seed".
	cat >"$stubdir/image" <<'IMAGE'
#!/bin/sh
made='@MADE@'
by='@BY@'
stub='@STUB@'
if [ -f "$stub/ergo-fail" ]; then echo 'stub native ergo: refused' >&2; exit 3; fi
[ "$1" = build ] && [ "$2" = -o ] && [ "$4" = ./cmd/ergo ] && [ -d cmd/ergo ] && [ -d "$ERGO_STD" ] || exit 2
if [ -f "$stub/drift" ]; then made=$made.$by; fi
sed -e "/^made=/s,@MADE@,$(cat "$stub/self-bytes")," -e "/^by=/s,@BY@,$made," -e "/^stub=/s,@STUB@,$stub," "$stub/image" >"$3"
chmod +x "$3"
IMAGE
	stub_image() { sed -e "/^made=/s,@MADE@,$1," -e "/^by=/s,@BY@,$2," -e "/^stub=/s,@STUB@,$stubdir," "$stubdir/image"; }
	stub_image seed seed >"$t/native-seed"
	native_lock() {
		printf 'seed seed-t\nsource %040d\npackage ./compiler/cmd/ergo\nbuilt-by native\nsha256 %s %s\n' 0 "$1" "$(sha256_of "$t/native-seed")" >"$fake/toolchain/seed.lock"
	}
	native_lock "$(host_platform)"
	# self_is SOURCE LABEL: bin/ergo-self is stage 2 of SOURCE, the image
	# that SOURCE's own compiler (stage 1) built, not the seed's (stage 1).
	self_is() {
		stub_image "$1" "$1" >"$t/want-self"
		cmp -s "$fake/bin/ergo-self" "$t/want-self" || self_test_fail "$2"
	}

	run() {
		BUILD_ERGO_ROOT="$fake" BUILD_ERGO_GO="$stubdir/go" ERGO_CACHE="$t/cache" ERGO_SEED_FILE="$t/native-seed" sh "$self" "$@" >"$t/run.log" 2>&1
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

	# No native seed for this host: a build and --check-fixpoint refuse by
	# the platform's name before they build anything, bin/ergo included.
	no_seed() {
		for arg in '' --check-fixpoint; do
			set +e; run $arg; expect_fail "$1: accepted"
			set -e
			grep -q -F "$2" "$t/run.log" && grep -q -F -e "on $(host_platform); bin/ergo alone needs no seed: sh scripts/build-ergo.sh --only-stage0" "$t/run.log" || { cat "$t/run.log" >&2; self_test_fail "$1: the refusal does not name the platform, the stanza and the command"; }
			[ -z "$(ls -A "$fake/bin")" ] || self_test_fail "$1: the refused build wrote $(ls -A "$fake/bin")"
		done
	}
	native_lock plan9/mips
	no_seed 'a lock with no native seed for this host' "has no \"sha256 $(host_platform)\" line"
	sed '/^built-by/d' "$fake/toolchain/seed.lock" >"$t/lock" && cp "$t/lock" "$fake/toolchain/seed.lock"
	no_seed 'a lock with no native seed' 'names 0 native seeds'
	native_lock "$(host_platform)"

	# First build installs all four binaries.
	set +e; run; expect_ok 'first build failed'
	set -e
	[ -f "$fake/bin/ergo" ] && [ -f "$fake/bin/ergo-self" ] && [ -f "$fake/bin/unitjudge" ] && [ -f "$fake/bin/landreach" ] || self_test_fail 'first build did not install all four binaries'
	cmp -s "$fake/bin/ergo" "$stubdir/ergo-stub" || self_test_fail 'bin/ergo is not the stage-0 output'
	self_is self-bytes-v1 "bin/ergo-self is not stage 2 of the seed's build"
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
	self_is self-bytes-v2 'changed rebuild did not replace bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/landreach'

	# Failed stage-0 build: the old binaries stay intact.
	: >"$stubdir/go-fail"
	set +e; run; expect_fail 'failing stub go was accepted'
	set -e
	self_is self-bytes-v2 'failed stage-0 build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/landreach'
	rm -f "$stubdir/go-fail"

	# Failed self-hosted build: bin/ergo-self, bin/unitjudge and bin/landreach stay intact.
	printf 'self-bytes-v3\n' >"$stubdir/self-bytes"
	: >"$stubdir/ergo-fail"
	set +e; run; expect_fail 'failing stub ergo was accepted'
	set -e
	printf 'self-bytes-v2\n' >"$t/want"
	self_is self-bytes-v2 'failed self-hosted build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail 'failed self-hosted build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail 'failed self-hosted build changed bin/landreach'
	rm -f "$stubdir/ergo-fail"
	[ -z "$(ls -A "$fake/bin" | grep '^\.')" ] || self_test_fail "a failed build left $(ls -A "$fake/bin")"

	# --check-fixpoint refuses a stage 3 that is not stage 2 and keeps the
	# old bin/ergo-self; a plain build does not look at stage 3; a fixpoint
	# passes and says so.
	: >"$stubdir/drift"
	set +e; run --check-fixpoint; expect_fail '--check-fixpoint accepted a stage 3 that is not stage 2'
	set -e
	grep -q '^fixpoint: stage 2 differs from stage 3' "$t/run.log" || { cat "$t/run.log" >&2; self_test_fail '--check-fixpoint does not name the differing stages'; }
	self_is self-bytes-v2 'a build that is no fixpoint changed bin/ergo-self'
	set +e; run; expect_ok 'a plain build failed for its stage 3'
	set -e
	rm -f "$stubdir/drift"
	printf 'self-bytes-v2\n' >"$stubdir/self-bytes"
	set +e; run --check-fixpoint; expect_ok '--check-fixpoint refused a fixpoint'
	set -e
	grep -q '^fixpoint: ok (stage2 == stage3, ' "$t/run.log" || self_test_fail '--check-fixpoint did not build stage 3'
	self_is self-bytes-v2 '--check-fixpoint did not keep stage 2'
	set +e; run --only-stage0 --check-fixpoint; expect_fail '--only-stage0 --check-fixpoint was accepted'
	set -e

	# --only-stage0 builds bin/ergo and does not touch bin/ergo-self,
	# bin/unitjudge or bin/landreach.
	printf 'self-bytes-v9\n' >"$stubdir/self-bytes"
	set +e; run --only-stage0; expect_ok '--only-stage0 build failed'
	set -e
	self_is self-bytes-v2 '--only-stage0 touched bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail '--only-stage0 touched bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail '--only-stage0 touched bin/landreach'

	# --only-stage0 reads no seed: it runs over a lock that is no lock, and
	# makes no seed cache.
	echo 'not a lock' >"$fake/toolchain/seed.lock"
	rm -rf -- "$t/cache"
	run --only-stage0 || { cat "$t/run.log" >&2; self_test_fail '--only-stage0 read the seed lock'; }
	[ ! -e "$t/cache" ] || self_test_fail '--only-stage0 touched the seed cache'

	self_test_seed
	echo 'self-test: ok'
}

# self_test_seed: --seed and --verify-seed over a stub seed, a stub curl
# and a scratch repository. Each fact of scripts/bootstrap's tests that
# holds for a native seed is named beside its check. Not ported:
# TestBuildIsAFunctionOfSourceAndGo's Go flags, the lock's Go release and
# the rebuild from source (a native seed has none of them), and the stages
# and capstone tests (they are about building the tree, not the seed).
self_test_seed() {
	repo=$t/seedrepo
	cache=$t/seedcache
	host=$(host_platform)
	mkdir -p "$repo/toolchain" "$repo/compiler/cmd/ergo" "$repo/std"
	unset ERGO_SEED_FILE

	# Stub seed: "build -o OUT PKG" writes itself, and one line more where
	# the source it builds has a compiler/drift file.
	{
		printf '#!/bin/sh\n'
		printf '[ "$1" = build ] && [ "$2" = -o ] && [ "$4" = ./cmd/ergo ] && [ -d "$ERGO_STD" ] || exit 2\n'
		printf 'cat "$0" >"$3"\n'
		printf 'if [ -f drift ]; then echo "# drift" >>"$3"; fi\n'
		printf 'chmod +x "$3"\n'
	} >"$t/seed"
	chmod +x "$t/seed"
	sum=$(sha256_of "$t/seed")
	# Stub curl: counts its calls, records its last argument (the url) and
	# answers with $t/asset, or fails as an unpublished asset does.
	{
		printf '#!/bin/sh\n'
		printf 'out=\nprev=\nfor a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf 'echo "$prev" >>"%s/curl.log"\n' "$t"
		printf '[ -f "%s/asset" ] || exit 22\ncp "%s/asset" "$out"\n' "$t" "$t"
	} >"$t/curl"
	chmod +x "$t/curl"

	seed_git() {
		git -C "$repo" -c user.name=self-test -c user.email=self-test@ergo.invalid -c commit.gpgsign=false -c tag.gpgsign=false -c core.hooksPath=/dev/null "$@" >/dev/null
	}
	: >"$repo/compiler/cmd/ergo/main.ergo"
	: >"$repo/std/ergo.mod"
	seed_git init -q
	seed_git add compiler std
	seed_git commit -q -m good
	good=$(git -C "$repo" rev-parse HEAD)
	: >"$repo/compiler/drift"
	seed_git add compiler
	seed_git commit -q -m drift
	drift=$(git -C "$repo" rev-parse HEAD)

	# seed_lock SOURCE SUM URL: a lock with the Go-built stanza first.
	seed_lock() {
		printf 'seed seed-0\nsource %s\ngo go1.27.4\npackage ./cmd/ergo\nsha256 %s %064d\n\n# native\nseed seed-t\nsource %s\npackage ./compiler/cmd/ergo\nbuilt-by native\n%ssha256 %s %s\n' "$good" "$host" 0 "$1" "$3" "$host" "$2" >"$repo/toolchain/seed.lock"
	}
	url='url https://example.invalid/{seed}/ergo-{goos}-{goarch}
'
	seed_run() {
		BUILD_ERGO_ROOT="$repo" BUILD_ERGO_CURL="$t/curl" ERGO_CACHE="$cache" sh "$self" "$@" >"$t/run.out" 2>"$t/run.log"
	}
	# seed_ok LABEL ARG...: the run exits 0. seed_refused LABEL TEXT ARG...:
	# it exits nonzero, prints no path and says TEXT.
	seed_ok() {
		label=$1
		shift
		seed_run "$@" || { cat "$t/run.log" >&2; self_test_fail "$label"; }
	}
	seed_refused() {
		label=$1
		text=$2
		shift 2
		if seed_run "$@"; then self_test_fail "$label: accepted"; fi
		grep -q -F -e "$text" "$t/run.log" || { cat "$t/run.log" >&2; self_test_fail "$label: the refusal does not say: $text"; }
		if grep -q "^$cache" "$t/run.out"; then self_test_fail "$label: a refused seed's path was printed"; fi
	}
	curls() { if [ -f "$t/curl.log" ]; then grep -c . "$t/curl.log"; else echo 0; fi; }

	# No release and no file: nonzero, with the line to run
	# (TestSeedDownloadIsCheckedAgainstTheLock's unpublished release; Go
	# rebuilt it from source, a native seed has no other source).
	seed_lock "$good" "$sum" "$url"
	seed_refused 'an unpublished seed' "ERGO_SEED_FILE=/path/to/ergo-$(echo "$host" | tr / -) sh scripts/build-ergo.sh --seed" --seed
	[ "$(cat "$t/curl.log")" = "https://example.invalid/seed-t/ergo-$(echo "$host" | tr / -)" ] || self_test_fail "the url template was expanded to $(cat "$t/curl.log")"
	seed_lock "$good" "$sum" ''
	seed_refused 'a lock with no url' 'toolchain/seed.lock has no url' --seed
	[ "$(curls)" = 1 ] || self_test_fail 'a lock with no url ran curl'

	# A tampered download is refused with both digests and never kept
	# (TestSeedDownloadIsCheckedAgainstTheLock).
	seed_lock "$good" "$sum" "$url"
	{ cat "$t/seed"; echo tampered; } >"$t/asset"
	seed_refused 'a tampered download' "its sha256 is $(sha256_of "$t/asset"), but toolchain/seed.lock says seed-t for $host is $sum" --seed
	[ -z "$(ls -A "$cache/seed")" ] || self_test_fail 'a refused download was left in the cache'

	# The published seed is downloaded, kept with the lock's digest and
	# executable (TestSeedDownloadIsCheckedAgainstTheLock), and a cached
	# seed is not fetched again.
	cp "$t/seed" "$t/asset"
	seed_ok 'the published seed was not downloaded' --seed
	[ "$(cat "$t/run.out")" = "$cache/seed/$sum" ] || self_test_fail "--seed printed $(cat "$t/run.out")"
	cmp -s "$t/seed" "$cache/seed/$sum" && [ -x "$cache/seed/$sum" ] || self_test_fail 'the cached seed is not the published one'
	n=$(curls)
	rm -f "$t/asset"
	seed_ok 'a cached seed was not used' --seed
	[ "$(curls)" = "$n" ] || self_test_fail 'a cached seed was fetched again'

	# Other bytes in the cache are not the seed
	# (TestSeedIsReproducedNotTrusted); ERGO_SEED_FILE is taken without a
	# download, and refused when it is another file.
	echo 'a binary that is not the seed' >"$cache/seed/$sum"
	ERGO_SEED_FILE=$t/curl
	export ERGO_SEED_FILE
	seed_refused 'another file as ERGO_SEED_FILE' "its sha256 is $(sha256_of "$t/curl"), but toolchain/seed.lock says seed-t for $host is $sum" --seed
	ERGO_SEED_FILE=$t/seed
	seed_ok 'ERGO_SEED_FILE was not taken' --seed
	cmp -s "$t/seed" "$cache/seed/$sum" || self_test_fail 'other bytes in the cache were not replaced'
	[ "$(curls)" = "$n" ] || self_test_fail 'ERGO_SEED_FILE was given and curl ran'
	unset ERGO_SEED_FILE

	# The seed reproduces itself from its commit, whatever the working tree
	# holds: drift is in the tree, not in the commit
	# (TestSeedIsReproducedNotTrusted, TestBuildIsAFunctionOfSourceAndGo).
	seed_ok 'a seed that reproduces was refused' --verify-seed
	grep -q '^verify-seed: ok' "$t/run.out" || self_test_fail '--verify-seed said no ok line'
	# A digest that the source does not build, a source that is no commit
	# and a tag of another commit are refused (TestSeedIsReproducedNotTrusted).
	seed_lock "$drift" "$sum" "$url"
	seed_refused 'a seed its source does not build' "but toolchain/seed.lock says $sum" --verify-seed
	seed_lock "$(printf %040d 0)" "$sum" "$url"
	seed_refused 'a source that is no commit' 'is not a commit of' --verify-seed
	seed_lock "$good" "$sum" "$url"
	seed_git tag seed-t "$drift"
	seed_refused 'a tag of another commit' "tag seed-t names $drift" --verify-seed

	# The lock names one native seed, for this host, in the form read here.
	seed_lock "$good" "$sum" "$url"
	cp "$repo/toolchain/seed.lock" "$t/lock"
	lock_refused() {
		sed "$2" "$t/lock" >"$repo/toolchain/seed.lock"
		seed_refused "a lock edited by $2" "$1" --seed
	}
	lock_refused 'names 0 native seeds' '/^built-by/d'
	lock_refused "has no seed-t for $host" "s,^sha256 $host $sum,sha256 plan9/mips $sum,"
	lock_refused 'digest is not 64 lowercase hex digits' "s,$sum,$(echo "$sum" | cut -c 1-63),"
	lock_refused 'url is not an https template' 's,https:,http:,'
	lock_refused 'unknown key' 's,^url ,uri ,'
}

only_stage0=0
stages=2
for arg in "$@"; do
	case $arg in
	--self-test) self_test; exit 0 ;;
	--only-stage0) only_stage0=1 ;;
	--check-fixpoint) stages=3 ;;
	--seed) ensure_seed "${BUILD_ERGO_ROOT:-$root_default}"; echo "$seed_path"; exit 0 ;;
	--verify-seed) verify_seed "${BUILD_ERGO_ROOT:-$root_default}"; exit 0 ;;
	*) echo "build-ergo.sh: unknown argument: $arg" >&2; exit 2 ;;
	esac
done

if [ "$only_stage0$stages" = 13 ]; then echo 'build-ergo.sh: --only-stage0 builds no bin/ergo-self for --check-fixpoint to check' >&2; exit 2; fi
build_both "${BUILD_ERGO_ROOT:-$root_default}" "${BUILD_ERGO_GO:-go}" "$only_stage0" "$stages"
