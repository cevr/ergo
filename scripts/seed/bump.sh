#!/bin/sh
# bump.sh lock NAME COMMIT | verify --chain | --self-test
#
# The seed bump, with no Go: how the compiler moves on when the compiler
# that builds it is the one before it (docs/tooling.md, "Seed bump"; the
# chain is docs/specs/release-and-governance.md, items 5, 7 and 9).
#
#   lock NAME COMMIT   builds COMMIT's compiler/cmd/ergo from the current
#                      seed (the native stanza of toolchain/seed.lock at
#                      HEAD) to a fixpoint, keeps stage 3 in the seed cache
#                      under its digest, and prints the new lock to stdout.
#                      All else, the image's path included, goes to stderr,
#                      so "bump.sh lock seed-2 HEAD >toolchain/seed.lock" is
#                      the whole edit. It publishes nothing and makes no tag.
#   verify --chain     builds the locked seed's source from the seed of the
#                      lock before it, to a fixpoint, and requires the
#                      lock's digest. build-ergo.sh --verify-seed shows that
#                      a seed rebuilds itself; a seed that inserts something
#                      into what it builds passes that and fails this.
#
# The lock before is the one at the parent of the commit that brought in the
# locked seed's name and source: a later commit that edits only a comment, a
# url or another host's digest is not a bump. A lock that is changed in the
# working tree is verified against HEAD's.
#
# While the lock has no native stanza, the current seed is the Go-built
# tree: lock starts from bin/ergo, which must exist (it is not built here).
# The first native seed therefore has no native seed before it, and verify
# --chain says so, names the Go-built seed's tag and exits 0.
#
# The stages are compiler/nb2/nb2fixpoint.sh's, over a clean export (git
# archive) of the source commit. The seeds and the cache are
# scripts/build-ergo.sh --seed's: ERGO_SEED_FILE names a copy of the seed to
# start from. A lock printed here has one sha256 line, for this host.
#
# BUMP_ROOT names another repository (default: this script's);
# --self-test uses it to run both commands over stub compilers in a scratch
# repository with two seeds, and builds nothing real.
set -eu

self=$0
case $self in /*) ;; *) self=$(pwd)/$self ;; esac
tools=$(cd "$(dirname "$0")/../.." && pwd -P)
root=$(cd "${BUMP_ROOT:-$tools}" && pwd -P)
lock_file=toolchain/seed.lock

fail() {
	echo "bump.sh: $1" >&2
	exit 1
}

# A stage's cache holds read-only entries, so they are made writable first.
scratch=
on_exit() {
	[ -n "$scratch" ] || return 0
	chmod -R u+w "$scratch" 2>/dev/null || true
	rm -rf -- "$scratch"
}
trap on_exit EXIT
trap 'exit 1' HUP INT TERM

make_scratch() {
	scratch=$(mktemp -d "${TMPDIR:-/tmp}/ergo-seed-bump.XXXXXX")
	[ -n "$scratch" ] && [ -d "$scratch" ] || fail 'no scratch directory'
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum <"$1" | cut -d ' ' -f 1
	else
		shasum -a 256 <"$1" | cut -d ' ' -f 1
	fi
}

# host_platform: this host as the lock names it (build-ergo.sh's rule).
host_platform() {
	hos=$(uname -s)
	harch=$(uname -m)
	case $hos in Linux) hos=linux ;; Darwin) hos=darwin ;; esac
	case $harch in x86_64) harch=amd64 ;; aarch64) harch=arm64 ;; esac
	echo "$hos/$harch"
}

# stanzas native|other FILE: the lock's native stanza, or all the rest, as
# written. A stanza starts at its seed line, or at the comment lines right
# above it, and is native when it holds a built-by line (cutNative of
# scripts/bootstrap/lock.go).
stanzas() {
	awk -v want="$1" '
		function flush(end,    i) {
			if (native == (want == "native")) for (i = start; i < end; i++) print line[i]
			start = end
			native = 0
		}
		{ line[NR] = $0; key[NR] = $1 }
		END {
			start = 1
			native = 0
			for (n = 1; n <= NR; n++) {
				if (key[n] == "seed") {
					s = n
					while (s > start && line[s - 1] ~ /^#/) s--
					flush(s)
				}
				if (key[n] == "built-by") native = 1
			}
			flush(NR + 1)
		}' "$2"
}

# field native|other FILE KEY: the value of KEY in those stanzas, "" for none.
field() { stanzas "$1" "$2" | awk -v key="$3" '$1 == key { print $2 }'; }

# digest_of FILE PLATFORM: the native seed's sha256 for PLATFORM, "" for none.
digest_of() { stanzas native "$1" | awk -v p="$2" '$1 == "sha256" && $2 == p { print $3 }'; }

# seed_id FILE: which native seed a lock names, "" for none.
seed_id() { stanzas native "$1" | awk '$1 == "seed" || $1 == "source" { printf "%s %s ", $1, $2 }'; }

# lock_at COMMIT FILE: COMMIT's lock, or an empty file when it has none.
lock_at() {
	if git -C "$root" cat-file -e "$1:$lock_file" 2>/dev/null; then
		git -C "$root" show "$1:$lock_file" >"$2"
	else
		: >"$2"
	fi
}

# check_tag NAME COMMIT: a tag of a seed's name names the seed's source.
check_tag() {
	tagged=$(git -C "$root" rev-parse --verify --quiet "refs/tags/$1^{commit}") || return 0
	[ "$tagged" = "$2" ] || fail "tag $1 names $tagged, not $2"
}

# seed_file LOCK: the path of the verified native seed LOCK names, by
# build-ergo.sh --seed over a tree that holds only that lock.
seed_file() {
	mkdir -p "$scratch/at/toolchain"
	cp "$1" "$scratch/at/$lock_file"
	BUILD_ERGO_ROOT="$scratch/at" sh "$tools/scripts/build-ergo.sh" --seed
}

# fixpoint TOOL COMMIT: builds COMMIT's CLI from TOOL in three stages and
# sets image to stage 3 and digest to its sha256; ends the run when stage 2
# and stage 3 differ or a stage fails (nb2fixpoint.sh names the cause).
fixpoint() {
	mkdir "$scratch/src"
	git -C "$root" archive -o "$scratch/src.tar" "$2"
	tar -x -f "$scratch/src.tar" -C "$scratch/src"
	[ -d "$scratch/src/compiler/cmd/ergo" ] || fail "$2 has no compiler/cmd/ergo to build"
	(cd "$scratch/src" && NB2FIXPOINT_ERGO="$1" NB2FIXPOINT_DIR='' NB2FIXPOINT_PKG=./cmd/ergo sh "$tools/compiler/nb2/nb2fixpoint.sh" "$scratch/out") >&2 ||
		fail "$2 reaches no fixpoint from $1: no lock names it"
	image=$scratch/out/s3
	digest=$(sha256_of "$image")
}

lock() {
	name=$1
	printf '%s\n' "$name" | grep -q -x '[A-Za-z0-9][A-Za-z0-9._-]*' || fail "not a seed name: $name"
	commit=$(git -C "$root" rev-parse --verify --quiet "$2^{commit}") || fail "$2 is not a commit of $root"
	platform=$(host_platform)
	make_scratch
	lock_at HEAD "$scratch/current"
	for k in native other; do
		[ "$(field $k "$scratch/current" seed)" != "$name" ] || fail "$lock_file already names a seed $name"
	done
	check_tag "$name" "$commit"

	before=$(field native "$scratch/current" seed)
	if [ -n "$before" ]; then
		tool=$(seed_file "$scratch/current") || fail "the current seed, $before, is not here"
		url=$(field native "$scratch/current" url)
	else
		tool=$root/bin/ergo
		[ -x "$tool" ] || fail "$lock_file names no native seed, so the first one is built from the Go-built tree, and there is no $tool"
		before='the Go-built tree (bin/ergo)'
		url=$(field other "$scratch/current" url)
	fi
	echo "bump.sh: building $commit from $before" >&2
	fixpoint "$tool" "$commit"

	rest=$(stanzas other "$scratch/current")
	{
		[ -z "$rest" ] || printf '%s\n\n' "$rest"
		echo "# The native seed: compiler/cmd/ergo at its source, stage 3 (equal to stage 2)"
		echo "# from $before. One sha256 line for each host a seed exists for."
		echo '# Reproduce: sh scripts/build-ergo.sh --verify-seed (from itself) and'
		echo '# sh scripts/seed/bump.sh verify --chain (from the seed before it)'
		echo "seed $name"
		echo "source $commit"
		echo 'package ./compiler/cmd/ergo'
		echo 'built-by native'
		[ -z "$url" ] || echo "url $url"
		echo "sha256 $platform $digest"
	} >"$scratch/new"
	# The lock's reader keeps the image under the new digest, so a lock that
	# it cannot read is never printed.
	kept=$(ERGO_SEED_FILE=$image && export ERGO_SEED_FILE && seed_file "$scratch/new") || fail 'the new lock does not name the image it was made from'
	echo "bump.sh: $name for $platform is $kept" >&2
	cat "$scratch/new"
}

# find_before ID: write the lock before the one that brought in the seed ID
# to $scratch/before.
find_before() {
	lock_at HEAD "$scratch/before"
	[ "$(seed_id "$scratch/before")" = "$1" ] || return 0
	for c in $(git -C "$root" log --topo-order --format=%H HEAD -- "$lock_file"); do
		if parent=$(git -C "$root" rev-parse --verify --quiet "$c^"); then
			lock_at "$parent" "$scratch/before"
		else
			[ "$(git -C "$root" rev-parse --is-shallow-repository)" = false ] || fail "the history of $lock_file is cut off (a shallow clone): fetch it"
			: >"$scratch/before"
		fi
		[ "$(seed_id "$scratch/before")" = "$1" ] || return 0
	done
	fail "no commit brought in the seed of $lock_file"
}

verify_chain() {
	[ -f "$root/$lock_file" ] || fail "no $lock_file in $root"
	make_scratch
	cp "$root/$lock_file" "$scratch/current"
	name=$(field native "$scratch/current" seed)
	[ -n "$name" ] || fail "$lock_file names no native seed: there is no chain to verify"
	commit=$(field native "$scratch/current" source)
	git -C "$root" rev-parse --verify --quiet "$commit^{commit}" >/dev/null || fail "the source of $name, $commit, is not a commit of $root; fetch it (tag $name)"
	check_tag "$name" "$commit"

	find_before "$(seed_id "$scratch/current")"
	before=$(field native "$scratch/before" seed)
	if [ -z "$before" ]; then
		go_seed=$(field other "$scratch/before" seed)
		echo "verify --chain: ok ($name is the first native seed: the seed before it is the Go-built tree, tag ${go_seed:-none}; nothing was rebuilt)"
		return 0
	fi
	platform=$(host_platform)
	want=$(digest_of "$scratch/current" "$platform")
	[ -n "$want" ] || fail "$lock_file has no $name for $platform (no sha256 $platform line)"
	tool=$(seed_file "$scratch/before") || fail "the seed before $name, $before, is not here; with a copy of it, set ERGO_SEED_FILE to its path and run bump.sh verify --chain again"
	echo "bump.sh: building $name from $before" >&2
	fixpoint "$tool" "$commit"
	[ "$digest" = "$want" ] || fail "broken chain: $before builds $commit to sha256 $digest, but $lock_file says $name for $platform is $want"
	echo "verify --chain: ok ($before builds $name from $commit: sha256 $want)"
}

self_test_fail() {
	echo "self-test: $1" >&2
	[ ! -s "$t/err" ] || cat "$t/err" >&2
	exit 1
}

# self_test: a "compiler" is a shell script and its source is that script
# (compiler/cmd/ergo/stub), so stage 1 is the source's text. A stub also
# copies its own "# mark" lines into what it builds, as a compiler that
# inserts itself does: the mark in an image shows which seed built it.
self_test() {
	make_scratch
	t=$scratch
	repo=$t/repo
	host=$(host_platform)
	mkdir -p "$repo/toolchain" "$repo/compiler/cmd/ergo" "$repo/std" "$repo/bin"
	unset ERGO_SEED_FILE
	ERGO_CACHE=$t/cache
	export ERGO_CACHE

	# stub KIND VERSION: the source of a stub compiler: same (a fixpoint),
	# grow (each generation adds a line) or fail.
	stub() {
		echo '#!/bin/sh'
		echo '[ "$1" = build ] && [ "$2" = -o ] && [ "$4" = ./cmd/ergo ] && [ -d "$ERGO_STD" ] || exit 2'
		case $1 in
		same) echo '{ cat cmd/ergo/stub; grep "^# mark" "$0"; } >"$3"' ;;
		grow) echo '{ cat "$0"; echo "# one more generation"; } >"$3"' ;;
		fail) echo 'echo "stub: refused"; exit 3' ;;
		esac
		echo 'chmod +x "$3"'
		echo "# version $2"
	}
	repo_git() {
		git -C "$repo" -c user.name=self-test -c user.email=self-test@ergo.invalid -c commit.gpgsign=false -c tag.gpgsign=false -c core.hooksPath=/dev/null "$@"
	}
	# commit_all SUBJECT: commit the scratch tree and print the commit.
	commit_all() {
		repo_git add compiler std toolchain
		repo_git commit -q -m "$1"
		repo_git rev-parse HEAD
	}
	run() { BUMP_ROOT="$repo" sh "$self" "$@" >"$t/out" 2>"$t/err"; }
	# refused LABEL TEXT ARG...: the run exits nonzero, prints nothing to
	# stdout, keeps no image and says TEXT.
	refused() {
		label=$1
		text=$2
		shift 2
		kept_before=$(ls "$ERGO_CACHE/seed" 2>/dev/null || true)
		if run "$@"; then self_test_fail "$label: accepted"; fi
		[ ! -s "$t/out" ] || self_test_fail "$label: printed $(cat "$t/out")"
		grep -q -F -e "$text" "$t/err" || self_test_fail "$label: the refusal does not say: $text"
		[ "$(ls "$ERGO_CACHE/seed" 2>/dev/null || true)" = "$kept_before" ] || self_test_fail "$label: an image was kept"
	}
	# locked NAME COMMIT IMAGE: the last run printed the lock of IMAGE, kept
	# it and left the Go-built stanza as it was.
	locked() {
		sum=$(sha256_of "$3")
		stanzas native "$t/out" | grep -v '^#' >"$t/got"
		printf 'seed %s\nsource %s\npackage ./compiler/cmd/ergo\nbuilt-by native\nurl %s\nsha256 %s %s\n' "$1" "$2" "$url" "$host" "$sum" >"$t/want"
		cmp -s "$t/got" "$t/want" || self_test_fail "lock $1 printed $(cat "$t/out")"
		[ "$(stanzas other "$t/out")" = "$(cat "$t/go-lock")" ] || self_test_fail "lock $1 changed the Go-built stanza"
		grep -q -F "$ERGO_CACHE/seed/$sum" "$t/err" || self_test_fail "lock $1 did not name the image it kept"
		cmp -s "$3" "$ERGO_CACHE/seed/$sum" && [ -x "$ERGO_CACHE/seed/$sum" ] || self_test_fail "lock $1 kept another image"
	}

	url='https://example.invalid/{seed}/ergo-{goos}-{goarch}'
	printf '# the Go-built seed\nseed seed-0\nsource %040d\ngo go1.27.4\npackage ./cmd/ergo\nurl %s\nsha256 %s %064d\n' 0 "$url" "$host" 0 >"$t/go-lock"
	cp "$t/go-lock" "$repo/$lock_file"
	: >"$repo/std/ergo.mod"
	stub same 1 >"$repo/compiler/cmd/ergo/stub"
	repo_git init -q
	c1=$(commit_all 'source of seed-1')

	# The first native seed, from the Go-built tree.
	refused 'no first compiler' "there is no $repo/bin/ergo" lock seed-1 HEAD
	refused 'a chain with no native seed' 'names no native seed' verify --chain
	stub same go >"$repo/bin/ergo"
	chmod +x "$repo/bin/ergo"
	run lock seed-1 HEAD || self_test_fail 'lock seed-1 failed'
	stub same 1 >"$t/v1"
	locked seed-1 "$c1" "$t/v1"
	cp "$t/out" "$repo/$lock_file"
	commit_all 'bump to seed-1' >/dev/null
	run verify --chain || self_test_fail 'the chain of the first native seed was refused'
	grep -q 'seed-1 is the first native seed: .* tag seed-0;' "$t/out" || self_test_fail "the first native seed's chain says $(cat "$t/out")"

	# The second seed, from the first and not from bin/ergo, which now fails,
	# written over the lock it is made from.
	stub fail go >"$repo/bin/ergo"
	stub same 2 >"$repo/compiler/cmd/ergo/stub"
	c2=$(commit_all 'source of seed-2')
	BUMP_ROOT="$repo" sh "$self" lock seed-2 "$c2" >"$repo/$lock_file" 2>"$t/err" || self_test_fail 'lock seed-2 failed'
	cp "$repo/$lock_file" "$t/out"
	stub same 2 >"$t/v2"
	locked seed-2 "$c2" "$t/v2"
	[ -z "$(repo_git tag)" ] || self_test_fail 'lock made a tag'
	refused 'a name in use' 'already names a seed seed-1' lock seed-1 HEAD
	refused 'a name of the Go-built seed' 'already names a seed seed-0' lock seed-0 HEAD
	refused 'a source that is no commit' 'is not a commit of' lock seed-3 no-such-commit
	repo_git tag seed-3 "$c1"
	refused 'a tag of another commit' "tag seed-3 names $c1" lock seed-3 HEAD
	echo 'lock: ok'

	# The chain holds before the bump is committed, after it, and after a
	# later commit that edits the lock and bumps nothing.
	chain_ok() {
		run verify --chain || self_test_fail "$1: the chain was refused"
		grep -q -F "ok (seed-1 builds seed-2 from $c2: sha256 $(sha256_of "$t/v2"))" "$t/out" || self_test_fail "$1: the chain says $(cat "$t/out")"
	}
	chain_ok 'an uncommitted bump'
	commit_all 'bump to seed-2' >/dev/null
	chain_ok 'a committed bump'
	echo '# a note' >>"$repo/$lock_file"
	commit_all 'a note in the lock' >/dev/null
	chain_ok 'a lock edited after its bump'
	mv "$ERGO_CACHE/seed/$(sha256_of "$t/v1")" "$t/seed-1"
	refused 'a lost seed before' 'the seed before seed-2, seed-1, is not here' verify --chain
	ERGO_SEED_FILE=$t/seed-1
	export ERGO_SEED_FILE
	chain_ok 'the seed before from ERGO_SEED_FILE'
	unset ERGO_SEED_FILE
	echo 'chain: ok'

	# A source that is no fixpoint, and one that does not build, make no lock.
	stub grow 3 >"$repo/compiler/cmd/ergo/stub"
	commit_all 'a compiler that grows' >/dev/null
	refused 'a compiler that grows' 'fixpoint: stage 2 differs from stage 3' lock seed-4 HEAD
	stub fail 4 >"$repo/compiler/cmd/ergo/stub"
	commit_all 'a compiler that fails' >/dev/null
	refused 'a compiler that fails' 'fixpoint: stage 2 build exit 3' lock seed-4 HEAD
	echo 'not a fixpoint refused: ok'

	# A seed that inserts a mark into what it builds rebuilds itself, so
	# --verify-seed accepts it; the seed before it does not build it.
	{ cat "$t/v2"; echo '# mark'; } >"$t/marked"
	good=$(sha256_of "$t/v2")
	bad=$(sha256_of "$t/marked")
	sed "s/$good/$bad/" "$repo/$lock_file" >"$t/lock"
	cp "$t/lock" "$repo/$lock_file"
	ERGO_SEED_FILE="$t/marked" BUILD_ERGO_ROOT="$repo" sh "$tools/scripts/build-ergo.sh" --verify-seed >"$t/out" 2>"$t/err" || self_test_fail 'the marked seed does not rebuild itself'
	refused 'a broken chain' "seed-1 builds $c2 to sha256 $good, but $lock_file says seed-2 for $host is $bad" verify --chain
	echo 'broken chain names both digests: ok'
	echo 'self-test: ok'
}

case $#:${1:-}:${2:-} in
3:lock:*) lock "$2" "$3" ;;
2:verify:--chain) verify_chain ;;
1:--self-test:) self_test ;;
*)
	echo 'usage: bump.sh lock NAME COMMIT | bump.sh verify --chain | bump.sh --self-test' >&2
	exit 2
	;;
esac
