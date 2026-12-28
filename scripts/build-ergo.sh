#!/bin/sh
# build-ergo.sh [--only-stage0] | --seed | --verify-seed | --self-test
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
#   bin/execkeeper compiler/cmd/execkeeper, the keeper of the programs a law
#                  the interpreter runs starts, on Linux only, built by the
#                  fresh bin/ergo-self (stage 0 refuses its extern c):
#                  (cd compiler && ../bin/ergo-self build -o OUT ./cmd/execkeeper)
#
# Each build goes to bin/.ergo.tmp.$$ (resp. bin/.ergo-self.tmp.$$,
# bin/.unitjudge.tmp.$$ and bin/.landreach.tmp.$$) and is moved onto its destination only when the
# destination is absent or cmp -s reports different bytes; otherwise the
# staged file is removed. --only-stage0 builds only bin/ergo.
#
# After a build that succeeds in a git checkout, bin/.build-ergo.stamp
# records the stamp version, script digest, mode, input key (git index
# entries, dirty/untracked file digests, Go binary/config digests, build
# environment) and the sha256 of each output. A later call with the same
# mode, equal key and matching output digests prints one line and exits 0
# without calling go or any ergo. Any doubt builds: no git or non-root
# checkout, any changed/unstaged/untracked input, any ignored file outside
# the known non-input directories, bin/std or share/ergo/std, external
# ERGO_STD/ERGO_SCHEMATA/ERGO_GO/GOWORK/go.work, another Go binary/config
# or build environment, another mode (--only-stage0), a missing or changed
# output, another stamp/script version, or BUILD_ERGO_NO_STAMP=1.
#
# BUILD_ERGO_ROOT and BUILD_ERGO_GO name the tree and the go command
# (defaults: this script's repository root and "go"); --self-test uses
# them to run the real build paths over stub compilers in a scratch
# tree and proves unchanged-mtime preservation, changed-bytes
# replacement, failed-build preservation, and the stamp rules. It builds
# nothing real.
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

STAMP_VERSION=1

self=$0
case $self in /*) ;; *) self=$(pwd)/$self ;; esac
root_default=$(cd "$(dirname "$0")/.." && pwd -P)

cleanup=
scratch=
stamp_tmp=
on_exit() {
	[ -z "$cleanup" ] || rm -f -- $cleanup
	[ -z "$scratch" ] || remove_scratch
	[ -z "$stamp_tmp" ] || rm -rf -- "$stamp_tmp"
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

stamp_drop_tmp() {
	if [ -n "$stamp_tmp" ]; then
		rm -rf -- "$stamp_tmp"
		stamp_tmp=
	fi
}

# resolve_path PATH: canonical path with symlinks resolved, without running PATH.
resolve_path() {
	if command -v realpath >/dev/null 2>&1; then
		realpath "$1" 2>/dev/null && return 0
	fi
	if command -v readlink >/dev/null 2>&1 && readlink -f "$1" >/dev/null 2>&1; then
		readlink -f "$1"
		return 0
	fi
	rp=$1
	rp_n=0
	while [ -L "$rp" ]; do
		rp_n=$((rp_n + 1))
		[ "$rp_n" -le 40 ] || return 1
		rp_dir=$(cd "$(dirname "$rp")" 2>/dev/null && pwd -P) || return 1
		rp_t=$(readlink "$rp" 2>/dev/null) || return 1
		case $rp_t in
		/*) rp=$rp_t ;;
		*) rp="$rp_dir/$rp_t" ;;
		esac
	done
	rp_dir=$(cd "$(dirname "$rp")" 2>/dev/null && pwd -P) || return 1
	printf '%s/%s\n' "$rp_dir" "$(basename "$rp")"
}

# resolve_cmd CMD: resolved executable file path of CMD without executing it.
resolve_cmd() {
	case $1 in
	''|-*) return 1 ;;
	*/*)
		[ -f "$1" ] && [ -x "$1" ] || return 1
		resolve_path "$1"
		;;
	*)
		rc_found=$(command -v "$1" 2>/dev/null) || return 1
		case $rc_found in
		/*) [ -f "$rc_found" ] && [ -x "$rc_found" ] && resolve_path "$rc_found" ;;
		*) return 1 ;;
		esac
		;;
	esac
}

# stamp_outputs MODE: relative paths of the binaries MODE produces.
stamp_outputs() {
	if [ "$1" = only-stage0 ]; then
		echo 'bin/ergo'
		return 0
	fi
	if [ "$(uname -s)" = Linux ]; then
		echo 'bin/ergo bin/ergo-self bin/unitjudge bin/landreach bin/execkeeper'
	else
		echo 'bin/ergo bin/ergo-self bin/unitjudge bin/landreach'
	fi
}

# stamp_goenv_path: the go/env file Go reads, or "off".
stamp_goenv_path() {
	if [ "${GOENV:-}" = off ]; then
		echo off
		return 0
	fi
	if [ -n "${GOENV:-}" ]; then
		printf '%s\n' "$GOENV"
		return 0
	fi
	case $(uname -s) in
	Darwin)
		[ -n "${HOME:-}" ] || { echo off; return 0; }
		printf '%s/Library/Application Support/go/env\n' "$HOME"
		;;
	*)
		if [ -n "${XDG_CONFIG_HOME:-}" ]; then
			printf '%s/go/env\n' "$XDG_CONFIG_HOME"
		elif [ -n "${HOME:-}" ]; then
			printf '%s/.config/go/env\n' "$HOME"
		else
			echo off
		fi
		;;
	esac
}

# stamp_build_env: canonical sorted lines for every build-affecting env var
# (all GO*, CGO_*, ERGO_*, and C/linker toolchain vars, minus pure
# scheduling, cache-location and runner-wrapper variables).
stamp_build_env() {
	awk '
	BEGIN {
		for (k in ENVIRON) {
			if (!(k ~ /^(GO|CGO_|ERGO_)/ || k ~ /^(CC|CXX|AR|LD|CFLAGS|CPPFLAGS|CXXFLAGS|LDFLAGS)$/)) continue
			if (k ~ /^(GOMAXPROCS|GOMEMLIMIT|GOTMPDIR|GOCACHE|GOMODCACHE|GOPATH|GOTELEMETRY|GOTELEMETRYDIR)$/) continue
			if (k ~ /^(ERGO_CACHE|ERGO_IRC|ERGO_STAGE_REPORT|ERGO_PARITY_LOG|ERGO_ROUTE|ERGO_TEST_CLI|ERGO_TEST_SELF_CLI|ERGO_BUILD_DEFAULT|ERGO_WORK_SOURCE|ERGO_MAIN_CHECKOUT)$/) continue
			if (k ~ /^ERGO_(BUDGET|GATE_|VERIFY_|BACKLOG_|BOUND_)/) continue
			v = ENVIRON[k]
			gsub(/%/, "%25", v)
			gsub(/\n/, "%0A", v)
			gsub(/\r/, "%0D", v)
			print "env " k "=" v
		}
	}' | LC_ALL=C sort
}

# stamp_allowed_ignored PATH: only these top-level ignored dirs are never
# read by any of the five builds (bin/std is refused separately).
stamp_allowed_ignored() {
	case $1 in
	bin/|tmp/|.ergo-run/|.bootstrap/|site/tokens/node_modules/) return 0 ;;
	*) return 1 ;;
	esac
}

# stamp_compute_key ROOT GO MODE: compute stamp_key, stamp_script_sum and
# stamp_hashed_files without invoking GO or any ergo and without reading
# tracked files when git can answer. Returns 1 on any doubt.
stamp_compute_key() {
	sk_root=$1
	sk_go=$2
	sk_mode=$3
	stamp_key=
	stamp_script_sum=
	stamp_hashed_files=0

	[ -f "$self" ] && [ -r "$self" ] || return 1
	stamp_script_sum=$(sha256_of "$self") || return 1
	stamp_hashed_files=$((stamp_hashed_files + 1))

	command -v git >/dev/null 2>&1 || return 1
	sk_root_real=$(cd "$sk_root" 2>/dev/null && pwd -P) || return 1
	sk_top=$(git --no-optional-locks -C "$sk_root_real" rev-parse --show-toplevel 2>/dev/null) || return 1
	sk_top_real=$(cd "$sk_top" 2>/dev/null && pwd -P) || return 1
	[ "$sk_top_real" = "$sk_root_real" ] || return 1

	# Refuse external paths or hidden std dirs that git here cannot observe.
	[ -z "${ERGO_STD:-}" ] || return 1
	[ -z "${ERGO_SCHEMATA:-}" ] || return 1
	case ${ERGO_GO:-} in ''|system) ;; *) return 1 ;; esac
	[ ! -e "$sk_root_real/bin/std" ] || return 1
	[ ! -e "$sk_root_real/share/ergo/std" ] || return 1

	# Refuse active GOWORK or any go.work at or above ROOT.
	if [ "${GOWORK:-}" != off ]; then
		[ -z "${GOWORK:-}" ] || return 1
		sk_gw=$sk_root_real
		while :; do
			[ ! -e "$sk_gw/go.work" ] || return 1
			sk_gwp=$(dirname "$sk_gw")
			[ "$sk_gwp" != "$sk_gw" ] || break
			sk_gw=$sk_gwp
		done
	fi

	# Identify the go binary and its configuration without calling go.
	sk_go_real=$(resolve_cmd "$sk_go") || return 1
	sk_go_sum=$(sha256_of "$sk_go_real") || return 1
	stamp_hashed_files=$((stamp_hashed_files + 1))
	sk_goroot_def=$(dirname "$(dirname "$sk_go_real")")
	if [ -n "${GOROOT:-}" ]; then
		sk_goroot=$(cd "$GOROOT" 2>/dev/null && pwd -P) || return 1
	else
		sk_goroot=$sk_goroot_def
	fi
	sk_go_ver_sum=missing
	sk_go_ver_line=
	if [ -f "$sk_goroot/VERSION" ]; then
		sk_go_ver_sum=$(sha256_of "$sk_goroot/VERSION") || return 1
		stamp_hashed_files=$((stamp_hashed_files + 1))
		IFS= read -r sk_go_ver_line <"$sk_goroot/VERSION" || true
	elif [ -e "$sk_goroot/VERSION" ]; then
		return 1
	fi
	sk_go_env_sum=missing
	if [ -f "$sk_goroot/go.env" ]; then
		sk_go_env_sum=$(sha256_of "$sk_goroot/go.env") || return 1
		stamp_hashed_files=$((stamp_hashed_files + 1))
	elif [ -e "$sk_goroot/go.env" ]; then
		return 1
	fi
	sk_go_compile_sum=default
	if [ "$sk_goroot" != "$sk_goroot_def" ]; then
		sk_plat=$(host_platform | tr / _)
		sk_compile="$sk_goroot/pkg/tool/$sk_plat/compile"
		[ -f "$sk_compile" ] || return 1
		sk_go_compile_sum=$(sha256_of "$sk_compile") || return 1
		stamp_hashed_files=$((stamp_hashed_files + 1))
	fi
	# Refuse if GOTOOLCHAIN may auto-switch to another Go binary.
	if [ "${GOTOOLCHAIN:-}" != local ]; then
		if [ -f "$sk_root_real/go.mod" ]; then
			sk_mod_tc=$(awk '$1 == "toolchain" && NF >= 2 { print $2; exit }' "$sk_root_real/go.mod")
			if [ -n "$sk_mod_tc" ] && [ -n "$sk_go_ver_line" ] && [ "$sk_go_ver_line" != "$sk_mod_tc" ]; then
				return 1
			fi
		fi
		case ${GOTOOLCHAIN:-} in
		''|auto) ;;
		*)
			if [ -z "$sk_go_ver_line" ] || { [ "$GOTOOLCHAIN" != "$sk_go_ver_line" ] && [ "$GOTOOLCHAIN" != "${sk_go_ver_line}+auto" ] && [ "$GOTOOLCHAIN" != "${sk_go_ver_line}+path" ]; }; then
				return 1
			fi
			;;
		esac
	fi
	sk_goenv_sum=off
	sk_goenv_file=$(stamp_goenv_path)
	if [ "$sk_goenv_file" != off ]; then
		if [ -f "$sk_goenv_file" ]; then
			sk_goenv_sum=$(sha256_of "$sk_goenv_file") || return 1
			stamp_hashed_files=$((stamp_hashed_files + 1))
		elif [ -e "$sk_goenv_file" ]; then
			return 1
		else
			sk_goenv_sum=missing
		fi
	fi

	stamp_tmp=$(mktemp -d "${TMPDIR:-/tmp}/build-ergo-stamp.XXXXXX") || return 1

	# Git index entries (0 working-tree files hashed here).
	git --no-optional-locks -C "$sk_root_real" ls-files -v -s -z >"$stamp_tmp/idx.z" 2>/dev/null || { stamp_drop_tmp; return 1; }
	sk_idx_sum=$(sha256_of "$stamp_tmp/idx.z") || { stamp_drop_tmp; return 1; }
	git --no-optional-locks -c core.quotepath=true -C "$sk_root_real" ls-files -v -s >"$stamp_tmp/idx.txt" 2>/dev/null || { stamp_drop_tmp; return 1; }
	awk '
		$1 != "H" || $4 != 0 { exit 2 }
		$2 == "100644" || $2 == "100755" { next }
		$2 != "120000" { exit 2 }
		{ sub(/^[^\t]*\t/, ""); print }
	' "$stamp_tmp/idx.txt" >"$stamp_tmp/idx.links" || { stamp_drop_tmp; return 1; }
	while IFS= read -r sk_spath; do
		[ -n "$sk_spath" ] || continue
		case $sk_spath in '"'*) stamp_drop_tmp; return 1 ;; esac
		sk_ltarget=$(resolve_path "$sk_root_real/$sk_spath") || { stamp_drop_tmp; return 1; }
		[ -f "$sk_ltarget" ] || { stamp_drop_tmp; return 1; }
		case $sk_ltarget in
		"$sk_root_real"/bin/*|"$sk_root_real"/tmp/*|"$sk_root_real"/.ergo-run/*|"$sk_root_real"/.bootstrap/*|"$sk_root_real"/site/tokens/node_modules/*) stamp_drop_tmp; return 1 ;;
		"$sk_root_real"/*) ;;
		*) stamp_drop_tmp; return 1 ;;
		esac
	done <"$stamp_tmp/idx.links"

	# Working-tree modifications, untracked files, and ignored entries.
	git --no-optional-locks -c core.quotepath=true -c core.fsmonitor=false -C "$sk_root_real" status --porcelain=v1 --no-renames -uall --ignored=traditional >"$stamp_tmp/status" 2>/dev/null || { stamp_drop_tmp; return 1; }
	: >"$stamp_tmp/dirty"
	while IFS= read -r sk_line; do
		[ -n "$sk_line" ] || continue
		sk_rest=${sk_line#??}
		sk_xy=${sk_line%"$sk_rest"}
		case $sk_rest in ' '*) sk_p=${sk_rest#' '} ;; *) stamp_drop_tmp; return 1 ;; esac
		if [ "$sk_xy" = '!!' ]; then
			stamp_allowed_ignored "$sk_p" || { stamp_drop_tmp; return 1; }
			continue
		fi
		case $sk_xy in *U*|AA|DD) stamp_drop_tmp; return 1 ;; esac
		case $sk_p in '"'*|*/) stamp_drop_tmp; return 1 ;; esac
		sk_full="$sk_root_real/$sk_p"
		if [ -L "$sk_full" ] || [ -d "$sk_full" ]; then
			stamp_drop_tmp; return 1
		elif [ -f "$sk_full" ]; then
			if [ -x "$sk_full" ]; then sk_perm=x; else sk_perm=-; fi
			sk_fsum=$(sha256_of "$sk_full") || { stamp_drop_tmp; return 1; }
			stamp_hashed_files=$((stamp_hashed_files + 1))
			printf 'status %s %s %s %s\n' "$sk_xy" "$sk_perm" "$sk_fsum" "$sk_p" >>"$stamp_tmp/dirty"
		elif [ ! -e "$sk_full" ]; then
			printf 'status %s deleted %s\n' "$sk_xy" "$sk_p" >>"$stamp_tmp/dirty"
		else
			stamp_drop_tmp; return 1
		fi
	done <"$stamp_tmp/status"

	{
		printf 'host %s %s\n' "$(uname -s)" "$(uname -m)"
		printf 'go-bin %s\n' "$sk_go_sum"
		printf 'go-version %s\n' "$sk_go_ver_sum"
		printf 'go-env %s\n' "$sk_go_env_sum"
		printf 'go-compile %s\n' "$sk_go_compile_sum"
		printf 'goenv-file %s\n' "$sk_goenv_sum"
		stamp_build_env
		printf 'index %s\n' "$sk_idx_sum"
		cat "$stamp_tmp/dirty"
	} >"$stamp_tmp/key.in" || { stamp_drop_tmp; return 1; }
	stamp_key=$(sha256_of "$stamp_tmp/key.in") || { stamp_drop_tmp; return 1; }
	stamp_drop_tmp
	return 0
}

# stamp_check ROOT MODE KEY SCRIPT_SUM: return 0 iff bin/.build-ergo.stamp
# matches this script version, MODE and KEY, and every expected output is
# present, executable and matches its recorded sha256.
stamp_check() {
	sc_root=$1
	sc_mode=$2
	sc_key=$3
	sc_script=$4
	stamp_checked_outputs=0
	sc_file="$sc_root/bin/.build-ergo.stamp"
	[ -f "$sc_file" ] && [ ! -L "$sc_file" ] || return 1
	sc_ver=
	sc_fscript=
	sc_fmode=
	sc_fkey=
	sc_outs=0
	while IFS=' ' read -r sc_k sc_v sc_rest || [ -n "$sc_k" ]; do
		case $sc_k in
		stamp-version) [ -z "$sc_ver" ] && [ -z "$sc_rest" ] || return 1; sc_ver=$sc_v ;;
		script-sha256) [ -z "$sc_fscript" ] && [ -z "$sc_rest" ] || return 1; sc_fscript=$sc_v ;;
		mode) [ -z "$sc_fmode" ] && [ -z "$sc_rest" ] || return 1; sc_fmode=$sc_v ;;
		key) [ -z "$sc_fkey" ] && [ -z "$sc_rest" ] || return 1; sc_fkey=$sc_v ;;
		output) sc_outs=$((sc_outs + 1)) ;;
		*) return 1 ;;
		esac
	done <"$sc_file"
	[ "$sc_ver" = "$STAMP_VERSION" ] || return 1
	[ "$sc_fscript" = "$sc_script" ] || return 1
	[ "$sc_fmode" = "$sc_mode" ] || return 1
	[ "$sc_fkey" = "$sc_key" ] || return 1
	sc_want=0
	for sc_out in $(stamp_outputs "$sc_mode"); do
		sc_want=$((sc_want + 1))
		[ -f "$sc_root/$sc_out" ] && [ ! -L "$sc_root/$sc_out" ] && [ -x "$sc_root/$sc_out" ] || return 1
		sc_expect=$(awk -v p="$sc_out" '$1 == "output" && $2 == p && NF == 3 { print $3 }' "$sc_file")
		[ -n "$sc_expect" ] || return 1
		sc_got=$(sha256_of "$sc_root/$sc_out") || return 1
		[ "$sc_got" = "$sc_expect" ] || return 1
	done
	[ "$sc_outs" = "$sc_want" ] || return 1
	stamp_checked_outputs=$sc_want
	return 0
}

# stamp_write ROOT MODE KEY SCRIPT_SUM: atomically write bin/.build-ergo.stamp.
stamp_write() {
	sw_root=$1
	sw_mode=$2
	sw_key=$3
	sw_script=$4
	sw_tmp="$sw_root/bin/.build-ergo.stamp.tmp.$$"
	cleanup="$cleanup $sw_tmp"
	{
		printf 'stamp-version %s\n' "$STAMP_VERSION"
		printf 'script-sha256 %s\n' "$sw_script"
		printf 'mode %s\n' "$sw_mode"
		printf 'key %s\n' "$sw_key"
		for sw_out in $(stamp_outputs "$sw_mode"); do
			[ -f "$sw_root/$sw_out" ] && [ ! -L "$sw_root/$sw_out" ] || return 1
			sw_sum=$(sha256_of "$sw_root/$sw_out") || return 1
			printf 'output %s %s\n' "$sw_out" "$sw_sum"
		done
	} >"$sw_tmp"
	mv -f -- "$sw_tmp" "$sw_root/bin/.build-ergo.stamp"
}

# build_both ROOT GO ONLY_STAGE0: the staged builds under ROOT.
build_both() {
	broot=$1
	bgo=$2
	if [ "$3" = 1 ]; then bmode=only-stage0; else bmode=full; fi
	bkey_ok=0
	bkey_before=
	bscript_sum=
	bhashed=0
	if [ "${BUILD_ERGO_NO_STAMP:-0}" != 1 ]; then
		if stamp_compute_key "$broot" "$bgo" "$bmode"; then
			bkey_ok=1
			bkey_before=$stamp_key
			bscript_sum=$stamp_script_sum
			bhashed=$stamp_hashed_files
			if stamp_check "$broot" "$bmode" "$bkey_before" "$bscript_sum"; then
				printf 'build-ergo.sh: up to date (mode=%s, key=%.12s, 0 compiler calls, hashed %s key files + %s outputs)\n' "$bmode" "$bkey_before" "$bhashed" "$stamp_checked_outputs"
				return 0
			fi
		fi
	fi

	mkdir -p "$broot/bin"
	tmp0="$broot/bin/.ergo.tmp.$$"
	tmp1="$broot/bin/.ergo-self.tmp.$$"
	tmp2="$broot/bin/.unitjudge.tmp.$$"
	tmp3="$broot/bin/.landreach.tmp.$$"
	cleanup="$tmp0"
	if [ "$3" = 1 ]; then cleanup="$tmp0"; else cleanup="$tmp0 $tmp1 $tmp2 $tmp3"; fi
	(cd "$broot" && CGO_ENABLED=0 "$bgo" build -trimpath -buildvcs=false -o "$tmp0" ./cmd/ergo)
	install_staged "$tmp0" "$broot/bin/ergo"
	if [ "$3" != 1 ]; then
		(cd "$broot/compiler" && ../bin/ergo build -o "$tmp1" ./cmd/ergo)
		install_staged "$tmp1" "$broot/bin/ergo-self"
		(cd "$broot/compiler" && ../bin/ergo build -o "$tmp2" ./cmd/unitjudge)
		install_staged "$tmp2" "$broot/bin/unitjudge"
		(cd "$broot/compiler" && ../bin/ergo build -o "$tmp3" ./cmd/landreach)
		install_staged "$tmp3" "$broot/bin/landreach"
		if [ "$(uname -s)" = Linux ]; then
			tmp4="$broot/bin/.execkeeper.tmp.$$"
			cleanup="$cleanup $tmp4"
			(cd "$broot/compiler" && ../bin/ergo-self build -o "$tmp4" ./cmd/execkeeper)
			install_staged "$tmp4" "$broot/bin/execkeeper"
		fi
	fi
	if [ "${BUILD_ERGO_NO_STAMP:-0}" != 1 ]; then
		if [ "$bkey_ok" = 1 ] && stamp_compute_key "$broot" "$bgo" "$bmode" && [ "$stamp_key" = "$bkey_before" ]; then
			stamp_write "$broot" "$bmode" "$stamp_key" "$stamp_script_sum"
		else
			rm -f -- "$broot/bin/.build-ergo.stamp"
		fi
	fi
}

seed_fail() {
	echo "build-ergo.sh: $1" >&2
	exit 1
}

# sha256_of FILE: its digest, by sha256sum or macOS's shasum.
sha256_of() {
	[ -f "$1" ] && [ -r "$1" ] || return 1
	if command -v sha256sum >/dev/null 2>&1; then
		sum_out=$(sha256sum <"$1" | cut -d ' ' -f 1)
	else
		sum_out=$(shasum -a 256 <"$1" | cut -d ' ' -f 1)
	fi
	[ "${#sum_out}" = 64 ] || return 1
	printf '%s\n' "$sum_out"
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
	[ -n "$seed_sum" ] || seed_fail "toolchain/seed.lock has no $seed_name for $platform (no sha256 $platform line)"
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

# self_stub TEXT: a stub bin/ergo-self that holds TEXT; its "build -o OUT PKG"
# writes itself to OUT (bin/execkeeper is built by the fresh bin/ergo-self).
self_stub() {
	printf '#!/bin/sh\n# %s\n' "$1"
	printf 'out=\nprev=\nfor a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
	printf '[ -n "$out" ] || exit 2\n'
	printf 'cp "$0" "$out"\n'
}

# keeper_is FILE WHAT: bin/execkeeper is FILE's bytes; a host that is no
# Linux builds none.
keeper_is() {
	if [ "$(uname -s)" = Linux ]; then
		cmp -s "$fake/bin/execkeeper" "$1" || self_test_fail "$2"
	else
		[ ! -e "$fake/bin/execkeeper" ] || self_test_fail 'bin/execkeeper was built on a host that is no Linux'
	fi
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
	self_stub self-bytes-v1 >"$stubdir/self-bytes"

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
	keeper_is "$stubdir/self-bytes" 'bin/execkeeper is not what bin/ergo-self built'

	# Unchanged rebuild: bytes are the same, so mtimes are preserved.
	# Stamp all destinations in 2000, make a newer reference file,
	# rebuild, and require all still older than the reference.
	touch -t 200001010000.00 "$fake/bin/ergo" "$fake/bin/ergo-self" "$fake/bin/unitjudge" "$fake/bin/landreach"
	[ ! -e "$fake/bin/execkeeper" ] || touch -t 200001010000.00 "$fake/bin/execkeeper"
	: >"$t/ref"
	set +e; run; expect_ok 'unchanged rebuild failed'
	set -e
	[ "$fake/bin/ergo" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/ergo (mtime moved)'
	[ "$fake/bin/ergo-self" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/ergo-self (mtime moved)'
	[ "$fake/bin/unitjudge" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/unitjudge (mtime moved)'
	[ "$fake/bin/landreach" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/landreach (mtime moved)'
	[ ! -e "$fake/bin/execkeeper" ] || [ "$fake/bin/execkeeper" -ot "$t/ref" ] || self_test_fail 'unchanged rebuild replaced bin/execkeeper (mtime moved)'

	# Changed self bytes: bin/ergo-self, bin/unitjudge and bin/landreach are replaced with the new bytes.
	self_stub self-bytes-v2 >"$stubdir/self-bytes"
	set +e; run; expect_ok 'changed rebuild failed'
	set -e
	cmp -s "$fake/bin/ergo-self" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'changed rebuild did not replace bin/landreach'
	keeper_is "$stubdir/self-bytes" 'changed rebuild did not replace bin/execkeeper'

	# Failed stage-0 build: the old binaries stay intact.
	: >"$stubdir/go-fail"
	set +e; run; expect_fail 'failing stub go was accepted'
	set -e
	cmp -s "$fake/bin/ergo-self" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$stubdir/self-bytes" || self_test_fail 'failed stage-0 build changed bin/landreach'
	keeper_is "$stubdir/self-bytes" 'failed stage-0 build changed bin/execkeeper'
	rm -f "$stubdir/go-fail"

	# Failed self-hosted build: bin/ergo-self, bin/unitjudge and bin/landreach stay intact.
	self_stub self-bytes-v3 >"$stubdir/self-bytes"
	: >"$stubdir/ergo-fail"
	set +e; run; expect_fail 'failing stub ergo was accepted'
	set -e
	self_stub self-bytes-v2 >"$t/want"
	cmp -s "$fake/bin/ergo-self" "$t/want" || self_test_fail 'failed self-hosted build changed bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail 'failed self-hosted build changed bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail 'failed self-hosted build changed bin/landreach'
	keeper_is "$t/want" 'failed self-hosted build changed bin/execkeeper'
	rm -f "$stubdir/ergo-fail"

	# --only-stage0 builds bin/ergo and does not touch bin/ergo-self,
	# bin/unitjudge or bin/landreach.
	self_stub self-bytes-v9 >"$stubdir/self-bytes"
	set +e; run --only-stage0; expect_ok '--only-stage0 build failed'
	set -e
	cmp -s "$fake/bin/ergo-self" "$t/want" || self_test_fail '--only-stage0 touched bin/ergo-self'
	cmp -s "$fake/bin/unitjudge" "$t/want" || self_test_fail '--only-stage0 touched bin/unitjudge'
	cmp -s "$fake/bin/landreach" "$t/want" || self_test_fail '--only-stage0 touched bin/landreach'
	keeper_is "$t/want" '--only-stage0 touched bin/execkeeper'

	# A plain build reads no seed: it runs over a lock that is no lock, and
	# makes no seed cache.
	mkdir -p "$fake/toolchain"
	echo 'not a lock' >"$fake/toolchain/seed.lock"
	(ERGO_CACHE=$t/unused && export ERGO_CACHE && run) || { cat "$t/run.log" >&2; self_test_fail 'a plain build read the seed lock'; }
	[ ! -e "$t/unused" ] || self_test_fail 'a plain build touched the seed cache'

	self_test_seed
	self_test_stamp
	echo 'self-test: ok'
}

# self_test_stamp: prove 0 compiler calls on an unchanged git tree
# (preserving each output's inode and mtime) and a rebuild with fresh
# outputs after each kind of change or doubt.
self_test_stamp() {
	(
	unset GOROOT GOWORK GOFLAGS GOEXPERIMENT GOTOOLCHAIN GOENV ERGO_STD ERGO_SCHEMATA ERGO_GO ERGO_FALLBACK ERGO_BUILD BUILD_ERGO_NO_STAMP
	GOENV=off
	export GOENV

	srepo=$t/stamprepo
	st_goroot=$t/goroot1
	st_calls=$t/stamp-calls.log
	st_seqfile=$t/stamp-seq
	st_tagfile=$t/stamp-tag
	st_out=$t/stamp-run.out
	printf '0\n' >"$st_seqfile"
	mkdir -p "$srepo/cmd/ergo" "$srepo/compiler/cmd/ergo" "$srepo/std" "$st_goroot/bin"
	printf '/bin/\ntmp/\ndist/\n' >"$srepo/.gitignore"
	printf 'module example.invalid/stamp\ngo 1.27\n' >"$srepo/go.mod"
	printf 'package main\nfunc main() {}\n' >"$srepo/cmd/ergo/main.go"
	printf 'module compiler\n' >"$srepo/compiler/ergo.mod"
	printf 'func main() {}\n' >"$srepo/compiler/cmd/ergo/main.ergo"
	printf 'module github.com/cevr/ergo/std\n' >"$srepo/std/ergo.mod"
	printf '// prelude\n' >"$srepo/std/prelude.ergo"
	printf 'go1.27.4\n' >"$st_goroot/VERSION"
	printf 'GOPROXY=off\n' >"$st_goroot/go.env"

	sgit() {
		git -C "$srepo" -c user.name=self-test -c user.email=self-test@ergo.invalid -c commit.gpgsign=false -c tag.gpgsign=false -c core.hooksPath=/dev/null "$@" >/dev/null
	}
	sgit init -q
	sgit add .
	sgit commit -q -m init

	# Stub compiler chain: every call appends a line to $st_calls and stamps
	# each generated output with the current tag from $st_tagfile.
	{
		printf '#!/bin/sh\n'
		printf 'echo ergo-self >>"%s"\n' "$st_calls"
		printf 'tag=$(cat "%s")\n' "$st_tagfile"
		printf 'out=; prev=; for a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'printf '\''#!/bin/sh\\n# tag=%%s\\n'\'' "$tag" >"$out" && chmod +x "$out"\n'
	} >"$t/stub-self"
	{
		printf '#!/bin/sh\n'
		printf 'echo ergo >>"%s"\n' "$st_calls"
		printf 'tag=$(cat "%s")\n' "$st_tagfile"
		printf 'out=; prev=; for a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'printf '\''#!/bin/sh\\n# tag=%%s\\nexec "%s/stub-self" "$@"\\n'\'' "$tag" >"$out" && chmod +x "$out"\n' "$t"
	} >"$t/stub-ergo"
	{
		printf '#!/bin/sh\n'
		printf 'echo go >>"%s"\n' "$st_calls"
		printf 'tag=$(cat "%s")\n' "$st_tagfile"
		printf 'out=; prev=; for a in "$@"; do if [ "$prev" = -o ]; then out=$a; fi; prev=$a; done\n'
		printf '[ -n "$out" ] || exit 2\n'
		printf 'printf '\''#!/bin/sh\\n# tag=%%s\\nexec "%s/stub-ergo" "$@"\\n'\'' "$tag" >"$out" && chmod +x "$out"\n' "$t"
	} >"$st_goroot/bin/go"
	chmod +x "$t/stub-self" "$t/stub-ergo" "$st_goroot/bin/go"

	next_tag() {
		nt_n=$(cat "$st_seqfile")
		nt_n=$((nt_n + 1))
		printf '%s\n' "$nt_n" >"$st_seqfile"
		cur_tag="v$nt_n"
		printf '%s\n' "$cur_tag" >"$st_tagfile"
	}
	calls_count() { wc -l <"$st_calls" | tr -d ' '; }
	file_id() {
		if stat -c '%i %y' "$1" 2>/dev/null; then return 0; fi
		stat -f '%i %m' "$1"
	}
	check_outputs_tag() {
		cot_root=$1; cot_mode=$2; cot_tag=$3; cot_why=$4
		for cot_f in $(stamp_outputs "$cot_mode"); do
			[ -f "$cot_root/$cot_f" ] && [ -x "$cot_root/$cot_f" ] || self_test_fail "$cot_why: missing $cot_f"
			grep -q "^# tag=$cot_tag$" "$cot_root/$cot_f" || self_test_fail "$cot_why: $cot_f does not hold tag $cot_tag"
		done
	}
	stamp_run_with() {
		srw_script=$1; srw_root=$2; srw_go=$3; shift 3
		BUILD_ERGO_ROOT="$srw_root" BUILD_ERGO_GO="$srw_go" sh "$srw_script" "$@" >"$st_out" 2>&1
	}
	expect_stamp_rebuilt() {
		esr_why=$1; esr_root=$2; esr_mode=$3; esr_go=$4; esr_script=$5; shift 5
		next_tag
		: >"$st_calls"
		stamp_run_with "$esr_script" "$esr_root" "$esr_go" "$@" || { cat "$st_out" >&2; self_test_fail "$esr_why: build failed"; }
		[ "$(calls_count)" -gt 0 ] || self_test_fail "$esr_why: expected compiler calls, got 0"
		check_outputs_tag "$esr_root" "$esr_mode" "$cur_tag" "$esr_why"
	}
	expect_stamp_hit() {
		esh_why=$1; esh_root=$2; esh_mode=$3; esh_want_tag=$4; shift 4
		for esh_f in $(stamp_outputs "$esh_mode"); do
			touch -t 200001010000.00 "$esh_root/$esh_f"
		done
		: >"$t/ids.before"
		for esh_f in $(stamp_outputs "$esh_mode"); do
			printf '%s %s\n' "$esh_f" "$(file_id "$esh_root/$esh_f")" >>"$t/ids.before"
		done
		next_tag
		: >"$st_calls"
		stamp_run_with "$self" "$esh_root" "$st_goroot/bin/go" "$@" || { cat "$st_out" >&2; self_test_fail "$esh_why: build failed"; }
		[ "$(calls_count)" = 0 ] || self_test_fail "$esh_why: expected 0 compiler calls, got $(calls_count)"
		grep -q 'up to date' "$st_out" || self_test_fail "$esh_why: missing up to date line"
		: >"$t/ids.after"
		for esh_f in $(stamp_outputs "$esh_mode"); do
			printf '%s %s\n' "$esh_f" "$(file_id "$esh_root/$esh_f")" >>"$t/ids.after"
		done
		cmp -s "$t/ids.before" "$t/ids.after" || self_test_fail "$esh_why: output inode or mtime changed"
		check_outputs_tag "$esh_root" "$esh_mode" "$esh_want_tag" "$esh_why"
	}

	# Baseline build and unchanged second call (0 compiler calls, inode & mtime preserved).
	expect_stamp_rebuilt 'stamp initial build' "$srepo" full "$st_goroot/bin/go" "$self"
	base_tag=$cur_tag
	[ -f "$srepo/bin/.build-ergo.stamp" ] || self_test_fail 'initial build wrote no bin/.build-ergo.stamp'
	expect_stamp_hit 'unchanged second call' "$srepo" full "$base_tag"
	# Pure scheduling env (GOMAXPROCS) changes do not invalidate the stamp.
	(GOMAXPROCS=2; export GOMAXPROCS; expect_stamp_hit 'unchanged with GOMAXPROCS=2' "$srepo" full "$base_tag")
	(GOMAXPROCS=5; export GOMAXPROCS; expect_stamp_hit 'unchanged with GOMAXPROCS=5' "$srepo" full "$base_tag")

	stamp_kinds=0

	# 1. No git (non-git dir and non-root subdir of a git repo).
	nogit=$t/nogit
	mkdir -p "$nogit/compiler/cmd/ergo"
	expect_stamp_rebuilt 'no-git first build' "$nogit" full "$st_goroot/bin/go" "$self"
	expect_stamp_rebuilt 'no-git second build' "$nogit" full "$st_goroot/bin/go" "$self"
	[ ! -e "$nogit/bin/.build-ergo.stamp" ] || self_test_fail 'no-git build left a stamp'
	subdir=$srepo/subproj
	mkdir -p "$subdir/compiler/cmd/ergo"
	expect_stamp_rebuilt 'git-subdir first build' "$subdir" full "$st_goroot/bin/go" "$self"
	expect_stamp_rebuilt 'git-subdir second build' "$subdir" full "$st_goroot/bin/go" "$self"
	expect_stamp_rebuilt 'git-subdir third build' "$subdir" full "$st_goroot/bin/go" "$self"
	rm -rf -- "$subdir"
	stamp_kinds=$((stamp_kinds + 1))

	# 2. Committed/staged change to a tracked input.
	printf '// tracked edit\n' >>"$srepo/compiler/cmd/ergo/main.ergo"
	sgit add compiler/cmd/ergo/main.ergo
	sgit commit -q -m 'edit tracked'
	expect_stamp_rebuilt 'committed tracked input' "$srepo" full "$st_goroot/bin/go" "$self"
	expect_stamp_hit 'unchanged after commit' "$srepo" full "$cur_tag"
	stamp_kinds=$((stamp_kinds + 1))

	# 3. Unstaged change to a tracked input (and a second edit to the same dirty file).
	printf '// unstaged 1\n' >>"$srepo/cmd/ergo/main.go"
	expect_stamp_rebuilt 'unstaged input edit 1' "$srepo" full "$st_goroot/bin/go" "$self"
	expect_stamp_hit 'unchanged dirty tree' "$srepo" full "$cur_tag"
	printf '// unstaged 2\n' >>"$srepo/cmd/ergo/main.go"
	expect_stamp_rebuilt 'unstaged input edit 2' "$srepo" full "$st_goroot/bin/go" "$self"
	sgit checkout -q -- cmd/ergo/main.go
	expect_stamp_rebuilt 'reverted unstaged input' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 4. Untracked input file (created, edited, removed).
	printf '// untracked 1\n' >"$srepo/compiler/cmd/ergo/extra.ergo"
	expect_stamp_rebuilt 'untracked input added' "$srepo" full "$st_goroot/bin/go" "$self"
	printf '// untracked 2\n' >>"$srepo/compiler/cmd/ergo/extra.ergo"
	expect_stamp_rebuilt 'untracked input edited' "$srepo" full "$st_goroot/bin/go" "$self"
	rm -f -- "$srepo/compiler/cmd/ergo/extra.ergo"
	expect_stamp_rebuilt 'untracked input removed' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 5. Ignored file in build paths (.gitignore dist/ and .git/info/exclude).
	mkdir -p "$srepo/compiler/dist"
	printf '// ignored dist\n' >"$srepo/compiler/dist/gen.ergo"
	expect_stamp_rebuilt 'ignored file under compiler/dist' "$srepo" full "$st_goroot/bin/go" "$self"
	rm -rf -- "$srepo/compiler/dist"
	printf 'local.ergo\n' >>"$srepo/.git/info/exclude"
	printf '// excluded\n' >"$srepo/compiler/cmd/ergo/local.ergo"
	expect_stamp_rebuilt 'ignored file via .git/info/exclude' "$srepo" full "$st_goroot/bin/go" "$self"
	rm -f -- "$srepo/compiler/cmd/ergo/local.ergo"
	: >"$srepo/.git/info/exclude"
	expect_stamp_rebuilt 'clean after ignored file' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 6. Ignored bin/std (inside gitignored /bin/, checked by stdroot before std/).
	mkdir -p "$srepo/bin/std"
	printf 'module github.com/cevr/ergo/std\n' >"$srepo/bin/std/ergo.mod"
	expect_stamp_rebuilt 'ignored bin/std present' "$srepo" full "$st_goroot/bin/go" "$self"
	rm -rf -- "$srepo/bin/std"
	expect_stamp_rebuilt 'clean after bin/std' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 7. External ERGO_STD (including content change under same path).
	mkdir -p "$t/extstd"
	printf 'module github.com/cevr/ergo/std\n' >"$t/extstd/ergo.mod"
	(ERGO_STD="$t/extstd"; export ERGO_STD; expect_stamp_rebuilt 'external ERGO_STD 1' "$srepo" full "$st_goroot/bin/go" "$self")
	printf '// extstd edit\n' >"$t/extstd/prelude.ergo"
	(ERGO_STD="$t/extstd"; export ERGO_STD; expect_stamp_rebuilt 'external ERGO_STD 2' "$srepo" full "$st_goroot/bin/go" "$self")
	expect_stamp_rebuilt 'clean after ERGO_STD' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 8. External ERGO_SCHEMATA (including content change under same path).
	printf '{"mutants":[]}\n' >"$t/schemata.json"
	(ERGO_SCHEMATA="$t/schemata.json"; export ERGO_SCHEMATA; expect_stamp_rebuilt 'external ERGO_SCHEMATA 1' "$srepo" full "$st_goroot/bin/go" "$self")
	printf '{"mutants":["x"]}\n' >"$t/schemata.json"
	(ERGO_SCHEMATA="$t/schemata.json"; export ERGO_SCHEMATA; expect_stamp_rebuilt 'external ERGO_SCHEMATA 2' "$srepo" full "$st_goroot/bin/go" "$self")
	expect_stamp_rebuilt 'clean after ERGO_SCHEMATA' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 9. External ancestor go.work.
	printf 'go 1.27\n' >"$t/go.work"
	expect_stamp_rebuilt 'ancestor go.work' "$srepo" full "$st_goroot/bin/go" "$self"
	rm -f -- "$t/go.work"
	expect_stamp_rebuilt 'clean after go.work' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 10. Another Go binary (modified bytes in place, same path/VERSION).
	printf '# go binary v2\n' >>"$st_goroot/bin/go"
	expect_stamp_rebuilt 'changed go binary bytes' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 11. Another Go VERSION / go.env / GOENV file.
	printf 'go1.27.5\n' >"$st_goroot/VERSION"
	expect_stamp_rebuilt 'changed GOROOT/VERSION' "$srepo" full "$st_goroot/bin/go" "$self"
	printf 'GOPROXY=direct\n' >"$st_goroot/go.env"
	expect_stamp_rebuilt 'changed GOROOT/go.env' "$srepo" full "$st_goroot/bin/go" "$self"
	printf 'GOFLAGS=-tags=a\n' >"$t/goenv"
	(GOENV="$t/goenv"; export GOENV; expect_stamp_rebuilt 'GOENV file 1' "$srepo" full "$st_goroot/bin/go" "$self")
	printf 'GOFLAGS=-tags=b\n' >"$t/goenv"
	(GOENV="$t/goenv"; export GOENV; expect_stamp_rebuilt 'GOENV file 2' "$srepo" full "$st_goroot/bin/go" "$self")
	expect_stamp_rebuilt 'clean after GOENV' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 12. Another build environment (GOFLAGS, GOEXPERIMENT, ERGO_FALLBACK).
	(GOFLAGS='-tags=foo'; export GOFLAGS; expect_stamp_rebuilt 'changed GOFLAGS' "$srepo" full "$st_goroot/bin/go" "$self")
	(GOEXPERIMENT='arenas'; export GOEXPERIMENT; expect_stamp_rebuilt 'changed GOEXPERIMENT' "$srepo" full "$st_goroot/bin/go" "$self")
	(ERGO_FALLBACK='off'; export ERGO_FALLBACK; expect_stamp_rebuilt 'changed ERGO_FALLBACK' "$srepo" full "$st_goroot/bin/go" "$self")
	expect_stamp_rebuilt 'clean after build env' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 13. Another mode (--only-stage0 vs full).
	expect_stamp_rebuilt 'mode switch full to only-stage0' "$srepo" only-stage0 "$st_goroot/bin/go" "$self" --only-stage0
	expect_stamp_hit 'unchanged only-stage0' "$srepo" only-stage0 "$cur_tag" --only-stage0
	expect_stamp_rebuilt 'mode switch only-stage0 to full' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 14. Missing output.
	rm -f -- "$srepo/bin/landreach"
	expect_stamp_rebuilt 'missing bin/landreach' "$srepo" full "$st_goroot/bin/go" "$self"
	if [ "$(uname -s)" = Linux ]; then
		rm -f -- "$srepo/bin/execkeeper"
		expect_stamp_rebuilt 'missing bin/execkeeper' "$srepo" full "$st_goroot/bin/go" "$self"
	fi
	stamp_kinds=$((stamp_kinds + 1))

	# 15. Changed output bytes (with old mtime).
	printf '# tampered\n' >>"$srepo/bin/ergo-self"
	touch -t 200001010000.00 "$srepo/bin/ergo-self"
	expect_stamp_rebuilt 'tampered bin/ergo-self' "$srepo" full "$st_goroot/bin/go" "$self"
	! grep -q '# tampered' "$srepo/bin/ergo-self" || self_test_fail 'tampered bin/ergo-self was not replaced'
	stamp_kinds=$((stamp_kinds + 1))

	# 16. Stamp of another format version.
	sed 's/^stamp-version .*/stamp-version 0/' "$srepo/bin/.build-ergo.stamp" >"$t/stamp.old"
	mv -f -- "$t/stamp.old" "$srepo/bin/.build-ergo.stamp"
	expect_stamp_rebuilt 'stamp of another format version' "$srepo" full "$st_goroot/bin/go" "$self"
	grep -q "^stamp-version $STAMP_VERSION$" "$srepo/bin/.build-ergo.stamp" || self_test_fail 'stamp-version was not refreshed'
	stamp_kinds=$((stamp_kinds + 1))

	# 17. Stamp of another script copy (script-sha256).
	cp "$self" "$t/build-ergo-v2.sh"
	printf '# script copy v2\n' >>"$t/build-ergo-v2.sh"
	expect_stamp_rebuilt 'another script copy' "$srepo" full "$st_goroot/bin/go" "$t/build-ergo-v2.sh"
	expect_stamp_rebuilt 'back to original script' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 18. BUILD_ERGO_NO_STAMP=1.
	(BUILD_ERGO_NO_STAMP=1; export BUILD_ERGO_NO_STAMP; expect_stamp_rebuilt 'BUILD_ERGO_NO_STAMP=1' "$srepo" full "$st_goroot/bin/go" "$self")
	expect_stamp_rebuilt 'clean after BUILD_ERGO_NO_STAMP=1' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 19. assume-unchanged tracked file.
	sgit update-index --assume-unchanged cmd/ergo/main.go
	printf '// hidden 1\n' >>"$srepo/cmd/ergo/main.go"
	expect_stamp_rebuilt 'assume-unchanged edit 1' "$srepo" full "$st_goroot/bin/go" "$self"
	printf '// hidden 2\n' >>"$srepo/cmd/ergo/main.go"
	expect_stamp_rebuilt 'assume-unchanged edit 2' "$srepo" full "$st_goroot/bin/go" "$self"
	sgit update-index --no-assume-unchanged cmd/ergo/main.go
	sgit checkout -q -- cmd/ergo/main.go
	expect_stamp_rebuilt 'clean after assume-unchanged' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	# 20. Tracked symlink escaping the repository.
	printf 'outside 1\n' >"$t/outside.txt"
	ln -s "$t/outside.txt" "$srepo/compiler/escape.txt"
	sgit add compiler/escape.txt
	sgit commit -q -m 'escape symlink'
	expect_stamp_rebuilt 'escaping symlink 1' "$srepo" full "$st_goroot/bin/go" "$self"
	printf 'outside 2\n' >"$t/outside.txt"
	expect_stamp_rebuilt 'escaping symlink 2' "$srepo" full "$st_goroot/bin/go" "$self"
	stamp_kinds=$((stamp_kinds + 1))

	printf 'self-test: stamp: 0 compiler calls on an unchanged tree; rebuilt after each of %s kinds of change\n' "$stamp_kinds"
	)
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
for arg in "$@"; do
	case $arg in
	--self-test) self_test; exit 0 ;;
	--only-stage0) only_stage0=1 ;;
	--seed) ensure_seed "${BUILD_ERGO_ROOT:-$root_default}"; echo "$seed_path"; exit 0 ;;
	--verify-seed) verify_seed "${BUILD_ERGO_ROOT:-$root_default}"; exit 0 ;;
	*) echo "build-ergo.sh: unknown argument: $arg" >&2; exit 2 ;;
	esac
done

build_both "${BUILD_ERGO_ROOT:-$root_default}" "${BUILD_ERGO_GO:-go}" "$only_stage0"
