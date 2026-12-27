#!/bin/sh
# nb2fixpoint.sh [--cold] [OUT]: NB-7a's fixpoint (docs/decisions.md, "the
# compiler builds itself natively on linux/amd64 and stage 2 equals stage
# 3"). Builds compiler/cmd/ergo-nb2 three times, every stage in compiler/
# with ERGO_STD set to the tree's std: OUT/s1 by the tree's bin/ergo (the Go
# route; or NB2FIXPOINT_ERGO), OUT/s2 by OUT/s1 (native) and OUT/s3 by OUT/s2
# (native), each stage's output in OUT/sK.log. With no OUT the images go to a
# scratch folder, removed at the end. It exits 0 only when s2 and s3 are the
# same bytes and not empty; otherwise it exits 1 with one line naming the
# cause: "fixpoint: stage K build exit R" (then the stage's first 5 lines),
# "fixpoint: stage K wrote no image", or "fixpoint: stage 2 differs from
# stage 3: " with both sha256 digests and cmp's line. No timeout and no
# retry: the caller bounds the run. NB2FIXPOINT_DIR and NB2FIXPOINT_PKG name
# the directory the stages build in and the package (compiler,
# ./cmd/ergo-nb2), the same for all three stages, so no path in an image can
# differ between them.
#
# WARM AND COLD (owner, 2026-12-22, q117). The last stage always starts from
# an empty store, OUT/s3.cache, removed after: a fault of a kept store then
# shows as unequal bytes. Stages 1 and 2 may take from the stores an earlier
# run kept, STORE/SEED.XXXXXX/s1 and s2: one folder per stage and per seed,
# where SEED is this host's sha256 in the native stanza of
# toolchain/seed.lock and STORE is NB2FIXPOINT_STORE, else the folder
# "fixpoint" of ergo's cache. (The keys in a store hold the builder's
# identity too, but that identity is what the builder says of itself, so
# stage 1's builder and stage 2's never share a folder.) A run that finds no
# store of its seed, as after a seed bump, builds every stage cold and keeps
# the folders of stages 1 and 2 only if it passes, so a warm run only ever
# reads stores of a run that proved them. A run that fails after stage 1
# removes the kept stores it read: the next run is cold.
# Every stage is cold, and nothing is kept, with --cold; when
# NB2FIXPOINT_ERGO names a builder and NB2FIXPOINT_STORE is not set
# (scripts/seed/bump.sh); and when the script cannot name or write a store.
# The first line says which it is.
#
# Each stage's cache reaches it through the variables the CLI's stores read:
# ERGO_CACHE, XDG_CACHE_HOME and HOME (the store root of compiler/cmd/ergo's
# checkstore.ergo, build_cmd.ergo and warm store) and ERGO_IRC (the shared IR
# compiler root). A stage whose store is not kept also builds with
# ERGO_BUILD=full (the warm store's reference path), and with --fresh when
# the tool's own `build --help` names it.
#
# Each stage's line has the packages it checked, counted as the package
# entries it added to its store, and the packages it took from the store: the
# cold last stage's packages less those.
# "nb2fixpoint.sh --self-test" proves the five outcomes on stub compilers and
# builds nothing real; nb2fixpoint_test.sh proves what is warm and what is
# cold. Run from the repository root.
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

usage='usage: nb2fixpoint.sh [--cold] [OUT] | nb2fixpoint.sh --self-test'
force=
out=
for arg in "$@"; do
	case $arg in
	--cold) force=1 ;;
	-*) echo "$usage" >&2; exit 2 ;;
	*) [ -z "$out" ] || { echo "$usage" >&2; exit 2; }; out=$arg ;;
	esac
done
dir=${NB2FIXPOINT_DIR:-$root/compiler}
pkg=${NB2FIXPOINT_PKG:-./cmd/ergo-nb2}

# drop DIR: remove it, making the IR compiler's read-only entries writable
# first.
drop() {
	[ -n "$1" ] && [ -d "$1" ] || return 0
	chmod -R u+w "$1" 2>/dev/null || true
	rm -rf -- "$1" 2>/dev/null || true
}

# The stores a run does not keep are scratch: remove them on every exit, so
# they leave no files the caller's cleanup cannot remove.
scratch=
filling=
cleanup() {
	for k in 1 2 3; do drop "$out/s$k.cache"; done
	drop "$filling"
	drop "$scratch"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

if [ -z "$out" ]; then
	scratch=$(mktemp -d "${TMPDIR:-/tmp}/nb2fixpoint.XXXXXX")
	out=$scratch
fi
case $out in /*) ;; *) out=$root/$out ;; esac
mkdir -p "$out"

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum <"$1" | cut -d ' ' -f 1
	else
		shasum -a 256 <"$1" | cut -d ' ' -f 1
	fi
}

# seed_digest: this host's sha256 in the lock's native stanza (the one with a
# built-by line), "" when there is none.
seed_digest() {
	[ -f "$root/toolchain/seed.lock" ] || return 0
	hos=$(uname -s)
	harch=$(uname -m)
	case $hos in Linux) hos=linux ;; Darwin) hos=darwin ;; esac
	case $harch in x86_64) harch=amd64 ;; aarch64) harch=arm64 ;; esac
	awk -v platform="$hos/$harch" '
		$1 == "seed" { n++ }
		$1 == "built-by" { native = n }
		$1 == "sha256" && $2 == platform { sum[n] = $3 }
		END { if (native && sum[native] ~ /^[0-9a-f]+$/ && length(sum[native]) == 64) print sum[native] }
	' "$root/toolchain/seed.lock"
}

# store_root: where stores are kept, "" when no variable names a place (the
# rule of ergo's own cache root, compiler/obs/host.Root).
store_root() {
	if [ -n "${NB2FIXPOINT_STORE:-}" ]; then
		case $NB2FIXPOINT_STORE in /*) echo "$NB2FIXPOINT_STORE" ;; *) echo "$root/$NB2FIXPOINT_STORE" ;; esac
	elif [ -n "${ERGO_CACHE:-}" ]; then
		case $ERGO_CACHE in /*) echo "$ERGO_CACHE/fixpoint" ;; esac
	elif [ -n "${XDG_CACHE_HOME:-}" ]; then
		case $XDG_CACHE_HOME in /*) echo "$XDG_CACHE_HOME/ergo/fixpoint" ;; esac
	else
		case ${HOME:-} in
		/*) if [ "$(uname -s)" = Darwin ]; then echo "$HOME/Library/Caches/ergo/fixpoint"; else echo "$HOME/.cache/ergo/fixpoint"; fi ;;
		esac
	fi
}

# proved: the folder of this seed's kept stores, "" when no run proved one.
proved() {
	for p in "$store/$seed".*/proved; do
		[ -f "$p" ] || continue
		p=${p%/proved}
		[ -d "$p/s1" ] && [ -d "$p/s2" ] || continue
		echo "$p"
		return 0
	done
}

# kept is the folder stages 1 and 2 read (a warm run); filling is the folder
# a cold run fills, which becomes a kept one when the run passes. The folder
# is never moved: a store may hold its own absolute path.
kept=
seed=$(seed_digest)
store=$(store_root)
if [ -n "$force" ]; then
	why=--cold
elif [ -n "${NB2FIXPOINT_ERGO:-}" ] && [ -z "${NB2FIXPOINT_STORE:-}" ]; then
	why='NB2FIXPOINT_ERGO names a builder and no NB2FIXPOINT_STORE'
elif [ -z "$seed" ]; then
	why='toolchain/seed.lock names no native seed for this host'
elif [ -z "$store" ]; then
	why='no variable names a cache to keep a store in'
else
	kept=$(proved)
	if [ -z "$kept" ]; then
		why="no store of seed $seed in $store"
		if mkdir -p "$store" 2>/dev/null && filling=$(mktemp -d "$store/$seed.XXXXXX" 2>/dev/null); then
			# What killed runs left: folders a day old that no run proved.
			find "$store" -mindepth 1 -maxdepth 1 -type d -name '*.??????' -mtime +0 2>/dev/null | while IFS= read -r old; do
				[ -f "$old/proved" ] || drop "$old"
			done
		else
			filling=
			why="$why, and none can be written"
		fi
	fi
fi
if [ -n "$kept" ]; then
	echo "stages: 1..2 warm from $kept, 3 cold"
else
	echo "every stage cold: $why"
fi

# entries CACHE: the package entries in a store, one name a line (its other
# files are whole images, build-KEY).
entries() {
	[ -d "$1/nb2/pkgs" ] || return 0
	find "$1/nb2/pkgs" -type f ! -name 'build-*' ! -name '.*' | sort
}

# red: the run failed after stage 1, so a kept store may be the cause.
red() {
	[ -n "$kept" ] || return 0
	rm -f "$kept/proved"
	drop "$kept"
	echo "fixpoint: removed the kept stores of this seed; the next run builds every stage cold"
}

# stage K TOOL: TOOL builds pkg into OUT/sK; any failure ends the run. Sets
# added_K ("" when the builder keeps no store) and secs_K.
stage() {
	k=$1
	tool=$2
	img=$out/s$k
	cache=$out/s$k.cache
	full=full
	fresh=
	rm -f "$img"
	drop "$cache"
	if [ "$k" != 3 ] && [ -n "$kept$filling" ]; then
		cache=${kept:-$filling}/s$k
		full=
	else
		case $(ERGO_CACHE= "$tool" build --help 2>&1 || true) in *--fresh*) fresh=--fresh ;; esac
	fi
	mkdir -p "$cache/xdg" "$cache/home" "$cache/irc"
	entries "$cache" >"$out/s$k.before"
	start=$(date +%s)
	set +e
	(cd "$dir" && ERGO_STD="$root/std" ERGO_CACHE="$cache" XDG_CACHE_HOME="$cache/xdg" HOME="$cache/home" ERGO_IRC="$cache/irc" ERGO_BUILD="$full" "$tool" build -o "$img" "$pkg" $fresh) >"$out/s$k.log" 2>&1
	r=$?
	set -e
	eval "secs_$k=$(($(date +%s) - start))"
	if [ "$r" != 0 ]; then
		echo "fixpoint: stage $k build exit $r"
		head -n 5 "$out/s$k.log"
		[ "$k" = 1 ] || red
		exit 1
	fi
	[ -s "$img" ] || { echo "fixpoint: stage $k wrote no image"; [ "$k" = 1 ] || red; exit 1; }
	added=
	if [ -d "$cache/nb2/pkgs" ]; then
		added=$(entries "$cache" | comm -13 "$out/s$k.before" - | wc -l | tr -d ' ')
	fi
	eval "added_$k=\$added"
	rm -f "$out/s$k.before"
}

# report K: stage K's line; it needs the last stage's count.
report() {
	eval "added=\$added_$1 secs=\$secs_$1"
	heat=cold
	[ "$1" = 3 ] || [ -z "$kept" ] || heat=warm
	if [ -z "$added" ]; then
		count='uncounted: the builder keeps no store'
	elif [ -z "$added_3" ]; then
		count="$added packages checked, taken uncounted: stage 3 keeps no store"
	else
		count="$added packages checked, $((added_3 - added)) taken from the store"
	fi
	echo "stage $1: $heat, $count, $secs s"
}

stage 1 "${NB2FIXPOINT_ERGO:-$root/bin/ergo}"
stage 2 "$out/s1"
stage 3 "$out/s2"
for k in 1 2 3; do report $k; done
sum2=$(sha256_of "$out/s2")
sum3=$(sha256_of "$out/s3")
set +e
d=$(cmp "$out/s2" "$out/s3" 2>&1)
r=$?
set -e
if [ "$r" != 0 ]; then
	echo "fixpoint: stage 2 differs from stage 3: sha256 $sum2 and $sum3: $d"
	red
	exit 1
fi
if [ -n "$filling" ]; then
	# Another run may have proved this seed meanwhile: one is enough.
	if [ -z "$(proved)" ]; then
		: >"$filling/proved"
		filling=
	fi
fi
n=$(wc -c <"$out/s3" | tr -d ' ')
echo "fixpoint: ok (stage2 == stage3, $n bytes)"
echo "fixpoint: stage 2 equals stage 3 (sha256 $sum3); last stage cold"
