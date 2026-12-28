#!/bin/sh
# land.sh: the orchestrator's lander. It lands a group of heads on main: a
# candidate branch at main in the batch lane, a --no-ff merge of each head,
# the derived-file tools and currency checks, the heads' Light verify and the
# always-checks, the regenerate commit, then under one lock: the candidate to
# the hub, a fast-forward of the hub's main, origin's main, the work base.
#
#   land.sh precheck [--write-trial] --head BRANCH=HASH...
#                                            pre-check heads by one sequential trial merge;
#                                            one OK or HOLD line each, and a REFUSED line
#                                            per failed source count or reach check (run does
#                                            it first); --write-trial leaves refs/land/trial
#                                            at the passing heads' trial commit
#   land.sh run --group G [--mode ordinary|bump] [--drop-bad] --head BRANCH=HASH... [--verify CMD]... [--verify-for BRANCH CMD]...
#                                            land the heads (log: $LAND_LOG_DIR/gG.log); the mode is
#                                            read from the candidate's diff unless stated: a head
#                                            that changes an input of the linked compiler is a bump
#   land.sh preflight --group G [--lane DIR] [--mode ordinary|bump] --head BRANCH=HASH...
#                 [--done-for BRANCH CMD]... [--verify CMD]... [--verify-for BRANCH CMD]...
#                                            run the group's landing steps without claiming
#                                            it: the trial merge in a scratch lane, the
#                                            derived files, bin/ergo,
#                                            the Light verify and each Done; no lease and
#                                            no ref moved, and the lane is kept on a red
#   land.sh derived [PATH...]                print the derived set's globs (no PATHs), or exit 0
#                                            only when every PATH is in it; one truth the
#                                            pre-flight and merge scripts query, never copy
#   land.sh status                           the begun landing, if any, and whether it runs
#   land.sh resume                           finish a landing whose process died, from a clean candidate
#   land.sh abandon                          end a dead landing: clean lane, lease ended at main
#   land.sh observe --group G --head HASH    record in the ledger a landing already on origin's main
#
# Every host fact is a parameter (defaults: bite-cristian-hel, 32 threads,
# Ergo's alone):
#   LAND_HUB          the main checkout, the hub   (/home/exedev/Developer/personal/ergo)
#   LAND_BASE         the work base                (/workspaces/ergo)
#   LAND_LANE         the batch lane               (/workspaces/.work/ergo/wf10-batch-25)
#   LAND_LOG_DIR      logs gG.log                  ($HOME/.cache/baton/wf10/batch-22/logs)
#   LAND_STATE_DIR    landing.state and records    ($LAND_LOG_DIR)
#   LAND_LOCK         the landing lock             (/tmp/opencode/land.lock)
#   LAND_ORIGIN       the hub's origin remote      (origin)
#   LAND_STORE        the ledger store; never made here ($HOME/.local/state/orchestrate/ledger.db)
#   LAND_ORCHESTRATE  the ledger binary            (orchestrate)
#   LAND_REPO LAND_RUN LAND_ACTOR                  (ergo, wf10, opencode-root)
#   LAND_GOMAXPROCS   (16)   LAND_NICE (none)   LAND_CORES, a taskset list (none)
#   LAND_MEMORY_MAX   each tool's systemd scope cap (24G; empty: no scope)
#   LAND_WORK         work, for the rows and lines merge drivers (work)
#   LAND_BRANCH_PREFIX the hub's candidate branches (wf10/batch-)
#   LAND_VERIFY_TIMEOUT, LAND_AGREE_TIMEOUT  seconds per Light verify command (600; nb2agree 1200)
#   LAND_FIXPOINT_TIMEOUT seconds for nb2fixpoint, the native self-build's three
#                     stages (3600; they took 2 m 46 s, 2 m 46 s and 6 m 52 s
#                     at load 60, 2026-12-10)
#   LAND_RESIDUE      the hygiene rules' command, both of them by default: bin/ergo-self
#                     verify hygiene (the rules of the tree in Ergo, compiler/hygiene),
#                     then go run ./scripts/residue (the rules of its Go sources).
#                     The Light verify runs each with its fix first (--fix, -fix: its
#                     fixes are committed, its exit recorded), then each alone as a
#                     line: a finding left fails the landing. Set, it names the one
#                     command that stands for both
#   LAND_VERIFY_STOP  1: the Light verify stops at its first failed line (empty: every
#                     line runs and the end names each failed one)
#   LAND_VERIFY_BOXES n: the Light verify's lines that only read the tree run in a
#                     pool of at most n instabox boxes (lbx_verify); unset or 0: on
#                     this host, one after another, as before. Its seams:
#                     LAND_BOX_BUILD (the build a new box runs once: sh
#                     scripts/build-ergo.sh), LAND_BOX_STAGGER (seconds between the
#                     first creates: 3), LAND_BOX_MAKES (boxes one slot may make: 3),
#                     LAND_BOX_BIG (nb2fixpoint's box size: --vcpus 16 --mem-mib 32768,
#                     dropped when the snapshot is size-locked), LAND_BOX_CREATE
#                     (more create flags: --secrets GH_TOKEN), LAND_BOX_HEL (a host
#                     path: a line naming one that exists here stays here),
#                     LAND_BOX_CC (the C toolchain: a line naming it stays here) and
#                     LAND_BOX_NET (a failed toolchain download: a red line whose
#                     output has it failed by its box; empty: no line is read for it)
#   LAND_LEASE_SECONDS the ledger lease (empty: the longest landing the timeouts allow)
#   LAND_PREBUILT     run: the landing makes compiler/nativert's prebuilt runtime again
#                     when its inputs changed; check: this host cannot, and such a
#                     landing fails (run)
#   LAND_NATIVE_EXTERNS the command that holds each row of std/native.externs to a
#                     symbol the prebuilt runtime defines or a function std declares
#                     (bin/ergo run ./compiler/nb2/cmd/nb2 -- externs std, building the
#                     candidate's bin/ergo first when it has none). It runs in the
#                     candidate when the batch changes std/native.externs or
#                     native.laws; none: nothing runs
#   LAND_STD_LAW_LEDGER the command that holds the std laws' ledger lines (go test -count=1
#                     -timeout 600s -run '^TestStdLawLedger$' ./internal/stage0/stdlib). It runs
#                     in the candidate, and in the pre-check's trial tree when reach runs and
#                     emitted no such line, whenever the batch changes std, internal/lawledger,
#                     the lower or stdlib test trees that declare runners, or runtime/v1; a
#                     merge that only edited internal/lawledger/testdata/runners.txt bypassed
#                     both and left main 508 red. With reach off the pre-check skips it, since
#                     the trial is not regenerated and the candidate judges the same ledger
#   LAND_REACH_CHECKS run: reach_checks regenerates the trial and runs the reach lines (and
#                     the law ledger pre-check); off or after: reach_checks is skipped whole
#                     (no trial checkout, regeneration, checker build or law ledger pre-check;
#                     the old spelling LAND_REACH=true does the same) (run)
#   LAND_STD_CHECKS   run: the std law suite line runs in the Light verify; after: the
#                     after-landing run holds the suite and the lander keeps only the std law
#                     ledger check (run)
#   LAND_PREFLIGHT_JOBS how many --done-for commands a pre-flight runs at once (4)
#   LAND_SURFACES     the command that writes every folder `ergo gen` wrote again (empty:
#                     bin/ergo gen KIND DIR.TYPE in the folder's module, then --check; a dry
#                     case names a stand-in)
#   LAND_LANES        the lanes, searched for a held branch's fix (the batch lane's folder)
#   LAND_UNREACHABLE_MAX the Unreachable ratchet (empty: main's own count)
#   LAND_AFTER        a command run with the landed main's hash once the base is
#                     fast-forwarded, detached: the landing never waits on it and its
#                     exit is a line in $LAND_LOG_DIR/after.log, never the landing's
#                     (sh <this folder>/../verify-runner/trigger.sh --local: the deep
#                     runner; empty: none; a dry run must set it)
# The dry run's (scripts/land/dry.sh), honoured only when LAND_DRY_ROOT holds
# every path above and the origin: LAND_TOOLS=skip (tools and Go checks are
# logged, not run) and LAND_KILL_AT=STEP (the lander kills itself there).
# Under LAND_TOOLS=skip a command named by LAND_RESIDUE,
# LAND_LINKED, LAND_BODIES, LAND_STDSNAP, LAND_DODFLOOR, LAND_NATIVE_EXTERNS, LAND_STD_LAW_LEDGER,
# LAND_NATIVE_ONLY or LAND_SURFACES still runs: each variable is a dry case's seam, as LAND_AFTER is.
#   LAND_ERGO         the checker the reach importer lines run (empty: bin/ergo
#                     built in the trial's scratch checkout, never the hub's)
#   LAND_ERGO_BUILD   the command that builds that bin/ergo, run in the trial
#                     checkout before its first reach line (sh scripts/build-ergo.sh
#                     --only-stage0; dry cases replace it with a cheap stand-in)
#   LAND_DERIVED_REGEN the command that makes the linked compiler again in the
#                     trial checkout before its checker is built, when the trial
#                     diff touches an input of it (go run ./scripts/linked; a dry
#                     case replaces it with a cheap stand-in). Under LAND_TOOLS=skip
#                     it never runs, as no checker is built there
#
# A landing writes landing.state as it goes (group, mode, main at its start,
# step reached, candidate, lease attempt) and holds run.lock while it, or a
# tool it started, lives. A call that finds the state with run.lock free says
# so; resume restarts it from a clean candidate, or finishes a landing that
# died after the hub or origin moved, so nothing is pushed twice.
#
# The hub's checkout holds this file and a landing moves it. Nothing runs
# before sh has read the whole file: the last line calls main and exits.
set -u

setup() {

  HERE=$(cd "$(dirname "$0")" && pwd)
  HUB=${LAND_HUB:-/home/exedev/Developer/personal/ergo}
  BASE=${LAND_BASE:-/workspaces/ergo}
  LANE=${LAND_LANE:-/workspaces/.work/ergo/wf10-batch-25}
  LOGS=${LAND_LOG_DIR:-$HOME/.cache/baton/wf10/batch-22/logs}
  STATE_DIR=${LAND_STATE_DIR:-$LOGS}
  LOCK=${LAND_LOCK:-/tmp/opencode/land.lock}
  ORIGIN=${LAND_ORIGIN:-origin}
  STORE=${LAND_STORE:-$HOME/.local/state/orchestrate/ledger.db}
  ORCH=${LAND_ORCHESTRATE:-orchestrate}
  REPO=${LAND_REPO:-ergo}
  RUN=${LAND_RUN:-wf10}
  ACTOR=${LAND_ACTOR:-opencode-root}
  LEASE_SECONDS=${LAND_LEASE_SECONDS:-}
  PROCS=${LAND_GOMAXPROCS:-16}
  NICE=${LAND_NICE:-}
  CORES=${LAND_CORES:-}
  MEMORY=${LAND_MEMORY_MAX-24G}
  WORKBIN=${LAND_WORK:-work}
  PREFIX=${LAND_BRANCH_PREFIX:-wf10/batch-}
  VERIFY_TIMEOUT=${LAND_VERIFY_TIMEOUT:-600}
  AGREE_TIMEOUT=${LAND_AGREE_TIMEOUT:-1200}
  FIXPOINT_TIMEOUT=${LAND_FIXPOINT_TIMEOUT:-3600}
  if [ -n "${LAND_RESIDUE:-}" ]; then
    HYGIENE=
    RESIDUE=$LAND_RESIDUE
  else
    HYGIENE='bin/ergo-self verify hygiene'
    RESIDUE='go run ./scripts/residue'
  fi
  BODIES=${LAND_BODIES:-go run ./scripts/exportgen && sh scripts/land/update-bodies.sh}
  STDSNAP=${LAND_STDSNAP:-go run ./scripts/stdlaws && go test -count=1 ./internal/stage0front -run '^TestStdSnapshotIsCurrent$' -update-std-snapshot}
  DODFLOOR=${LAND_DODFLOOR:-go run ./scripts/dodfloor -check}
  NATIVE_EXTERNS=${LAND_NATIVE_EXTERNS:-sh -c '[ -x bin/ergo ] || sh scripts/build-ergo.sh --only-stage0; cd compiler && ../bin/ergo run ./nb2/cmd/nb2 -- externs ../std'}
  ERGO_BUILD_DEFAULT='sh scripts/build-ergo.sh --only-stage0'
  STD_LAW_LEDGER=${LAND_STD_LAW_LEDGER:-go test -count=1 -timeout 600s -run '^TestStdLawLedger$' ./internal/stage0/stdlib}
  REACH_CHECKS=${LAND_REACH_CHECKS:-run}
  case $REACH_CHECKS in run | off | after) ;; *) fail "LAND_REACH_CHECKS is run, off or after, not $REACH_CHECKS" ;; esac
  STD_CHECKS=${LAND_STD_CHECKS:-run}
  case $STD_CHECKS in run | after) ;; *) fail "LAND_STD_CHECKS is run or after, not $STD_CHECKS" ;; esac
  REGEN=${LAND_DERIVED_REGEN:-go run ./scripts/linked}
  SURFACES=${LAND_SURFACES:-}
  UNREACHABLE_MAX=${LAND_UNREACHABLE_MAX:-}
  AFTER=${LAND_AFTER-sh $HERE/../verify-runner/trigger.sh --local}
  TOOLS=${LAND_TOOLS:-run}
  KILL_AT=${LAND_KILL_AT:-}
  VERIFY_STOP=${LAND_VERIFY_STOP:-}
  BOXES=${LAND_VERIFY_BOXES:-0}
  case $BOXES in '' | *[!0-9]*) fail "LAND_VERIFY_BOXES is a count of boxes, not $BOXES" ;; esac
  BOX_BUILD=${LAND_BOX_BUILD:-sh scripts/build-ergo.sh}
  BOX_STAGGER=${LAND_BOX_STAGGER:-3}
  BOX_MAKES=${LAND_BOX_MAKES:-3}
  BOX_BIG=${LAND_BOX_BIG---vcpus 16 --mem-mib 32768}
  BOX_CREATE=${LAND_BOX_CREATE---secrets GH_TOKEN}
  BOX_HEL=${LAND_BOX_HEL-'(/home/|/workspaces/|/tmp/opencode/)[A-Za-z0-9_./@+-]*'}
  BOX_CC=${LAND_BOX_CC-'nativert-prebuilt|prebuilt\.sh|prebuilt-check|(^|[^A-Za-z0-9_./-])(cc|gcc|clang|clang-[0-9]+|aarch64-linux-gnu-[a-z+]+)([^A-Za-z0-9_-]|$)'}
  BOX_NET=${LAND_BOX_NET-'install go[0-9.]+ for [a-z0-9/]+: Get .https://|(proxy|sum)[.]golang[.]org[^ ]*: (EOF|dial tcp|net/http: TLS handshake timeout|read tcp)'}
  PREBUILT=${LAND_PREBUILT:-run}
  LANES=${LAND_LANES:-$(dirname "$LANE")}
  SF=$STATE_DIR/landing.state
  NL='
'
  TAB='	'
  DROP_BAD=0
  DROP_RETRY=0
  STEP_FAILED=0
  MODE_DERIVED=
  MODE_FILES=
  MODE_NOTE=
  BODIES_CHANGED=0
  STDSNAP_CHANGED=0
  CURRENT_OWNER=
  FAILED_OWNER=
  ACTIVE_VF=
  PREFLIGHT=
  PF_REDS=0
  PF_FAILS=
  PF_STEP=
  PF_LANE=
  PF_DONES=
  PF_DONE_FILE=
  merge_drivers
}

fail() {
  printf 'land: %s\n' "$*" >&2
  exit 1
}

now() { date -u +%H:%MZ; }

# DERIVED_GLOBS is the one definition of the derived set: the files the
# tools make again after a merge, so a conflict in them alone holds no
# head. derived() matches a path against each glob (a case pattern from the
# expansion, where '*' already matches every folder); the pre-check, the
# merge, the reach regeneration and 'land.sh derived' all ask this list, and
# .gitattributes wires each to the ergo-derived merge driver.
DERIVED_GLOBS='internal/linked/**
std/ergo.laws
internal/stage0front/stdsnap/std.snap
internal/stage0front/stdsnap_gen.go
runtime/v1/files_gen.go
compiler/nativert/prebuilt_linux_amd64.ergo
compiler/nativert/prebuilt_linux_amd64_hosted.ergo
compiler/nativert/prebuilt_linux_arm64.ergo
compiler/nativert/prebuilt_linux_arm64_hosted.ergo
compiler/nativert/prebuilt_darwin_arm64_live.ergo'

derived() {
  # -f: split the list into words without letting '*' name files here.
  dg_hit=1
  set -f
  for dg in $DERIVED_GLOBS; do
    case $1 in $dg) dg_hit=0; break ;; esac
  done
  set +f
  [ "$dg_hit" = 0 ] || derived_generated "$1"
}

# derived_generated PATH reports whether PATH is in a folder `ergo gen`
# wrote: the folder's marker (genmark.Name) says [generator ergo gen KIND].
# It asks the working tree this call runs in (the candidate, the hub or a
# lane), else the hub's main tree, so a pre-check sees a marker only a head
# adds.
derived_generated() {
  dg_dir=${1%/*}
  [ "$dg_dir" != "$1" ] || dg_dir=.
  if [ -f "$dg_dir/ergo.gen" ]; then
    grep -q '^generator ergo gen ' "$dg_dir/ergo.gen" 2>/dev/null
    return
  fi
  [ -n "${HUB:-}" ] || return 1
  git -C "$HUB" cat-file -p "refs/heads/main:$dg_dir/ergo.gen" 2>/dev/null |
    grep -q '^generator ergo gen '
}

# sources prints, space-separated, the files of the list $1 outside the
# derived set.
sources() {
  printf '%s\n' "$1" | while IFS= read -r f; do
    [ -n "$f" ] && ! derived "$f" && printf '%s ' "$f"
  done
}

# merge_drivers sets the rows and lines merge drivers of work, for every
# merge and merge-tree.
merge_drivers() {
  if w=$(command -v "$WORKBIN" 2>/dev/null) && [ -n "$w" ]; then
    export GIT_CONFIG_COUNT=3
    export GIT_CONFIG_KEY_0=merge.ergo-rows.driver
    export GIT_CONFIG_VALUE_0="$w merge-file -path %P rows %O %A %B >&2"
    export GIT_CONFIG_KEY_1=merge.ergo-lines.driver
    export GIT_CONFIG_VALUE_1="$w merge-file -path %P lines %O %A %B >&2"
    export GIT_CONFIG_KEY_2=merge.ergo-derived.driver
    export GIT_CONFIG_VALUE_2="$w merge-file -path %P derived %O %A %B >&2"
  fi
}

# cmd_derived prints the derived set's canonical globs, one per line, or with
# PATHs checks every one against derived() and prints the paths in it: it
# exits 0 only when all of them are. A pre-flight or merge script asks this
# instead of copying a partial list of the files the tools make again.
cmd_derived() {
  if [ "$#" -eq 0 ]; then
    printf '%s\n' "$DERIVED_GLOBS"
    return 0
  fi
  cd_bad=0
  for cd_f in "$@"; do
    if derived "$cd_f"; then
      printf '%s\n' "$cd_f"
    else
      printf 'land: not derived: %s\n' "$cd_f" >&2
      cd_bad=1
    fi
  done
  [ "$cd_bad" = 0 ]
}

# side_tree TREE COMMIT FILES prints TREE with each file of FILES taken whole
# from COMMIT: the file's entry from that tree, or its removal when COMMIT
# has none. It is how a conflict in a derived file alone is resolved, giving
# one coherent side of the whole file, never a mix of the two sides' hunks
# of a generated Go file.
side_tree() {
  st_tree=$1
  st_from=$2
  st_files=$3
  st_idx=$(mktemp) || return 2
  GIT_INDEX_FILE=$st_idx git -C "$HUB" read-tree "$st_tree" || { rm -f "$st_idx"; return 2; }
  for st_f in $st_files; do
    st_line=$(git -C "$HUB" ls-tree "$st_from" -- "$st_f")
    if [ -n "$st_line" ]; then
      st_mode=$(printf '%s\n' "$st_line" | awk '{print $1}')
      st_sha=$(printf '%s\n' "$st_line" | awk '{print $3}')
      GIT_INDEX_FILE=$st_idx git -C "$HUB" update-index --add --cacheinfo "$st_mode,$st_sha,$st_f" || { rm -f "$st_idx"; return 2; }
    else
      GIT_INDEX_FILE=$st_idx git -C "$HUB" update-index --force-remove -- "$st_f" || { rm -f "$st_idx"; return 2; }
    fi
  done
  st_out=$(GIT_INDEX_FILE=$st_idx git -C "$HUB" write-tree) || { rm -f "$st_idx"; return 2; }
  rm -f "$st_idx"
  printf '%s\n' "$st_out"
}

# conflicts prints the files a merge of $1 and $2 in the hub conflicts in.
conflicts() {
  out=$(git -C "$HUB" merge-tree --write-tree --name-only --no-messages "$1" "$2")
  r=$?
  case $r in
    0) ;;
    1) printf '%s\n' "$out" | sed 1d | sort -u ;;
    *) printf 'land: git merge-tree failed (%s) on %s %s\n' "$r" "$1" "$2" >&2; return 2 ;;
  esac
}

hub_main() { git -C "$HUB" rev-parse --verify --quiet refs/heads/main; }
origin_main() { git -C "$HUB" ls-remote "$ORIGIN" refs/heads/main | cut -f1; }
base_head() { git -C "$BASE" rev-parse --verify --quiet HEAD; }

# precheck reads "BRANCH HASH" lines from $1 and writes "BRANCH HASH SIDE"
# for each head that may land to $2; it prints OK or HOLD per head and
# fails when it holds any. A head is held when the hub's branch is not at
# its hash, or when it conflicts in a source file with the trial merge of
# main and the heads before it. One running commit ($cur) is judged against
# each head in order, the merge the landing would actually test, never the
# head pairs from their old common ancestor (a criss-cross conflicts
# pairwise while it merges cleanly in order, Landing 480). A conflict in
# derived files alone takes ours, one coherent side of the whole file
# (never a mix of the two sides' hunks of a generated Go file); the head is
# OK and later heads keep merging, because the regeneration makes the file
# again from the merged inputs before anything reads it. Then it runs the
# source counts and reach's checks on the trial merge of the heads it
# passes, and fails, after every HOLD and REFUSED line, when any is over or
# fails.
precheck() {
  main=$(hub_main) || fail "the hub $HUB has no main"
  held=0
  : >"$2"
  cur=$main
  while read -r b h; do
    reason=
    side=ours
    pm_out=
    tip=$(git -C "$HUB" rev-parse --verify --quiet "refs/heads/$b^{commit}" || true)
    if [ "$tip" != "$h" ]; then
      reason="the hub's $b is at ${tip:-nothing}, not $h"
      fix=$(lane_fix "$b" "$h" "$tip") && reason="$reason; fix: $fix"
    else
      pm_out=$(git -C "$HUB" merge-tree --write-tree --name-only --no-messages "$cur" "$h")
      pm_r=$?
      case $pm_r in
        0) pm_files= ;;
        1) pm_files=$(printf '%s\n' "$pm_out" | sed 1d | sort -u) ;;
        *) printf 'land: git merge-tree failed (%s) on the trial and %s\n' "$pm_r" "$b" >&2; exit 2 ;;
      esac
      if [ -n "$pm_files" ]; then
        src=$(sources "$pm_files")
        if [ -n "$src" ]; then
          if [ "$cur" = "$main" ]; then
            reason="conflict with main in source: $src"
          else
            reason="conflict with the heads before it in source: $src"
          fi
        else
          side=ours
          pm_tree=$(printf '%s\n' "$pm_out" | head -n 1)
          pm_out=$(side_tree "$pm_tree" "$cur" "$pm_files") ||
            { printf 'land: cannot keep one side of the derived files (%s) on the trial and %s\n' "$cur" "$b" >&2; exit 2; }
        fi
      fi
      if [ -z "$reason" ]; then
        pm_tree=$(printf '%s\n' "$pm_out" | head -n 1)
        cur=$(GIT_AUTHOR_NAME=land GIT_AUTHOR_EMAIL=land@localhost GIT_COMMITTER_NAME=land GIT_COMMITTER_EMAIL=land@localhost \
          git -C "$HUB" commit-tree "$pm_tree" -p "$cur" -p "$h" -m "land: pre-check trial merge of $b") || exit 2
      fi
    fi
    if [ -n "$reason" ]; then
      echo "HOLD $b $h: $reason"
      held=$((held + 1))
    else
      echo "OK $b $h ($side)"
      echo "$b $h $side" >>"$2"
    fi
  done <"$1"
  TRIAL_CUR=$cur
  source_counts "$main" "$cur" || held=$((held + 1))
  [ "$held" -ne 0 ] || reach_checks "$main" "$cur" || held=$((held + 1))
  [ "$held" -eq 0 ]
}

# precheck_drop_bad checks branch tips for a multi-head --drop-bad landing
# without rejecting source conflicts or trial-merge counts: conflicting or
# failing heads are dropped inside do_landing and the surviving queue is
# rebuilt and re-verified from clean $P.
precheck_drop_bad() {
  main=$(hub_main) || fail "the hub $HUB has no main"
  held=0
  : >"$2"
  while read -r b h; do
    side=ours
    tip=$(git -C "$HUB" rev-parse --verify --quiet "refs/heads/$b^{commit}" || true)
    if [ "$tip" != "$h" ]; then
      reason="the hub's $b is at ${tip:-nothing}, not $h"
      db_fix=$(lane_fix "$b" "$h" "$tip") && reason="$reason; fix: $db_fix"
      echo "HOLD $b $h: $reason"
      held=$((held + 1))
      continue
    fi
    files=$(conflicts "$main" "$h") || exit 2
    # A conflict in derived files alone is resolved by ours on the merge
    # below (the file is made again from the merged inputs), so the side
    # stays ours: one coherent file, never two sides' hunks.
    echo "OK $b $h ($side)"
    echo "$b $h $side" >>"$2"
  done <"$1"
  [ "$held" -eq 0 ]
}

# batch_tree prints the commit of the tree the landing would test: main
# ($1) with each head of $2 ("BRANCH HASH SIDE" lines) merged in order, a
# conflict in derived files alone resolved by one coherent side of each
# whole file (the branch's, "ours", or the head's, "theirs"). A conflict in
# source files is refused when $3 is "strict" (a pre-flight tests only the
# tree a landing would make); the mode reader, which only compares inputs,
# keeps one side as before. Each step is a trial merge (git merge-tree) on a
# commit object that no ref names; nothing is checked out.
batch_tree() {
  bt_c=$1
  bt_strict=${3:-}
  bt_bad=0
  bt_t=$(git -C "$HUB" rev-parse --verify --quiet "$1^{tree}") || return 2
  while read -r bt_b bt_h bt_s; do
    bt_side=$bt_c
    [ "$bt_s" = ours ] || bt_side=$bt_h
    bt_out=$(git -C "$HUB" merge-tree --write-tree --name-only --no-messages "$bt_c" "$bt_h")
    bt_r=$?
    [ "$bt_r" -le 1 ] || return 2
    bt_t=$(printf '%s\n' "$bt_out" | head -n 1)
    if [ "$bt_r" = 1 ]; then
      bt_files=$(printf '%s\n' "$bt_out" | sed 1d | sort -u)
      if [ -n "$bt_strict" ]; then
        bt_src=$(sources "$bt_files")
        if [ -n "$bt_src" ]; then
          echo "CONFLICT in source ($bt_b): $bt_src" >&2
          bt_bad=1
          continue
        fi
      fi
      bt_t=$(side_tree "$bt_t" "$bt_side" "$bt_files") || return 2
    fi
    bt_c=$(GIT_AUTHOR_NAME=land GIT_AUTHOR_EMAIL=land@localhost GIT_COMMITTER_NAME=land GIT_COMMITTER_EMAIL=land@localhost \
      git -C "$HUB" commit-tree "$bt_t" -p "$bt_c" -p "$bt_h" -m "land: pre-check trial merge of $bt_b") || return 2
  done <"$2"
  [ "$bt_bad" = 0 ] || return 2
  echo "$bt_c"
}

# source_counts runs, on the batch's trial merge commit ($2), every check
# of the lander that reads only source text, against main ($1): today the
# Unreachable ratchet (the rest build or run Go). It prints each refusal
# with the line the landing's own check prints, so a count a landing would
# fail refuses it before a group, log, state or lease exists.
source_counts() {
  sc_max=${UNREACHABLE_MAX:-$(unreachable_count "$1" "$HUB")}
  sc_have=$(unreachable_count "$2" "$HUB")
  [ "$sc_have" -le "$sc_max" ] && return 0
  echo "REFUSED $(unreachable_line "$sc_have" "$sc_max"): refused in precheck: nothing claimed"
  return 1
}

# reach_checks asks bin/landreach for the checks the trial diff ($1 to
# $2) reaches: the guard rows of scripts/land/reach.tsv and a bin/ergo check
# of every touched Ergo package and its importers, but the native-only ones,
# which it names and the Light verify checks (lander_native_only). reach reads the trial
# tree, a scratch checkout of $2, so a package a head deletes (or leaves
# without .ergo files) is not named as one, while its importers at the trial
# still are. Before the trial's checker is built, a trial diff that touches
# an input of the linked compiler makes the derived files again in that
# checkout (LAND_DERIVED_REGEN): the merge took one coherent side of them,
# and the tree's own generator is the only thing that makes them true of the
# merged inputs. Each line runs in that checkout with the trial's own checker:
# bin/ergo built there once, before the first line, so a guard row finds it
# and the importer checks run the trial's binary (LAND_ERGO overrides; the
# hub's bin/ergo is never used). A line killed in the trial (reach_killed:
# a timeout, the kernel's memory kill, a termination) answered nothing and is
# REFUSED. Any other failed line is judged once more on a scratch checkout of
# the base $1, with the base's own checker, over the packages of a check line
# the base has. It is KNOWN (a red the landing did not bring, not a hold) only
# when the base fails the same way: the same exit status, and every package
# the trial's run names failed named failed by the base's run too. A base run
# that is killed, green, exits otherwise or misses a failed package REFUSES
# the line, before a group, log, state or lease exists. Every line runs with
# the law-verdict store off (ERGO_LAWCACHE=off) in both arms, as
# scripts/examples' check legs already run it, and a check line with ergo's
# warm answer off too (ERGO_BUILD=full): the warm store under the user's cache
# keeps a checked package's answer keyed by its inputs and answered the
# compiler line of Landing 504 in under a second. So no verdict a run kept —
# this landing's own check leg, an earlier run, or the trial arm itself — can
# answer for a line: the base arm is a run made the same way as the trial's,
# in the base tree. A guard row's go test or scripts/examples run keeps its
# own environment: they set their stores themselves. Under LAND_TOOLS=skip the lines are logged, not run (a dry case
# names LAND_REACH to see them).
# reach_killed says whether exit status $1 is a run stopped from outside:
# 124 the timeout, 137 SIGKILL (the kernel's memory kill), 143 SIGTERM. A
# killed run answered nothing, so it is never KNOWN, in either arm.
reach_killed() {
  case $1 in
    124 | 137 | 143) return 0 ;;
  esac
  return 1
}

# reach_check_pkgs prints the packages of an 'env CI=1 BIN check PKG...'
# line of reach, one a line; nothing for any other line.
reach_check_pkgs() {
  printf '%s\n' "$1" | sed -n 's/^.*env CI=1 [^ ]* check //p' | tr ' ' '\n' | sed '/^$/d'
}

# reach_failed prints the packages a check run's output ($1) names failed
# ("PKG: check failed", ergo check's line on standard error), one a line.
reach_failed() {
  sed -n 's/^\([^ ]*\): check failed$/\1/p' "$1" | sort -u
}

# reach_law_ledger TRIAL BASE HEAD [LINES] runs the std law ledger check in
# the trial tree when the trial diff touches a tree TestStdLawLedger reads.
# LINES holds the reach rows the trial emitted: when they already name the
# test and the tools run, it runs once, and the row's run answers for this.
reach_law_ledger() {
  rl_lines=${4:-}
  rl_paths=$(git -C "$1" diff --name-only "$2" "$3" -- \
    std internal/lawledger internal/stage0/lower internal/stage0/stdlib runtime/v1) ||
    { echo "REFUSED reach: cannot read the trial's std law ledger diff"; return 2; }
  [ -n "$rl_paths" ] || return 0
  if [ -n "$rl_lines" ] && [ "$TOOLS" = run ] && grep -qF 'TestStdLawLedger' "$rl_lines"; then
    return 0
  fi
  std_law_ledger_check "$1" "$2" "$3" pre-check
}

# reach_off reports whether the pre-check's reach checks are off: either the
# caller set LAND_REACH_CHECKS to off/after, or used the old spelling
# LAND_REACH=true.
reach_off() {
  [ "$REACH_CHECKS" != run ] || [ "${LAND_REACH:-}" = true ]
}

reach_checks() {
  if reach_off; then
    echo "-- reach: skipped (off)"
    return 0
  fi
  if [ "$TOOLS" = skip ] && [ -z "${LAND_REACH:-}" ]; then
    echo "-- reach: skipped (LAND_TOOLS=skip)"
    return 0
  fi
  rc_diff="$1..$2"
  rc_dir=$(mktemp -d) || { echo "REFUSED reach: cannot make the trial checkout"; return 1; }
  rc_tree=$rc_dir/tree
  if ! { git clone -q --shared --no-checkout "$HUB" "$rc_tree" &&
    git -C "$rc_tree" checkout -q --detach "$2"; }; then
    echo "REFUSED reach: cannot check out the trial $2"
    rm -rf "$rc_dir"
    return 1
  fi
  # Before the trial's checker is built, make the derived files again in the
  # trial tree when the trial diff touches an input of the linked compiler:
  # a merge takes one whole side of a generated file, so what it holds is
  # stale until the tree's own generator runs. scripts/land/changed asks the
  # generator for its input list; a failure to compute it refuses the trial,
  # never guesses. LAND_TOOLS=skip keeps the dry path: nothing regenerates or
  # builds there.
  if [ "$TOOLS" = run ]; then
    rc_changed=$rc_dir/changed
    if ! rc_cout=$( cd "$rc_tree" && bounded sh -c "go build -o '$rc_changed' ./scripts/land/changed" </dev/null 2>&1 ); then
      [ -z "$rc_cout" ] || printf '%s\n' "$rc_cout"
      echo "REFUSED reach: cannot build the changed tool in the trial to ask whether a derived file needs making again"
      rm -rf "$rc_dir"
      return 1
    fi
    rc_in=$( cd "$rc_tree" && "$rc_changed" -dir "$rc_tree" -base "$1" -head "$2" linked 2>&1 )
    rc_ir=$?
    case $rc_ir in
      0)
        echo "== regenerate the derived files in the trial (inputs changed: $(printf '%s\n' "$rc_in" | head -n 3 | tr '\n' ' '))"
        if ! rc_gout=$( cd "$rc_tree" && bounded sh -c "$REGEN" </dev/null 2>&1 ); then
          [ -z "$rc_gout" ] || printf '%s\n' "$rc_gout"
          if printf '%s\n' "$rc_gout" | grep -q -- 'scripts/linked -bootstrap'; then
            echo "-- scripts/linked asked for two-stage bootstrap; running -bootstrap"
            if ! rc_gout=$( cd "$rc_tree" && bounded sh -c "$REGEN -bootstrap" </dev/null 2>&1 ); then
              [ -z "$rc_gout" ] || printf '%s\n' "$rc_gout"
              echo "REFUSED reach: the derived files did not regenerate in $rc_tree"
              rm -rf "$rc_dir"
              return 1
            fi
          else
            echo "REFUSED reach: the derived files did not regenerate in $rc_tree"
            rm -rf "$rc_dir"
            return 1
          fi
        fi
        echo "exit 0 $(now)"
        ;;
      1) ;;
      *)
        [ -z "$rc_in" ] || printf '%s\n' "$rc_in"
        echo "REFUSED reach: cannot read the trial's linked inputs"
        rm -rf "$rc_dir"
        return 1
        ;;
    esac
  fi
  rc_build=
  rc_own=
  rc_ergo=
  if [ -n "${LAND_ERGO:-}" ]; then
    rc_ergo=$LAND_ERGO
    if [ ! -x "$rc_ergo" ]; then
      echo "-- reach: no ergo binary at $rc_ergo; the importer checks are skipped"
      rc_ergo=
    fi
  elif [ "$TOOLS" = skip ]; then
    echo "-- reach: the trial's checker is not built (LAND_TOOLS=skip); the importer checks are skipped"
  else
    rc_ergo=$rc_tree/bin/ergo
    rc_own=1
  fi
  [ "$TOOLS" = skip ] || rc_build=1
  rc_cmd=${LAND_REACH:-bin/landreach}
  REACH_ROOT=$rc_tree REACH_DIFF=$rc_diff REACH_TSV=$HERE/reach.tsv REACH_ERGO=$rc_ergo
  export REACH_ROOT REACH_DIFF REACH_TSV REACH_ERGO
  rc_out=$(cd "$HUB" && sh -c "$rc_cmd" 2>&1)
  rc_r=$?
  unset REACH_ROOT REACH_DIFF REACH_TSV REACH_ERGO
  if [ "$rc_r" != 0 ]; then
    echo "REFUSED reach: $rc_out"
    rm -rf "$rc_dir"
    return 1
  fi
  echo "== reach $rc_diff"
  printf '%s\n' "$rc_out" | sed -n 's/^native only: .*$/-- reach: &: the Light verify checks it/p'
  rc_out=$(printf '%s\n' "$rc_out" | sed '/^native only: /d')
  if [ -z "$rc_out" ]; then
    echo "-- reach: no check"
    if ! reach_law_ledger "$rc_tree" "$1" "$2"; then
      rm -rf "$rc_dir"
      return 1
    fi
    rm -rf "$rc_dir"
    return 0
  fi
  rc_lines=$(mktemp) || { rm -rf "$rc_dir"; echo "REFUSED reach: cannot keep the check lines"; return 1; }
  printf '%s\n' "$rc_out" >"$rc_lines"
  if [ -n "$rc_build" ]; then
    echo "== build the trial's checker"
    if ! rc_bout=$( cd "$rc_tree" && bounded sh -c "${LAND_ERGO_BUILD:-$ERGO_BUILD_DEFAULT}" </dev/null 2>&1 ); then
      [ -z "$rc_bout" ] || printf '%s\n' "$rc_bout"
      echo "REFUSED reach: the trial's checker did not build in $rc_tree"
      rm -f "$rc_lines"
      rm -rf "$rc_dir"
      return 1
    fi
    echo "exit 0 $(now)"
  fi
  rc_base_dir=
  rc_base_tree=
  rc_fail=0
  while IFS= read -r rc_line; do
    [ -n "$rc_line" ] || continue
    if [ "$TOOLS" = skip ]; then
      echo "-- $rc_line (skipped: LAND_TOOLS=skip)"
      continue
    fi
    echo "== $rc_line"
    rc_pkgs=$(reach_check_pkgs "$rc_line")
    rc_cold=
    [ -z "$rc_pkgs" ] || rc_cold=full
    ( cd "$rc_tree" && export ERGO_LAWCACHE=off && { [ -z "$rc_cold" ] || export ERGO_BUILD=full; } &&
      bounded timeout "$VERIFY_TIMEOUT" sh -c "$rc_line" </dev/null ) >"$rc_dir/trial.out" 2>&1
    rc_line_r=$?
    cat "$rc_dir/trial.out"
    echo "exit $rc_line_r $(now)"
    [ "$rc_line_r" = 0 ] && continue
    if reach_killed "$rc_line_r"; then
      echo "REFUSED reach (killed, exit $rc_line_r): $rc_line"
      rc_fail=1
      continue
    fi
    if [ -z "$rc_base_tree" ]; then
      rc_base_dir=$(mktemp -d) || { echo "REFUSED reach: cannot make the base checkout"; rc_fail=1; break; }
      rc_base_tree=$rc_base_dir/tree
      if ! { git clone -q --shared --no-checkout "$HUB" "$rc_base_tree" &&
        git -C "$rc_base_tree" checkout -q --detach "$1"; }; then
        echo "REFUSED reach: cannot check out the base $1"
        rc_fail=1
        break
      fi
      if [ -n "$rc_build" ]; then
        echo "== build the base's checker"
        if ! rc_bout=$( cd "$rc_base_tree" && bounded sh -c "${LAND_ERGO_BUILD:-$ERGO_BUILD_DEFAULT}" </dev/null 2>&1 ); then
          [ -z "$rc_bout" ] || printf '%s\n' "$rc_bout"
          echo "REFUSED reach: the base's checker did not build in $rc_base_tree"
          rc_fail=1
          break
        fi
        echo "exit 0 $(now)"
      fi
    fi
    rb_line=$rc_line
    if [ -n "$rc_own" ]; then
      rb_line=$(printf '%s\n' "$rc_line" | sed "s|$rc_tree|$rc_base_tree|g")
    fi
    # A check line names the trial's packages; one the head adds is no
    # folder at the base, where ergo check refuses the whole line (exit 2,
    # "source file must have .ergo extension": Landings 503 and 504). The
    # base checks the line's packages it has; a package only the trial has
    # can fail only there, a new failure.
    rb_r=0
    : >"$rc_dir/base.out"
    if [ -n "$rc_pkgs" ]; then
      rb_keep=
      for rb_p in $rc_pkgs; do
        if ls "$rc_base_tree/$rb_p"/*.ergo >/dev/null 2>&1; then
          rb_keep="$rb_keep $rb_p"
        else
          echo "-- base: no package $rb_p at the base"
        fi
      done
      rb_line="${rb_line%% check *} check$rb_keep"
      [ -n "$rb_keep" ] || rb_line=
    fi
    if [ -n "$rb_line" ]; then
      echo "== base: $rb_line"
      ( cd "$rc_base_tree" && export ERGO_LAWCACHE=off && { [ -z "$rc_cold" ] || export ERGO_BUILD=full; } &&
        bounded timeout "$VERIFY_TIMEOUT" sh -c "$rb_line" </dev/null ) >"$rc_dir/base.out" 2>&1
      rb_r=$?
      cat "$rc_dir/base.out"
      echo "exit $rb_r $(now) (base)"
    else
      echo "-- base: no package of the line is at the base"
    fi
    if reach_killed "$rb_r"; then
      echo "REFUSED reach (base killed, exit $rb_r): $rc_line"
      rc_fail=1
      continue
    fi
    if [ "$rb_r" != "$rc_line_r" ]; then
      echo "REFUSED reach (exit $rc_line_r, base exit $rb_r): $rc_line"
      rc_fail=1
      continue
    fi
    rc_new=
    for rc_p in $(reach_failed "$rc_dir/trial.out"); do
      reach_failed "$rc_dir/base.out" | grep -qxF -- "$rc_p" || rc_new="$rc_new $rc_p"
    done
    if [ -n "$rc_new" ]; then
      for rc_p in $rc_new; do
        echo "REFUSED reach (new failure $rc_p): $rc_line"
      done
      rc_fail=1
      continue
    fi
    echo "KNOWN reach (red at the base too): $rb_line"
  done <"$rc_lines"
  reach_law_ledger "$rc_tree" "$1" "$2" "$rc_lines" || rc_fail=1
  rm -f "$rc_lines"
  [ -z "$rc_base_dir" ] || rm -rf "$rc_base_dir"
  rm -rf "$rc_dir"
  [ "$rc_fail" = 0 ]
}

# lane_fix prints the fetch that moves the hub's branch $1 (at $3) to $2
# from the lane whose branch $1 is at $2: the lane named after it in
# LAND_LANES, else any lane there with that branch checked out.
lane_fix() {
  for d in "$LANES/$1" "$LANES/${1##*/}" "$LANES"/*/; do
    d=${d%/}
    [ -e "$d/.git" ] || continue
    [ "$(git -C "$d" rev-parse --verify --quiet "refs/heads/$1")" = "$2" ] || continue
    plus=
    if [ -n "$3" ]; then
      git -C "$d" merge-base --is-ancestor "$3" "$2" 2>/dev/null
      [ $? != 1 ] || plus=+
    fi
    echo "git -C $HUB fetch $d $plus$1:$1"
    return 0
  done
  return 1
}

# State: key=value lines in landing.state, rewritten whole by rename.
sget() { sed -n "s/^$1=//p" "$SF" 2>/dev/null | head -n 1; }
sset() {
  { grep -v "^$1=" "$SF" 2>/dev/null; printf '%s=%s\n' "$1" "$2"; } >"$SF.new" && mv -f "$SF.new" "$SF"
}

# mark records the step reached; the dry run's kill point is here.
mark() {
  [ -z "$PREFLIGHT" ] || return 0
  sset step "$1"
  if [ -n "$KILL_AT" ] && [ "$KILL_AT" = "$1" ]; then
    echo "KILLED at $1 (LAND_KILL_AT)"
    kill -KILL $$
  fi
}

# finish files the state as gG.state with its result; no landing is begun after.
finish_state() {
  sset result "$1"
  rm -f "$STATE_DIR/g$G.queue.heads" "$STATE_DIR/g$G.active.heads" "$STATE_DIR/g$G.active.verify" "$STATE_DIR/g$G.changed.bin"
  mv -f "$SF" "$STATE_DIR/g$G.state"
}

# lease_lifetime prints the lease's seconds: LAND_LEASE_SECONDS, else the
# longest landing the timeouts allow, since the ledger renews no lease: an
# hour for the merges, tools and builds, each line of $VF at its timeout,
# the lander's three bounded checks at LAND_VERIFY_TIMEOUT, nb2agree at
# LAND_AGREE_TIMEOUT and nb2fixpoint at LAND_FIXPOINT_TIMEOUT.
lease_lifetime() {
  if [ -n "$LEASE_SECONDS" ]; then
    echo "$LEASE_SECONDS"
    return
  fi
  s=$((3600 + 3 * VERIFY_TIMEOUT + AGREE_TIMEOUT + FIXPOINT_TIMEOUT))
  while IFS= read -r c; do
    [ -n "$c" ] || continue
    case $c in *nb2agree.sh*) s=$((s + AGREE_TIMEOUT)) ;; *) s=$((s + VERIFY_TIMEOUT)) ;; esac
  done <"$VF"
  echo "$s"
}

# The ledger's landing lease, one command id per attempt.
lease_begin() {
  "$ORCH" landing-begin --store "$STORE" --json --actor "$ACTOR" --command-id "lb-g$G-$1" \
    --repo "$REPO" --run "$RUN" --expected-head "$P" --lifetime-seconds "$(lease_lifetime)"
}
lease_end() {
  "$ORCH" landing-end --store "$STORE" --json --actor "$ACTOR" --command-id "le-g$G-$(sget attempt)" \
    --repo "$REPO" --run "$RUN" --new-head "$1"
}
ledger_head() {
  "$ORCH" run-summary --store "$STORE" --json --repo "$REPO" --run "$RUN" 2>/dev/null |
    sed -n 's/.*"mainHead":{"_tag":"Some","value":"\([^"]*\)".*/\1/p'
}

# lease_said prints the LEASE line of a landing-begin's answer $1.
lease_said() {
  echo "LEASE g$G $(lease_lifetime) s until $(printf '%s' "$1" | sed -n 's/.*"until":"\([^"]*\)".*/\1/p')"
}

# observe_cmd prints the command that records the landing of $1 in the ledger.
observe_cmd() {
  echo "LAND_HUB=$HUB LAND_STORE=$STORE LAND_REPO=$REPO LAND_RUN=$RUN LAND_ACTOR=$ACTOR LAND_STATE_DIR=$STATE_DIR LAND_LOG_DIR=$LOGS sh $HERE/land.sh observe --group $G --head $1"
}

# run_lock takes run.lock on fd 8 for this process and every tool it
# starts, so a tool that outlives a killed lander still counts as live.
run_lock() {
  mkdir -p "$STATE_DIR" "$LOGS" || fail "cannot make $STATE_DIR or $LOGS"
  exec 8>"$STATE_DIR/run.lock"
  flock -n 8
}

# bounded runs a tool in the host's bounds.
bounded() {
  [ -z "$CORES" ] || set -- taskset -c "$CORES" "$@"
  [ -z "$NICE" ] || set -- nice -n "$NICE" "$@"
  [ -z "$MEMORY" ] || set -- systemd-run --user --scope -q -p MemoryMax="$MEMORY" -p MemorySwapMax=0 -- "$@"
  "$@"
}

step() {
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  PF_STEP=$*
  echo "== $*"
  "$@"
  r=$?
  echo "exit $r $(now)"
  [ "$r" = 0 ] || failed "$r"
}

tool() {
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  # The CLI build has one route, scripts/build-ergo.sh. The historical
  # spelling stays accepted here because the mutant ledger anchors on the
  # run_candidate line it appears in.
  if [ "$#" -eq 5 ] && [ "$1" = go ] && [ "$2" = build ] && [ "$3" = -o ] &&
    [ "$4" = bin/ergo ] && [ "$5" = ./cmd/ergo ]; then
    set -- sh scripts/build-ergo.sh
  fi
  if [ "$TOOLS" = skip ]; then
    echo "== $*"
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return
  fi
  step bounded "$@"
}

# seamed SEAM CMD runs the shell command CMD as a tool; under LAND_TOOLS=skip
# only when SEAM, the value of the variable that names CMD, is set (the dry
# run's seam), else it is logged.
seamed() {
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  if [ "$TOOLS" = skip ] && [ -z "$1" ]; then
    echo "== $2"
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return
  fi
  step bounded sh -c "$2"
}

clean_lane() {
  git -C "$LANE" merge --abort >/dev/null 2>&1 || true
  git -C "$LANE" reset -q --hard
  git -C "$LANE" clean -fdq
}

merge_tip() {
  git merge -q --no-ff -m "merge: $1 (orchestrator)" "$1" && return 0
  u=$(git diff --name-only --diff-filter=U)
  [ -n "$u" ] || { echo "merge of $1 failed with no conflicted file"; git merge --abort 2>/dev/null; return 7; }
  c=$(sources "$u")
  if [ -n "$c" ]; then
    echo "CONFLICT in source: $c"
    git merge --abort
    return 7
  fi
  for f in $u; do
    git checkout --"$2" -- "$f" && git add -- "$f" || return 7
  done
  git commit -q --no-edit
}

# unreachable_count counts the Unreachable calls of the Ergo source at
# commit or tree $1, or in the worktree (untracked files too) when $1 is
# empty, of the repository $2 (empty: the current directory). It counts
# calls, not text: scripts/land/unreachable reads the tokens with the
# repository's own scanner, so the text in a comment or a string literal
# (group 505's pre-flight counted two law strings) is no call. It runs from
# the checkout that holds this file, as reach runs from the hub's.
unreachable_count() {
  uc_dir=$(cd "${2:-.}" && pwd) || return 1
  ( cd "$HERE/../.." && go run ./scripts/land/unreachable -C "$uc_dir" ${1:+"$1"} )
}

# unreachable_line is the Unreachable ratchet's line: $1 calls, at most $2.
unreachable_line() { echo "Unreachable ratchet: $1 calls, at most $2"; }

# vline NAME CMD... runs one line of the Light verify. A failed line is
# counted and named at the end, and the lines after it still run; it
# returns 1 only to stop there (LAND_VERIFY_STOP=1).
vline() {
  if [ -n "${LBX_COLLECT:-}" ]; then
    lbx_collect "$@"
    return 0
  fi
  name=$1
  shift
  echo "-- $name"
  "$@" </dev/null
  vline_end "$?"
}

# vline_end R counts the line $name, ended with exit R, as vline does.
vline_end() {
  r=$1
  NRUN=$((NRUN + 1))
  [ "$r" != 0 ] || return 0
  echo "LINE FAILED: exit $r"
  NFAIL=$((NFAIL + 1))
  FAILS="$FAILS  exit $r: $name$NL"
  if [ -n "${CURRENT_OWNER:-}" ] && [ -z "${FAILED_OWNER:-}" ]; then
    FAILED_OWNER=$CURRENT_OWNER
  fi
  [ "$VERIFY_STOP" != 1 ]
}

# STD_RUN names the stdlib tests the std line runs; SEAL_RUN the check
# package's. They are kept as one name list each, printed by the LAND_TOOLS=skip
# line, so what the lander runs is what it says it runs: the tests that
# enumerate what std exports and seals, which a head can break without failing
# any law it runs itself.
STD_RUN='TestStdGoShareOnlyFalls|TestStdSnapshotIsCurrent|TestStdExternCallersHoldAuthority|TestStdLawLedger|TestStdHostProvidersHaveAuthority|TestStdCoverageIsTotal|TestStdFSScanLawsRun|TestExternArgumentClauses'
SEAL_RUN='TestSealingIsTheVisibilityRule'

# lander_native_only checks, with bin/ergo-self, the packages this landing
# reaches that are native only: bin/ergo refuses one by name (S109), so
# bin/landreach leaves them out of the reach lines and prints each as
# "native only: DIR (WHY)". It asks the lane's own bin/landreach over the
# landing's diff, as the pre-check's answer is not kept (a resumed landing and
# --drop-bad have none). None named is no line. A red one fails the landing:
# there is no base arm. Under LAND_TOOLS=skip it asks only the landreach a dry
# case names (LAND_REACH), and runs only a checker one names (LAND_NATIVE_ONLY).
lander_native_only() {
  ln_check=${LAND_NATIVE_ONLY:-env CI=1 bin/ergo-self check}
  if [ "$TOOLS" = skip ] && [ -z "${LAND_REACH:-}" ]; then
    echo "-- the native-only packages' Ergo check (skipped: LAND_TOOLS=skip): $ln_check of each package bin/landreach names"
    return 0
  fi
  if ! ln_out=$(REACH_ROOT=. REACH_DIFF=$P..HEAD REACH_TSV=$HERE/reach.tsv REACH_ERGO=bin/ergo \
    sh -c "${LAND_REACH:-bin/landreach}" 2>&1); then
    printf '%s\n' "$ln_out"
    vline "the native-only packages' Ergo check: landreach cannot name them" false
    return
  fi
  ln_pkgs=$(printf '%s\n' "$ln_out" | sed -n 's/^native only: \([^ ]*\) .*$/\1/p' | tr '\n' ' ')
  ln_pkgs=${ln_pkgs% }
  [ -n "$ln_pkgs" ] || return 0
  if [ "$TOOLS" = skip ] && [ -z "${LAND_NATIVE_ONLY:-}" ]; then
    echo "-- the native-only packages' Ergo check: $ln_check $ln_pkgs (skipped: LAND_TOOLS=skip)"
    return 0
  fi
  # One line for each module, as the reach lines have.
  ln_mods=$(for p in $ln_pkgs; do
    m=$p
    while [ "$m" != . ] && [ ! -f "$m/ergo.mod" ]; do m=$(dirname "$m"); done
    echo "$m"
  done | sort -u)
  for ln_mod in $ln_mods; do
    ln_batch=$(for p in $ln_pkgs; do
      m=$p
      while [ "$m" != . ] && [ ! -f "$m/ergo.mod" ]; do m=$(dirname "$m"); done
      [ "$m" != "$ln_mod" ] || printf ' %s' "$p"
    done)
    vline "the native-only packages' Ergo check: $ln_check$ln_batch" bounded timeout "$VERIFY_TIMEOUT" sh -c "$ln_check$ln_batch" || return 1
  done
}

# lander_cheap runs the lander's own checks of under about a minute, before
# the heads' lines: the hygiene rules, then residue (each its fix pass first,
# whose fixes are committed and whose exit is recorded; then each alone, a
# line: a finding left fails the landing), the Unreachable ratchet, the format fixpoint, the std
# checks and the sealing check (the check package's: its own line).
lander_cheap() {
  if [ "$TOOLS" = skip ] && [ -z "${LAND_RESIDUE:-}" ]; then
    [ -z "$HYGIENE" ] || echo "-- $HYGIENE (skipped: LAND_TOOLS=skip)"
    echo "-- $RESIDUE (skipped: LAND_TOOLS=skip)"
  else
    if [ -n "$HYGIENE" ]; then
      echo "== $HYGIENE --fix (its fixes are committed; the line after it blocks)"
      bounded timeout "$VERIFY_TIMEOUT" sh -c "$HYGIENE --fix" </dev/null
      echo "HYGIENE --fix exit $? $(now)"
    fi
    echo "== $RESIDUE -fix (its fixes are committed; the line after it blocks)"
    bounded timeout "$VERIFY_TIMEOUT" sh -c "$RESIDUE -fix" </dev/null
    echo "RESIDUE -fix exit $? $(now)"
    if [ -n "$HYGIENE" ]; then
      vline "$HYGIENE" bounded timeout "$VERIFY_TIMEOUT" sh -c "$HYGIENE" || return 1
    fi
    vline "$RESIDUE" bounded timeout "$VERIFY_TIMEOUT" sh -c "$RESIDUE" || return 1
  fi
  max=${UNREACHABLE_MAX:-$(unreachable_count "$P")}
  have=$(unreachable_count '')
  vline "$(unreachable_line "$have" "$max")" [ "$have" -le "$max" ] || return 1
  if [ "$TOOLS" = skip ]; then
    echo "-- go run ./cmd/ergo test -k WrittenFormsRoundTrip ./compiler/format (skipped: LAND_TOOLS=skip)"
    echo "-- bin/ergo-self fmt --check ./compiler/... ./examples/... ./std/... ./modules/... (skipped: LAND_TOOLS=skip)"
    if [ "$STD_CHECKS" = after ]; then
      echo "-- the std checks (skipped: LAND_STD_CHECKS=after)"
      echo "-- the std Ergo check (skipped: LAND_STD_CHECKS=after)"
    else
      echo "-- the std checks (skipped: LAND_TOOLS=skip): go test -count=1 -short -run '$STD_RUN' ./internal/stage0/stdlib ./internal/stage0/stdlib/pkgs"
      echo "-- the std Ergo check (skipped: LAND_TOOLS=skip): bin/ergo-self check ./std/..."
    fi
    lander_native_only || return 1
    echo "-- the sealing check (skipped: LAND_TOOLS=skip): go test -count=1 -short -run '^$SEAL_RUN$' ./internal/stage0/check"
    return 0
  fi
  vline "go run ./cmd/ergo test -k WrittenFormsRoundTrip ./compiler/format" \
    bounded timeout "$VERIFY_TIMEOUT" go run ./cmd/ergo test -k WrittenFormsRoundTrip ./compiler/format || return 1
  vline "bin/ergo-self fmt --check ./compiler/... ./examples/... ./std/... ./modules/..." \
    bounded timeout "$VERIFY_TIMEOUT" bin/ergo-self fmt --check ./compiler/... ./examples/... ./std/... ./modules/... || return 1
  if [ "$STD_CHECKS" = after ]; then
    echo "-- the std checks (LAND_STD_CHECKS=after: the after-landing run holds them)"
    echo "-- the std Ergo check (LAND_STD_CHECKS=after: the after-landing run holds it)"
  else
    vline "the std checks" bounded timeout "$VERIFY_TIMEOUT" go test -count=1 -short \
      -run "$STD_RUN" ./internal/stage0/stdlib ./internal/stage0/stdlib/pkgs || return 1
    vline "the std Ergo check" bounded timeout "$VERIFY_TIMEOUT" bin/ergo-self check ./std/... || return 1
  fi
  lander_native_only || return 1
  vline "the sealing check" bounded timeout "$VERIFY_TIMEOUT" go test -count=1 -short \
    -run "^$SEAL_RUN\$" ./internal/stage0/check
}

# filter_verify writes to $3 the lines of $2 owned by a branch in $1 plus
# global lines (empty owner).
filter_verify() {
  : >"$3"
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    case $line in
      *"$TAB"*) fv_owner=${line%%"$TAB"*} ;;
      *) fv_owner= ;;
    esac
    if [ -z "$fv_owner" ]; then
      printf '%s\n' "$line" >>"$3"
    elif awk -v b="$fv_owner" '$1 == b { found = 1; exit } END { exit !found }' "$1"; then
      printf '%s\n' "$line" >>"$3"
    fi
  done <"$2"
}

# pick_bad_head sets BAD_B and BAD_H to the offending head in $1: the head
# named by $2 if present in $1, else the last head of $1.
pick_bad_head() {
  BAD_B=
  BAD_H=
  if [ -n "$2" ]; then
    pb_line=$(awk -v b="$2" '$1 == b { print $1, $2; exit }' "$1")
    if [ -n "$pb_line" ]; then
      BAD_B=${pb_line%% *}
      BAD_H=${pb_line#* }
      return 0
    fi
  fi
  pb_line=$(awk 'NF >= 2 { b = $1; h = $2 } END { if (b != "") print b, h }' "$1")
  BAD_B=${pb_line%% *}
  BAD_H=${pb_line#* }
}

# drop_head_from copies $1 to $3 omitting branch $2.
drop_head_from() {
  awk -v b="$2" '$1 != b { print }' "$1" >"$3.new" && mv -f "$3.new" "$3"
}

# caller_lines runs the active heads' Light verify commands, each at its timeout.
caller_lines() {
  cl_vf=${ACTIVE_VF:-$VF}
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    case $line in
      *"$TAB"*)
        cl_owner=${line%%"$TAB"*}
        c=${line#*"$TAB"}
        ;;
      *)
        cl_owner=
        c=$line
        ;;
    esac
    [ -n "$c" ] || continue
    t=$VERIFY_TIMEOUT
    case $c in *nb2agree.sh*) t=$AGREE_TIMEOUT ;; esac
    CURRENT_OWNER=$cl_owner
    vline "$c" bounded timeout "$t" sh -c "$c" || { CURRENT_OWNER=; return 1; }
    CURRENT_OWNER=
  done <"$cl_vf"
}

# native_changed holds when compiler/nb2, std, compiler/check, compiler/eval,
# compiler/nativert, compiler/objfmt, or compiler/nativeabi changed: the
# trigger of both native lines, nb2agree and nb2fixpoint.
native_changed() {
  [ -n "$(git diff --name-only "$P" HEAD -- compiler/nb2 std compiler/check compiler/eval compiler/nativert compiler/objfmt compiler/nativeabi)" ]
}

# lander_agree runs nb2agree, after the caller's lines, when native code
# changed.
lander_agree() {
  native_changed || return 0
  a='GOMAXPROCS=4 NB2AGREE_ORACLE=record sh compiler/nb2/nb2agree.sh (compiler/nb2, std, or front/runtime touched)'
  if [ "$TOOLS" = skip ]; then
    echo "-- $a (skipped: LAND_TOOLS=skip)"
    return 0
  fi
  vline "$a" bounded env GOMAXPROCS=4 NB2AGREE_ORACLE=record timeout "$AGREE_TIMEOUT" sh compiler/nb2/nb2agree.sh "${TMPDIR:-/tmp}/nb2agree-g$G"
}

# lander_fixpoint runs nb2fixpoint after nb2agree, on its trigger: ergo-nb2
# built by the Go route, then by itself twice, and stage 2 must equal stage 3
# (NB-7a), so a head that makes the native self-build fail or drift is red.
lander_fixpoint() {
  native_changed || return 0
  a='GOMAXPROCS=4 sh compiler/nb2/nb2fixpoint.sh (compiler/nb2, std, or front/runtime touched)'
  if [ "$TOOLS" = skip ]; then
    echo "-- $a (skipped: LAND_TOOLS=skip)"
    return 0
  fi
  vline "$a" bounded env GOMAXPROCS=4 timeout "$FIXPOINT_TIMEOUT" sh compiler/nb2/nb2fixpoint.sh "${TMPDIR:-/tmp}/nb2fixpoint-g$G"
}

# verify_lines runs the Light verify's lines in their order; light_verify
# runs them here, lbx_verify collects them for the boxes.
verify_lines() {
  lander_cheap && caller_lines && lander_agree && lander_fixpoint
}

# light_verify runs the lander's cheap checks, the heads' Light verify
# commands, nb2agree and nb2fixpoint, in both modes, and names every failed line at the
# end. A failed build of bin/ergo before it stops the landing at the build.
light_verify() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the Light verify"
  lv_vf=${ACTIVE_VF:-$VF}
  n=$(grep -c . "$lv_vf" || true)
  echo "== LIGHT VERIFY ($n)"
  NRUN=0
  NFAIL=0
  FAILS=
  CURRENT_OWNER=
  if [ "$BOXES" -gt 0 ]; then
    lbx_verify
  else
    verify_lines
  fi
  if [ "$NFAIL" = 0 ]; then
    echo "VERIFY OK"
    return 0
  fi
  echo "VERIFY FAILED: $NFAIL of $NRUN lines:"
  printf '%s' "$FAILS"
  return 1
}

# lbx_verify runs the Light verify's lines in boxes (LAND_VERIFY_BOXES=n), in
# three passes. Collect: the four line functions run as in the sequential
# verify, but vline records each line (lbx_collect) instead of running it; the
# rest of their output (the residue -fix pass, which writes the tree and so runs
# here, and the skipped lines) is kept in order, a marker where each line
# stands. Run: the tree as the collect left it is one commit, pushed as the one
# scratch ref refs/heads/hel/land-gG; the lines that only read the tree go to a
# pool of at most n boxes (lbx_slot), nb2fixpoint to slot 1's box, the largest;
# the lines that stay (lbx_stays) run here meanwhile. Replay: the kept output is
# printed in order, each line's output and exit in its place, counted by
# vline_end as the sequential run counts it, so NRUN, NFAIL and FAILS read each
# line's exit from its box. A box's failure is never a line's verdict, and a red
# line whose output has a failed toolchain download is one (BOX_NET): the line
# goes back to the pool, after two failed boxes it runs here, and each failure
# prints BOX-RETRY. Every box made and the scratch ref are removed on every
# path (lbx_cleanup, also the EXIT trap; --delete-after is the backstop).
#
# Where each line runs: residue -fix stays (it writes the tree the boxes get);
# the Unreachable ratchet stays (a comparison of two counts made here, no tool);
# residue, the format law, fmt --check, the std checks, the sealing check, the
# heads' lines, nb2agree and nb2fixpoint go to boxes (they only read the tree),
# except a line whose text names a host path that exists here or the C
# toolchain (lbx_stays): a box has neither as this host has them.
lbx_verify() {
  LBX=$(mktemp -d "${TMPDIR:-/tmp}/land-box-g$G.XXXXXX") || LBX=
  if [ -z "$LBX" ] || ! mkdir "$LBX/items" "$LBX/rc" "$LBX/log" "$LBX/where" "$LBX/tries" "$LBX/claim" "$LBX/kit"; then
    echo "BOX: no scratch folder: every line runs here"
    verify_lines
    return
  fi
  : >"$LBX/list"
  : >"$LBX/here.list"
  : >"$LBX/boxes.made"
  : >"$LBX/boxes.removed"
  : >"$LBX/pids"
  LBX_N=0
  LBX_MARK='@@land-box-line@@ '
  LBX_REF=hel/land-g$G
  LBX_URL=
  trap 'lbx_cleanup' EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  LBX_COLLECT=1
  verify_lines >"$LBX/collected" 2>&1
  LBX_COLLECT=
  [ ! -s "$LBX/list" ] || lbx_pool
  lbx_replay
  lbx_cleanup
}

# lbx_q quotes $1 for sh.
lbx_q() {
  printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}

# lbx_collect NAME CMD... records one line of the Light verify (vline's
# arguments) and prints its marker: its name, owner, command, the body a box
# runs (the command without "bounded": the box is the bound) and its deadline.
# A box runs Go as its snapshot pins it (go env GOTOOLCHAIN, go.mod's
# toolchain), not GOTOOLCHAIN=local: a box's own go is another release
# (measured 2026-12-18: go1.27.5 in the box, go1.27.4 here); setup.sh checks
# that the pinned one is this host's.
lbx_collect() {
  LBX_N=$((LBX_N + 1))
  lc=$LBX/items/$LBX_N
  printf '%s\n' "$1" >"$lc.name"
  printf '%s\n' "${CURRENT_OWNER:-}" >"$lc.owner"
  shift
  : >"$lc.argv"
  for la in "$@"; do printf '%s ' "$(lbx_q "$la")" >>"$lc.argv"; done
  echo "$LBX_MARK$LBX_N"
  [ "$1" = bounded ] || return 0
  printf '%s\n' "$*" | grep -a -o -E 'timeout [0-9]+' | awk '$2 > m { m = $2 } END { print (m > 0 ? m : 600) + 600 }' >"$lc.tl"
  case $(cat "$lc.name" "$lc.argv") in *nb2fixpoint.sh*) : >"$lc.big" ;; esac
  if lbx_stays "$lc"; then
    [ "$VERIFY_STOP" = 1 ] || echo "$LBX_N" >>"$LBX/here.list"
    return 0
  fi
  shift
  {
    echo 'export ERGO_FALLBACK=off'
    echo 'unset GOMEMLIMIT GOMAXPROCS GOTOOLCHAIN'
    for la in "$@"; do printf '%s ' "$(lbx_q "$la")"; done
    echo
  } >"$lc.body"
  : >"$lc.boxed"
  echo "$LBX_N" >>"$LBX/list"
}

# lbx_stays holds when the line $1 names what a box lacks: the C toolchain
# (LAND_BOX_CC: a box's cc is not this host's), or a path under a host root
# (LAND_BOX_HEL) that exists here, a file or folder the line reads. A host path
# that does not exist yet is an output the box writes in its own /tmp/opencode.
lbx_stays() {
  [ -z "$BOX_CC" ] || ! cat "$1.name" "$1.argv" | grep -a -q -E -e "$BOX_CC" || return 0
  [ -n "$BOX_HEL" ] || return 1
  for lsp in $(cat "$1.name" "$1.argv" | grep -a -o -E -e "$BOX_HEL"); do
    [ ! -e "$lsp" ] || return 0
  done
  return 1
}

# lbx_pool pushes the tree, picks the snapshot, starts the slots, runs the
# lines that stay here meanwhile and waits for the slots.
lbx_pool() {
  command -v instabox >/dev/null 2>&1 || PATH=$HOME/.local/bin:$PATH
  export PATH
  : >"$LBX/order"
  while read -r li; do printf '%s %s\n' "$(cat "$LBX/items/$li.tl")" "$li"; done <"$LBX/list" |
    sort -s -k1,1nr | cut -d' ' -f2 >"$LBX/order.tl"
  # nb2fixpoint first: slot 1 takes it into the largest box.
  while read -r li; do [ ! -f "$LBX/items/$li.big" ] || { echo "$li" >>"$LBX/order"; : >"$LBX/big"; }; done <"$LBX/order.tl"
  while read -r li; do [ -f "$LBX/items/$li.big" ] || echo "$li" >>"$LBX/order"; done <"$LBX/order.tl"
  if ! lbx_push; then
    lbx_none "the candidate tree was not pushed as $LBX_REF"
  elif ! lbx_snapshot; then
    lbx_none "no ergo-main snapshot to make a box from"
  elif ! lbx_kit; then
    lbx_none "the box kit was not made"
  else
    lb_n=$(grep -c . "$LBX/list")
    lb_ls=$BOXES
    [ "$lb_ls" -le "$lb_n" ] || lb_ls=$lb_n
    echo "BOX: $lb_n line(s) to at most $lb_ls box(es) from $LBX_SNAP at $LBX_C ($LBX_REF)"
    lb_k=1
    while [ "$lb_k" -le "$lb_ls" ]; do
      lbx_slot "$lb_k" "$lb_ls" </dev/null >>"$LBX/slot.$lb_k.log" 2>&1 &
      echo "$!" >>"$LBX/pids"
      lb_k=$((lb_k + 1))
    done
  fi
  lbx_here
  for lb_p in $(cat "$LBX/pids"); do wait "$lb_p"; done
  : >"$LBX/waited"
  echo "BOX: $(grep -c . "$LBX/boxes.made") box(es) made, $(grep -c . "$LBX/boxes.removed") removed"
}

# lbx_none REASON gives every boxed line a failed box: each runs here.
lbx_none() {
  echo "BOX: $1: every line runs here"
  while read -r li; do echo "$1" >>"$LBX/tries/$li"; done <"$LBX/list"
}

# lbx_push writes the tree as it stands (merges, regenerated files and the
# residue -fix pass; the candidate branch is not moved) as one commit and
# pushes it as the scratch ref.
lbx_push() {
  LBX_URL=$(git -C "$HUB" remote get-url "$ORIGIN") || return 1
  lb_idx=$LBX/index
  cp "$(git rev-parse --git-path index)" "$lb_idx" 2>/dev/null || GIT_INDEX_FILE=$lb_idx git read-tree HEAD || return 1
  GIT_INDEX_FILE=$lb_idx git add -A || return 1
  lb_t=$(GIT_INDEX_FILE=$lb_idx git write-tree) || return 1
  LBX_C=$(git commit-tree "$lb_t" -p HEAD -m "land g$G: the Light verify's tree") || return 1
  : >"$LBX/ref.pushed"
  git push -q "$LBX_URL" "+$LBX_C:refs/heads/$LBX_REF"
}

# lbx_snapshot picks the newest ergo-main-<hash> snapshot whose commit is an
# ancestor of the landing's base (the fewest commits from it to P); when none
# is, the newest by date. A size-locked snapshot makes boxes of its own size
# only: then nb2fixpoint's box is that size.
lbx_snapshot() {
  instabox snapshot ls --json >"$LBX/snaps.json" 2>"$LBX/snaps.err" || return 1
  jq -r '(if type == "array" then . else .items end)[] | select(.name | test("^ergo-main-[0-9a-f]{7,40}$"))
    | select((.status // "ready") == "ready")
    | [.createdAt, .name, (.sizeLocked // false), (.defaultSpec.vcpus // 0), (.defaultSpec.memMiB // 0)] | @tsv' \
    "$LBX/snaps.json" 2>/dev/null | sort -r >"$LBX/snaps.tsv"
  LBX_SNAP=
  LBX_BIG=$BOX_BIG
  lb_best=
  lb_lock=
  while IFS="$TAB" read -r lb_at lb_name lb_locked lb_cpu lb_mem; do
    lb_h=$(git rev-parse --verify -q "${lb_name#ergo-main-}^{commit}") || continue
    git merge-base --is-ancestor "$lb_h" "$P" || continue
    lb_d=$(git rev-list --count "$lb_h..$P")
    if [ -z "$lb_best" ] || [ "$lb_d" -lt "$lb_best" ]; then
      lb_best=$lb_d
      LBX_SNAP=$lb_name
      lb_lock="$lb_locked $lb_cpu $lb_mem"
    fi
  done <"$LBX/snaps.tsv"
  if [ -z "$LBX_SNAP" ]; then
    lb_l=$(head -n 1 "$LBX/snaps.tsv")
    [ -n "$lb_l" ] || return 1
    LBX_SNAP=$(printf '%s\n' "$lb_l" | cut -f2)
    lb_lock=$(printf '%s\n' "$lb_l" | cut -f3-5 | tr '\t' ' ')
    echo "BOX: no snapshot is an ancestor of $P: $LBX_SNAP, the newest"
  fi
  case $lb_lock in
    true\ *)
      [ ! -f "$LBX/big" ] || [ -z "$LBX_BIG" ] ||
        echo "BOX: $LBX_SNAP is size-locked (${lb_lock#true }: vCPU, MiB): nb2fixpoint's box is that size"
      LBX_BIG=
      ;;
  esac
  return 0
}

# lbx_kit writes the files a new box gets: setup.sh, item.sh, the systemd-run
# shim (scripts/land/box), the build and the ref, commit and Go it checks.
lbx_kit() {
  cp "$HERE/box/setup.sh" "$HERE/box/item.sh" "$HERE/box/systemd-run.shim" "$LBX/kit/" || return 1
  printf 'REF=%s\nC=%s\nGOVER=%s\n' "$LBX_REF" "$LBX_C" "$(go version 2>/dev/null | awk '{ print $3 }')" >"$LBX/kit/box.env"
  printf 'export ERGO_FALLBACK=off\nunset GOMEMLIMIT GOTOOLCHAIN\n%s\n' "$BOX_BUILD" >"$LBX/kit/build.sh"
  tar -C "$LBX/kit" -cf "$LBX/kit.tar" .
}

lbx_jobid() {
  sed -n 's/.*"jobId" *: *"\([^"]*\)".*/\1/p' | head -n 1
}

# lbx_pick K claims the next line for slot K (under a lock: two mkdir of one
# path both succeeded on this host's btrfs). Only slot 1 takes nb2fixpoint.
lbx_pick() {
  (
    flock 9
    while IFS= read -r lp_i; do
      { [ -f "$LBX/rc/$lp_i" ] || [ -f "$LBX/items/$lp_i.here" ] || [ -d "$LBX/claim/$lp_i" ]; } && continue
      [ ! -f "$LBX/items/$lp_i.big" ] || [ "$1" = 1 ] || continue
      mkdir "$LBX/claim/$lp_i" && { echo "$lp_i"; exit 0; }
    done <"$LBX/order"
    exit 1
  ) 9>"$LBX/claim.lock"
}

lbx_giveback() {
  rmdir "$LBX/claim/$1" 2>/dev/null || true
}

# lbx_rm B removes the box B; one whose removal failed is tried again by
# lbx_cleanup.
lbx_rm() {
  instabox rm "$1" --yes >/dev/null 2>&1 && echo "$1" >>"$LBX/boxes.removed"
}

# lbx_boxfail I WHY: the box failed line I, never its verdict. The box goes,
# the line goes back to the pool; after two failed boxes it runs here.
lbx_boxfail() {
  echo "$2" >>"$LBX/tries/$1"
  echo "$(date -u +%H:%M:%SZ) line $1: $2"
  [ -z "$lb_box" ] || lbx_rm "$lb_box"
  lb_box=
  [ "$(grep -c . "$LBX/tries/$1")" -lt 2 ] || : >"$LBX/items/$1.here"
  lbx_giveback "$1"
}

# lbx_slot K N: slot K of N takes line after line into its box, made on its
# first line (at most LAND_BOX_MAKES boxes, named land-gG-<k>).
lbx_slot() {
  trap - EXIT HUP INT TERM
  lb_k=$1
  lb_made=0
  lb_box=
  while lb_i=$(lbx_pick "$lb_k"); do
    if [ -z "$lb_box" ]; then
      if [ "$lb_made" -ge "$BOX_MAKES" ]; then
        lbx_giveback "$lb_i"
        break
      fi
      lb_made=$((lb_made + 1))
      lbx_mk "land-g$G-$((lb_k + (lb_made - 1) * $2))" || { lbx_boxfail "$lb_i" "$lbx_why"; continue; }
    fi
    lbx_run "$lb_i"
  done
  [ -z "$lb_box" ] || lbx_rm "$lb_box"
}

# lbx_mk B makes the box B from the snapshot, uploads the kit and runs
# setup.sh once: the scratch ref fetched and checked out, bin/ergo built.
lbx_mk() {
  echo "$1" >>"$LBX/boxes.made"
  [ "$lb_made" != 1 ] || [ "$BOX_STAGGER" = 0 ] || sleep $(((lb_k - 1) * BOX_STAGGER))
  lb_size=
  [ "$lb_k" != 1 ] || [ ! -f "$LBX/big" ] || lb_size=$LBX_BIG
  echo "$(date -u +%H:%M:%SZ) create $1 $lb_size"
  # shellcheck disable=SC2086
  if ! instabox create --name "$1" --snapshot "$LBX_SNAP" --delete-after 4h $BOX_CREATE $lb_size; then
    lbx_why="the create of $1 failed"
    lbx_rm "$1"
    return 1
  fi
  if ! instabox exec --stdin --timeout 120 "$1" -- 'mkdir -p ~/landbox && tar -C ~/landbox -xf -' <"$LBX/kit.tar"; then
    lbx_why="the kit upload to $1 failed"
    lbx_rm "$1"
    return 1
  fi
  lb_j=$(instabox exec --background --json "$1" -- 'sh ~/landbox/setup.sh' | lbx_jobid)
  if [ -z "$lb_j" ]; then
    lbx_why="the setup of $1 did not start"
    lbx_rm "$1"
    return 1
  fi
  instabox jobs wait "$1" "$lb_j" --timeout 40m >/dev/null 2>&1
  lb_r=$?
  instabox jobs logs "$1" "$lb_j" >"$LBX/setup.$1.log" 2>&1
  if [ "$lb_r" != 0 ]; then
    lbx_why="the setup of $1 exit $lb_r: $(grep -a '^SETUP' "$LBX/setup.$1.log" | tail -n 1)"
    lbx_rm "$1"
    return 1
  fi
  echo "$(date -u +%H:%M:%SZ) ready $1: $(grep -a '^SETUP' "$LBX/setup.$1.log" | tail -n 1)"
  lb_box=$1
}

# lbx_run I runs line I in the slot's box and reads its exit, seconds and
# output back; any fault of the box is lbx_boxfail.
lbx_run() {
  lb_b=$lb_box
  echo "$(date -u +%H:%M:%SZ) line $1 to $lb_b"
  instabox exec --stdin --timeout 120 "$lb_b" -- "cat > ~/landbox/$1.body" <"$LBX/items/$1.body" ||
    { lbx_boxfail "$1" "the upload to $lb_b failed"; return; }
  lb_j=$(instabox exec --background --json "$lb_b" -- "sh ~/landbox/item.sh $1" | lbx_jobid)
  [ -n "$lb_j" ] || { lbx_boxfail "$1" "the line did not start in $lb_b"; return; }
  lb_tl=$(cat "$LBX/items/$1.tl")
  lb_w=$(instabox jobs wait "$lb_b" "$lb_j" --timeout "${lb_tl}s" --json 2>&1)
  lb_wr=$?
  if [ "$lb_wr" = 124 ]; then
    instabox jobs kill "$lb_b" "$lb_j" >/dev/null 2>&1
    lbx_boxfail "$1" "no end in $lb_b within $lb_tl s"
    return
  fi
  case $lb_w in *'"oomKilled":true'* | *'"oomKilled": true'*)
    lbx_boxfail "$1" "killed by memory in $lb_b (oomKilled)"
    return
    ;;
  esac
  lb_res=$(instabox exec --timeout 120 "$lb_b" -- "cat ~/landbox/$1.rc 2>/dev/null || :") ||
    { lbx_boxfail "$1" "the result in $lb_b was not read (wait $lb_wr)"; return; }
  lb_r=$(printf '%s\n' "$lb_res" | sed -n 's/^RC \([0-9]*\) SECONDS [0-9]*$/\1/p')
  lb_s=$(printf '%s\n' "$lb_res" | sed -n 's/^RC [0-9]* SECONDS \([0-9]*\)$/\1/p')
  [ -n "$lb_r" ] || { lbx_boxfail "$1" "the job in $lb_b ended with no exit (wait $lb_wr)"; return; }
  [ "$lb_r" != 137 ] || { lbx_boxfail "$1" "killed by memory in $lb_b (exit 137)"; return; }
  instabox exec --timeout 300 "$lb_b" -- "gzip -c ~/landbox/$1.log | base64" >"$LBX/log/$1.b64" &&
    base64 -d <"$LBX/log/$1.b64" | gunzip >"$LBX/log/$1" || { lbx_boxfail "$1" "the output in $lb_b was not read"; return; }
  if [ "$lb_r" != 0 ] && [ -n "$BOX_NET" ] && lb_net=$(grep -a -o -E "($BOX_NET).*" "$LBX/log/$1"); then
    lbx_boxfail "$1" "the box could not download the toolchain ($(printf '%s\n' "$lb_net" | head -n 1 | cut -c1-120))"
    return
  fi
  echo "box $lb_b, $lb_s s" >"$LBX/where/$1"
  echo "$lb_r" >"$LBX/rc/$1.t" && mv "$LBX/rc/$1.t" "$LBX/rc/$1"
  echo "$(date -u +%H:%M:%SZ) line $1 exit $lb_r in $lb_s s"
}

# lbx_here runs the lines that stay here, one after another, while the slots
# work (none under LAND_VERIFY_STOP=1: the replay runs them in order).
lbx_here() {
  while read -r lh_i; do
    eval "set -- $(cat "$LBX/items/$lh_i.argv")"
    lh_s=$(date +%s)
    "$@" >"$LBX/log/$lh_i" 2>&1 </dev/null
    lh_r=$?
    echo "here, $(($(date +%s) - lh_s)) s" >"$LBX/where/$lh_i"
    echo "$lh_r" >"$LBX/rc/$lh_i"
  done <"$LBX/here.list"
}

# lbx_replay prints the collected output in order, each line in its place.
lbx_replay() {
  while IFS= read -r lr_l || [ -n "$lr_l" ]; do
    case $lr_l in
      *"$LBX_MARK"*)
        lr_pre=${lr_l%%"$LBX_MARK"*}
        [ -z "$lr_pre" ] || printf '%s\n' "$lr_pre"
        lbx_line "${lr_l#*"$LBX_MARK"}" || return 1
        ;;
      *) printf '%s\n' "$lr_l" ;;
    esac
  done <"$LBX/collected"
}

# lbx_line I prints line I and counts it: its BOX-RETRY lines, then, from
# the box or from here, its name, output and exit; a line no box ran to an
# exit runs here now.
lbx_line() {
  ll=$LBX/items/$1
  CURRENT_OWNER=$(cat "$ll.owner")
  if [ -f "$LBX/tries/$1" ]; then
    while IFS= read -r ll_w; do echo "BOX-RETRY $(cat "$ll.name"): $ll_w"; done <"$LBX/tries/$1"
  elif [ -f "$ll.boxed" ] && [ ! -f "$LBX/rc/$1" ]; then
    echo "BOX-RETRY $(cat "$ll.name"): no box took it"
  fi
  if [ -f "$LBX/rc/$1" ]; then
    name=$(cat "$ll.name")
    echo "-- $name"
    cat "$LBX/log/$1"
    [ -z "$(tail -c 1 "$LBX/log/$1")" ] || echo
    echo "($(cat "$LBX/where/$1"))"
    vline_end "$(cat "$LBX/rc/$1")"
  else
    eval "set -- $(cat "$ll.argv")"
    vline "$(cat "$ll.name")" "$@"
  fi
  ll_r=$?
  CURRENT_OWNER=
  return "$ll_r"
}

# lbx_cleanup removes every box the pool made and the scratch ref, once.
lbx_cleanup() {
  [ -n "${LBX:-}" ] && [ -d "$LBX" ] && [ ! -f "$LBX/cleaned" ] || return 0
  : >"$LBX/cleaned"
  if [ ! -f "$LBX/waited" ]; then
    for lb_p in $(cat "$LBX/pids"); do kill "$lb_p" 2>/dev/null; done
  fi
  for lb_b in $(cat "$LBX/boxes.made"); do
    grep -q -x -F -e "$lb_b" "$LBX/boxes.removed" || lbx_rm "$lb_b" || echo "BOX: $lb_b not removed (its --delete-after 4h removes it)"
  done
  if [ -f "$LBX/ref.pushed" ]; then
    git push -q "$LBX_URL" ":refs/heads/$LBX_REF" || echo "BOX: the scratch ref $LBX_REF was not deleted"
  fi
  trap - EXIT HUP INT TERM
  case $LBX in */land-box-g*) rm -r -f "$LBX" ;; esac
  LBX=
}

# pf_red records a failed step or Done of a pre-flight and keeps going:
# every step and every Done after it still runs, the trial lane stays
# untouched on disk, and the summary names each red with its branch.
pf_red() {
  PF_REDS=$((PF_REDS + 1))
  PF_FAILS="$PF_FAILS  exit $1: $2${3:+ ($3)}$NL"
  echo "PREFLIGHT RED${3:+ ($3)}: exit $1: $2"
}

# failed ends a landing that stopped. Before the hub and origin moved:
# the lane is cleaned and the lease ended at main. After: the state stays
# for resume, which finishes it. In a pre-flight it only records the red:
# nothing is cleaned, leased or ended.
failed() {
  if [ -n "$PREFLIGHT" ]; then
    pf_red "$1" "${PF_STEP:-step}" "g$G"
    STEP_FAILED=0
    return 0
  fi
  if [ "$DROP_RETRY" = 1 ]; then
    STEP_FAILED=$1
    return "$1"
  fi
  exec 9>&-
  hm=$(hub_main)
  om=$(origin_main)
  if [ "$hm" = "$P" ] && [ "$om" = "$P" ]; then
    clean_lane
    lease_end "$P"
    finish_state failed
    echo "DONE FAILED"
    echo "DONE FAILED g$G exit $1: nothing landed; $LOG" >&3
  else
    echo "the hub's main ($hm) or origin's ($om) moved past $P: run land.sh resume to finish"
    echo "DONE FAILED"
    echo "DONE FAILED g$G exit $1: partial landing; run land.sh resume; $LOG" >&3
  fi
  exit "$1"
}

landed() {
  # Merge rounds target one ref, never a main hash that rots during a pace
  # hold: the trial is the landed main until the next pre-check moves it.
  git -C "$HUB" update-ref refs/land/trial "$(git -C "$HUB" rev-parse main)" ||
    echo "land: cannot reset refs/land/trial to the landed main"
  echo "LANDED main $(git -C "$HUB" rev-parse --short=9 main) origin $(origin_main | cut -c1-9) base $(git -C "$BASE" rev-parse --short=9 HEAD) $(now)"
  git -C "$HUB" diff --shortstat "$P..main"
  why=$(ledger_moves "$C")
  finish_state landed
  after_landing "$(git -C "$HUB" rev-parse main)"
  if [ -z "$why" ]; then
    echo "DONE OK"
    echo "DONE OK g$G main $C" >&3
    exit 0
  fi
  echo "DONE OK (LEDGER NOT MOVED: $why)"
  echo "REPAIR: $(observe_cmd "$C")"
  echo "DONE OK g$G main $C (LEDGER NOT MOVED: $why); repair: $(observe_cmd "$C")" >&3
  exit 8
}

# ledger_moves ends the lease at $1 and prints why the ledger's head is not
# $1 after it; nothing when it is.
ledger_moves() {
  out=$(lease_end "$1") || printf 'landing-end refused %s; ' "$(printf '%s' "$out" | tr '\n' ' ')"
  have=$(ledger_head)
  [ "$have" = "$1" ] || echo "the ledger's head is ${have:-none}, not $1"
}

# after_landing starts LAND_AFTER with the landed hash in its own session,
# without the lander's locks or output: a hook that fails, hangs or outlives
# the lander never fails, delays or holds a landing.
after_landing() {
  [ -n "$AFTER" ] || return 0
  a=$LOGS/after.log
  echo "AFTER $1: $AFTER (log $a)"
  s=
  command -v setsid >/dev/null && s=setsid
  # shellcheck disable=SC2016
  $s sh -c 'echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) start g$2 $1: $3"; sh -c "$3 \"\$1\"" after "$1"; echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) end g$2 $1: exit $?"' \
    after "$1" "$G" "$AFTER" </dev/null >>"$a" 2>&1 3>&- 8>&- 9>&- &
}

# land_base fast-forwards the base to the landed candidate and ends the
# landing. The hash is named before the fetch: another process that fetches
# into the base between the two commands rewrites FETCH_HEAD, so merging
# FETCH_HEAD lands another commit or fails (Landing 460, 2026-12-06T07:36Z).
# If origin/main fast-forwarded concurrently past the landed candidate, hub
# and base advance cleanly to origin/main; non-fast-forward rewrites refuse.
land_base() {
  h=${C:-$(git -C "$HUB" rev-parse main)}
  while :; do
    target=$h
    if ! git -C "$HUB" fetch -q "$ORIGIN" "+refs/heads/main:refs/land/origin-main"; then
      echo "landing step failed: base (cannot fetch $ORIGIN main)"
      failed 4
    fi
    om=$(git -C "$HUB" rev-parse --verify --quiet refs/land/origin-main || true)
    if [ -n "$om" ] && [ "$om" != "$target" ]; then
      if git -C "$HUB" merge-base --is-ancestor "$target" "$om" 2>/dev/null; then
        echo "-- land_base: origin/main fast-forwarded $target -> $om; advancing hub and base"
        git -C "$HUB" merge -q --ff-only "$om" ||
          { echo "landing step failed: base (hub fast-forward to $om)"; failed 4; }
        target=$om
        h=$om
        C=$om
        [ ! -f "$SF" ] || sset candidate "$C"
      else
        echo "landing step failed: base (non-fast-forward origin/main $om vs $target)"
        failed 4
      fi
    fi
    git -C "$BASE" fetch -q "$HUB" main && git -C "$BASE" merge -q --ff-only "$target" ||
      { echo "landing step failed: base"; failed 4; }
    om_after=$(origin_main)
    [ -z "$om_after" ] || [ "$om_after" = "$target" ] && break
  done
  exec 9>&-
  mark base
  landed
}

# land_origin pushes main to origin (the hub's main is the candidate).
land_origin() {
  git -C "$HUB" push -q "$ORIGIN" main || { echo "landing step failed: origin"; failed 4; }
  mark origin
  land_base
}

# prebuilt_inputs prints, one per line, what compiler/nativert/prebuilt.sh reads
# at commit $1: its own source, compiler/nativert/nativert.ergo (whose
# FreestandingFlags() are its flags) and the headers and units that
# nativert.ergo's Headers() and Freestanding() name.
prebuilt_inputs() {
  echo compiler/nativert/prebuilt.sh
  echo compiler/nativert/nativert.ergo
  git show "$1:compiler/nativert/nativert.ergo" 2>/dev/null | awk '
    /^func (Headers|Freestanding)\(\) \[\]Source/ { on = 1; next }
    on && /^}/ { on = 0 }
    on {
      while (match($0, /Name: *"[^"]+"/)) {
        s = substr($0, RSTART, RLENGTH)
        sub(/^Name: *"/, "", s)
        sub(/"$/, "", s)
        print "compiler/nativert/" s
        $0 = substr($0, RSTART + RLENGTH)
      }
    }'
}

# prebuilt_make makes compiler/nativert's prebuilt runtime again in the
# candidate when its inputs at main and the candidate, or the file itself,
# differ; a host that cannot (LAND_PREBUILT=check) fails the landing then.
prebuilt_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the prebuilt runtime"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  ch=$({ prebuilt_inputs "$P"; prebuilt_inputs HEAD; printf '%s\n' "$DERIVED_GLOBS" | grep '^compiler/nativert/prebuilt_'; } |
    sort -u | xargs git diff --name-only "$P" HEAD -- | tr '\n' ' ')
  if [ -z "$ch" ]; then
    echo "-- the prebuilt runtime: no input changed"
    return 0
  fi
  if [ "$PREBUILT" = check ]; then
    echo "PREBUILT FAILED: LAND_PREBUILT=check (this host does not make the prebuilt runtime) and its inputs changed: $ch"
    failed 1
  fi
  tool sh compiler/nativert/prebuilt.sh
  tool sh compiler/nativert/prebuilt.sh --check
}

# changed_for TARGET asks scripts/land/changed (go list -deps closure matching
# internal/linked/stamp.go) whether $P..HEAD intersects TARGET's inputs.
# Returns 0 (first 3 matched paths on stdout) when changed, 1 when unchanged,
# 2 on tool error.
changed_for() {
  cf_bin=$STATE_DIR/g$G.changed.bin
  if [ ! -x "$cf_bin" ]; then
    if [ -n "${LAND_DRY_ROOT:-}" ]; then
      cf_build=$( (cd "$HERE/../.." && go build -o "$cf_bin" ./scripts/land/changed) 2>&1 )
    else
      cf_build=$(go build -o "$cf_bin" ./scripts/land/changed 2>&1)
    fi
    cf_br=$?
    if [ "$cf_br" != 0 ]; then
      printf 'CHANGED BUILD FAILED (%s, exit %s): %s\n' "$1" "$cf_br" "$cf_build"
      return 2
    fi
  fi
  cf_out=$("$cf_bin" -dir "$LANE" -base "$P" "$1" 2>&1)
  cf_r=$?
  case $cf_r in
    0) printf '%s\n' "$cf_out" | head -n 3 | tr '\n' ' '; return 0 ;;
    1) return 1 ;;
    *) printf 'CHANGED FAILED (%s, exit %s): %s\n' "$1" "$cf_r" "$cf_out"; return 2 ;;
  esac
}

# derive_mode BASE HEADS reads the landing's mode from the candidate's diff:
# a diff that touches an input of the linked compiler (scripts/land/changed
# target linked, which asks the generator for its own input list) is a bump,
# anything else ordinary. It diffs BASE against the heads' trial merge tree,
# made in the hub's object store, so nothing is merged and nothing is checked
# out. Sets MODE_DERIVED and, for a bump, MODE_FILES (the first three changed
# inputs), and fails when the input list cannot be computed.
derive_mode() {
  dm_bin=$STATE_DIR/land-mode-g$G.changed
  dm_build=$( (cd "$HUB" && go build -o "$dm_bin" ./scripts/land/changed) 2>&1 )
  dm_r=$?
  if [ "$dm_r" != 0 ]; then
    echo "CHANGED BUILD FAILED (mode, exit $dm_r): $dm_build" >&2
    return 2
  fi
  dm_tree=$(batch_tree "$1" "$2") || { echo "MODE FAILED (trial merge)" >&2; return 2; }
  dm_out=$("$dm_bin" -dir "$HUB" -base "$1" -head "$dm_tree" linked 2>&1)
  dm_r=$?
  case $dm_r in
    0)
      MODE_DERIVED=bump
      MODE_FILES=$(printf '%s\n' "$dm_out" | head -n 3 | tr '\n' ' ')
      ;;
    1)
      MODE_DERIVED=ordinary
      MODE_FILES=
      ;;
    *)
      echo "MODE FAILED (linked, exit $dm_r): $dm_out" >&2
      return 2
      ;;
  esac
  return 0
}

# linked_make runs scripts/linked in the candidate. When the plain run asks
# for the two-stage bootstrap (a node-layout change or new syntax that the
# checked-in linked parser cannot read), it falls back to
# 'go run ./scripts/linked -bootstrap'. Under LAND_TOOLS=skip only a dry
# case's seam (LAND_LINKED) runs; else the command is logged.
linked_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the linked compiler"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  if [ "$TOOLS" = skip ] && [ -z "${LAND_LINKED:-}" ]; then
    echo "== go run ./scripts/linked"
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return 0
  fi
  lm_cmd=${LAND_LINKED:-go run ./scripts/linked}
  PF_STEP=$lm_cmd
  echo "== $lm_cmd"
  lm_out=$(mktemp) || { echo "cannot make temp file for scripts/linked"; failed 1; return 1; }
  bounded sh -c "$lm_cmd" </dev/null >"$lm_out" 2>&1
  lm_r=$?
  cat "$lm_out"
  echo "exit $lm_r $(now)"
  if [ "$lm_r" = 0 ]; then
    rm -f "$lm_out"
    return 0
  fi
  if grep -q -- 'scripts/linked -bootstrap' "$lm_out"; then
    rm -f "$lm_out"
    echo "-- scripts/linked asked for two-stage bootstrap; running -bootstrap"
    lm_bs="$lm_cmd -bootstrap"
    PF_STEP=$lm_bs
    echo "== $lm_bs"
    bounded sh -c "$lm_bs" </dev/null
    lm_r=$?
    echo "exit $lm_r $(now)"
    [ "$lm_r" = 0 ] || failed "$lm_r"
    return 0
  fi
  rm -f "$lm_out"
  failed "$lm_r"
}

# bodies_make runs exportgen and update-bodies.sh when bodies' closure changed.
bodies_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the runtime body table"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  BODIES_CHANGED=0
  ch=$(changed_for bodies)
  r=$?
  if [ "$r" = 1 ]; then
    echo "-- bodies: no input changed"
    return 0
  fi
  if [ "$r" != 0 ]; then
    echo "$ch"
    failed 1
    return 1
  fi
  BODIES_CHANGED=1
  echo "-- bodies: inputs changed (first: $ch)"
  if [ -n "${LAND_BODIES:-}" ]; then
    seamed "$LAND_BODIES" "$BODIES"
  else
    tool go run ./scripts/exportgen
    tool sh scripts/land/update-bodies.sh
  fi
}

# stdsnap_make runs stdlaws and -update-std-snapshot when stdsnap's closure changed.
stdsnap_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the std snapshot"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  STDSNAP_CHANGED=0
  ch=$(changed_for stdsnap)
  r=$?
  if [ "$r" = 1 ]; then
    echo "-- stdsnap: no input changed"
    return 0
  fi
  if [ "$r" != 0 ]; then
    echo "$ch"
    failed 1
    return 1
  fi
  STDSNAP_CHANGED=1
  echo "-- stdsnap: inputs changed (first: $ch)"
  if [ -n "${LAND_STDSNAP:-}" ]; then
    seamed "$LAND_STDSNAP" "$STDSNAP"
  else
    tool go run ./scripts/stdlaws
    tool go test -count=1 ./internal/stage0front -run '^TestStdSnapshotIsCurrent$' -update-std-snapshot
  fi
}

# dodfloor_make runs dodfloor -check when dodfloor's closure changed.
dodfloor_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the DoD floor"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  ch=$(changed_for dodfloor)
  r=$?
  if [ "$r" = 1 ]; then
    echo "-- dodfloor: no input changed"
    return 0
  fi
  if [ "$r" != 0 ]; then
    echo "$ch"
    failed 1
    return 1
  fi
  echo "-- dodfloor: inputs changed (first: $ch)"
  seamed "${LAND_DODFLOOR:-}" "$DODFLOOR"
}

# native_externs_check runs std's native row check when the batch changes
# std/native.externs or std/native.laws: an invalid row there fails the
# candidate in pre-flight, before the hub or origin moves (Landing 503).
native_externs_check() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the native externs check"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  ne_changed=$(git -C "$LANE" diff --name-only "$P" HEAD -- std/native.externs std/native.laws) || return 2
  if [ -z "$ne_changed" ]; then
    echo "-- native externs: no input changed"
    return 0
  fi
  echo "-- native externs: changed ($(printf '%s\n' "$ne_changed" | tr '\n' ' '))"
  seamed "${LAND_NATIVE_EXTERNS:-}" "$NATIVE_EXTERNS"
}

# std_law_ledger_check REPO BASE HEAD runs the std law ledger test when the
# diff BASE..HEAD in REPO touches a tree the test reads: std's source, the law
# ledger's runner file, the lower and stdlib test trees that declare runners,
# and runtime/v1's runner tests. A batch that only edited
# internal/lawledger/testdata/runners.txt matched no reach row and, under
# LAND_STD_CHECKS=after, no std line either, and left main 508 red (Landing
# 518). The command runs in REPO with a timeout; exit 124 is named hung, never
# a flake.
std_law_ledger_check() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the std law ledger check"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  sl_repo=$1
  sl_base=$2
  sl_head=$3
  sl_pre=${4:-}
  sl_changed=$(git -C "$sl_repo" diff --name-only "$sl_base" "$sl_head" -- \
    std internal/lawledger internal/stage0/lower internal/stage0/stdlib runtime/v1) || return 2
  if [ -z "$sl_changed" ]; then
    echo "-- std law ledger: no input changed"
    return 0
  fi
  sl_named=$(printf '%s\n' "$sl_changed" | head -n 3 | tr '\n' ' ')
  if [ -z "$sl_pre" ] && [ "$STD_CHECKS" = run ] && [ "$TOOLS" = run ]; then
    echo "-- std law ledger: inputs changed ($sl_named); the std line runs it (LAND_STD_CHECKS=run)"
    return 0
  fi
  echo "-- std law ledger: inputs changed ($sl_named)"
  if [ "$TOOLS" = skip ] && [ -z "${LAND_STD_LAW_LEDGER:-}" ]; then
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return 0
  fi
  echo "== $STD_LAW_LEDGER"
  ( cd "$sl_repo" && bounded timeout "$VERIFY_TIMEOUT" sh -c "$STD_LAW_LEDGER" </dev/null )
  sl_r=$?
  echo "exit $sl_r $(now)"
  [ "$sl_r" = 0 ] && return 0
  [ "$sl_r" != 124 ] || echo "hung: std law ledger ($STD_LAW_LEDGER)"
  echo "REFUSED std law ledger (exit $sl_r): $STD_LAW_LEDGER"
  return 1
}

# gen_module DIR prints the root folder of the module holding DIR: the
# nearest ancestor (itself included) with ergo.mod or go.mod, else '.'.
gen_module() {
  gm=$1
  while [ "$gm" != . ] && [ ! -f "$LANE/$gm/go.mod" ] && [ ! -f "$LANE/$gm/ergo.mod" ]; do
    gm=$(dirname "$gm")
  done
  printf '%s\n' "$gm"
}

# surfaces_affected prints one TAB line "MODULE KIND DIR TYPE" per folder
# `ergo gen` wrote that this landing must write again, api hubs first: a
# diff that touches a generator's own sources affects every folder, otherwise
# a folder is affected when the diff touches the module that holds it (the
# nearest ancestor of its contract with ergo.mod or go.mod). A marker whose
# contract folder is a module root belongs to the linked generator, not
# `ergo gen` (which reads a package inside a module): it is left alone.
surfaces_affected() {
  sa_files=$STATE_DIR/g$G.surfaces.files
  sa_mods=$STATE_DIR/g$G.surfaces.modules
  sa_marks=$STATE_DIR/g$G.surfaces.marks
  git -C "$LANE" diff --name-only "$P" HEAD >"$sa_files" || return 2
  : >"$sa_mods"
  sa_all=0
  while IFS= read -r sa_f; do
    [ -n "$sa_f" ] || continue
    case $sa_f in
      internal/rpcgen/*|internal/apigen/*|internal/mcpgen/*|internal/llmgen/*|internal/genmark/*|compiler/gen/*|cmd/ergo/*)
        sa_all=1 ;;
    esac
    sa_m=$(gen_module "$(dirname "$sa_f")")
    grep -qxF "$sa_m" "$sa_mods" || printf '%s\n' "$sa_m" >>"$sa_mods"
  done <"$sa_files"
  git -C "$LANE" ls-files -- '*/ergo.gen' | sort >"$sa_marks" || return 2
  for sa_kind in api rpc mcp cli llm fleet schema; do
    while IFS= read -r sa_mark; do
      [ -n "$sa_mark" ] || continue
      [ "$(sed -n '1s/^kind //p' "$LANE/$sa_mark")" = "$sa_kind" ] || continue
      grep -qxF "generator ergo gen $sa_kind" "$LANE/$sa_mark" || continue
      sa_contract=$(dirname "$(dirname "$sa_mark")")
      if [ -f "$LANE/$sa_contract/go.mod" ] || [ -f "$LANE/$sa_contract/ergo.mod" ]; then
        continue
      fi
      sa_mod=$(gen_module "$sa_contract")
      if [ "$sa_all" != 1 ] && ! grep -qxF "$sa_mod" "$sa_mods"; then
        continue
      fi
      sa_subj=$(sed -n 's/^subject //p' "$LANE/$sa_mark" | head -n 1)
      [ -n "$sa_subj" ] || continue
      sa_dir=$sa_contract
      [ "$sa_mod" = . ] || sa_dir=${sa_contract#$sa_mod/}
      printf '%s\t%s\t%s\t%s\n' "$sa_mod" "$sa_kind" "$sa_dir" "${sa_subj##*.}"
    done <"$sa_marks"
  done
}

# surfaces_tool CMD runs one folder's write and check as a tool; under
# LAND_TOOLS=skip only a dry case's seam (LAND_SURFACES) runs, with CMD in
# LAND_SURFACE_CMD so it can see, and stand in for, the folder's command.
surfaces_tool() {
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  if [ "$TOOLS" = skip ] && [ -z "$SURFACES" ]; then
    echo "== $1"
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return
  fi
  if [ -n "$SURFACES" ]; then
    step bounded env LAND_SURFACE_CMD="$1" sh -c "$SURFACES"
  else
    step bounded sh -c "$1"
  fi
}

# surfaces_make writes again every folder `ergo gen` wrote that the group's
# diff affects, and checks each is current, after bin/ergo is built: the
# candidate's own binary must make the candidate's files, or a generator head
# composed with a head that adds a surface (or a contract head beside the
# generated files) lands a stale generated folder.
surfaces_make() {
  [ -z "$PREFLIGHT" ] || PF_STEP="the generated surfaces"
  [ "$STEP_FAILED" = 0 ] || return "$STEP_FAILED"
  sa_list=$STATE_DIR/g$G.surfaces.list
  if ! surfaces_affected >"$sa_list"; then
    echo "SURFACES FAILED: cannot read the group's diff"
    failed 1
    return 1
  fi
  if [ ! -s "$sa_list" ]; then
    echo "-- surfaces: no generated folder affected"
    return 0
  fi
  echo "-- surfaces: $(grep -c . "$sa_list") folders written again from their contracts"
  while IFS=$TAB read -r sm_mod sm_kind sm_dir sm_type; do
    [ -n "$sm_type" ] || continue
    sm_cmd="( cd '$LANE/$sm_mod' && '$LANE/bin/ergo-self' gen $sm_kind '$sm_dir.$sm_type' && '$LANE/bin/ergo-self' gen $sm_kind --check '$sm_dir.$sm_type' )"
    surfaces_tool "$sm_cmd"
  done <"$sa_list"
}

# run_candidate runs gated regenerations, builds and light_verify on ACTIVE_HF.
run_candidate() {
  mark merged
  prebuilt_make
  if [ "$MODE" = bump ]; then
    linked_make
  fi
  bodies_make
  stdsnap_make
  if [ "$MODE" = bump ]; then
    linked_make
    tool sh scripts/build-ergo.sh
  fi
  tool go build ./...
  if [ "$STDSNAP_CHANGED" = 1 ]; then
    tool go test -count=1 -run '^TestStdSnapshotIsCurrent$' ./internal/stage0front
  fi
  if [ "$BODIES_CHANGED" = 1 ]; then
    tool go test -count=1 -run '^TestBodyTableIsCurrent$' ./runtime/v1
  fi
  tool go test -count=1 -run '^TestLinkedGoIsFresh$' ./cmd/ergo
  native_externs_check
  if [ "$STEP_FAILED" = 0 ]; then
    std_law_ledger_check "$LANE" "$P" HEAD
    sl_r=$?
    [ "$sl_r" = 0 ] || failed "$sl_r"
  fi
  dodfloor_make
  [ "$MODE" = bump ] || tool sh scripts/build-ergo.sh
  surfaces_make
  mark regenerated
  filter_verify "$ACTIVE_HF" "$VF" "$ACTIVE_VF"
  [ "$STEP_FAILED" = 0 ] || return 0
  light_verify || { echo "exit 1 $(now)"; failed 1; }
}

# do_landing builds the candidate in the clean lane and lands it. Every
# derived tool runs in the candidate, from the candidate's own copy, so the
# candidate's tools make the candidate's files.
do_landing() {
  cd "$LANE" || exit 9
  export GOMAXPROCS="$PROCS" GOTOOLCHAIN=local ERGO_FALLBACK=off
  unset GOMEMLIMIT
  mark begun
  branches=$(cut -d' ' -f1 "$HF" | tr '\n' ' ')
  # shellcheck disable=SC2086
  step git fetch -q "$HUB" main $branches
  QUEUE_HF=$STATE_DIR/g$G.queue.heads
  ACTIVE_HF=$STATE_DIR/g$G.active.heads
  ACTIVE_VF=$STATE_DIR/g$G.active.verify
  cp "$HF" "$QUEUE_HF" || failed 1
  retry=0
  while :; do
    STEP_FAILED=0
    FAILED_OWNER=
    DROP_RETRY=0
    [ "$retry" = 0 ] || clean_lane
    step git checkout -q -B "$PREFIX$G" "$P"
    qn=$(grep -c . "$QUEUE_HF" || true)
    : >"$ACTIVE_HF"
    while read -r b h s; do
      [ -n "$b" ] || continue
      if [ "$DROP_BAD" = 1 ] && [ "$qn" -gt 1 ]; then
        echo "== merge_tip $h $s"
        if ! merge_tip "$h" "$s" </dev/null; then
          echo "DROPPED $b $h conflict"
          continue
        fi
        echo "exit 0 $(now)"
      else
        step merge_tip "$h" "$s" </dev/null
      fi
      printf '%s %s %s\n' "$b" "$h" "$s" >>"$ACTIVE_HF"
    done <"$QUEUE_HF"
    ACTIVE_N=$(grep -c . "$ACTIVE_HF" || true)
    if [ "$ACTIVE_N" -eq 0 ]; then
      echo "no heads left after conflict drops"
      failed 7
    fi
    if [ "$DROP_BAD" = 1 ] && [ "$ACTIVE_N" -gt 1 ]; then
      DROP_RETRY=1
    fi
    run_candidate
    if [ "$STEP_FAILED" = 0 ]; then
      DROP_RETRY=0
      echo "exit 0 $(now)"
      mark verified
      break
    fi
    DROP_RETRY=0
    pick_bad_head "$ACTIVE_HF" "$FAILED_OWNER"
    echo "DROPPED $BAD_B $BAD_H verify"
    drop_head_from "$ACTIVE_HF" "$BAD_B" "$QUEUE_HF"
    rm -f "$STATE_DIR/g$G.changed.bin"
    clean_lane
    retry=$((retry + 1))
  done
  git add -A && git commit -q -m "chore: regenerate after landing g$G" || true
  [ -z "$(git status --short --untracked-files=no)" ] ||
    { echo "dirty after regen"; git status --short | head; failed 6; }
  C=$(git rev-parse HEAD)
  sset candidate "$C"
  mark committed
  [ "$(git -C "$HUB" branch --show-current)" = main ] && [ -z "$(git -C "$HUB" status --short --untracked-files=no)" ] &&
    [ "$(hub_main)" = "$P" ] || { echo "hub not on a clean main at $P"; failed 5; }
  [ "$(origin_main)" = "$P" ] && [ "$(base_head)" = "$P" ] || { echo "origin or base not at $P"; failed 5; }
  exec 9>"$LOCK"
  flock 9
  git push -q "$HUB" "+HEAD:refs/heads/$PREFIX$G" && git -C "$HUB" merge -q --ff-only "$PREFIX$G" ||
    { echo "landing step failed: hub"; failed 4; }
  mark hub
  land_origin
}

# load reads the begun landing's state into the globals.
load() {
  G=$(sget group)
  MODE=$(sget mode)
  P=$(sget main)
  C=$(sget candidate)
  DROP_BAD=$(sget drop_bad)
  DROP_BAD=${DROP_BAD:-0}
  HF=$STATE_DIR/g$G.heads
  VF=$STATE_DIR/g$G.verify
  LOG=$LOGS/g$G.log
}

dry_guard() {
  [ "$TOOLS" = run ] && [ -z "$KILL_AT" ] && return 0
  [ "$TOOLS" = skip ] || [ "$TOOLS" = run ] || fail "LAND_TOOLS is run or skip, not $TOOLS"
  root=${LAND_DRY_ROOT:-}
  [ -n "$root" ] || fail "LAND_TOOLS=skip and LAND_KILL_AT are the dry run's: LAND_DRY_ROOT must hold every path"
  [ "${LAND_AFTER+set}" = set ] || fail "dry run: LAND_AFTER must be set (empty for none), so no dry landing feeds the real runner"
  url=$(git -C "$HUB" remote get-url "$ORIGIN") || fail "the hub has no remote $ORIGIN"
  for p in "$url" "$HUB" "$BASE" "$LANE" "$STORE" "$STATE_DIR" "$LOGS" "$LOCK"; do
    case $p in "$root"/?*) ;; *) fail "dry run: $p is not under $root" ;; esac
  done
}

need() {
  [ -f "$STORE" ] || fail "no ledger store at $STORE (the lander never makes one)"
  command -v "$ORCH" >/dev/null || fail "no $ORCH"
  [ -d "$HUB/.git" ] || fail "no hub at $HUB"
  [ -d "$BASE/.git" ] || fail "no base at $BASE"
  [ -d "$LANE/.git" ] || fail "no batch lane at $LANE"
  case $PREBUILT in run | check) ;; *) fail "LAND_PREBUILT is run or check, not $PREBUILT" ;; esac
  dry_guard
}

# status prints the begun landing; exit 0 when none or running, 3 when
# begun with no live process.
cmd_status() {
  [ -f "$SF" ] || { echo "no landing begun"; return 0; }
  load
  if ! (flock -n 8) 8>"$STATE_DIR/run.lock"; then
    echo "landing g$G ($MODE) running: step $(sget step) (pid $(sget pid))"
    return 0
  fi
  say_dead
  return 3
}

say_dead() {
  echo "landing g$G ($MODE) begun at $P has no live process; step reached: $(sget step); candidate: ${C:-none}. land.sh resume restarts or finishes it; land.sh abandon ends it"
}

parse_heads() {
  HEADS=
  VERIFY=
  VERIFY_OWNERS=
  G=
  MODE=
  DROP_BAD=0
  WRITE_TRIAL=0
  PF_LANE=
  PF_DONES=
  while [ "$#" -gt 0 ]; do
    case $1 in
      --write-trial) WRITE_TRIAL=1; shift ;;
      --head)
        [ "$#" -ge 2 ] || fail '--head needs BRANCH=HASH'
        b=${2%%=*}
        h=${2#*=}
        printf '%s\n' "$h" | grep -Eq '^[0-9a-f]{40}$' || fail "not a 40-hex hash: $2"
        git check-ref-format --branch "$b" >/dev/null 2>&1 || fail "not a branch name: $b"
        HEADS="$HEADS$b $h$NL"
        shift 2
        ;;
      --verify)
        [ "$#" -ge 2 ] || fail '--verify needs a command'
        case $2 in *"$NL"*) fail 'a --verify command is one line' ;; esac
        VERIFY="$VERIFY$TAB$2$NL"
        shift 2
        ;;
      --verify-for)
        [ "$#" -ge 3 ] || fail '--verify-for needs BRANCH CMD'
        git check-ref-format --branch "$2" >/dev/null 2>&1 || fail "not a branch name: $2"
        case $3 in *"$NL"*) fail 'a --verify-for command is one line' ;; esac
        VERIFY="$VERIFY$2$TAB$3$NL"
        VERIFY_OWNERS="$VERIFY_OWNERS$2$NL"
        shift 3
        ;;
      --done-for)
        [ "$#" -ge 3 ] || fail '--done-for needs BRANCH CMD'
        case $2 in '' | *" "* | *"$NL"*) fail "not a branch name: $2" ;; esac
        case $3 in *"$NL"*) fail 'a --done-for command is one line' ;; esac
        PF_DONES="$PF_DONES$2$TAB$3$NL"
        shift 3
        ;;
      --lane) [ "$#" -ge 2 ] || fail '--lane needs a directory'; PF_LANE=$2; shift 2 ;;
      --drop-bad) DROP_BAD=1; shift ;;
      --group) [ "$#" -ge 2 ] || fail '--group needs a name'; G=$2; shift 2 ;;
      --mode) [ "$#" -ge 2 ] || fail '--mode needs ordinary or bump'; MODE=$2; shift 2 ;;
      *) fail "unknown argument: $1" ;;
    esac
  done
  [ -n "$HEADS" ] || fail 'no --head'
  if [ -n "$VERIFY_OWNERS" ]; then
    printf '%s' "$VERIFY_OWNERS" | while IFS= read -r vo; do
      [ -n "$vo" ] || continue
      printf '%s' "$HEADS" | awk -v b="$vo" '$1 == b { ok = 1; exit } END { exit !ok }' ||
        fail "--verify-for branch not in --head list: $vo"
    done || exit 1
  fi
}

# preflight_usage prints what 'land.sh preflight' does and how to call it.
preflight_usage() {
  printf '%s\n' \
    'land.sh preflight --group G [--lane DIR] [--mode ordinary|bump] --head BRANCH=HASH...' \
    '                 [--done-for BRANCH CMD]... [--verify CMD]... [--verify-for BRANCH CMD]...' \
    '' \
    'Run the landing steps of group G without claiming it: the trial merge of the heads' \
    'on the hub main in a scratch lane, the candidate steps (the derived members and' \
    'bin/ergo), the Light verify, and each --done-for command in that lane with' \
    'LANE exported and VERIFY_STOP=0. Every step and every Done runs even after a red, and' \
    'the summary names each one. It claims no group, opens no lease, pushes nothing and' \
    'moves no hub, origin or base ref; on a red the trial lane is kept for attribution.' \
    "--lane is the scratch checkout (default: $STATE_DIR/preflight-g<G>)."
}

# need_preflight checks what a pre-flight uses: the hub, and the dry run's
# bounds when it is one. It asks for neither a ledger store nor the base.
need_preflight() {
  [ -d "$HUB/.git" ] || fail "no hub at $HUB"
  dry_guard
}

# preflight_lock holds a pre-flight's own lock, never the landing's
# run.lock, so a pre-flight for another group can run beside the landing.
preflight_lock() {
  mkdir -p "$STATE_DIR" "$LOGS" || fail "cannot make $STATE_DIR or $LOGS"
  exec 8>"$STATE_DIR/preflight-g$G.lock"
  flock -n 8 || fail "a pre-flight for g$G is running (preflight-g$G.lock is held)"
}

# preflight_lane makes or updates the scratch checkout at the trial merge
# $1. It never deletes one: a tree kept from a red pre-flight is refused
# until the owner has read it, or until --lane names another.
preflight_lane() {
  if [ -e "$LANE" ]; then
    [ -d "$LANE/.git" ] || fail "the trial lane $LANE is not a git checkout"
    [ -z "$(git -C "$LANE" status --porcelain)" ] ||
      fail "the trial lane $LANE holds a kept tree (a red pre-flight?); read it, then remove it or pass --lane"
  else
    mkdir -p "$(dirname "$LANE")" || fail "cannot make $(dirname "$LANE")"
    git clone -q --shared --no-checkout "$HUB" "$LANE" || fail "cannot make the trial lane $LANE"
  fi
  git -C "$LANE" checkout -q --detach "$1" || fail "cannot check out the trial $1 in $LANE"
}

# preflight_dones runs each --done-for command in the trial lane, with LANE
# exported and VERIFY_STOP=0, and never stops at a red: one Done that fails
# hides no Done after it. Up to LAND_PREFLIGHT_JOBS (4) run at once; each
# one's output and exit code are kept per index, then printed in the order
# the Dones were given, so a concurrent run reads as a serial one.
preflight_dones() {
  [ -n "$PF_DONES" ] || return 0
  printf '%s' "$PF_DONES" >"$PF_DONE_FILE" || fail "cannot write $PF_DONE_FILE"
  pd_jobs=${LAND_PREFLIGHT_JOBS:-4}
  case $pd_jobs in '' | *[!0-9]* | 0) pd_jobs=4 ;; esac
  pd_n=0
  pd_act=0
  pd_pids=
  while IFS="$TAB" read -r pd_b pd_c; do
    [ -n "$pd_b" ] || continue
    pd_n=$((pd_n + 1))
    (
      if cd "$LANE"; then
        export LANE="$LANE" VERIFY_STOP=0
        bounded timeout "$VERIFY_TIMEOUT" sh -c "$pd_c" </dev/null
      else
        echo "land: no trial lane at $LANE" >&2
        false
      fi
      printf '%s\n' "$?" >"$PF_DONE_FILE.$pd_n.rc"
    ) >"$PF_DONE_FILE.$pd_n.out" 2>&1 &
    pd_pids="$pd_pids $!"
    pd_act=$((pd_act + 1))
    if [ "$pd_act" -ge "$pd_jobs" ]; then
      # shellcheck disable=SC2086
      set -- $pd_pids
      wait "$1"
      shift
      pd_pids=$*
      pd_act=$((pd_act - 1))
    fi
  done <"$PF_DONE_FILE"
  for pd_p in $pd_pids; do wait "$pd_p"; done
  pd_i=0
  while IFS="$TAB" read -r pd_b pd_c; do
    [ -n "$pd_b" ] || continue
    pd_i=$((pd_i + 1))
    echo "== done-for $pd_b: $pd_c"
    [ ! -f "$PF_DONE_FILE.$pd_i.out" ] || cat "$PF_DONE_FILE.$pd_i.out"
    pd_r=2
    [ ! -f "$PF_DONE_FILE.$pd_i.rc" ] || pd_r=$(cat "$PF_DONE_FILE.$pd_i.rc")
    echo "exit $pd_r $(now)"
    [ "$pd_r" = 0 ] || pf_red "$pd_r" "--done-for $pd_b: $pd_c" "$pd_b"
  done <"$PF_DONE_FILE"
}

# do_preflight runs the landing's own steps on the trial lane without
# claiming the group: run_candidate (whose every red is recorded, never
# fatal), the regeneration commit a landing would make, then each Done.
# It ends with the summary and a red exit, and leaves the lane as it is.
do_preflight() {
  cd "$LANE" || fail "no trial lane at $LANE"
  export GOMAXPROCS="$PROCS" GOTOOLCHAIN=local ERGO_FALLBACK=off
  unset GOMEMLIMIT
  PREFLIGHT=1
  run_candidate
  git add -A && git commit -q -m "chore: regenerate (pre-flight g$G)" || true
  preflight_dones
  if [ "$PF_REDS" -ne 0 ]; then
    echo "PREFLIGHT RED: $PF_REDS red(s):"
    printf '%s' "$PF_FAILS"
    echo "PREFLIGHT RED: the trial lane is kept at $LANE for attribution"
    return 1
  fi
  echo "PREFLIGHT OK $TRIAL (trial lane $LANE)"
}

cmd_preflight() {
  case ${1:-} in --help | -h) preflight_usage; return 0 ;; esac
  parse_heads "$@"
  [ "$DROP_BAD" = 0 ] || fail '--drop-bad is a run option, not a pre-flight one'
  [ "$WRITE_TRIAL" = 0 ] || fail '--write-trial is a precheck option'
  case $G in '' | *[!A-Za-z0-9._-]*) fail "--group is a name of letters, digits, '.', '_' or '-': '$G'" ;; esac
  case $MODE in '' | ordinary | bump) ;; *) fail "--mode is ordinary or bump, not '$MODE'" ;; esac
  LANE=${PF_LANE:-$STATE_DIR/preflight-g$G}
  case $LANE in /*) ;; *) fail "--lane is an absolute path: $LANE" ;; esac
  need_preflight
  preflight_lock
  P=$(hub_main) || fail 'the hub has no main'
  HF=$STATE_DIR/preflight-g$G.heads
  VF=$STATE_DIR/preflight-g$G.verify
  printf '%s' "$HEADS" | awk '{ print $1, $2, "ours" }' >"$HF" || fail "cannot write $HF"
  TRIAL=$(batch_tree "$P" "$HF" strict) || fail "the trial merge of main $P and the heads failed"
  derive_mode "$P" "$HF" || fail 'cannot derive the mode from the trial tree'
  case $MODE in
    '') MODE=$MODE_DERIVED ;;
    ordinary)
      [ "$MODE_DERIVED" = ordinary ] ||
        fail "MODE: bump needed: $MODE_FILES (a head changes an input of the linked compiler; leave --mode out, or state bump)" ;;
  esac
  if [ "$MODE" = bump ] && [ "$MODE_DERIVED" = ordinary ]; then
    echo 'MODE: bump stated, ordinary would do'
  fi
  printf '%s' "$VERIFY" >"$VF" || fail "cannot write $VF"
  ACTIVE_HF=$HF
  ACTIVE_VF=$STATE_DIR/preflight-g$G.active.verify
  PF_DONE_FILE=$STATE_DIR/preflight-g$G.dones
  preflight_lane "$TRIAL"
  do_preflight
}

cmd_precheck() {
  parse_heads "$@"
  [ -z "$PF_LANE$PF_DONES" ] || fail '--lane and --done-for are preflight options'
  tmp=$(mktemp) || fail 'mktemp'
  printf '%s' "$HEADS" >"$tmp.in"
  precheck "$tmp.in" "$tmp"
  r=$?
  if [ "$r" = 0 ] && [ "$WRITE_TRIAL" = 1 ]; then
    git -C "$HUB" update-ref refs/land/trial "$TRIAL_CUR" ||
      { rm -f "$tmp" "$tmp.in"; fail 'cannot write refs/land/trial'; }
    echo "TRIAL refs/land/trial $TRIAL_CUR"
  fi
  rm -f "$tmp" "$tmp.in"
  return "$r"
}

cmd_run() {
  parse_heads "$@"
  [ -z "$PF_LANE$PF_DONES" ] || fail '--lane and --done-for are preflight options'
  case $G in '' | *[!A-Za-z0-9._-]*) fail "--group is a name of letters, digits, '.', '_' or '-': '$G'" ;; esac
  case $MODE in '' | ordinary | bump) ;; *) fail "--mode is ordinary or bump, not '$MODE'" ;; esac
  need
  run_lock || fail 'a landing is running (run.lock is held)'
  [ ! -f "$SF" ] || { load; say_dead; exit 3; }
  LOG=$LOGS/g$G.log
  HF=$STATE_DIR/g$G.heads
  VF=$STATE_DIR/g$G.verify
  [ ! -e "$LOG" ] && [ ! -e "$STATE_DIR/g$G.state" ] || fail "group $G was used already ($LOG)"
  [ -z "$(git -C "$LANE" status --short --untracked-files=no)" ] || fail "the batch lane $LANE is dirty"
  P=$(hub_main) || fail 'the hub has no main'
  tmp=$(mktemp) || fail 'mktemp'
  printf '%s' "$HEADS" >"$tmp.in"
  hn=$(grep -c . "$tmp.in" || true)
  if [ "$DROP_BAD" = 1 ] && [ "$hn" -gt 1 ]; then
    pre=$(precheck_drop_bad "$tmp.in" "$tmp")
  else
    pre=$(precheck "$tmp.in" "$tmp")
  fi
  r=$?
  printf '%s\n' "$pre"
  rm -f "$tmp.in"
  [ "$r" = 0 ] || { rm -f "$tmp"; fail "the pre-check holds a head or refuses a source count; nothing begun"; }
  derive_mode "$P" "$tmp" || { rm -f "$tmp"; fail 'cannot derive the mode from the candidate diff'; }
  case $MODE in
    '') MODE=$MODE_DERIVED ;;
    ordinary)
      [ "$MODE_DERIVED" = ordinary ] ||
        { rm -f "$tmp"; fail "MODE: bump needed: $MODE_FILES (a head changes an input of the linked compiler; leave --mode out, or state bump)"; } ;;
  esac
  if [ "$MODE" = bump ] && [ "$MODE_DERIVED" = ordinary ]; then
    MODE_NOTE='MODE: bump stated, ordinary would do'
  fi
  mv -f "$tmp" "$HF" || fail "cannot write $HF"
  printf '%s' "$VERIFY" >"$VF"
  printf 'group=%s\nmode=%s\nmain=%s\ndrop_bad=%s\nattempt=1\npid=%s\nstep=begin\n' "$G" "$MODE" "$P" "$DROP_BAD" "$$" >"$SF"
  out=$(lease_begin 1) || { mv -f "$SF" "$STATE_DIR/g$G.state"; fail "landing-begin refused: $out$(stale_said "$out")"; }
  exec 3>&1 >>"$LOG" 2>&1
  echo "# landing g$G MODE $MODE on main $P $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  [ -z "$MODE_NOTE" ] || echo "$MODE_NOTE"
  lease_said "$out"
  printf '%s\n' "$pre"
  do_landing
}

cmd_resume() {
  [ -f "$SF" ] || fail 'no landing begun'
  need
  run_lock || fail 'the landing is running (run.lock is held)'
  load
  attempt=$(($(sget attempt) + 1))
  sset attempt "$attempt"
  sset pid "$$"
  exec 3>&1 >>"$LOG" 2>&1
  echo "== RESUME g$G (attempt $attempt): the landing had no live process at step $(sget step) $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  hm=$(hub_main)
  om=$(origin_main)
  if [ -n "$C" ] && [ "$om" = "$C" ]; then
    echo "origin's main is the candidate $C: landed already"
    [ "$hm" = "$C" ] || { echo "but the hub's main is $hm"; echo "DONE FAILED"; exit 5; }
    exec 9>"$LOCK"
    flock 9
    [ "$(base_head)" = "$C" ] && { exec 9>&-; landed; }
    land_base
  elif [ -n "$C" ] && [ -n "$om" ] &&
    git -C "$HUB" fetch -q "$ORIGIN" "+refs/heads/main:refs/land/origin-main" &&
    git -C "$HUB" merge-base --is-ancestor "$C" "$hm" 2>/dev/null &&
    git -C "$HUB" merge-base --is-ancestor "$hm" "$om" 2>/dev/null; then
    echo "origin's main fast-forwarded past the candidate $C to $om: landed already"
    exec 9>"$LOCK"
    flock 9
    land_base
  elif [ -n "$C" ] && [ "$hm" = "$C" ] && [ "$om" = "$P" ]; then
    echo "the hub's main is the candidate $C; origin is at $P"
    exec 9>"$LOCK"
    flock 9
    land_origin
  elif [ "$hm" = "$P" ] && [ "$om" = "$P" ]; then
    echo "main is still $P: restart from a clean candidate"
    clean_lane
    out=$(lease_begin "$attempt") || { echo "landing-begin refused: $out$(stale_said "$out")"; echo "DONE FAILED"; exit 5; }
    lease_said "$out"
    sset candidate ''
    C=
    do_landing
  else
    echo "main moved: hub $hm origin $om, not $P or the candidate ${C:-none}; land.sh abandon ends the landing"
    echo "DONE FAILED"
    echo "DONE FAILED g$G: main moved under the landing" >&3
    exit 5
  fi
}

# stale_said prints, for a landing-begin refused StaleHead ($1), the three
# heads and the command that records a landing the ledger missed.
stale_said() {
  case $1 in *StaleHead*) ;; *) return 0 ;; esac
  om=$(origin_main)
  printf '; the ledger'"'"'s head %s, the hub'"'"'s main %s, origin'"'"'s main %s; when origin'"'"'s main landed unrecorded, record it: %s' \
    "$(ledger_head)" "$(hub_main)" "$om" "$(observe_cmd "$om")"
}

# cmd_observe records in the ledger a landing already on origin's main
# whose landing-end did not move the ledger: the ledger's head moves
# forward to it under a lease of its own.
cmd_observe() {
  G=
  NEW=
  while [ "$#" -gt 0 ]; do
    case $1 in
      --group) [ "$#" -ge 2 ] || fail '--group needs a name'; G=$2; shift 2 ;;
      --head) [ "$#" -ge 2 ] || fail '--head needs a hash'; NEW=$2; shift 2 ;;
      *) fail "unknown argument: $1" ;;
    esac
  done
  case $G in '' | *[!A-Za-z0-9._-]*) fail "--group is a name of letters, digits, '.', '_' or '-': '$G'" ;; esac
  printf '%s\n' "$NEW" | grep -Eq '^[0-9a-f]{40}$' || fail "--head is a 40-hex hash, not '$NEW'"
  [ -f "$STORE" ] || fail "no ledger store at $STORE (the lander never makes one)"
  command -v "$ORCH" >/dev/null || fail "no $ORCH"
  [ -d "$HUB/.git" ] || fail "no hub at $HUB"
  run_lock || fail 'a landing is running (run.lock is held)'
  [ ! -f "$SF" ] || fail "landing g$(sget group) is begun: land.sh resume or abandon ends it first"
  om=$(origin_main)
  git -C "$HUB" merge-base --is-ancestor "$NEW" "$om" 2>/dev/null || fail "$NEW is not on origin's main ($om) as the hub knows it"
  have=$(ledger_head)
  if [ "$have" = "$NEW" ]; then
    echo "the ledger's head is $NEW already"
    return 0
  fi
  [ -z "$have" ] || git -C "$HUB" merge-base --is-ancestor "$have" "$NEW" 2>/dev/null ||
    fail "the ledger's head $have is not before $NEW: observe moves the ledger forward only"
  out=$("$ORCH" landing-begin --store "$STORE" --json --actor "$ACTOR" --command-id "ob-g$G-$NEW" \
    --repo "$REPO" --run "$RUN" --expected-head "${have:-$NEW}" --lifetime-seconds 600) || fail "landing-begin refused: $out"
  out=$("$ORCH" landing-end --store "$STORE" --json --actor "$ACTOR" --command-id "oe-g$G-$NEW" \
    --repo "$REPO" --run "$RUN" --new-head "$NEW") || fail "landing-end refused: $out"
  [ "$(ledger_head)" = "$NEW" ] || fail "the ledger's head is $(ledger_head) after landing-end, not $NEW"
  line="OBSERVED g$G: the ledger's head ${have:-none} -> $NEW $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "$line"
  [ ! -f "$LOGS/g$G.log" ] || echo "$line" >>"$LOGS/g$G.log"
}

cmd_abandon() {
  [ -f "$SF" ] || fail 'no landing begun'
  need
  run_lock || fail 'the landing is running (run.lock is held)'
  load
  hm=$(hub_main)
  om=$(origin_main)
  [ "$hm" = "$P" ] && [ "$om" = "$P" ] || fail "main moved (hub $hm, origin $om): run land.sh resume"
  clean_lane
  lease_end "$P" >/dev/null || fail 'landing-end refused'
  finish_state abandoned
  echo "abandoned landing g$G: the batch lane is clean and the lease ended at $P" | tee -a "$LOG"
}

main() {
  setup
  command=${1:-}
  [ "$#" -gt 0 ] && shift
  case $command in
    precheck) cmd_precheck "$@" ;;
    preflight) cmd_preflight "$@" ;;
    derived) cmd_derived "$@" ;;
    run) cmd_run "$@" ;;
    status) cmd_status ;;
    resume) cmd_resume ;;
    abandon) cmd_abandon ;;
    observe) cmd_observe "$@" ;;
    *) sed -n '2,31p' "$0" >&2; exit 2 ;;
  esac
}

main "$@"; exit
