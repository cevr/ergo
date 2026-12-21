#!/bin/sh
# rows.sh [--rows FILE] [--coverage] [--prefix DIR | --ergo PATH]
# rows.sh --self-test
#
# Runs every row of a TSV row file in a Go-free environment: `env -i` with
# HOME and TMPDIR inside a fresh scratch directory and a PATH that is a
# symlink-only bin/ built from `command -v` of a fixed coreutils list plus
# git. The run refuses to start (exit 1, a FAIL line) if go, cc, gcc or
# clang resolves on that PATH. Each row runs in a fresh copy of its fixture
# folder, never in the tracked folder, under a hang bound of
# ${GOFREE_HANG:-900} seconds (a stopped run is a FAIL, never a pass).
#
# Row format (tab-separated, '#' comment lines and blank lines skipped):
#   NAME <TAB> UNIT <TAB> FIXTURE <TAB> ARGS
# NAME     label printed in the result line; for --coverage it also counts
#          as covering the command of the same name.
# UNIT     '-' (or empty) when the row must pass. Any other value names the
#          unit tracking why the row is pending: the row is expected to
#          fail until that unit lands.
# FIXTURE  folder (relative to the repository root, or absolute) whose
#          contents are copied to the row's fresh work folder; '-' or empty
#          for an empty work folder; a file is copied as a single file.
# ARGS     arguments for ergo, split on whitespace ('-' or empty for none);
#          its first token counts for --coverage as the covered command.
#
# Result lines, one per row:
#   ok NAME                     UNIT empty and ergo exited 0
#   pending NAME (UNIT)         UNIT set and ergo exited non-zero (expected)
#   now passes NAME (UNIT)      UNIT set but ergo exited 0: the pending
#                               marker is stale, so the run fails
#   FAIL NAME: ...              UNIT empty and ergo exited non-zero, the
#                               run hit the hang bound, or the fixture is
#                               missing; captured output follows on stderr
# Exit status is 1 if any row prints FAIL or now passes, else 0. In
# particular a FAIL never leaves exit 0, and a pending failure is never
# counted as a FAIL.
#
# The ergo under test is $PREFIX/bin/ergo (PREFIX from --prefix,
# $GOFREE_PREFIX, $PREFIX or $ERGO_PREFIX; default build/gofree-prefix
# under the repository root, as scripts/gofree/install.sh installs it), or
# the path given to --ergo / $GOFREE_ERGO.
#
# --coverage runs `ergo help` in the same Go-free environment, takes the
# command names it prints, and fails (exit 1) listing each command that is
# in neither the rows file nor scripts/gofree/not-commands.txt
# ($GOFREE_NOT_COMMANDS overrides that file). Covered commands print
# `ok CMD`, excluded ones `excluded CMD`.
#
# --self-test builds nothing and runs no real ergo: it drives this same
# script as a subprocess over stub ergo scripts and fixture folders in a
# scratch directory it removes on exit. Mutant rows the self-test checks:
#   - exit status ignored (a row whose ergo exits 7 must FAIL, exit 1)
#   - pending failure counted as FAIL (a pending row exiting 7 must print
#     `pending`, exit 0)
#   - FAIL leaving exit 0 (the exit-7 row above must make the run exit 1)
#   - go on PATH not refused (a `go` planted in the Go-free bin/ through
#     $GOFREE_BIN_EXTRA must make the run refuse to start)
#   - row mutating the tracked folder instead of a copy (a stub that
#     appends to tracked.txt in its work folder must leave the fixture's
#     tracked.txt byte-identical, and its mutation marker must exist)
#   - a pending row that now passes must print `now passes` and exit 1
#   - coverage missing a help command that is in neither rows nor
#     not-commands.txt must FAIL naming it, and exit 0 once covered
#   - the scratch directory is removed on exit
# Run from the repository root.
set -eu

hang=${GOFREE_HANG:-900}
gf_scratch=${GOFREE_SCRATCH:-}
gf_tab=$(printf '\t')
gf_self=$0
case $gf_self in
/*) ;;
*) gf_self=$(pwd)/$gf_self ;;
esac
gf_root=${GOFREE_ROOT:-}
if [ -z "$gf_root" ]; then
	gf_root=$(cd "$(dirname -- "$gf_self")/../.." && pwd -P)
fi

cleanup_scratch() {
	if [ -n "${gf_scratch:-}" ] && [ -d "$gf_scratch" ]; then
		rm -rf "$gf_scratch"
	fi
}
trap cleanup_scratch EXIT INT TERM

build_corebin() {
	bc_bin=$1
	mkdir -p "$bc_bin"
	for bc_cmd in sh env timeout cat chmod cp cut date dirname find grep head ln ls mkdir mktemp mv rm rmdir sed sort tail tar tr wc xargs basename git; do
		bc_src=$(command -v "$bc_cmd" 2>/dev/null || true)
		case $bc_src in
		/*) ln -sf "$bc_src" "$bc_bin/$bc_cmd" ;;
		esac
	done
	if [ -n "${GOFREE_BIN_EXTRA:-}" ]; then
		for bc_f in "$GOFREE_BIN_EXTRA"/*; do
			[ -e "$bc_f" ] || [ -L "$bc_f" ] || continue
			ln -sf "$bc_f" "$bc_bin/$(basename "$bc_f")"
		done
	fi
}

check_no_go() {
	cg_bin=$1
	for cg_bad in go cc gcc clang; do
		if [ -e "$cg_bin/$cg_bad" ] || [ -L "$cg_bin/$cg_bad" ] || env -i PATH="$cg_bin" sh -c "command -v $cg_bad" >/dev/null 2>&1; then
			printf 'FAIL gofree-rows: %s resolves on the Go-free PATH; refusing to start\n' "$cg_bad" >&2
			return 1
		fi
	done
}

# run_row_ergo ERGO BIN WORK HOME TMPDIR ARGS OUTFILE ERRFILE: sets rr_rc.
run_row_ergo() {
	re_ergo=$1
	re_bin=$2
	re_work=$3
	re_home=$4
	re_tmp=$5
	re_args=$6
	re_out=$7
	re_err=$8
	rr_rc=0
	(
		cd "$re_work" || exit 127
		eval "set -- $re_args"
		if [ -x "$re_bin/timeout" ]; then
			exec timeout "$hang" env -i HOME="$re_home" TMPDIR="$re_tmp" PATH="$re_bin" "$re_ergo" "$@"
		else
			exec env -i HOME="$re_home" TMPDIR="$re_tmp" PATH="$re_bin" "$re_ergo" "$@"
		fi
	) </dev/null >"$re_out" 2>"$re_err" || rr_rc=$?
}

strip_cr() {
	printf '%s' "$1" | tr -d '\r'
}

run_rows_file() {
	rf_rows=$1
	rf_ergo=$2
	gf_scratch=$(mktemp -d "${TMPDIR:-/tmp}/gofree-rows.XXXXXX")
	rf_bin="$gf_scratch/bin"
	build_corebin "$rf_bin"
	if ! check_no_go "$rf_bin"; then
		return 1
	fi
	if [ ! -f "$rf_rows" ]; then
		printf 'FAIL gofree-rows: rows file not found: %s\n' "$rf_rows" >&2
		return 1
	fi
	rf_failed=0
	rf_count=0
	rf_idx=0
	while IFS=$gf_tab read -r rf_name rf_unit rf_fixture rf_args || [ -n "${rf_name:-}${rf_unit:-}${rf_fixture:-}${rf_args:-}" ]; do
		rf_name=$(strip_cr "${rf_name:-}")
		rf_unit=$(strip_cr "${rf_unit:-}")
		rf_fixture=$(strip_cr "${rf_fixture:-}")
		rf_args=$(strip_cr "${rf_args:-}")
		case $rf_name in
		'' | '#'*) continue ;;
		esac
		case $rf_unit in '-' | '') rf_unit='' ;;
		esac
		case $rf_fixture in '-' | '') rf_fixture='' ;;
		esac
		case $rf_args in '-' | '') rf_args='' ;;
		esac
		rf_idx=$((rf_idx + 1))
		rf_count=$((rf_count + 1))
		rf_work="$gf_scratch/row$rf_idx/work"
		rf_home="$gf_scratch/row$rf_idx/home"
		rf_tmp="$gf_scratch/row$rf_idx/tmp"
		mkdir -p "$rf_work" "$rf_home" "$rf_tmp"
		rf_src=$rf_fixture
		case $rf_src in
		'') ;;
		/*) ;;
		*) rf_src=$gf_root/$rf_src ;;
		esac
		if [ -n "$rf_fixture" ]; then
			if [ -d "$rf_src" ]; then
				cp -R "$rf_src/." "$rf_work/"
			elif [ -f "$rf_src" ]; then
				cp "$rf_src" "$rf_work/"
			else
				printf 'FAIL %s: fixture not found: %s\n' "$rf_name" "$rf_fixture" >&2
				rf_failed=1
				continue
			fi
		fi
		run_row_ergo "$rf_ergo" "$rf_bin" "$rf_work" "$rf_home" "$rf_tmp" "$rf_args" "$gf_scratch/row$rf_idx/out" "$gf_scratch/row$rf_idx/err"
		if [ "$rr_rc" -eq 124 ]; then
			printf 'FAIL %s: stopped at the hang bound of %ss\n' "$rf_name" "$hang"
			rf_failed=1
		elif [ -n "$rf_unit" ]; then
			if [ "$rr_rc" -eq 0 ]; then
				printf 'now passes %s (%s)\n' "$rf_name" "$rf_unit"
				rf_failed=1
			else
				printf 'pending %s (%s)\n' "$rf_name" "$rf_unit"
			fi
		elif [ "$rr_rc" -eq 0 ]; then
			printf 'ok %s\n' "$rf_name"
		else
			printf 'FAIL %s: exit %s\n' "$rf_name" "$rr_rc"
			cat "$gf_scratch/row$rf_idx/out" "$gf_scratch/row$rf_idx/err" >&2
			rf_failed=1
		fi
	done <"$rf_rows"
	if [ "$rf_count" -eq 0 ]; then
		printf 'FAIL gofree-rows: no rows in %s\n' "$rf_rows" >&2
		return 1
	fi
	return "$rf_failed"
}

run_coverage() {
	cv_rows=$1
	cv_ergo=$2
	cv_not=${GOFREE_NOT_COMMANDS:-$gf_root/scripts/gofree/not-commands.txt}
	gf_scratch=$(mktemp -d "${TMPDIR:-/tmp}/gofree-rows.XXXXXX")
	cv_bin="$gf_scratch/bin"
	build_corebin "$cv_bin"
	if ! check_no_go "$cv_bin"; then
		return 1
	fi
	mkdir -p "$gf_scratch/home" "$gf_scratch/tmp" "$gf_scratch/work"
	run_row_ergo "$cv_ergo" "$cv_bin" "$gf_scratch/work" "$gf_scratch/home" "$gf_scratch/tmp" "help" "$gf_scratch/help.out" "$gf_scratch/help.err"
	if [ "$rr_rc" -ne 0 ]; then
		printf 'FAIL coverage: ergo help exited %s\n' "$rr_rc" >&2
		cat "$gf_scratch/help.out" "$gf_scratch/help.err" >&2
		return 1
	fi
	sed -n 's/^  ergo \([A-Za-z][A-Za-z-]*\).*/\1/p' "$gf_scratch/help.out" | sort -u >"$gf_scratch/commands"
	: >"$gf_scratch/excluded"
	if [ -f "$cv_not" ]; then
		while IFS= read -r cv_line || [ -n "$cv_line" ]; do
			case $cv_line in
			'' | '#'*) continue ;;
			esac
			cv_cmd=${cv_line%% -- *}
			printf '%s\n' "$cv_cmd" >>"$gf_scratch/excluded"
		done <"$cv_not"
	fi
	: >"$gf_scratch/covered"
	if [ -f "$cv_rows" ]; then
		while IFS=$gf_tab read -r cv_name cv_unit cv_fixture cv_args || [ -n "${cv_name:-}${cv_args:-}" ]; do
			cv_name=$(strip_cr "${cv_name:-}")
			cv_args=$(strip_cr "${cv_args:-}")
			case $cv_name in
			'' | '#'*) continue ;;
			esac
			printf '%s\n' "$cv_name" >>"$gf_scratch/covered"
			set -- $cv_args
			if [ "$#" -ge 1 ]; then
				printf '%s\n' "$1" >>"$gf_scratch/covered"
			fi
			if [ "$#" -ge 2 ]; then
				printf '%s %s\n' "$1" "$2" >>"$gf_scratch/covered"
			fi
		done <"$cv_rows"
	fi
	cv_failed=0
	while IFS= read -r cv_cmd || [ -n "$cv_cmd" ]; do
		[ -n "$cv_cmd" ] || continue
		if grep -Fxq "$cv_cmd" "$gf_scratch/covered"; then
			printf 'ok %s\n' "$cv_cmd"
		elif grep -Fxq "$cv_cmd" "$gf_scratch/excluded"; then
			printf 'excluded %s\n' "$cv_cmd"
		else
			printf 'FAIL coverage: %s is in ergo help but in neither %s nor %s\n' "$cv_cmd" "$cv_rows" "$cv_not"
			cv_failed=1
		fi
	done <"$gf_scratch/commands"
	return "$cv_failed"
}

# st_expect LABEL ROWSFILE WANT_RC WANT_PATTERN [POISON_DIR] [MODE_FLAGS]: run
# rows.sh as a subprocess against the stub prefix; fail the self-test unless
# the exit code and output pattern match. Sets st_out and st_rc.
st_expect() {
	se_label=$1
	se_rows=$2
	se_want_rc=$3
	se_want_pat=$4
	se_poison=${5:-}
	se_mode=${6:-}
	set +e
	st_out=$(cd "$st_root" && TMPDIR="$st_tmp" GOFREE_PREFIX="$st_prefix" GOFREE_BIN_EXTRA="$se_poison" GOFREE_ROOT="$st_root" sh "$st_root/scripts/gofree/rows.sh" $se_mode --rows "$se_rows" 2>&1)
	st_rc=$?
	set -e
	if [ "$st_rc" -ne "$se_want_rc" ] || ! printf '%s\n' "$st_out" | grep -q -- "$se_want_pat"; then
		printf 'self-test (%s) failed: rc=%s want %s and a line matching %s; got:\n%s\n' "$se_label" "$st_rc" "$se_want_rc" "$se_want_pat" "$st_out" >&2
		exit 1
	fi
}

run_self_test() {
	gf_scratch=$(mktemp -d "${TMPDIR:-/tmp}/gofree-rows-selftest.XXXXXX")
	st_dir=$gf_scratch
	st_root="$st_dir/root"
	st_tmp="$st_dir/tmp"
	st_prefix="$st_dir/prefix"
	mkdir -p "$st_root/scripts/gofree" "$st_root/fixtures/pass" "$st_root/fixtures/fail" "$st_root/fixtures/mutate" "$st_prefix/bin" "$st_dir/poison" "$st_tmp"
	cp "$gf_self" "$st_root/scripts/gofree/rows.sh"
	printf 'build -- stub: excluded for the coverage case\n' >"$st_root/scripts/gofree/not-commands.txt"

	# Stub ergo: `help` prints a fixed table; otherwise the behaviour comes
	# from mode.txt in the work folder (pass, fail, or mutate). mutate
	# appends to tracked.txt in the work folder and drops a marker at the
	# absolute path recorded in marker.txt.
	printf '#!/bin/sh\nif [ "${1:-}" = "help" ]; then\n\tprintf "usage: ergo COMMAND\\n\\nCore:\\n  ergo check [PATH...]\\n  ergo build [PATH]\\n  ergo bind [-o DIR] PACKAGE...\\n"\n\texit 0\nfi\nst_mode=pass\nif [ -f ./mode.txt ]; then\n\tst_mode=$(cat ./mode.txt)\nfi\ncase $st_mode in\npass) printf "stub ok\\n"; exit 0 ;;\nfail) printf "stub fail\\n" >&2; exit 7 ;;\nmutate) printf "mutated\\n" >> tracked.txt; st_marker=$(cat ./marker.txt); printf "mutated\\n" > "$st_marker"; exit 0 ;;\nesac\nexit 3\n' >"$st_prefix/bin/ergo"
	chmod +x "$st_prefix/bin/ergo"
	printf '#!/bin/sh\nexit 0\n' >"$st_dir/poison/go"
	chmod +x "$st_dir/poison/go"
	printf 'pass\n' >"$st_root/fixtures/pass/mode.txt"
	printf 'fail\n' >"$st_root/fixtures/fail/mode.txt"
	printf 'mutate\n' >"$st_root/fixtures/mutate/mode.txt"
	printf '%s\n' "$st_dir/marker.out" >"$st_root/fixtures/mutate/marker.txt"
	printf 'orig\n' >"$st_root/fixtures/mutate/tracked.txt"
	cp "$st_root/fixtures/mutate/tracked.txt" "$st_dir/tracked.orig"

	# ok row: exit 0, `ok NAME`, run exit 0.
	printf 'passrow\t-\tfixtures/pass\tcheck\n' >"$st_dir/rows-ok.tsv"
	st_expect ok "$st_dir/rows-ok.tsv" 0 '^ok passrow$'

	# Exit status ignored + FAIL leaving exit 0: ergo exits 7, no unit.
	printf 'failrow\t-\tfixtures/fail\tcheck\n' >"$st_dir/rows-fail.tsv"
	st_expect fail "$st_dir/rows-fail.tsv" 1 '^FAIL failrow: exit 7$'

	# Pending failure counted as FAIL: ergo exits 7 with a unit.
	printf 'pendrow\tUNITX\tfixtures/fail\tcheck\n' >"$st_dir/rows-pending.tsv"
	st_expect pending "$st_dir/rows-pending.tsv" 0 '^pending pendrow (UNITX)$'

	# Pending row that now passes: `now passes`, run exit 1.
	printf 'nowrow\tUNITX\tfixtures/pass\tcheck\n' >"$st_dir/rows-now.tsv"
	st_expect now-passes "$st_dir/rows-now.tsv" 1 '^now passes nowrow (UNITX)$'

	# go on PATH not refused: a go planted in the Go-free bin/ must refuse.
	st_expect go-on-path "$st_dir/rows-ok.tsv" 1 'FAIL gofree-rows: go resolves on the Go-free PATH; refusing to start' "$st_dir/poison"

	# Row mutating the tracked folder instead of a copy.
	printf 'mutrow\t-\tfixtures/mutate\tcheck\n' >"$st_dir/rows-mutate.tsv"
	st_expect mutate "$st_dir/rows-mutate.tsv" 0 '^ok mutrow$'
	if ! cmp -s "$st_dir/tracked.orig" "$st_root/fixtures/mutate/tracked.txt"; then
		printf 'self-test (mutate) failed: tracked fixture changed: %s\n' "$(cat "$st_root/fixtures/mutate/tracked.txt")" >&2
		exit 1
	fi
	if [ ! -f "$st_dir/marker.out" ]; then
		printf 'self-test (mutate) failed: stub mutation marker missing\n' >&2
		exit 1
	fi

	# Coverage: help lists check/build/bind; rows cover check, the
	# not-commands stub excludes build, bind is in neither -> FAIL bind.
	printf 'checkrow\t-\t-\tcheck --json\n' >"$st_dir/rows-cov.tsv"
	st_expect coverage-missing "$st_dir/rows-cov.tsv" 1 'FAIL coverage: bind is in ergo help' '' '--coverage'
	printf 'bindrow\t-\t-\tbind go fmt\n' >>"$st_dir/rows-cov.tsv"
	st_expect coverage-covered "$st_dir/rows-cov.tsv" 0 '^ok bind$' '' '--coverage'

	# Scratch removed on exit: the subprocess TMPDIR must be empty.
	st_left=$(ls -A "$st_tmp")
	if [ -n "$st_left" ]; then
		printf 'self-test (scratch) failed: residue in %s: %s\n' "$st_tmp" "$st_left" >&2
		exit 1
	fi
	printf 'self-test: ok\n'
}

rows_file=${GOFREE_ROWS:-$gf_root/scripts/gofree/rows.tsv}
mode=rows
prefix=${GOFREE_PREFIX:-${PREFIX:-${ERGO_PREFIX:-$gf_root/build/gofree-prefix}}}
ergo=${GOFREE_ERGO:-}
while [ "$#" -gt 0 ]; do
	case $1 in
	--self-test) mode=self-test ;;
	--coverage) mode=coverage ;;
	--rows)
		[ "$#" -ge 2 ] || { echo 'rows.sh: --rows needs a file' >&2; exit 2; }
		rows_file=$2
		shift
		;;
	--prefix)
		[ "$#" -ge 2 ] || { echo 'rows.sh: --prefix needs a directory' >&2; exit 2; }
		prefix=$2
		shift
		;;
	--ergo)
		[ "$#" -ge 2 ] || { echo 'rows.sh: --ergo needs a path' >&2; exit 2; }
		ergo=$2
		shift
		;;
	-h | --help)
		printf 'usage: sh scripts/gofree/rows.sh [--rows FILE] [--coverage] [--prefix DIR | --ergo PATH] | --self-test\n'
		exit 0
		;;
	*)
		printf 'rows.sh: unknown argument: %s\n' "$1" >&2
		exit 2
		;;
	esac
	shift
done

case $rows_file in
/*) ;;
*) rows_file=$(pwd)/$rows_file ;;
esac

if [ "$mode" = self-test ]; then
	run_self_test
	exit 0
fi

if [ -z "$ergo" ]; then
	ergo=$prefix/bin/ergo
fi
case $ergo in
/*) ;;
*) ergo=$(pwd)/$ergo ;;
esac
if [ ! -x "$ergo" ]; then
	printf 'FAIL gofree-rows: no ergo at %s (run scripts/gofree/install.sh first)\n' "$ergo" >&2
	exit 1
fi

if [ "$mode" = coverage ]; then
	run_coverage "$rows_file" "$ergo"
else
	run_rows_file "$rows_file" "$ergo"
fi
