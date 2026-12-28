#!/bin/sh
# dry.sh [--tools] [CASE...]: the lander's acceptance law. A dry landing by
# scripts/land/land.sh alone, against a scratch bare clone of origin with a
# scratch hub, base, batch lane and ledger store under one temporary
# directory; it prints one line per case and exits 0 only when all hold.
#
#   1  a no-op head lands in ordinary mode: origin, hub and base are one new hash
#   2  a no-op head lands in bump mode, its Light verify having run
#   3  a head whose Light verify is red lands nothing: the three hashes are
#      unchanged, the lease is ended, the batch lane is clean
#   4  a landing killed mid-run (the lander kills itself at a step, then a
#      killed tool's edits are left in the lane) is detected by the next call
#      and restarted, and lands once; one killed after the origin push is
#      recognised as landed and pushes nothing again
#   5  a head that conflicts with main only in the derived set passes the
#      pre-check and lands; one that conflicts in a source file is held with
#      the file named
#   6  a landing calls its after-landing hook (LAND_AFTER) once, with the
#      landed hash, and ends with DONE OK while the hook still runs; the
#      hook's failure is a line in after.log, never the landing's
#   7  the prebuilt runtime is derived: a head that changes its generator's
#      inputs and conflicts with main in it alone passes the pre-check, and the
#      landing makes it again; a head that changes no input makes nothing; a
#      host that cannot generate (LAND_PREBUILT=check) fails such a landing
#   8  the lease outlives the landing (its default covers every line's
#      timeout); a landing whose ledger head did not move says so, exits non-
#      zero and names the command (land.sh observe) that records it; a start
#      refused StaleHead prints the ledger's, hub's and origin's heads and it
#   9  the lander's cheap checks run before the caller's lines, nb2agree after
#      them and nb2fixpoint (stage 2 == stage 3) after nb2agree, last,
#      and the std line names the tests that enumerate std's surface (the std
#      package's own two and the check package's sealing one), so a test a
#      surface change breaks is run by the landing
#  10  a failed line hides none after it: every failed line is named at the
#      end and nothing lands; LAND_VERIFY_STOP=1 stops at the first
#  11  a landing whose head changes scripts/land/land.sh, run from the hub's
#      own copy as the host wrapper runs it, finishes once and correctly
#  12  a head held because the hub's branch is behind gets the one command
#      that fixes it, fetching from the branch's lane
#  13  (--tools only) the real generator in a landing: a head that adds a
#      function to a freestanding unit, without the prebuilt file, lands with
#      the file made again in the candidate (its unit's object changed,
#      -check passes, the file in the regenerate commit); a comment-only head
#      leaves the unit's object as it was; LAND_PREBUILT=check fails the same
#      head and lands nothing
#  14  unreachable-precheck: a head that adds one Unreachable( call to an
#      .ergo file under compiler/ is refused by run in its pre-check with the
#      ratchet's line: no log, heads or state file of the group, the lease
#      never opened, origin = hub = base unchanged; the pre-check names a held
#      head and the count in one run; with LAND_UNREACHABLE_MAX one higher
#      the same head lands
#  15  a fetch into the base between the base step's fetch and its merge
#      (another process fetches there) replaces FETCH_HEAD: the landing
#      fast-forwards to the hash it landed, not to FETCH_HEAD, and ends
#      LANDED with origin, hub and base at the one new hash
#  16  residue blocks: a residue (LAND_RESIDUE) whose -fix pass fixes a file and
#      exits 1 while the check after it passes lands, the fix in the landed
#      commit; one whose check still finds something lands nothing, its line
#      named at the end
#  18  closure input gate: docs-only and modules-only heads skip bodies,
#      stdsnap and dodfloor; std-touching runs bodies + stdsnap; compiler-
#      touching runs dodfloor only; Go-package-closure heads run only their
#      computed go list -deps targets
#  19  --drop-bad: [good1, bad_verify, good2] drops bad_verify, rebuilds
#      [good1, good2] from clean $P (no revert), filters verify lines, re-runs
#      good1+good2 verify on the rebuilt tree and lands [good1, good2];
#      conflict drop, global-verify last-head fallback, and single-head fail
#  20  a head that changes an input of the linked compiler (a C source under
#      compiler/nativert) is a bump read from the candidate's diff: with --mode
#      ordinary it is refused before the merge, the file named, the three
#      hashes unmoved and the group not burnt; with --mode left out it lands as
#      a bump; a docs-only head lands ordinary with --mode left out, and a bump
#      when stated, the log saying so
#  21  land.sh's pre-check runs bin/landreach on the trial diff: a head
#      under compiler/nb2/emit emits and runs the emit guard row and the emit
#      package's importer check (logged under LAND_TOOLS=skip), while a
#      docs-only head reaches no guard
#  22  one sequential pre-check passes a criss-cross that conflicts pairwise:
#      two heads continue the two sides of a merge main already resolved, the
#      old pairwise judge holds them, the sequential judge says OK to both,
#      and --write-trial leaves refs/land/trial at the trial holding both
#  23  the reach lines run on a scratch checkout of the trial, not the hub:
#      with the tools on for that step and a cheap table through LAND_REACH, a
#      line that reads a file only the head has succeeds inside a tree git
#      accepts as a checkout (the residue guard's tracked tree), and the hub's
#      checkout never holds it
#  24  the derived mode is taken from the trial merge's tree alone: two heads
#      that each add a row to one testdata/mutants.json make the rows driver
#      print on standard error, and a landing with --mode left out still lands,
#      the log naming the derived mode
#  25  reach-checker-is-built-from-the-trial: with the tools on and a cheap
#      build seam, bin/ergo is built in the scratch checkout of the trial
#      before the first line, and the importer check runs that binary (it sees
#      a file only the head has), never the hub's bin/ergo
#  26  reach-skips-a-deleted-package: a head that deletes a package gets no
#      check line for it (the folder remains, without .ergo files), while the
#      package importing it at the trial is still checked
#  27  reach-known-needs-the-same-failure: a reach line red on the trial and
#      red at the base the same way (the same exit, every package the trial
#      names failed named at the base too) prints a KNOWN line and the
#      pre-check passes; a package failed in the trial alone is REFUSED as a
#      new failure
#  28  reach-kept-verdict-does-not-answer: a reach line that would take a kept
#      verdict for an answer is red in both arms (the reach lines run with the
#      law-verdict store off), so the base rerun of a red trial line is a run
#      made the same way as the trial's, never a replay; the pre-check passes
#      with one KNOWN line and no REFUSED
#  29  agree-trigger-on-compiler/check: a docs-only head lands without nb2agree
#      or nb2fixpoint; heads touching compiler/check, compiler/eval,
#      compiler/nativert, compiler/objfmt, or compiler/nativeabi each trigger
#      nb2agree and nb2fixpoint
#  30  concurrent-fast-forward-during-land_base: a concurrent fast-forward of
#      origin/main during land_base (and before resume after kill at origin)
#      advances hub, base and ledger cleanly; a non-fast-forward history rewrite
#      of origin/main still refuses
#  31  land.sh derived is the one truth of the derived set: with no PATHs it
#      prints the canonical globs, each wired in .gitattributes to the derived
#      merge driver; with PATHs it exits 0 only when every one is derived
#  32  two heads that both conflict in internal/linked/** pass the pre-check
#      together, the trial holding one coherent side (never a mix of hunks of
#      the two sides); the second head does not wait for the next landing
#  33  reach makes the derived files again before it builds the trial's checker:
#      with the tools on and a stand-in generator, a trial diff that touches an
#      input of the linked compiler regenerates in the scratch tree first, and
#      LAND_TOOLS=skip runs neither the generator nor a build
#  34  generated surfaces are derived and made again: two sibling heads, one
#      editing a contract and one touching the generated surface beside it, land
#      with the surface written again from the merged contract (a stand-in names
#      itself), land.sh derived knows a generated folder and its marker, and a
#      group touching no module that holds a marker writes none
#  35  preflight: the group's trial merge, candidate steps, Light verify and
#      Done run in a scratch lane and claim nothing: no lease, no landing log
#      or state, and origin, hub and base stay where they were
#  36  preflight keeps going and keeps its lane on a red: a Done that fails
#      hides no Done after it (each runs in the lane with LANE and
#      VERIFY_STOP=0 exported), the summary names its branch, and the lane's
#      written file survives for attribution; nothing claims or moves a ref
#  37  preflight runs the candidate's regeneration on the trial tree: a head
#      that changes std gets the std snapshot's command run in the lane before
#      the Dones, the file it writes is in the trial lane and never in the hub
#  38  preflight names every source conflict in one pass (heads 1 and 3
#      conflict on different files) and runs its Dones up to
#      LAND_PREFLIGHT_JOBS at once, printing them in input order and still
#      recording a red one
#  39  a head that changes std/native.externs runs the native row check in
#      the candidate; a docs-only head runs none
#  40  reach-a-killed-run-is-refused: a reach line killed in the trial (exit
#      137) is REFUSED as killed, never KNOWN, whatever the base does
#  41  unreachable-ratchet-counts-calls-not-text: a head that adds the text
#      Unreachable( only in a comment and in strings (plain, raw,
#      interpolated) adds no call and passes the pre-check
#  42  std-law-ledger-gates-a-runners-only-merge: a head that edits only
#      internal/lawledger/testdata/runners.txt skips the law ledger pre-check
#      when reach is off (LAND_REACH=true), since the trial is not regenerated
#      and the candidate judges the same ledger; reach on names TestStdLawLedger;
#      pre-flight and run judge it under LAND_STD_CHECKS=after; a red check
#      refuses the landing and moves nothing; a docs-only head skips it
#  43  light-verify-runs-in-boxes: for seeded draws of caller lines (green; red
#      with an exit) the landing with LAND_VERIFY_BOXES=3, against a stand-in
#      instabox (testdata/instabox.sh) that fails creates, fetches and jobs as
#      drawn (a job also by a failed toolchain download), prints the verdict and DONE lines of the same landing without it
#      (the sequential run, the reference model, which calls no instabox);
#      every line ran to an exit once; each box failure is one BOX-RETRY line,
#      never a verdict; nb2fixpoint's box is made large; no box and no scratch
#      ref are left (DRY_BOX_SEEDS picks the seeds: 1 to 6)
#  44  native-only-packages-are-checked-in-the-verify: a head that touches an
#      extern c package: with the tools on, no reach line names it to bin/ergo;
#      the Light verify's one line checks it and its importers, and that line
#      red lands nothing; a head that touches none has no such line
#  45  reach-off-and-single-cli-build: with reach off (LAND_REACH=true or
#      LAND_REACH_CHECKS=off), a bump head editing compiler/syntax generates
#      and builds nothing before the candidate, runs scripts/linked before
#      bodies_make and again after stdsnap_make, runs scripts/build-ergo.sh
#      once after stdsnap_make, falls back to scripts/linked -bootstrap when
#      asked, and lands stale internal/linked fresh via the candidate's
#      regenerate commit; with reach on, the trial regeneration still runs
#
# By default the derived-file tools and Go checks are logged, not run
# (LAND_TOOLS=skip); --tools runs them for real in cases 1, 2 and 13 (the
# deep runner's: four regenerations of the whole tree). The scratch origin is the
# lane's HEAD. The run refuses to start when the hub's origin is not a path
# under its own temporary directory, so it can never push to a real remote.
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
LAND=$ROOT/scripts/land/land.sh
tools=skip
if [ "${1:-}" = --tools ]; then
  tools=run
  shift
fi
cases=${*:-1 2 3 4 5 6 7 8 9 10 11 12 14 15 16 18 19 20 21 22 23 24 25 26 27 28 29 30 31 32 33 34 35 36 37 38 39 40 41 42 43 44 45}
[ "$tools" = skip ] || [ "$#" -gt 0 ] || cases="1 2 13"

T=$(mktemp -d "${TMPDIR:-/tmp}/land-dry.XXXXXX") || exit 2
setup_fail() {
  echo "dry: setup failed: $*; scratch kept at $T" >&2
  exit 2
}

export GIT_AUTHOR_NAME=land-dry GIT_AUTHOR_EMAIL=land-dry@localhost
export GIT_COMMITTER_NAME=land-dry GIT_COMMITTER_EMAIL=land-dry@localhost
src=$(git -C "$ROOT" rev-parse HEAD) || setup_fail "no HEAD in $ROOT"
git clone -q --bare --shared --no-tags "$ROOT" "$T/origin.git" || setup_fail 'clone origin'
git -C "$T/origin.git" update-ref refs/heads/main "$src" || setup_fail 'origin main'
git -C "$T/origin.git" config core.logAllRefUpdates always
git clone -q --shared --branch main "$T/origin.git" "$T/hub" || setup_fail 'clone hub'
git clone -q --shared --branch main "$T/hub" "$T/base" || setup_fail 'clone base'
git clone -q --shared --branch main "$T/base" "$T/lane" || setup_fail 'clone lane'
url=$(git -C "$T/hub" remote get-url origin)
case $url in
  "$T"/?*) ;;
  *) echo "dry: refused: the hub's origin $url is not under $T" >&2; exit 2 ;;
esac
orchestrate project-set --store "$T/ledger.db" --json --actor land-dry --command-id project-1 \
  --key ergo --remote "$T/origin.git" >/dev/null || setup_fail 'ledger store'

export LAND_DRY_ROOT="$T" LAND_HUB="$T/hub" LAND_BASE="$T/base" LAND_LANE="$T/lane"
export LAND_LOG_DIR="$T/logs" LAND_STATE_DIR="$T/logs" LAND_LOCK="$T/land.lock" LAND_ORIGIN=origin
export LAND_STORE="$T/ledger.db" LAND_REPO=ergo LAND_RUN=dry LAND_ACTOR=lander
export LAND_BRANCH_PREFIX=land/ LAND_TOOLS="$tools" LAND_AFTER=
[ "$tools" = run ] || export LAND_MEMORY_MAX=
unset LAND_KILL_AT

main_of() { git -C "$T/hub" rev-parse refs/heads/main; }
origin_of() { git -C "$T/origin.git" rev-parse refs/heads/main; }
three() { echo "$(origin_of) $(main_of) $(git -C "$T/base" rev-parse HEAD)"; }
lease_open() {
  orchestrate query --store "$T/ledger.db" --json \
    --sql "select lease_actor from run_meta where repo = 'ergo' and run = 'dry'" | grep -q CellText
}
lane_clean() { [ -z "$(git -C "$T/lane" status --porcelain)" ]; }
ledger_head() {
  orchestrate run-summary --store "$T/ledger.db" --json --repo ergo --run dry |
    sed -n 's/.*"mainHead":{"_tag":"Some","value":"\([^"]*\)".*/\1/p'
}

# advance COMMIT [unrecorded]: main moves to COMMIT in the hub, origin and
# base, as a landing before this one moved it; the ledger records it unless
# the landing is one the ledger missed.
advance() {
  from=$(main_of)
  git -C "$T/hub" merge -q --ff-only "$1" && git -C "$T/hub" push -q origin main &&
    git -C "$T/base" fetch -q "$T/hub" main && git -C "$T/base" merge -q --ff-only FETCH_HEAD || return 1
  [ "${2:-}" != unrecorded ] || return 0
  orchestrate landing-begin --store "$T/ledger.db" --json --actor land-dry --command-id "advance-$1" --repo ergo \
    --run dry --expected-head "$from" --lifetime-seconds 600 >/dev/null &&
    orchestrate landing-end --store "$T/ledger.db" --json --actor land-dry --command-id "advance-end-$1" --repo ergo \
      --run dry --new-head "$1" >/dev/null
}

# landed_once checks that origin, hub and base are one hash, not $1, and
# the lease is ended; it prints the hash.
landed_once() {
  set -- "$1" $(three)
  [ "$2" = "$3" ] && [ "$3" = "$4" ] || { echo "origin, hub and base differ: $2 $3 $4"; return 1; }
  [ "$2" != "$1" ] || { echo "main did not move from $1"; return 1; }
  ! lease_open || { echo "the lease is still open"; return 1; }
  echo "$2"
}

# mkhead NAME PARENT [PATH TEXT]...: a commit on PARENT whose files PATH
# hold TEXT, as the hub's branch NAME; prints its hash.
mkhead() {
  name=$1
  parent=$2
  shift 2
  idx=$T/index.$name
  GIT_INDEX_FILE=$idx git -C "$T/hub" read-tree "$parent" || return 1
  while [ "$#" -ge 2 ]; do
    blob=$(printf '%s\n' "$2" | git -C "$T/hub" hash-object -w --stdin) || return 1
    GIT_INDEX_FILE=$idx git -C "$T/hub" update-index --add --cacheinfo "100644,$blob,$1" || return 1
    shift 2
  done
  tree=$(GIT_INDEX_FILE=$idx git -C "$T/hub" write-tree) || return 1
  c=$(git -C "$T/hub" commit-tree "$tree" -p "$parent" -m "dry: $name") || return 1
  git -C "$T/hub" update-ref "refs/heads/$name" "$c" || return 1
  echo "$c"
}

# mkhead_edit NAME PARENT PATH...: like mkhead, for a commit on PARENT whose
# files PATH hold their PARENT content with one marker line appended; prints
# its hash. It keeps a tree buildable where mkhead's replacement text would
# not: land.sh builds scripts/land/changed from main before it merges.
mkhead_edit() {
  name=$1
  parent=$2
  shift 2
  idx=$T/index.$name
  GIT_INDEX_FILE=$idx git -C "$T/hub" read-tree "$parent" || return 1
  for f in "$@"; do
    text=$(git -C "$T/hub" show "$parent:$f") || return 1
    blob=$(printf '%s\n%s\n' "$text" "// dry: $name" | git -C "$T/hub" hash-object -w --stdin) || return 1
    GIT_INDEX_FILE=$idx git -C "$T/hub" update-index --add --cacheinfo "100644,$blob,$f" || return 1
  done
  tree=$(GIT_INDEX_FILE=$idx git -C "$T/hub" write-tree) || return 1
  c=$(git -C "$T/hub" commit-tree "$tree" -p "$parent" -m "dry: $name") || return 1
  git -C "$T/hub" update-ref "refs/heads/$name" "$c" || return 1
  echo "$c"
}

# mkhead_rm NAME PARENT PATH...: a commit on PARENT deleting PATH, as the
# hub's branch NAME; prints its hash.
mkhead_rm() {
  name=$1
  parent=$2
  shift 2
  idx=$T/index.$name
  GIT_INDEX_FILE=$idx git -C "$T/hub" read-tree "$parent" || return 1
  GIT_INDEX_FILE=$idx git -C "$T/hub" update-index --force-remove -- "$@" || return 1
  tree=$(GIT_INDEX_FILE=$idx git -C "$T/hub" write-tree) || return 1
  c=$(git -C "$T/hub" commit-tree "$tree" -p "$parent" -m "dry: $name") || return 1
  git -C "$T/hub" update-ref "refs/heads/$name" "$c" || return 1
  echo "$c"
}

fails=0
report() {
  if [ "$2" = ok ]; then
    echo "ok $1 $3"
  else
    echo "FAIL $1 $3"
    fails=$((fails + 1))
  fi
}

case1() {
  before=$(main_of)
  h=$(mkhead dry-1 "$before") || { report 1 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d1 --mode ordinary --head "dry-1=$h" 2>&1)
  [ $? = 0 ] || { report 1 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 1 fail "$got"; return; }
  [ "$(git -C "$T/hub" rev-parse "$got^2" 2>/dev/null)" = "$h" ] ||
    [ "$(git -C "$T/hub" rev-parse "$got^^2" 2>/dev/null)" = "$h" ] || { report 1 fail "main $got does not merge $h"; return; }
  grep -q '^LANDED main' "$T/logs/gd1.log" && grep -q '^DONE OK' "$T/logs/gd1.log" || { report 1 fail 'no LANDED or DONE OK in the log'; return; }
  report 1 ok "ordinary no-op head landed: origin = hub = base = $(echo "$got" | cut -c1-9)"
}

case2() {
  before=$(main_of)
  h=$(mkhead dry-2 "$before") || { report 2 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d2 --mode bump --head "dry-2=$h" --verify 'touch "$LAND_DRY_ROOT/verified-2"' 2>&1)
  [ $? = 0 ] || { report 2 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 2 fail "$got"; return; }
  [ -f "$T/verified-2" ] || { report 2 fail 'the Light verify did not run'; return; }
  grep -q '^== LIGHT VERIFY (1)' "$T/logs/gd2.log" || { report 2 fail 'no LIGHT VERIFY line'; return; }
  report 2 ok "bump no-op head landed after its Light verify: $(echo "$got" | cut -c1-9)"
}

case3() {
  before=$(three)
  h=$(mkhead dry-3 "$(main_of)") || { report 3 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d3 --mode ordinary --head "dry-3=$h" --verify 'false' 2>&1)
  [ $? != 0 ] || { report 3 fail "a red Light verify landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 3 fail "the hashes moved: $before -> $(three)"; return; }
  ! lease_open || { report 3 fail 'the lease is open'; return; }
  lane_clean || { report 3 fail 'the batch lane is dirty'; return; }
  st=$(sh "$LAND" status) && [ "$st" = "no landing begun" ] || { report 3 fail "status: $st"; return; }
  grep -q '^VERIFY FAILED' "$T/logs/gd3.log" && grep -q '^DONE FAILED' "$T/logs/gd3.log" || { report 3 fail 'no VERIFY FAILED or DONE FAILED in the log'; return; }
  report 3 ok "red Light verify landed nothing; lease ended, batch lane clean"
}

case4() {
  before=$(main_of)
  readme=$(git -C "$T/hub" rev-parse "$before:README.md")
  h=$(mkhead dry-4a "$before") || { report 4 fail 'mkhead'; return; }
  LAND_KILL_AT=regenerated sh "$LAND" run --group d4a --mode ordinary --head "dry-4a=$h" >/dev/null 2>&1
  r=$?
  [ "$r" = 137 ] || { report 4 fail "the kill at regenerated gave exit $r"; return; }
  st=$(sh "$LAND" status)
  [ $? = 3 ] && case $st in *"no live process"*) true ;; *) false ;; esac || { report 4 fail "status after the kill: $st"; return; }
  out=$(sh "$LAND" run --group d4z --mode ordinary --head "dry-4a=$h" 2>&1)
  [ $? = 3 ] || { report 4 fail "a new landing over the dead one was not refused: $out"; return; }
  # What a killed tool leaves: an edited tracked file and a new one.
  echo 'killed mid-write' >>"$T/lane/README.md"
  echo 'killed mid-write' >"$T/lane/dry-junk"
  out=$(sh "$LAND" resume 2>&1)
  [ $? = 0 ] || { report 4 fail "resume after the kill at regenerated: $out"; return; }
  got=$(landed_once "$before") || { report 4 fail "$got"; return; }
  [ "$(git -C "$T/hub" rev-parse "$got:README.md")" = "$readme" ] || { report 4 fail 'the restart landed the killed tool'"'"'s edit'; return; }
  ! git -C "$T/hub" cat-file -e "$got:dry-junk" 2>/dev/null || { report 4 fail 'the restart landed the killed tool'"'"'s file'; return; }
  lane_clean || { report 4 fail 'the batch lane is dirty after the restart'; return; }

  before=$got
  h=$(mkhead dry-4b "$before") || { report 4 fail 'mkhead'; return; }
  LAND_KILL_AT=origin sh "$LAND" run --group d4b --mode ordinary --head "dry-4b=$h" >/dev/null 2>&1
  r=$?
  [ "$r" = 137 ] || { report 4 fail "the kill at origin gave exit $r"; return; }
  pushed=$(origin_of)
  [ "$pushed" != "$before" ] || { report 4 fail 'the kill at origin came before the push'; return; }
  n=$(git -C "$T/origin.git" reflog show --format=%H refs/heads/main | wc -l)
  sh "$LAND" status >/dev/null
  [ $? = 3 ] || { report 4 fail 'status did not see the dead landing after the push'; return; }
  out=$(sh "$LAND" resume 2>&1)
  [ $? = 0 ] || { report 4 fail "resume after the kill at origin: $out"; return; }
  got=$(landed_once "$before") || { report 4 fail "$got"; return; }
  [ "$got" = "$pushed" ] || { report 4 fail "origin moved again after the kill: $pushed -> $got"; return; }
  [ "$(git -C "$T/origin.git" reflog show --format=%H refs/heads/main | wc -l)" = "$n" ] || { report 4 fail 'origin was pushed again'; return; }
  report 4 ok "killed landings detected; one restarted from a clean lane and landed once, one recognised as landed"
}

case5() {
  before=$(main_of)
  set -- internal/linked/code/code.go std/ergo.laws internal/stage0front/stdsnap/std.snap \
    internal/stage0front/stdsnap_gen.go runtime/v1/files_gen.go
  # Both sides change every derived file, but by a marker line rather than by
  # text that would leave the tree unbuildable: land.sh builds its changed
  # tool from main before it merges, so main stays a tree a landing can start
  # from.
  m=$(mkhead dry-5-main "$before" README.md main-side) || { report 5 fail 'mkhead main'; return; }
  m=$(mkhead_edit dry-5-main2 "$m" "$@") || { report 5 fail 'mkhead main derived'; return; }
  x=$(mkhead_edit dry-5-derived "$before" "$@") || { report 5 fail 'mkhead derived'; return; }
  y=$(mkhead dry-5-source "$before" README.md head-side) || { report 5 fail 'mkhead source'; return; }
  # main moves to m, as a landing before this one moved it.
  git -C "$T/hub" merge -q --ff-only "$m" && git -C "$T/hub" push -q origin main &&
    git -C "$T/base" fetch -q "$T/hub" main && git -C "$T/base" merge -q --ff-only FETCH_HEAD &&
    orchestrate landing-begin --store "$T/ledger.db" --json --actor land-dry --command-id dry-5-begin --repo ergo \
      --run dry --expected-head "$before" --lifetime-seconds 600 >/dev/null &&
    orchestrate landing-end --store "$T/ledger.db" --json --actor land-dry --command-id dry-5-end --repo ergo \
      --run dry --new-head "$m" >/dev/null || { report 5 fail 'moving main'; return; }
  pre=$(sh "$LAND" precheck --head "dry-5-source=$y" --head "dry-5-derived=$x" 2>&1)
  [ $? = 1 ] || { report 5 fail "the pre-check held nothing: $pre"; return; }
  printf '%s\n' "$pre" | grep -q "^HOLD dry-5-source $y: conflict with main in source: README.md $" ||
    { report 5 fail "the source conflict is not held naming README.md: $pre"; return; }
  printf '%s\n' "$pre" | grep -q "^OK dry-5-derived $x (ours)$" || { report 5 fail "the derived-only conflict was held: $pre"; return; }
  # The head changes the std snapshot and a linked package the generator
  # imports: inputs of the linked compiler, so the lander reads bump from the
  # diff and no --mode is stated.
  out=$(sh "$LAND" run --group d5 --head "dry-5-derived=$x" 2>&1)
  [ $? = 0 ] || { report 5 fail "the derived-only head did not land: $out"; return; }
  got=$(landed_once "$m") || { report 5 fail "$got"; return; }
  # The trial took one coherent side of each derived file (main's), never a
  # mix of the two sides' hunks; the tools are logged, not run, so nothing
  # made them again from the merged inputs.
  for f in "$@"; do
    [ "$(git -C "$T/hub" rev-parse "$got:$f")" = "$(git -C "$T/hub" rev-parse "$m:$f")" ] ||
      { report 5 fail "$f did not keep one coherent side (main's)"; return; }
  done
  report 5 ok "derived-only conflict passed the pre-check on one coherent side and landed; source conflict held naming README.md"
}

# case6's hook records its hash, then waits for release.fifo and fails: the
# landing must end before the hook does. Every writer of after.fifo (the
# lander, the detached hook and its wrapper) has closed it once the reader
# ends, so the reader's end is the hook's end, its line in after.log written.
# release lets case6's hook end; a hook that never started leaves no reader,
# so the write stops after a minute instead of hanging the run.
release() { timeout 60 sh -c 'echo go >"$1"' release "$T/release.fifo"; }

case6() {
  before=$(main_of)
  h=$(mkhead dry-6 "$before") || { report 6 fail 'mkhead'; return; }
  mkfifo "$T/after.fifo" "$T/release.fifo" || { report 6 fail 'mkfifo'; return; }
  printf '%s\n' 'printf "%s\n" "$1" >>"$(dirname "$0")/after.calls"' 'read -r _ <"$(dirname "$0")/release.fifo"' 'exit 3' >"$T/hook.sh"
  timeout 300 cat "$T/after.fifo" >/dev/null &
  reader=$!
  out=$(LAND_AFTER="sh $T/hook.sh" timeout 300 sh "$LAND" run --group d6 --mode ordinary --head "dry-6=$h" 2>&1 7>"$T/after.fifo")
  r=$?
  [ "$r" = 0 ] || { release; report 6 fail "land exit $r while its hook ran: $out"; return; }
  got=$(landed_once "$before") || { release; report 6 fail "$got"; return; }
  grep -q '^DONE OK' "$T/logs/gd6.log" || { release; report 6 fail 'no DONE OK in the log'; return; }
  release
  wait "$reader" || { report 6 fail 'the hook did not end'; return; }
  [ "$(cat "$T/after.calls" 2>/dev/null)" = "$got" ] || { report 6 fail "the hook's calls: $(cat "$T/after.calls" 2>/dev/null | tr '\n' ' '), want $got once"; return; }
  grep -q "^[0-9TZ:-]* end gd6 $got: exit 3$" "$T/logs/after.log" || { report 6 fail "after.log: $(cat "$T/logs/after.log")"; return; }
  report 6 ok "the hook ran once with $(echo "$got" | cut -c1-9) after DONE OK; its exit 3 is in after.log only"
}

case7() {
  pb=compiler/nativert/prebuilt_linux_amd64.ergo
  in=compiler/nativert/ergo_std.c
  before=$(main_of)
  m=$(mkhead dry-7-main "$before" "$pb" main-side) || { report 7 fail 'mkhead main'; return; }
  x=$(mkhead dry-7-head "$before" "$pb" head-side "$in" dry-7-input) || { report 7 fail 'mkhead head'; return; }
  advance "$m" || { report 7 fail 'moving main'; return; }
  pre=$(sh "$LAND" precheck --head "dry-7-head=$x" 2>&1)
  printf '%s\n' "$pre" | grep -q "^OK dry-7-head $x (ours)$" || { report 7 fail "a conflict in the prebuilt runtime alone was held: $pre"; return; }
  # The head changes a C source and the prebuilt runtime under compiler/, which
  # the linked generator reads: the lander derives a bump, no --mode stated.
  out=$(sh "$LAND" run --group d7 --head "dry-7-head=$x" 2>&1)
  [ $? = 0 ] || { report 7 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$m") || { report 7 fail "$got"; return; }
  grep -qx '== sh compiler/nativert/prebuilt.sh' "$T/logs/gd7.log" &&
    grep -qx '== sh compiler/nativert/prebuilt.sh --check' "$T/logs/gd7.log" ||
    { report 7 fail 'the landing did not make the prebuilt runtime again'; return; }
  y=$(mkhead dry-7-same "$got") || { report 7 fail 'mkhead same'; return; }
  out=$(sh "$LAND" run --group d7s --mode ordinary --head "dry-7-same=$y" 2>&1)
  [ $? = 0 ] || { report 7 fail "land exit nonzero with no input changed: $out"; return; }
  got=$(landed_once "$got") || { report 7 fail "$got"; return; }
  ! grep -q 'compiler/nativert/prebuilt.sh' "$T/logs/gd7s.log" || { report 7 fail 'made the prebuilt runtime with no input changed'; return; }
  b=$(three)
  z=$(mkhead dry-7-check "$got" "$in" dry-7-input-2) || { report 7 fail 'mkhead check'; return; }
  out=$(LAND_PREBUILT=check sh "$LAND" run --group d7c --head "dry-7-check=$z" 2>&1)
  [ $? != 0 ] || { report 7 fail "a host that cannot generate landed changed inputs: $out"; return; }
  [ "$(three)" = "$b" ] || { report 7 fail "the hashes moved: $b -> $(three)"; return; }
  grep -q "^PREBUILT FAILED: LAND_PREBUILT=check .*$in" "$T/logs/gd7c.log" && grep -q '^DONE FAILED' "$T/logs/gd7c.log" ||
    { report 7 fail 'no PREBUILT FAILED line naming the input, or no DONE FAILED'; return; }
  report 7 ok "the prebuilt runtime is derived: made again when its inputs changed, not otherwise; LAND_PREBUILT=check fails"
}

case8() {
  before=$(main_of)
  h=$(mkhead dry-8a "$before") || { report 8 fail 'mkhead'; return; }
  out=$(LAND_VERIFY_TIMEOUT=1000 sh "$LAND" run --group d8a --mode ordinary --head "dry-8a=$h" \
    --verify true --verify true --verify true --verify true --verify true 2>&1)
  [ $? = 0 ] || { report 8 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 8 fail "$got"; return; }
  s=$(sed -n 's/^LEASE gd8a \([0-9]*\) s .*/\1/p' "$T/logs/gd8a.log")
  [ -n "$s" ] && [ "$s" -ge 5000 ] || { report 8 fail "the default lease (${s:-no LEASE line}) is shorter than five lines of 1000 s"; return; }

  before=$got
  h=$(mkhead dry-8b "$before") || { report 8 fail 'mkhead'; return; }
  steal="orchestrate landing-end --store \"\$LAND_STORE\" --json --actor \"\$LAND_ACTOR\" --command-id dry-8-steal --repo ergo --run dry --new-head $before >/dev/null"
  out=$(sh "$LAND" run --group d8b --mode ordinary --head "dry-8b=$h" --verify "$steal" 2>&1)
  [ $? != 0 ] || { report 8 fail "a landing whose ledger head did not move exited 0: $out"; return; }
  set -- $(three)
  [ "$1" = "$2" ] && [ "$2" = "$3" ] && [ "$1" != "$before" ] || { report 8 fail "the head did not land: $*"; return; }
  got=$1
  [ "$(ledger_head)" = "$before" ] || { report 8 fail "the ledger moved after all: $(ledger_head)"; return; }
  grep -q '^DONE OK (LEDGER NOT MOVED: ' "$T/logs/gd8b.log" || { report 8 fail 'no DONE OK (LEDGER NOT MOVED line'; return; }
  grep -q "land.sh observe --group d8b --head $got$" "$T/logs/gd8b.log" || { report 8 fail 'no repair command'; return; }
  out=$(sh "$LAND" observe --group d8b --head "$got" 2>&1) || { report 8 fail "observe: $out"; return; }
  [ "$(ledger_head)" = "$got" ] || { report 8 fail "observe left the ledger at $(ledger_head)"; return; }

  n=$(mkhead dry-8c "$got") || { report 8 fail 'mkhead'; return; }
  advance "$n" unrecorded || { report 8 fail 'moving main'; return; }
  h=$(mkhead dry-8d "$n") || { report 8 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d8d --mode ordinary --head "dry-8d=$h" 2>&1)
  [ $? != 0 ] || { report 8 fail "a start on a stale ledger began: $out"; return; }
  for want in "the ledger's head $got" "the hub's main $n" "origin's main $n" "land.sh observe --group d8d --head $n"; do
    printf '%s\n' "$out" | grep -qF "$want" || { report 8 fail "the StaleHead refusal does not say '$want': $out"; return; }
  done
  out=$(sh "$LAND" observe --group d8d --head "$n" 2>&1) || { report 8 fail "observe: $out"; return; }
  out=$(sh "$LAND" run --group d8e --mode ordinary --head "dry-8d=$h" 2>&1)
  [ $? = 0 ] || { report 8 fail "land after observe: $out"; return; }
  got=$(landed_once "$n") || { report 8 fail "$got"; return; }
  report 8 ok "lease ${s} s for five lines of 1000 s; a ledger left behind is said, exits non-zero and observe repairs it; StaleHead names the heads"
}

case9() {
  before=$(main_of)
  # A std file: a source change the lander's nb2agree line reads, and not a
  # linked-generator input, so the landing stays ordinary.
  h=$(mkhead dry-9 "$before" std/dry-9/dry-9.txt dry-9) || { report 9 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d9 --mode ordinary --head "dry-9=$h" --verify 'echo dry-9 caller line' 2>&1)
  [ $? = 0 ] || { report 9 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 9 fail "$got"; return; }
  log=$T/logs/gd9.log
  caller=$(grep -n -F -x -- '-- echo dry-9 caller line' "$log" | head -n 1 | cut -d: -f1)
  [ -n "$caller" ] || { report 9 fail "the caller's line is not in the log"; return; }
  for c in '-- Unreachable ratchet' 'WrittenFormsRoundTrip' 'bin/ergo-self fmt --check' \
    '-- the std checks' 'TestStdCoverageIsTotal' 'TestExternArgumentClauses' \
    'bin/ergo-self check ./std/...' '-- the sealing check' \
    'TestSealingIsTheVisibilityRule' 'bin/ergo-self verify hygiene' 'go run ./scripts/residue'; do
    n=$(grep -n -F -- "$c" "$log" | head -n 1 | cut -d: -f1)
    [ -n "$n" ] && [ "$n" -lt "$caller" ] || { report 9 fail "'$c' is not before the caller's lines"; return; }
  done
  n=$(grep -n -F -- 'nb2agree' "$log" | head -n 1 | cut -d: -f1)
  [ -n "$n" ] && [ "$n" -gt "$caller" ] || { report 9 fail "nb2agree is not after the caller's lines"; return; }
  f=$(grep -n -F -- 'nb2fixpoint' "$log" | head -n 1 | cut -d: -f1)
  [ -n "$f" ] && [ "$f" -gt "$n" ] || { report 9 fail "nb2fixpoint is not after nb2agree"; return; }
  report 9 ok "ratchet, format fixpoint, the std line naming the surface enumerations, the sealing check, the hygiene rules and residue before the caller's lines; nb2agree after them, nb2fixpoint last"
}

case10() {
  before=$(three)
  h=$(mkhead dry-10 "$(main_of)") || { report 10 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d10 --mode ordinary --head "dry-10=$h" \
    --verify false --verify 'touch "$LAND_DRY_ROOT/ran-10"' --verify 'exit 3' 2>&1)
  [ $? != 0 ] || { report 10 fail "red lines landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 10 fail "the hashes moved: $before -> $(three)"; return; }
  [ -f "$T/ran-10" ] || { report 10 fail 'the line after a failed one did not run'; return; }
  log=$T/logs/gd10.log
  grep -q '^VERIFY FAILED: 2 of [0-9]* lines:$' "$log" && grep -qx '  exit 1: false' "$log" && grep -qx '  exit 3: exit 3' "$log" ||
    { report 10 fail 'the end does not name both failed lines'; return; }
  grep -q '^DONE FAILED' "$log" || { report 10 fail 'no DONE FAILED'; return; }
  lane_clean || { report 10 fail 'the batch lane is dirty'; return; }
  out=$(LAND_VERIFY_STOP=1 sh "$LAND" run --group d10s --mode ordinary --head "dry-10=$h" \
    --verify false --verify 'touch "$LAND_DRY_ROOT/ran-10s"' 2>&1)
  [ $? != 0 ] || { report 10 fail "red lines landed: $out"; return; }
  [ ! -e "$T/ran-10s" ] || { report 10 fail 'LAND_VERIFY_STOP=1 ran a line after the failed one'; return; }
  report 10 ok "both failed lines named after every line ran; nothing landed; LAND_VERIFY_STOP=1 stops at the first"
}

case11() {
  before=$(main_of)
  new=$T/land-11.sh
  {
    i=0
    while [ "$i" -lt 600 ]; do
      echo "# dry-11: every offset of the old text moves ($i)"
      i=$((i + 1))
    done
    cat "$T/hub/scripts/land/land.sh"
    echo 'echo SELF-REPLACED-TAIL-RAN'
    echo 'exit 42'
  } >"$new"
  h=$(mkhead dry-11 "$before" scripts/land/land.sh "$(cat "$new")") || { report 11 fail 'mkhead'; return; }
  out=$(cd "$T/hub" && sh scripts/land/land.sh run --group d11 --mode ordinary --head "dry-11=$h" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 11 fail "land exit $r: $out"; return; }
  got=$(landed_once "$before") || { report 11 fail "$got"; return; }
  ! grep -q SELF-REPLACED "$T/logs/gd11.log" && ! printf '%s' "$out" | grep -q SELF-REPLACED ||
    { report 11 fail 'the lander ran text of the replaced script'; return; }
  [ "$(grep -c '^DONE OK' "$T/logs/gd11.log")" = 1 ] || { report 11 fail 'not one DONE OK in the log'; return; }
  cmp -s "$new" "$T/hub/scripts/land/land.sh" || { report 11 fail "the hub's land.sh is not the head's"; return; }
  report 11 ok "a landing that replaces the hub's land.sh it runs from finished once: $(echo "$got" | cut -c1-9)"
}

case12() {
  before=$(main_of)
  h=$(mkhead dry-12 "$before") || { report 12 fail 'mkhead'; return; }
  git -C "$T/hub" update-ref refs/heads/dry-12 "$before" || { report 12 fail 'hub branch'; return; }
  git clone -q --shared --no-checkout "$T/hub" "$T/dry-12" && git -C "$T/dry-12" checkout -q -b dry-12 "$h" ||
    { report 12 fail 'the branch lane'; return; }
  pre=$(sh "$LAND" precheck --head "dry-12=$h" 2>&1)
  [ $? = 1 ] || { report 12 fail "the pre-check held nothing: $pre"; return; }
  fix="git -C $T/hub fetch $T/dry-12 dry-12:dry-12"
  printf '%s\n' "$pre" | grep -qxF "HOLD dry-12 $h: the hub's dry-12 is at $before, not $h; fix: $fix" ||
    { report 12 fail "the HOLD line does not give the fix: $pre"; return; }
  $fix >/dev/null 2>&1 || { report 12 fail "the fix failed: $fix"; return; }
  pre=$(sh "$LAND" precheck --head "dry-12=$h" 2>&1) || { report 12 fail "held after the fix: $pre"; return; }
  report 12 ok "the HOLD line gives the fetch from the branch's lane, which clears it"
}

case14() {
  before=$(main_of)
  b=$(three)
  m=$(cd "$ROOT" && go run ./scripts/land/unreachable -C "$T/hub" "$before") || { report 14 fail 'unreachable-precheck: counting main'; return; }
  h=$(mkhead dry-14 "$before" compiler/dry14/dry14.ergo 'package dry14

func dry14() {
	Unreachable("dry-14")
}') || { report 14 fail 'unreachable-precheck: mkhead'; return; }
  line="REFUSED Unreachable ratchet: $((m + 1)) calls, at most $m: refused in precheck: nothing claimed"
  out=$(sh "$LAND" run --group d14 --mode ordinary --head "dry-14=$h" 2>&1)
  [ $? != 0 ] || { report 14 fail "unreachable-precheck: the head landed: $out"; return; }
  printf '%s\n' "$out" | grep -qxF "$line" || { report 14 fail "unreachable-precheck: no ratchet line: $out"; return; }
  for f in gd14.log gd14.state gd14.heads gd14.heads.in gd14.verify landing.state; do
    [ ! -e "$T/logs/$f" ] || { report 14 fail "unreachable-precheck: the refused landing left $f"; return; }
  done
  ! lease_open || { report 14 fail 'unreachable-precheck: the lease is open'; return; }
  [ "$(three)" = "$b" ] || { report 14 fail "unreachable-precheck: the hashes moved: $b -> $(three)"; return; }
  out=$(sh "$LAND" precheck --head "dry-14=$h" --head "dry-14-none=$h" 2>&1)
  [ $? != 0 ] || { report 14 fail "unreachable-precheck: the pre-check passed: $out"; return; }
  printf '%s\n' "$out" | grep -qxF "$line" && printf '%s\n' "$out" | grep -q "^HOLD dry-14-none $h" ||
    { report 14 fail "unreachable-precheck: the pre-check does not name the held head and the count in one run: $out"; return; }
  # A compiler/*.ergo file is a linked-generator input, so the override run
  # states no --mode and the lander derives a bump; the refusal above is still
  # the pre-check's, which runs before the mode gate.
  out=$(LAND_UNREACHABLE_MAX=$((m + 1)) sh "$LAND" run --group d14o --head "dry-14=$h" 2>&1)
  [ $? = 0 ] || { report 14 fail "unreachable-precheck: the override did not land: $out"; return; }
  got=$(landed_once "$before") || { report 14 fail "unreachable-precheck: $got"; return; }
  report 14 ok "unreachable-precheck: $((m + 1)) calls over main's $m refused before a group, log, state or lease, with the held head named in the same run; LAND_UNREACHABLE_MAX=$((m + 1)) landed $(echo "$got" | cut -c1-9)"
}

# unit_obj prints the prebuilt file's object line of ergo_profile.c at $1.
unit_obj() { git -C "$T/hub" show "$1:compiler/nativert/prebuilt_linux_amd64.ergo" | grep '^func prebuiltObjErgoProfile()'; }

case13() {
  [ "$tools" = run ] || { report 13 fail 'case 13 runs the real generator: dry.sh --tools 13'; return; }
  pb=compiler/nativert/prebuilt_linux_amd64.ergo
  in=compiler/nativert/ergo_profile.c
  before=$(main_of)
  text=$(git -C "$T/hub" show "$before:$in") || { report 13 fail "no $in"; return; }
  fn=$(mkhead dry-13-fn "$before" "$in" "$text
int ergo_dry13_probe(void) { return 13; }") || { report 13 fail 'mkhead fn'; return; }
  b=$(three)
  # The head changes compiler/nativert C sources, which the linked generator
  # reads: a bump read from the diff, no --mode stated.
  out=$(LAND_PREBUILT=check sh "$LAND" run --group d13c --head "dry-13-fn=$fn" 2>&1)
  [ $? != 0 ] || { report 13 fail "a host that cannot generate landed a changed input: $out"; return; }
  [ "$(three)" = "$b" ] || { report 13 fail "the hashes moved: $b -> $(three)"; return; }
  grep -q "^PREBUILT FAILED: LAND_PREBUILT=check .*inputs changed: .*$in" "$T/logs/gd13c.log" ||
    { report 13 fail 'no PREBUILT FAILED … inputs changed line'; return; }
  out=$(sh "$LAND" run --group d13 --head "dry-13-fn=$fn" 2>&1)
  [ $? = 0 ] || { report 13 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 13 fail "$got"; return; }
  grep -qx '== bounded sh compiler/nativert/prebuilt.sh' "$T/logs/gd13.log" || { report 13 fail 'the generator did not run'; return; }
  [ "$(unit_obj "$got")" != "$(unit_obj "$before")" ] || { report 13 fail "the unit's object did not change with a new function"; return; }
  git -C "$T/hub" show --name-only --format= "$got" | grep -qx "$pb" || { report 13 fail 'the prebuilt file is not in the regenerate commit'; return; }
  (cd "$T/lane" && git checkout -q --detach "$got" && sh compiler/nativert/prebuilt.sh --check) ||
    { report 13 fail "--check fails at the landed $got"; return; }
  before=$got
  text=$(git -C "$T/hub" show "$before:$in")
  cm=$(mkhead dry-13-comment "$before" "$in" "$text
/* dry-13: a comment the object does not hold */") || { report 13 fail 'mkhead comment'; return; }
  out=$(sh "$LAND" run --group d13m --head "dry-13-comment=$cm" 2>&1)
  [ $? = 0 ] || { report 13 fail "land exit nonzero (comment): $out"; return; }
  got=$(landed_once "$before") || { report 13 fail "$got"; return; }
  [ "$(unit_obj "$got")" = "$(unit_obj "$before")" ] || { report 13 fail "a comment changed the unit's object"; return; }
  (cd "$T/lane" && git checkout -q --detach "$got" && sh compiler/nativert/prebuilt.sh --check) ||
    { report 13 fail "--check fails at the landed $got"; return; }
  rest=$(git -C "$T/hub" diff -U0 "$before" "$got" -- "$pb" | grep -c '^[-+][^-+]')
  report 13 ok "the generator ran in the candidate: a new function changed the unit's object and the commit holds the file; a comment left the object equal ($rest changed lines of the file: the sources hash); LAND_PREBUILT=check landed nothing"
}

# case15 forces the interleaving of Landing 460 (2026-12-06T07:36Z): a
# process fetches into the base between the base step's fetch and its merge,
# so FETCH_HEAD names a commit other than the landed one. A wrapper on PATH
# runs the lander's own base fetch, then fetches a different branch into the
# base (a sibling of main, so a merge of FETCH_HEAD would fast-forward to it),
# and the landing must still end at the hash it landed. The order is forced;
# nothing races.
case15() {
  before=$(main_of)
  h=$(mkhead dry-15 "$before") || { report 15 fail 'mkhead'; return; }
  other=$(mkhead dry-15-other "$before") || { report 15 fail 'mkhead other'; return; }
  dir=$T/bin-15
  mkdir -p "$dir" || { report 15 fail 'mkdir'; return; }
  real=$(command -v git) || { report 15 fail 'no git'; return; }
  {
    printf '%s\n' '#!/bin/sh'
    printf '%s\n' "if [ \"\$1\" = -C ] && [ \"\$2\" = \"\$DRY15_BASE\" ] && [ \"\$3\" = fetch ]; then"
    printf '%s\n' "  '$real' \"\$@\" || exit \$?"
    printf '%s\n' "  '$real' -C \"\$DRY15_BASE\" fetch -q \"\$DRY15_HUB\" \"\$DRY15_OTHER\" || exit \$?"
    printf '%s\n' '  : >"$DRY15_FLAG"'
    printf '%s\n' '  exit 0'
    printf '%s\n' 'fi'
    printf '%s\n' "exec '$real' \"\$@\""
  } >"$dir/git" || { report 15 fail 'the git wrapper'; return; }
  chmod +x "$dir/git" || { report 15 fail 'chmod the git wrapper'; return; }
  out=$(PATH="$dir:$PATH" DRY15_BASE=$T/base DRY15_HUB=$T/hub DRY15_OTHER=dry-15-other \
    DRY15_FLAG=$T/base-fetched-15 sh "$LAND" run --group d15 --mode ordinary --head "dry-15=$h" 2>&1)
  [ $? = 0 ] || { report 15 fail "land exit nonzero: $out"; return; }
  [ -f "$T/base-fetched-15" ] || { report 15 fail 'the base fetch was not intercepted: FETCH_HEAD was never replaced'; return; }
  got=$(landed_once "$before") || { report 15 fail "$got"; return; }
  [ "$got" != "$other" ] || { report 15 fail 'the base took the commit a fetch left in FETCH_HEAD'; return; }
  grep -q '^LANDED main' "$T/logs/gd15.log" && grep -q '^DONE OK' "$T/logs/gd15.log" ||
    { report 15 fail 'no LANDED or DONE OK in the log'; return; }
  report 15 ok "a fetch into the base during its step replaced FETCH_HEAD; the landing ended LANDED with origin = hub = base = $(echo "$got" | cut -c1-9), not FETCH_HEAD"
}

# case16 names a residue command (LAND_RESIDUE): with -fix it writes a file
# (a fix) and exits 1, as residue -fix does when something is left; alone it
# exits as DRY16_RED says. A clean check lands the fix; a finding left lands
# nothing and is named at the end.
case16() {
  res=$T/residue-16
  {
    printf '%s\n' '#!/bin/sh'
    printf '%s\n' 'if [ "${1:-}" = -fix ]; then echo dry-16-fixed >dry-16-fixed; exit 1; fi'
    printf '%s\n' 'if [ -n "${DRY16_RED:-}" ]; then echo "residue: dry-16: a finding"; exit 1; fi'
    printf '%s\n' 'exit 0'
  } >"$res" || { report 16 fail 'the residue script'; return; }
  before=$(main_of)
  h=$(mkhead dry-16 "$before") || { report 16 fail 'mkhead'; return; }
  out=$(LAND_RESIDUE="sh $res" sh "$LAND" run --group d16 --mode ordinary --head "dry-16=$h" 2>&1)
  [ $? = 0 ] || { report 16 fail "a residue -fix exit 1 with a clean check did not land: $out"; return; }
  got=$(landed_once "$before") || { report 16 fail "$got"; return; }
  [ "$(git -C "$T/hub" show "$got:dry-16-fixed")" = dry-16-fixed ] || { report 16 fail 'the -fix pass'"'"'s fix is not in the landed commit'; return; }
  before=$(three)
  h=$(mkhead dry-16r "$(main_of)") || { report 16 fail 'mkhead'; return; }
  out=$(DRY16_RED=1 LAND_RESIDUE="sh $res" sh "$LAND" run --group d16r --mode ordinary --head "dry-16r=$h" \
    --verify 'touch "$LAND_DRY_ROOT/ran-16"' 2>&1)
  [ $? != 0 ] || { report 16 fail "a residue finding landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 16 fail "the hashes moved: $before -> $(three)"; return; }
  log=$T/logs/gd16r.log
  grep -qxF "  exit 1: sh $res" "$log" && grep -q '^DONE FAILED' "$log" ||
    { report 16 fail 'the end does not name the residue line, or no DONE FAILED'; return; }
  [ -f "$T/ran-16" ] || { report 16 fail 'the line after the residue line did not run'; return; }
  lane_clean || { report 16 fail 'the batch lane is dirty'; return; }
  report 16 ok "residue -fix's fix landed with its exit 1 recorded; a finding left after it landed nothing and was named"
}

case18() {
  # 18a: docs-only head skips bodies, stdsnap and dodfloor.
  before=$(main_of)
  h=$(mkhead dry-18d "$before" docs/dry-18.md 'dry 18 docs') || { report 18 fail 'mkhead 18d'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18d-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18d-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18d-dodfloor"' \
    sh "$LAND" run --group d18d --mode ordinary --head "dry-18d=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18d exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18d: $got"; return; }
  [ ! -e "$T/ran-18d-bodies" ] && [ ! -e "$T/ran-18d-stdsnap" ] && [ ! -e "$T/ran-18d-dodfloor" ] ||
    { report 18 fail 'docs-only head ran a gated regeneration'; return; }

  # 18b: modules-only head skips bodies, stdsnap and dodfloor.
  before=$got
  h=$(mkhead dry-18m "$before" modules/dry18/mod.ergo 'func Dry18Mod() Int { 1 }') || { report 18 fail 'mkhead 18m'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18m-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18m-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18m-dodfloor"' \
    sh "$LAND" run --group d18m --mode ordinary --head "dry-18m=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18m exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18m: $got"; return; }
  [ ! -e "$T/ran-18m-bodies" ] && [ ! -e "$T/ran-18m-stdsnap" ] && [ ! -e "$T/ran-18m-dodfloor" ] ||
    { report 18 fail 'modules-only head ran a gated regeneration'; return; }

  # 18c: std-touching head runs bodies and stdsnap.
  before=$got
  h=$(mkhead dry-18s "$before" std/dry18/dry18.ergo 'func Dry18Std() Int { 2 }') || { report 18 fail 'mkhead 18s'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18s-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18s-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18s-dodfloor"' \
    sh "$LAND" run --group d18s --mode ordinary --head "dry-18s=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18s exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18s: $got"; return; }
  [ -f "$T/ran-18s-bodies" ] && [ -f "$T/ran-18s-stdsnap" ] ||
    { report 18 fail 'std-touching head did not run both bodies and stdsnap'; return; }

  # 18d: compiler/**/*.ergo head runs dodfloor and skips bodies and stdsnap.
  before=$got
  h=$(mkhead dry-18c "$before" compiler/dry18/dry18.ergo 'func Dry18Comp() Int { 3 }') || { report 18 fail 'mkhead 18c'; return; }
  # A compiler/*.ergo head is an input of the linked compiler: a bump read
  # from the diff, so no --mode is stated and dodfloor still gates the change.
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18c-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18c-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18c-dodfloor"' \
    sh "$LAND" run --group d18c --head "dry-18c=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18c exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18c: $got"; return; }
  [ -f "$T/ran-18c-dodfloor" ] && [ ! -e "$T/ran-18c-bodies" ] && [ ! -e "$T/ran-18c-stdsnap" ] ||
    { report 18 fail 'compiler-only head did not run dodfloor alone'; return; }

  # 18e: Go-package closure head (scripts/exportgen) runs bodies only via go list -deps.
  before=$got
  h=$(mkhead dry-18e "$before" scripts/exportgen/dry18_probe.go 'package main
func dry18ExportProbe() {}') || { report 18 fail 'mkhead 18e'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18e-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18e-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18e-dodfloor"' \
    sh "$LAND" run --group d18e --mode ordinary --head "dry-18e=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18e exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18e: $got"; return; }
  [ -f "$T/ran-18e-bodies" ] && [ ! -e "$T/ran-18e-stdsnap" ] && [ ! -e "$T/ran-18e-dodfloor" ] ||
    { report 18 fail 'exportgen Go package head did not gate on go list closure (bodies only)'; return; }

  # 18f: Go-package closure head (scripts/stdlaws) runs stdsnap only via go list -deps.
  before=$got
  h=$(mkhead dry-18l "$before" scripts/stdlaws/dry18_probe.go 'package main
func dry18LawsProbe() {}') || { report 18 fail 'mkhead 18l'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18l-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18l-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18l-dodfloor"' \
    sh "$LAND" run --group d18l --mode ordinary --head "dry-18l=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18l exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18l: $got"; return; }
  [ -f "$T/ran-18l-stdsnap" ] && [ ! -e "$T/ran-18l-bodies" ] && [ ! -e "$T/ran-18l-dodfloor" ] ||
    { report 18 fail 'stdlaws Go package head did not gate on go list closure (stdsnap only)'; return; }

  # 18g: Go-package closure head (scripts/dodfloor/static) runs dodfloor only via go list -deps.
  before=$got
  h=$(mkhead dry-18f "$before" scripts/dodfloor/static/dry18_probe.go 'package static
func dry18DodProbe() {}') || { report 18 fail 'mkhead 18f'; return; }
  out=$(LAND_BODIES='touch "$LAND_DRY_ROOT/ran-18f-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-18f-stdsnap"' \
    LAND_DODFLOOR='touch "$LAND_DRY_ROOT/ran-18f-dodfloor"' \
    sh "$LAND" run --group d18f --mode ordinary --head "dry-18f=$h" 2>&1)
  [ $? = 0 ] || { report 18 fail "18f exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 18 fail "18f: $got"; return; }
  [ -f "$T/ran-18f-dodfloor" ] && [ ! -e "$T/ran-18f-bodies" ] && [ ! -e "$T/ran-18f-stdsnap" ] ||
    { report 18 fail 'dodfloor/static Go package head did not gate on go list closure (dodfloor only)'; return; }

  report 18 ok "docs/modules skip bodies+stdsnap+dodfloor; std runs bodies+stdsnap; compiler runs dodfloor; Go package closures gate each target independently"
}

case19() {
  # 19a: [good1, bad_verify, good2] under --drop-bad drops bad_verify, rebuilds
  # [good1, good2] cleanly from $P (never git revert), filters out bad_verify's
  # verify line, re-runs good1+good2 verify on the rebuilt tree, and lands [good1, good2].
  before=$(main_of)
  h1=$(mkhead dry-19-g1 "$before" docs/dry19-g1.md 'good1') || { report 19 fail 'mkhead g1'; return; }
  hb=$(mkhead dry-19-bad "$before" docs/dry19-bad.md 'bad') || { report 19 fail 'mkhead bad'; return; }
  h2=$(mkhead dry-19-g2 "$before" docs/dry19-g2.md 'good2') || { report 19 fail 'mkhead g2'; return; }
  v1='has_bad=no; [ ! -f docs/dry19-bad.md ] || has_bad=yes; echo "$has_bad $(git rev-parse HEAD)" >>"$LAND_DRY_ROOT/v19-g1.log"; test -f docs/dry19-g1.md'
  vb='echo ran >>"$LAND_DRY_ROOT/v19-bad.log"; false'
  v2='has_bad=no; [ ! -f docs/dry19-bad.md ] || has_bad=yes; echo "$has_bad $(git rev-parse HEAD)" >>"$LAND_DRY_ROOT/v19-g2.log"; test -f docs/dry19-g2.md'
  out=$(sh "$LAND" run --group d19a --mode ordinary --drop-bad \
    --head "dry-19-g1=$h1" --head "dry-19-bad=$hb" --head "dry-19-g2=$h2" \
    --verify-for dry-19-g1 "$v1" \
    --verify-for dry-19-bad "$vb" \
    --verify-for dry-19-g2 "$v2" 2>&1)
  [ $? = 0 ] || { report 19 fail "19a exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 19 fail "19a: $got"; return; }
  git -C "$T/hub" cat-file -e "$got:docs/dry19-g1.md" 2>/dev/null &&
    git -C "$T/hub" cat-file -e "$got:docs/dry19-g2.md" 2>/dev/null &&
    ! git -C "$T/hub" cat-file -e "$got:docs/dry19-bad.md" 2>/dev/null ||
    { report 19 fail '19a landed tree does not match [good1, good2]'; return; }
  git -C "$T/hub" merge-base --is-ancestor "$h1" "$got" &&
    git -C "$T/hub" merge-base --is-ancestor "$h2" "$got" &&
    ! git -C "$T/hub" merge-base --is-ancestor "$hb" "$got" ||
    { report 19 fail '19a history includes dropped head (must rebuild from clean $P, never revert)'; return; }
  grep -q "^DROPPED dry-19-bad $hb verify$" "$T/logs/gd19a.log" ||
    { report 19 fail '19a log lacks DROPPED dry-19-bad verify line'; return; }
  [ "$(wc -l <"$T/v19-g1.log" | tr -d ' ')" = 2 ] && [ "$(wc -l <"$T/v19-g2.log" | tr -d ' ')" = 2 ] &&
    [ "$(wc -l <"$T/v19-bad.log" | tr -d ' ')" = 1 ] ||
    { report 19 fail '19a verify counts wrong (expected g1=2, g2=2, bad=1)'; return; }
  tail -n 1 "$T/v19-g1.log" | grep -q '^no ' && tail -n 1 "$T/v19-g2.log" | grep -q '^no ' ||
    { report 19 fail '19a rebuilt verify did not run on tree without bad head'; return; }
  lane_clean || { report 19 fail '19a batch lane dirty'; return; }

  # 19b: conflict-drop: [cg1, conf, cg2] where conf conflicts with main in README.md.
  base19b=$got
  m19b=$(mkhead dry-19-main "$base19b" README.md 'main-19b') || { report 19 fail 'mkhead main 19b'; return; }
  cg1=$(mkhead dry-19-cg1 "$base19b" docs/dry19-cg1.md 'cg1') || { report 19 fail 'mkhead cg1'; return; }
  conf=$(mkhead dry-19-conf "$base19b" README.md 'conf-19b') || { report 19 fail 'mkhead conf'; return; }
  cg2=$(mkhead dry-19-cg2 "$base19b" docs/dry19-cg2.md 'cg2') || { report 19 fail 'mkhead cg2'; return; }
  advance "$m19b" || { report 19 fail 'advance 19b'; return; }
  out=$(sh "$LAND" run --group d19b --mode ordinary --drop-bad \
    --head "dry-19-cg1=$cg1" --head "dry-19-conf=$conf" --head "dry-19-cg2=$cg2" \
    --verify-for dry-19-cg1 'touch "$LAND_DRY_ROOT/v19-cg1-ran"' \
    --verify-for dry-19-conf 'touch "$LAND_DRY_ROOT/v19-conf-ran"; false' \
    --verify-for dry-19-cg2 'touch "$LAND_DRY_ROOT/v19-cg2-ran"' 2>&1)
  [ $? = 0 ] || { report 19 fail "19b exit nonzero: $out"; return; }
  got=$(landed_once "$m19b") || { report 19 fail "19b: $got"; return; }
  grep -q "^DROPPED dry-19-conf $conf conflict$" "$T/logs/gd19b.log" ||
    { report 19 fail '19b log lacks DROPPED dry-19-conf conflict line'; return; }
  [ -f "$T/v19-cg1-ran" ] && [ -f "$T/v19-cg2-ran" ] && [ ! -e "$T/v19-conf-ran" ] ||
    { report 19 fail '19b verify filtering failed for conflict-dropped head'; return; }
  git -C "$T/hub" merge-base --is-ancestor "$cg1" "$got" &&
    git -C "$T/hub" merge-base --is-ancestor "$cg2" "$got" &&
    ! git -C "$T/hub" merge-base --is-ancestor "$conf" "$got" ||
    { report 19 fail '19b landed history wrong'; return; }

  # 19c: global verify failure falls back to dropping last head of ACTIVE_HF.
  before=$got
  u1=$(mkhead dry-19-u1 "$before" docs/dry19-u1.md 'u1') || { report 19 fail 'mkhead u1'; return; }
  u2=$(mkhead dry-19-u2 "$before" docs/dry19-forbid.md 'forbid') || { report 19 fail 'mkhead u2'; return; }
  out=$(sh "$LAND" run --group d19c --mode ordinary --drop-bad \
    --head "dry-19-u1=$u1" --head "dry-19-u2=$u2" \
    --verify '! test -f docs/dry19-forbid.md' 2>&1)
  [ $? = 0 ] || { report 19 fail "19c exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 19 fail "19c: $got"; return; }
  grep -q "^DROPPED dry-19-u2 $u2 verify$" "$T/logs/gd19c.log" ||
    { report 19 fail '19c did not fall back to dropping last head'; return; }
  git -C "$T/hub" merge-base --is-ancestor "$u1" "$got" &&
    ! git -C "$T/hub" merge-base --is-ancestor "$u2" "$got" ||
    { report 19 fail '19c landed history wrong'; return; }

  # 19d: single failing head under --drop-bad must NOT drop to empty / must land nothing.
  before_t=$(three)
  solo=$(mkhead dry-19-solo "$(main_of)" docs/dry19-solo.md 'solo') || { report 19 fail 'mkhead solo'; return; }
  out=$(sh "$LAND" run --group d19d --mode ordinary --drop-bad \
    --head "dry-19-solo=$solo" --verify 'false' 2>&1)
  [ $? != 0 ] || { report 19 fail "19d single failing head landed: $out"; return; }
  [ "$(three)" = "$before_t" ] || { report 19 fail "19d hashes moved: $before_t -> $(three)"; return; }
  ! grep -q '^DROPPED ' "$T/logs/gd19d.log" || { report 19 fail '19d dropped a single failing head'; return; }
  ! lease_open || { report 19 fail '19d lease still open'; return; }
  lane_clean || { report 19 fail '19d batch lane dirty'; return; }

  report 19 ok '--drop-bad drops bad_verify and rebuilds+re-verifies [good1, good2] from clean $P, drops conflicting head, falls back to last head on global verify fail, and refuses single failing head'
}

case20() {
  # 20a: a head that changes an input of the linked compiler, in --mode
  # ordinary, is refused before the merge: the three hashes stay, no log and
  # no state file, and the group is not burnt (20b starts the same group).
  before=$(three)
  h=$(mkhead dry-20c "$(main_of)" compiler/nativert/dry20_probe.c '/* dry 20: a C source the linked generator reads */') ||
    { report 20 fail 'mkhead 20c'; return; }
  out=$(sh "$LAND" run --group d20a --mode ordinary --head "dry-20c=$h" 2>&1)
  r=$?
  [ "$r" != 0 ] || { report 20 fail "a linked-input head landed in ordinary mode: $out"; return; }
  printf '%s\n' "$out" | grep -q 'MODE: bump needed: compiler/nativert/dry20_probe.c' ||
    { report 20 fail "no MODE: bump needed line naming the C source: $out"; return; }
  [ "$(three)" = "$before" ] || { report 20 fail "20a: the hashes moved: $before -> $(three)"; return; }
  [ ! -e "$T/logs/gd20a.log" ] && [ ! -e "$T/logs/gd20a.state" ] ||
    { report 20 fail '20a: the refused landing left a log or state file'; return; }
  ! lease_open || { report 20 fail '20a: the lease is open'; return; }

  # 20b: the same head with --mode left out lands as a bump.
  out=$(sh "$LAND" run --group d20a --head "dry-20c=$h" 2>&1)
  [ $? = 0 ] || { report 20 fail "20b: land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 20 fail "20b: $got"; return; }
  grep -q '^# landing gd20a MODE bump' "$T/logs/gd20a.log" && grep -qx '== go run ./scripts/linked' "$T/logs/gd20a.log" ||
    { report 20 fail '20b: the derived landing is not a bump (no MODE bump line or linked run)'; return; }

  # 20c: a docs-only head with --mode left out lands as ordinary.
  before=$got
  h=$(mkhead dry-20d "$before" docs/dry-20.md 'dry 20 docs') || { report 20 fail 'mkhead 20d'; return; }
  out=$(sh "$LAND" run --group d20c --head "dry-20d=$h" 2>&1)
  [ $? = 0 ] || { report 20 fail "20c: land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 20 fail "20c: $got"; return; }
  grep -q '^# landing gd20c MODE ordinary' "$T/logs/gd20c.log" &&
    ! grep -q '^== go run ./scripts/linked' "$T/logs/gd20c.log" ||
    { report 20 fail '20c: the docs-only head was not an ordinary landing'; return; }

  # 20d: a docs-only head with --mode bump lands as a bump and the log says so.
  before=$got
  h=$(mkhead dry-20b "$before" docs/dry-20b.md 'dry 20 docs bump') || { report 20 fail 'mkhead 20b'; return; }
  out=$(sh "$LAND" run --group d20d --mode bump --head "dry-20b=$h" 2>&1)
  [ $? = 0 ] || { report 20 fail "20d: land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 20 fail "20d: $got"; return; }
  grep -qx 'MODE: bump stated, ordinary would do' "$T/logs/gd20d.log" ||
    { report 20 fail '20d: the log does not say MODE: bump stated, ordinary would do'; return; }

  report 20 ok "the mode is read from the diff: an input of the linked compiler is refused in ordinary naming the file (nothing landed, the group not burnt), lands a bump with no --mode; a docs head lands ordinary with no --mode and a bump when stated, the log saying so"
}

case21() {
  before=$(main_of)
  h=$(mkhead dry-21 "$before" compiler/nb2/emit/dry21.ergo 'func dry21() {}') || { report 21 fail 'mkhead'; return; }
  out=$(LAND_REACH="$ROOT/bin/landreach" LAND_ERGO=/bin/true sh "$LAND" precheck --head "dry-21=$h" 2>&1)
  [ $? = 0 ] || { report 21 fail "the pre-check failed: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- "== reach $before.." ||
    { report 21 fail "the pre-check does not show the reach range: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- 'emitCopiesCount.EmitCopiesNoContext' ||
    { report 21 fail "the emit guard is not reached: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- './compiler/nb2/emit' ||
    { report 21 fail "the emit guard does not reach nb2/emit (law emitCopiesCount.EmitCopiesNoContext): $out"; return; }
  # Every emitted command line is inside a memory scope.
  unscoped=$(printf '%s\n' "$out" | grep -E '^-- ' | grep -vF -- '-- reach:' |
    grep -vF -- 'systemd-run --user --scope')
  [ -z "$unscoped" ] || { report 21 fail "an emitted reach line is not scoped: $unscoped"; return; }
  # The compiler module's reached packages arrive as ONE scoped check line
  # naming the touched package and the importers the closure reaches.
  clines=$(printf '%s\n' "$out" | grep -F -- 'CI=1 /bin/true check ' | grep -F -- 'compiler/')
  [ "$(printf '%s\n' "$clines" | grep -c .)" = 1 ] ||
    { report 21 fail "the compiler module's reached packages are not one check line: $out"; return; }
  printf '%s\n' "$clines" | grep -qF -- 'systemd-run --user --scope -q -p MemoryMax=8G' ||
    { report 21 fail "the compiler module's check line is not scoped: $clines"; return; }
  printf '%s\n' "$clines" | grep -qF -- 'compiler/nb2/emit' ||
    { report 21 fail "the batched check does not name the touched emit package: $clines"; return; }
  n=$(printf '%s\n' "$clines" | tr ' ' '\n' | grep -c '^compiler/')
  [ "$n" -ge 2 ] ||
    { report 21 fail "the check line names $n compiler package(s), not the reached importers as one batch: $clines"; return; }
  d=$(mkhead dry-21-docs "$before" docs/dry-21.md 'dry 21') || { report 21 fail 'mkhead docs'; return; }
  out=$(LAND_REACH="$ROOT/bin/landreach" sh "$LAND" precheck --head "dry-21-docs=$d" 2>&1)
  [ $? = 0 ] || { report 21 fail "the docs pre-check failed: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- reach: no check' ||
    { report 21 fail "a docs-only head reached no-check is not said: $out"; return; }
  printf '%s\n' "$out" | grep -q 'emitCopiesCount.EmitCopiesNoContext' &&
    { report 21 fail "a docs-only head reached the emit guard: $out"; return; }
  report 21 ok "land.sh's pre-check runs reach on the trial: the emit row's guard is reached and the compiler module's touched package and importers arrive as one scoped check line (logged under LAND_TOOLS=skip); a docs-only head reaches none"
}

case22() {
  before=$(main_of)
  base=$(mkhead dry-22-base "$before" f 0 g 0 h 0) || { report 22 fail 'mkhead base'; return; }
  advance "$base" || { report 22 fail 'moving main to base'; return; }
  a=$(mkhead dry-22-a "$base" f A) || { report 22 fail 'mkhead a'; return; }
  b=$(mkhead dry-22-b "$base" f B) || { report 22 fail 'mkhead b'; return; }
  idx=$T/index.dry22m
  GIT_INDEX_FILE=$idx git -C "$T/hub" read-tree "$a" || { report 22 fail 'read-tree'; return; }
  blob=$(printf 'AB\n' | git -C "$T/hub" hash-object -w --stdin) || { report 22 fail 'hash-object'; return; }
  GIT_INDEX_FILE=$idx git -C "$T/hub" update-index --add --cacheinfo "100644,$blob,f" ||
    { report 22 fail 'update-index'; return; }
  tree=$(GIT_INDEX_FILE=$idx git -C "$T/hub" write-tree) || { report 22 fail 'write-tree'; return; }
  m=$(git -C "$T/hub" commit-tree "$tree" -p "$a" -p "$b" -m 'dry: 22 M') || { report 22 fail 'commit-tree'; return; }
  advance "$m" || { report 22 fail 'moving main to M'; return; }
  ha=$(mkhead dry-22-ha "$a" g 1) || { report 22 fail 'mkhead ha'; return; }
  hb=$(mkhead dry-22-hb "$b" h 1) || { report 22 fail 'mkhead hb'; return; }
  # The head pair conflicts from its old common ancestor: this is the shape
  # the pairwise judge held (Landing 480) and the sequential judge must pass.
  git -C "$T/hub" merge-tree --write-tree --no-messages "$ha" "$hb" >/dev/null
  [ $? = 1 ] || { report 22 fail 'the heads do not conflict pairwise, so this is not a criss-cross'; return; }
  out=$(sh "$LAND" precheck --write-trial --head "dry-22-ha=$ha" --head "dry-22-hb=$hb" 2>&1)
  [ $? = 0 ] || { report 22 fail "the sequential pre-check held the criss-cross: $out"; return; }
  printf '%s\n' "$out" | grep -qx "OK dry-22-ha $ha (ours)" &&
    printf '%s\n' "$out" | grep -qx "OK dry-22-hb $hb (ours)" ||
    { report 22 fail "the pre-check did not pass both heads: $out"; return; }
  trial=$(git -C "$T/hub" rev-parse refs/land/trial)
  [ "$trial" != "$m" ] || { report 22 fail 'refs/land/trial is main, not the sequential trial'; return; }
  for f in 'AB f' '1 g' '1 h'; do
    want=${f%% *}
    file=${f##* }
    got=$(git -C "$T/hub" show "$trial:$file")
    [ "$got" = "$want" ] || { report 22 fail "the trial tree's $file is '$got', want '$want'"; return; }
  done
  report 22 ok "a pairwise-conflicting criss-cross passes the one sequential pre-check and --write-trial leaves refs/land/trial at the trial with both heads"
}

case23() {
  before=$(main_of)
  h=$(mkhead dry-23 "$before" dry-23-head-only.txt 'dry 23') || { report 23 fail 'mkhead'; return; }
  # The line proves both halves: it reads a file only the trial has, and it
  # records the folder it ran in, which must be the scratch checkout.
  printf '%s\n' 'test -f dry-23-head-only.txt && [ "$(git rev-parse --show-toplevel)" = "$PWD" ] && [ "$PWD" != "$LAND_HUB" ] && printf "%s\n" "$PWD" >"$LAND_DRY_ROOT/reach-23"' >"$T/reach-23.line" ||
    { report 23 fail 'writing the reach line'; return; }
  out=$(LAND_TOOLS=run LAND_REACH='cat "$LAND_DRY_ROOT/reach-23.line"' LAND_ERGO=/bin/true LAND_ERGO_BUILD=true \
    sh "$LAND" precheck --head "dry-23=$h" 2>&1)
  [ $? = 0 ] || { report 23 fail "the tools-on pre-check refused the reach line: $out"; return; }
  got=$(cat "$T/reach-23" 2>/dev/null)
  [ -n "$got" ] || { report 23 fail "the reach line did not run on a git checkout holding the head-only file: $out"; return; }
  case $got in */tree) ;; *) report 23 fail "the reach line ran in '$got', not the trial's tree: $out"; return ;; esac
  [ ! -e "$T/hub/dry-23-head-only.txt" ] ||
    { report 23 fail 'the head-only file was written into the hub checkout'; return; }
  printf '%s\n' "$out" | grep -qF -- '== test -f dry-23-head-only.txt' ||
    { report 23 fail "the pre-check does not show the reach line: $out"; return; }
  printf '%s\n' "$out" | grep -q '^exit 0 ' ||
    { report 23 fail "the reach line's exit is not logged: $out"; return; }
  report 23 ok "the reach lines run on a scratch checkout of the trial: a git tree with the head-only file, not the hub's checkout, and the line's exit is logged"
}

case24() {
  before=$(main_of)
  # A minimal valid ledger with one row; each head writes its own, so the two
  # sides of the trial merge each add a row by name and the rows driver runs.
  led24() {
    printf '{\n  "about": "dry 24",\n  "mutants": [\n    {\n      "name": "dry-24-%s",\n      "origin": "wf10 FIX-LAND-TRIAL-CHECKOUT-AND-MODE-CAPTURE r1",\n      "file": "scripts/land/land.sh",\n      "from": "dry 24",\n      "to": "dry 24",\n      "rule": "dry 24: two heads each add a row to one ledger",\n      "killers": []\n    }\n  ]\n}\n' "$1"
  }
  h1=$(mkhead dry-24-a "$before" scripts/land/testdata/mutants.json "$(led24 a)") ||
    { report 24 fail 'mkhead a'; return; }
  h2=$(mkhead dry-24-b "$before" scripts/land/testdata/mutants.json "$(led24 b)") ||
    { report 24 fail 'mkhead b'; return; }
  out=$(sh "$LAND" run --group d24 --head "dry-24-a=$h1" --head "dry-24-b=$h2" 2>&1)
  [ $? = 0 ] || { report 24 fail "the landing failed: $out"; return; }
  got=$(landed_once "$before") || { report 24 fail "$got"; return; }
  printf '%s\n' "$out" | grep -q '"class":"rows"' ||
    { report 24 fail "the trial merge did not run the rows driver: $out"; return; }
  grep -q '^# landing gd24 MODE ordinary' "$T/logs/gd24.log" ||
    { report 24 fail "the log does not name the derived mode: $out"; return; }
  git -C "$T/hub" cat-file -e "$got:scripts/land/testdata/mutants.json" 2>/dev/null ||
    { report 24 fail 'the merged ledger is not in the landed commit'; return; }
  git -C "$T/hub" show "$got:scripts/land/testdata/mutants.json" | grep -q 'dry-24-a' &&
    git -C "$T/hub" show "$got:scripts/land/testdata/mutants.json" | grep -q 'dry-24-b' ||
    { report 24 fail 'the landed ledger lacks a row of one head'; return; }
  report 24 ok "a landing with --mode left out derives ordinary from the trial tree alone: two heads adding rows make the rows driver print on standard error, the landing lands and its log names the mode"
}

case25() {
  before=$(main_of)
  h=$(mkhead dry-25 "$before" compiler/dry25/dry25.ergo 'func dry25() {}' dry-25-head-only.txt 'dry 25') ||
    { report 25 fail 'mkhead'; return; }
  # The cheap checker proves two things: it was built where a file only the
  # trial has exists, and it prints the folder it runs in.
  printf '%s\n' '#!/bin/sh' \
    'test -f dry-25-head-only.txt || exit 1' \
    'printf "%s\n" "$PWD" >"$LAND_DRY_ROOT/reach-25"' >"$T/reach-25.ergo" ||
    { report 25 fail 'writing the trial checker'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH="$ROOT/bin/landreach" LAND_ERGO= \
    LAND_ERGO_BUILD='mkdir -p bin && cp "$LAND_DRY_ROOT/reach-25.ergo" bin/ergo && chmod +x bin/ergo' \
    sh "$LAND" precheck --head "dry-25=$h" 2>&1)
  [ $? = 0 ] || { report 25 fail "the pre-check refused the trial's checker: $out"; return; }
  got=$(cat "$T/reach-25" 2>/dev/null)
  [ -n "$got" ] || { report 25 fail "the trial's checker did not run: $out"; return; }
  case $got in */tree) ;; *) report 25 fail "the checker ran in '$got', not the trial's checkout: $out"; return ;; esac
  [ "$got" != "$T/hub" ] || { report 25 fail 'the checker is the hub checkout'; return; }
  printf '%s\n' "$out" | grep -qF "CI=1 $got/bin/ergo check compiler/dry25" ||
    { report 25 fail "the importer check does not name the trial's checker: $out"; return; }
  [ ! -e "$T/hub/compiler/dry25" ] ||
    { report 25 fail 'the head-only package was written into the hub'; return; }
  report 25 ok "reach-checker-is-built-from-the-trial: bin/ergo is built in the scratch checkout of the trial before the first line; the importer check runs that binary, which sees the trial-only file, not the hub's"
}

case26() {
  before=$(main_of)
  h=$(mkhead_rm dry-26 "$before" compiler/ergoversion/version.ergo) || { report 26 fail 'mkhead_rm'; return; }
  out=$(LAND_REACH="$ROOT/bin/landreach" LAND_ERGO=/bin/true sh "$LAND" precheck --head "dry-26=$h" 2>&1)
  [ $? = 0 ] || { report 26 fail "the pre-check refused a deleted package: $out"; return; }
  importer=$(printf '%s\n' "$out" | grep -F -- 'CI=1 /bin/true check ' | grep -F -- 'compiler/cmd/testinputsdump')
  [ -n "$importer" ] ||
    { report 26 fail "the deleted package's importer is not checked: $out"; return; }
  printf '%s\n' "$importer" | grep -qF -- 'systemd-run --user --scope -q -p MemoryMax=8G' ||
    { report 26 fail "the importer's check line is not scoped: $importer"; return; }
  printf '%s\n' "$out" | tr ' ' '\n' | grep -qx 'compiler/ergoversion' &&
    { report 26 fail "the deleted package is checked: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- reach: no check' &&
    { report 26 fail "the deleted package reached no check at all: $out"; return; }
  report 26 ok "reach-skips-a-deleted-package: a head deleting a package (the folder left without .ergo files) names no check for it as a package, while its importer at the trial is still checked in one scoped check line"
}

case27() {
  before=$(main_of)
  a=compiler/cmd/bindcdump
  p=compiler/cmd/derivedump
  # The checker fails the package $a wherever it runs, and a package whose
  # files hold the marker of the head dry-27-new: that head adds it to $p,
  # so $p fails in the trial alone.
  {
    printf '%s\n' '#!/bin/sh' '[ "$1" = check ] && shift' 'r=0' 'for p in "$@"; do'
    printf '%s\n' "  if [ \"\$p\" = $a ] || grep -qs 'dry: dry-27-new' \"\$p\"/*.ergo; then echo \"\$p: check failed\" >&2; r=1; fi"
    printf '%s\n' 'done' 'exit $r'
  } >"$T/reach-27.ergo" || { report 27 fail 'writing the red checker'; return; }
  # The same failure in both arms: $a fails in the trial and at the base.
  h=$(mkhead_edit dry-27 "$before" "$a/main.ergo" "$p/main.ergo") || { report 27 fail 'mkhead'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH="$ROOT/bin/landreach" LAND_ERGO= \
    LAND_ERGO_BUILD='mkdir -p bin && cp "$LAND_DRY_ROOT/reach-27.ergo" bin/ergo && chmod +x bin/ergo' \
    sh "$LAND" precheck --head "dry-27=$h" 2>&1)
  [ $? = 0 ] || { report 27 fail "a red at the base held the landing: $out"; return; }
  n=$(printf '%s\n' "$out" | grep -c '^KNOWN reach (red at the base too): ')
  [ "$n" = 1 ] || { report 27 fail "the run prints $n KNOWN lines, want one: $out"; return; }
  known=$(printf '%s\n' "$out" | grep '^KNOWN reach (red at the base too): ')
  printf '%s\n' "$known" | grep -qF -- 'systemd-run --user --scope' ||
    { report 27 fail "the KNOWN line is not in a memory scope: $known"; return; }
  printf '%s\n' "$known" | grep -qF -- 'CI=1 ' &&
    printf '%s\n' "$known" | grep -q "check $a $p" ||
    { report 27 fail "the KNOWN line does not name the check: $known"; return; }
  printf '%s\n' "$out" | grep -q '^REFUSED' &&
    { report 27 fail "a red at the base is still refused: $out"; return; }
  # A new failure under the same exit status: $p fails in the trial alone.
  h=$(mkhead_edit dry-27-new "$before" "$a/main.ergo" "$p/main.ergo") || { report 27 fail 'mkhead new'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH="$ROOT/bin/landreach" LAND_ERGO= \
    LAND_ERGO_BUILD='mkdir -p bin && cp "$LAND_DRY_ROOT/reach-27.ergo" bin/ergo && chmod +x bin/ergo' \
    sh "$LAND" precheck --head "dry-27-new=$h" 2>&1)
  [ $? != 0 ] || { report 27 fail "a package failed in the trial alone passed as known: $out"; return; }
  printf '%s\n' "$out" | grep -q "^REFUSED reach (new failure $p): " ||
    { report 27 fail "the new failure of $p is not named: $out"; return; }
  printf '%s\n' "$out" | grep -q '^KNOWN' &&
    { report 27 fail "a new failure printed KNOWN: $out"; return; }
  report 27 ok "reach-known-needs-the-same-failure: a reach line red on the trial is KNOWN and not held when the base fails the same way (the same exit, every package the trial names failed named at the base too); a package failed in the trial alone, under the same exit, is REFUSED as a new failure"
}

case28() {
  before=$(main_of)
  h=$(mkhead dry-28 "$before" compiler/dry28/dry28.ergo 'func dry28() {}') || { report 28 fail 'mkhead'; return; }
  # A verdict a run before this landing kept, in the store both runs see.
  store=$T/reach-28-store
  mkdir -p "$store" && : >"$store/verdict" || { report 28 fail 'seeding the kept verdict'; return; }
  # The line keeps a verdict of its own and is red; a second run is red too
  # unless it reads one. With the law store off (the lander's line
  # environment) both runs are red and the line is KNOWN, not REFUSED.
  printf '%s\n' 'd="${ERGO_CACHE:?}"; if [ "${ERGO_LAWCACHE:-on}" != off ] && [ -e "$d/verdict" ]; then exit 0; fi; : >"$d/verdict"; exit 1' >"$T/reach-28.line" ||
    { report 28 fail 'writing the reach line'; return; }
  out=$(ERGO_CACHE=$store LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH='cat "$LAND_DRY_ROOT/reach-28.line"' LAND_ERGO=/bin/true LAND_ERGO_BUILD=true \
    sh "$LAND" precheck --head "dry-28=$h" 2>&1)
  [ $? = 0 ] || { report 28 fail "a kept verdict answered for the base: $out"; return; }
  n=$(printf '%s\n' "$out" | grep -c '^KNOWN reach (red at the base too): ')
  [ "$n" = 1 ] || { report 28 fail "the run prints $n KNOWN lines, want one: $out"; return; }
  printf '%s\n' "$out" | grep -q '^== base:' ||
    { report 28 fail "the line was not judged at the base: $out"; return; }
  printf '%s\n' "$out" | grep -q '^REFUSED' &&
    { report 28 fail "a kept verdict still refuses the landing: $out"; return; }
  report 28 ok "reach-kept-verdict-does-not-answer: a reach line runs with the law-verdict store off in both arms, so a verdict an earlier run or the trial's own run kept cannot answer for the base's rerun; both are judged red and the line is KNOWN"
}

case29() {
  before=$(main_of)
  # A docs-only head must not trigger nb2agree.
  h0=$(mkhead dry-29-docs "$before" docs/dry-29.md 'dry 29 docs') || { report 29 fail 'mkhead docs'; return; }
  out=$(sh "$LAND" run --group d29docs --head "dry-29-docs=$h0" 2>&1)
  [ $? = 0 ] || { report 29 fail "docs-only land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 29 fail "docs-only: $got"; return; }
  ! grep -q 'nb2agree' "$T/logs/gd29docs.log" ||
    { report 29 fail 'docs-only head unexpectedly ran nb2agree'; return; }
  ! grep -q 'nb2fixpoint' "$T/logs/gd29docs.log" ||
    { report 29 fail 'docs-only head unexpectedly ran nb2fixpoint'; return; }

  # Each widened front/runtime package must trigger nb2agree.
  for pkg in compiler/check compiler/eval compiler/nativert compiler/objfmt compiler/nativeabi; do
    before=$got
    tag=$(printf '%s' "$pkg" | tr '/' '-')
    h=$(mkhead "dry-29-$tag" "$before" "$pkg/dry-29.txt" "dry 29 $pkg") ||
      { report 29 fail "mkhead $pkg"; return; }
    out=$(sh "$LAND" run --group "d29-$tag" --head "dry-29-$tag=$h" 2>&1)
    [ $? = 0 ] || { report 29 fail "$pkg land exit nonzero: $out"; return; }
    got=$(landed_once "$before") || { report 29 fail "$pkg: $got"; return; }
    grep -q 'nb2agree' "$T/logs/gd29-$tag.log" ||
      { report 29 fail "$pkg did not trigger nb2agree"; return; }
    grep -q 'nb2fixpoint' "$T/logs/gd29-$tag.log" ||
      { report 29 fail "$pkg did not trigger nb2fixpoint"; return; }
  done
  report 29 ok "agree-trigger-on-compiler/check: docs-only skips nb2agree and nb2fixpoint; compiler/check, compiler/eval, compiler/nativert, compiler/objfmt, and compiler/nativeabi each trigger nb2agree and nb2fixpoint"
}

case30() {
  before=$(main_of)
  h=$(mkhead dry-30a "$before" docs/dry-30a.md 'dry 30a') || { report 30 fail 'mkhead 30a'; return; }
  dir=$T/bin-30a
  mkdir -p "$dir" || { report 30 fail 'mkdir 30a'; return; }
  real=$(command -v git) || { report 30 fail 'no git'; return; }
  {
    printf '%s\n' '#!/bin/sh'
    printf '%s\n' "if [ \"\$1\" = -C ] && [ \"\$2\" = \"\$DRY30_BASE\" ] && [ \"\$3\" = fetch ] && [ ! -f \"\$DRY30_FLAG\" ]; then"
    printf '%s\n' "  '$real' \"\$@\" || exit \$?"
    printf '%s\n' "  om=\$('$real' -C \"\$DRY30_ORIGIN\" rev-parse refs/heads/main) || exit \$?"
    printf '%s\n' "  blob=\$(printf 'concurrent ff\\n' | '$real' -C \"\$DRY30_ORIGIN\" hash-object -w --stdin) || exit \$?"
    printf '%s\n' "  tree=\$(GIT_INDEX_FILE=\"\$DRY30_IDX\" '$real' -C \"\$DRY30_ORIGIN\" read-tree \"\$om\" && GIT_INDEX_FILE=\"\$DRY30_IDX\" '$real' -C \"\$DRY30_ORIGIN\" update-index --add --cacheinfo \"100644,\$blob,docs/dry-30a-ff.md\" && GIT_INDEX_FILE=\"\$DRY30_IDX\" '$real' -C \"\$DRY30_ORIGIN\" write-tree) || exit \$?"
    printf '%s\n' "  ff=\$(GIT_AUTHOR_NAME=land-dry GIT_AUTHOR_EMAIL=land-dry@localhost GIT_COMMITTER_NAME=land-dry GIT_COMMITTER_EMAIL=land-dry@localhost '$real' -C \"\$DRY30_ORIGIN\" commit-tree \"\$tree\" -p \"\$om\" -m 'dry: concurrent ff') || exit \$?"
    printf '%s\n' "  '$real' -C \"\$DRY30_ORIGIN\" update-ref refs/heads/main \"\$ff\" \"\$om\" || exit \$?"
    printf '%s\n' "  printf '%s\\n' \"\$ff\" >\"\$DRY30_FLAG\""
    printf '%s\n' '  exit 0'
    printf '%s\n' 'fi'
    printf '%s\n' "exec '$real' \"\$@\""
  } >"$dir/git" || { report 30 fail 'git wrapper 30a'; return; }
  chmod +x "$dir/git" || { report 30 fail 'chmod wrapper 30a'; return; }
  out=$(PATH="$dir:$PATH" DRY30_BASE=$T/base DRY30_ORIGIN=$T/origin.git DRY30_IDX=$T/idx-30a \
    DRY30_FLAG=$T/ff-30a sh "$LAND" run --group d30a --mode ordinary --head "dry-30a=$h" 2>&1)
  [ $? = 0 ] || { report 30 fail "30a land exit nonzero: $out"; return; }
  [ -f "$T/ff-30a" ] || { report 30 fail '30a concurrent ff was not injected'; return; }
  ff=$(cat "$T/ff-30a")
  got=$(landed_once "$before") || { report 30 fail "30a: $got"; return; }
  [ "$got" = "$ff" ] || { report 30 fail "30a landed $got, want fast-forwarded $ff"; return; }
  git -C "$T/hub" merge-base --is-ancestor "$h" "$got" ||
    { report 30 fail '30a landed head is not an ancestor of fast-forwarded main'; return; }
  [ "$(ledger_head)" = "$ff" ] || { report 30 fail "30a ledger head is $(ledger_head), want $ff"; return; }
  grep -q '^LANDED main' "$T/logs/gd30a.log" && grep -q '^DONE OK' "$T/logs/gd30a.log" ||
    { report 30 fail '30a log lacks LANDED or DONE OK'; return; }

  # 30b: concurrent fast-forward after kill at origin before land.sh resume.
  before=$got
  h2=$(mkhead dry-30b "$before" docs/dry-30b.md 'dry 30b') || { report 30 fail 'mkhead 30b'; return; }
  LAND_KILL_AT=origin sh "$LAND" run --group d30b --mode ordinary --head "dry-30b=$h2" >/dev/null 2>&1
  [ $? = 137 ] || { report 30 fail '30b kill at origin did not exit 137'; return; }
  om2=$(origin_of)
  ff2=$(mkhead dry-30b-ff "$om2" docs/dry-30b-ff.md 'dry 30b ff') || { report 30 fail 'mkhead 30b ff'; return; }
  git -C "$T/origin.git" fetch -q "$T/hub" "refs/heads/dry-30b-ff:refs/heads/main" ||
    { report 30 fail '30b advancing origin'; return; }
  out=$(sh "$LAND" resume 2>&1)
  [ $? = 0 ] || { report 30 fail "30b resume failed after concurrent ff: $out"; return; }
  got=$(landed_once "$before") || { report 30 fail "30b: $got"; return; }
  [ "$got" = "$ff2" ] || { report 30 fail "30b landed $got, want $ff2"; return; }
  [ "$(ledger_head)" = "$ff2" ] || { report 30 fail "30b ledger head is $(ledger_head), want $ff2"; return; }

  # 30c: non-fast-forward history rewrite of origin/main during land_base MUST refuse.
  before=$got
  h3=$(mkhead dry-30c "$before" docs/dry-30c.md 'dry 30c') || { report 30 fail 'mkhead 30c'; return; }
  nonff=$(mkhead dry-30c-nonff "$before" docs/dry-30c-nonff.md 'dry 30c nonff') || { report 30 fail 'mkhead 30c nonff'; return; }
  git -C "$T/origin.git" fetch -q "$T/hub" "refs/heads/dry-30c-nonff:refs/heads/dry-30c-nonff" ||
    { report 30 fail '30c seeding nonff object in origin'; return; }
  dir3=$T/bin-30c
  mkdir -p "$dir3" || { report 30 fail 'mkdir 30c'; return; }
  {
    printf '%s\n' '#!/bin/sh'
    printf '%s\n' "if [ \"\$1\" = -C ] && [ \"\$2\" = \"\$DRY30_BASE\" ] && [ \"\$3\" = fetch ] && [ ! -f \"\$DRY30_FLAG\" ]; then"
    printf '%s\n' "  '$real' \"\$@\" || exit \$?"
    printf '%s\n' "  '$real' -C \"\$DRY30_ORIGIN\" update-ref refs/heads/main \"\$DRY30_NONFF\" || exit \$?"
    printf '%s\n' "  : >\"\$DRY30_FLAG\""
    printf '%s\n' '  exit 0'
    printf '%s\n' 'fi'
    printf '%s\n' "exec '$real' \"\$@\""
  } >"$dir3/git" || { report 30 fail 'git wrapper 30c'; return; }
  chmod +x "$dir3/git" || { report 30 fail 'chmod wrapper 30c'; return; }
  out=$(PATH="$dir3:$PATH" DRY30_BASE=$T/base DRY30_ORIGIN=$T/origin.git DRY30_NONFF=$nonff \
    DRY30_FLAG=$T/nonff-30c sh "$LAND" run --group d30c --mode ordinary --head "dry-30c=$h3" 2>&1)
  [ $? != 0 ] || { report 30 fail "30c non-fast-forward rewrite of origin/main was not refused: $out"; return; }
  [ -f "$T/nonff-30c" ] || { report 30 fail '30c nonff rewrite was not injected'; return; }
  grep -q 'non-fast-forward' "$T/logs/gd30c.log" && grep -q '^DONE FAILED' "$T/logs/gd30c.log" ||
    { report 30 fail '30c log lacks non-fast-forward or DONE FAILED'; return; }
  # Restore origin/main to hub's candidate and finish d30c so subsequent cases start clean.
  hm3=$(main_of)
  git -C "$T/origin.git" update-ref refs/heads/main "$hm3" || { report 30 fail '30c restore origin'; return; }
  sh "$LAND" resume >/dev/null 2>&1 || { report 30 fail '30c cleanup resume failed'; return; }
  report 30 ok "concurrent fast-forward during land_base and resume advances hub, base and ledger cleanly; non-fast-forward rewrite refuses"
}

case31() {
  globs=$(sh "$LAND" derived) || { report 31 fail 'land.sh derived exits nonzero with no arguments'; return; }
  # Every glob of the set is printed, and git wires a file it names to the
  # derived merge driver: one truth, asked rather than copied.
  for pair in 'internal/linked/** internal/linked/compiler/compiler.go' \
    'std/ergo.laws std/ergo.laws' \
    'internal/stage0front/stdsnap/std.snap internal/stage0front/stdsnap/std.snap' \
    'internal/stage0front/stdsnap_gen.go internal/stage0front/stdsnap_gen.go' \
    'runtime/v1/files_gen.go runtime/v1/files_gen.go' \
    'compiler/nativert/prebuilt_linux_amd64.ergo compiler/nativert/prebuilt_linux_amd64.ergo'; do
    g=${pair%% *}
    f=${pair#* }
    printf '%s\n' "$globs" | grep -qxF "$g" ||
      { report 31 fail "the derived globs lack $g: $globs"; return; }
    a=$(git -C "$T/hub" check-attr merge -- "$f")
    case $a in *': merge: ergo-derived') ;; *)
      report 31 fail "$f is '$a', not ergo-derived"; return ;;
    esac
  done
  # The wiring is the file's own line (a mutant of it is a working-tree
  # edit, while the scratch hub holds the committed file, which check-attr
  # above proves git honors), so both are asked.
  grep -qxF 'internal/linked/** merge=ergo-derived' "$ROOT/.gitattributes" ||
    { report 31 fail 'the root .gitattributes does not wire internal/linked/** to the derived driver'; return; }
  grep -qxF '**/ergo.cases merge=ergo-lines' "$ROOT/.gitattributes" ||
    { report 31 fail 'the root .gitattributes does not wire **/ergo.cases to the lines driver'; return; }
  grep -qxF '**/ergo.cases merge=ergo-lines' "$T/hub/.gitattributes" ||
    { report 31 fail '.gitattributes does not wire **/ergo.cases to the lines driver'; return; }
  a=$(git -C "$T/hub" check-attr merge -- std/ergo.cases)
  case $a in *': merge: ergo-lines') ;; *)
    report 31 fail "std/ergo.cases is '$a', not ergo-lines"; return ;;
  esac
  both=$(sh "$LAND" derived internal/linked/compiler/compiler.go std/ergo.laws 2>&1) ||
    { report 31 fail "two derived paths were refused: $both"; return; }
  printf '%s\n' "$both" | grep -qx internal/linked/compiler/compiler.go &&
    printf '%s\n' "$both" | grep -qx std/ergo.laws ||
    { report 31 fail "the derived paths were not printed: $both"; return; }
  sh "$LAND" derived compiler/lint/registry.ergo >/dev/null 2>&1 &&
    { report 31 fail 'a source path passed as derived'; return; }
  sh "$LAND" derived std/ergo.laws README.md >/dev/null 2>&1 &&
    { report 31 fail 'a list with one non-derived path passed'; return; }
  report 31 ok "land.sh derived prints the canonical globs git wires to the derived driver, and takes a PATH list only when every PATH is derived"
}

case32() {
  before=$(main_of)
  f=internal/linked/compiler/compiler.go
  # main already changed the generated file, as a landing's regeneration does;
  # each head changes the same file's tail, so every merge conflicts in it alone.
  m=$(mkhead_edit dry-32-main "$before" "$f") || { report 32 fail 'mkhead main'; return; }
  advance "$m" || { report 32 fail 'moving main'; return; }
  a=$(mkhead_edit dry-32-a "$before" "$f") || { report 32 fail 'mkhead a'; return; }
  b=$(mkhead_edit dry-32-b "$before" "$f") || { report 32 fail 'mkhead b'; return; }
  pre=$(sh "$LAND" precheck --write-trial --head "dry-32-a=$a" --head "dry-32-b=$b" 2>&1)
  [ $? = 0 ] || { report 32 fail "the pre-check held a derived-only conflict: $pre"; return; }
  printf '%s\n' "$pre" | grep -qx "OK dry-32-a $a (ours)" &&
    printf '%s\n' "$pre" | grep -qx "OK dry-32-b $b (ours)" ||
    { report 32 fail "both heads are not OK on ours: $pre"; return; }
  trial=$(git -C "$T/hub" rev-parse refs/land/trial)
  [ "$(git -C "$T/hub" rev-parse "$trial:$f")" = "$(git -C "$T/hub" rev-parse "$m:$f")" ] ||
    { report 32 fail 'the trial does not hold one coherent side (main'\''s) of the derived file'; return; }
  [ "$(git -C "$T/hub" rev-parse "$trial:$f")" != "$(git -C "$T/hub" rev-parse "$a:$f")" ] &&
    [ "$(git -C "$T/hub" rev-parse "$trial:$f")" != "$(git -C "$T/hub" rev-parse "$b:$f")" ] ||
    { report 32 fail 'the trial mixed in a head'\''s side of the derived file'; return; }
  report 32 ok "two heads conflicting with main and each other in internal/linked/** pass the pre-check together; the trial holds one coherent side, never a hunk mix"
}

case33() {
  before=$(main_of)
  h=$(mkhead dry-33 "$before" compiler/dry33/dry33.ergo 'func dry33() {}') ||
    { report 33 fail 'mkhead'; return; }
  # The stand-in generator proves where it ran and leaves the file the
  # stand-in build needs: a build before the regeneration fails.
  printf '%s\n' 'printf "%s\n" "$PWD" >"$LAND_DRY_ROOT/regen-33"' ': >regen-33-made' >"$T/regen-33.sh" ||
    { report 33 fail 'writing the stand-in generator'; return; }
  printf '%s\n' '#!/bin/sh' 'test -f regen-33-made || exit 1' \
    'mkdir -p bin && printf "#!/bin/sh\nexit 0\n" >bin/ergo && chmod +x bin/ergo' >"$T/build-33.sh" ||
    { report 33 fail 'writing the stand-in build'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN="sh $T/regen-33.sh" \
    LAND_REACH='printf "true\n"' LAND_ERGO= LAND_ERGO_BUILD="sh $T/build-33.sh" \
    sh "$LAND" precheck --head "dry-33=$h" 2>&1)
  [ $? = 0 ] || { report 33 fail "the pre-check refused a trial whose derived files regenerate: $out"; return; }
  got=$(cat "$T/regen-33" 2>/dev/null)
  [ -n "$got" ] || { report 33 fail "the derived generator did not run: $out"; return; }
  case $got in */tree) ;; *) report 33 fail "the generator ran in '$got', not the trial's tree: $out"; return ;; esac
  printf '%s\n' "$out" | grep -q '^== regenerate the derived files in the trial' ||
    { report 33 fail "the pre-check does not say it regenerated: $out"; return; }
  printf '%s\n' "$out" | grep -qF "== true" &&
    printf '%s\n' "$out" | grep -q '^exit 0 ' ||
    { report 33 fail "the reach line did not run after the regeneration: $out"; return; }
  printf '%s\n' 'printf x >"$LAND_DRY_ROOT/regen-33-skip"' >"$T/regen-33-skip.sh" ||
    { report 33 fail 'writing the skip stand-in'; return; }
  LAND_TOOLS=skip LAND_DERIVED_REGEN="sh $T/regen-33-skip.sh" LAND_REACH=/bin/true \
    sh "$LAND" precheck --head "dry-33=$h" >/dev/null 2>&1 ||
    { report 33 fail 'the skip-mode pre-check failed'; return; }
  [ ! -e "$T/regen-33-skip" ] ||
    { report 33 fail 'LAND_TOOLS=skip ran the derived regeneration'; return; }
  report 33 ok "reach makes the derived files again in the scratch trial before it builds the checker when the trial touches a linked input; LAND_TOOLS=skip runs neither"
}

# case34: the lander writes every folder `ergo gen` wrote again when the
# group touches the module that holds its contract, so two sibling heads —
# one editing a contract, one touching the generated surface beside it —
# land a current folder, never the head's stale file; a group touching no
# such module writes none. The stand-in names itself and writes the surface,
# so the case sees where it ran.
case34() {
  before=$(main_of)
  contract=examples/limiter/limits/limits.ergo
  surface=examples/limiter/limits/limitsapi/api.ergo
  a=$(mkhead_edit dry-34-a "$before" "$contract") || { report 34 fail 'mkhead contract'; return; }
  b=$(mkhead_edit dry-34-b "$before" "$surface") || { report 34 fail 'mkhead surface'; return; }
  seam=$T/surfaces-34.sh
  count=$T/surfaces-34.count
  printf '%s\n' '#!/bin/sh' \
    'printf "%s\n" "$LAND_SURFACE_CMD" >>"$DRY34_COUNT"' \
    'printf "%s\n" dry-34-surfaces >"examples/limiter/limits/limitsapi/api.ergo"' >"$seam" ||
    { report 34 fail 'the stand-in'; return; }
  out=$(DRY34_COUNT=$count LAND_SURFACES="sh $seam" sh "$LAND" run --group d34 --mode ordinary \
    --head "dry-34-a=$a" --head "dry-34-b=$b" 2>&1)
  [ $? = 0 ] || { report 34 fail "the compose landing did not land: $out"; return; }
  got=$(landed_once "$before") || { report 34 fail "$got"; return; }
  [ -s "$count" ] || { report 34 fail 'the generated surface was never written again'; return; }
  grep -q '^-- surfaces: ' "$T/logs/gd34.log" ||
    { report 34 fail 'the log does not say the surfaces were written'; return; }
  [ "$(git -C "$T/hub" show "$got:$surface" 2>/dev/null)" = dry-34-surfaces ] ||
    { report 34 fail 'the landed commit does not hold the surface written again'; return; }
  n=$(grep -c . "$count")
  [ "$n" -gt 0 ] && grep -q 'gen api' "$count" && grep -q 'gen rpc' "$count" ||
    { report 34 fail "the stand-in did not see the hub's and the rpc folder's commands: $(cat "$count")"; return; }
  # A generated folder and its marker are derived (their sibling ergo.gen
  # says [generator ergo gen KIND]); a hand-written contract is not.
  sh "$LAND" derived "$surface" "$(dirname "$surface")/ergo.gen" >/dev/null ||
    { report 34 fail 'land.sh derived refused a generated folder or its marker'; return; }
  sh "$LAND" derived "$contract" >/dev/null 2>&1 &&
    { report 34 fail 'land.sh derived took a hand-written contract as derived'; return; }
  before=$got
  u=$(mkhead dry-34-unrelated "$before" examples/admit/dry-34.txt 'dry 34 unrelated') ||
    { report 34 fail 'mkhead unrelated'; return; }
  out=$(DRY34_COUNT=$count LAND_SURFACES="sh $seam" sh "$LAND" run --group d34u --mode ordinary \
    --head "dry-34-unrelated=$u" 2>&1)
  [ $? = 0 ] || { report 34 fail "the unrelated landing did not land: $out"; return; }
  got=$(landed_once "$before") || { report 34 fail "$got"; return; }
  grep -q '^-- surfaces: no generated folder affected' "$T/logs/gd34u.log" ||
    { report 34 fail 'an unrelated group did not say it wrote no surface'; return; }
  [ "$(grep -c . "$count")" = "$n" ] ||
    { report 34 fail 'an unrelated group wrote a generated surface'; return; }
  report 34 ok "a contract head beside a head touching its generated surface lands a folder written again ($n from the stand-in), land.sh derived knows a generated folder by its marker, and a group touching none writes none"
}

case35() {
  before=$(three)
  lane=$T/logs/preflight-gg35
  h=$(mkhead dry-35 "$(main_of)" docs/dry-35.md 'dry 35') || { report 35 fail 'mkhead'; return; }
  out=$(sh "$LAND" preflight --group g35 --mode ordinary --head "dry-35=$h" \
    --done-for dry-35 "test \"\$LANE\" = \"$lane\" && test -f docs/dry-35.md && touch \"\$LAND_DRY_ROOT/pf35-done\"" \
    --verify 'test -f docs/dry-35.md && touch "$LAND_DRY_ROOT/pf35-verify"' 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 35 fail "exit $r: $out"; return; }
  printf '%s\n' "$out" | grep -q '^PREFLIGHT OK ' || { report 35 fail "no PREFLIGHT OK: $out"; return; }
  [ -f "$T/pf35-verify" ] || { report 35 fail 'the --verify line did not run'; return; }
  [ -f "$T/pf35-done" ] || { report 35 fail 'the Done did not run in the trial lane with LANE set'; return; }
  [ "$(three)" = "$before" ] || { report 35 fail "origin, hub or base moved: $before -> $(three)"; return; }
  ! lease_open || { report 35 fail 'the pre-flight claimed the landing lease'; return; }
  [ ! -e "$T/logs/gg35.log" ] && [ ! -e "$T/logs/landing.state" ] ||
    { report 35 fail 'the pre-flight wrote a landing log or state'; return; }
  [ -d "$lane/.git" ] || { report 35 fail 'no trial lane was made'; return; }
  [ "$(git -C "$lane" show HEAD:docs/dry-35.md 2>/dev/null)" = 'dry 35' ] ||
    { report 35 fail 'the trial lane is not the merged tree'; return; }
  git -C "$T/hub" merge-base --is-ancestor "$h" "$(git -C "$lane" rev-parse HEAD)" ||
    { report 35 fail 'the trial commit does not hold the head'; return; }
  report 35 ok "pre-flight g35 ran the trial merge, the verify and the Done in lane $lane; no lease, no hub/origin ref moved"
}

case36() {
  before=$(three)
  lane=$T/logs/preflight-gg36
  a=$(mkhead dry-36-a "$(main_of)" docs/dry-36-a.md 'a') || { report 36 fail 'mkhead a'; return; }
  b=$(mkhead dry-36-b "$(main_of)" docs/dry-36-b.md 'b') || { report 36 fail 'mkhead b'; return; }
  out=$(sh "$LAND" preflight --group g36 --mode ordinary --head "dry-36-a=$a" --head "dry-36-b=$b" \
    --done-for dry-36-a "test \"\$VERIFY_STOP\" = 0 && test \"\$LANE\" = \"$lane\" && touch \"\$LAND_DRY_ROOT/pf36-a\"" \
    --done-for dry-36-b 'echo dry-36-b-red; exit 3' \
    --done-for dry-36-c "test \"\$VERIFY_STOP\" = 0 && test \"\$LANE\" = \"$lane\" && test -f docs/dry-36-b.md && touch \"\$LANE/kept-36\" && touch \"\$LAND_DRY_ROOT/pf36-c\"" 2>&1)
  r=$?
  [ "$r" != 0 ] || { report 36 fail "a red Done exited 0: $out"; return; }
  [ -f "$T/pf36-a" ] && [ -f "$T/pf36-c" ] || { report 36 fail 'a failed Done hid the Dones after it'; return; }
  [ -f "$lane/kept-36" ] || { report 36 fail 'the trial lane was not kept on red'; return; }
  printf '%s\n' "$out" | grep -q '^PREFLIGHT RED (dry-36-b): exit 3: --done-for dry-36-b: echo dry-36-b-red; exit 3$' ||
    { report 36 fail "the summary does not name the red Done and its branch"; return; }
  printf '%s\n' "$out" | grep -q '^PREFLIGHT RED: the trial lane is kept at ' ||
    { report 36 fail 'no kept-lane line'; return; }
  printf '%s\n' "$out" | grep -q '^  exit 3: --done-for dry-36-b: echo dry-36-b-red; exit 3 (dry-36-b)$' ||
    { report 36 fail 'the summary list lacks the red Done and its branch'; return; }
  [ "$(three)" = "$before" ] || { report 36 fail "origin, hub or base moved: $before -> $(three)"; return; }
  ! lease_open || { report 36 fail 'the pre-flight claimed the lease'; return; }
  report 36 ok "one red Done (dry-36-b) hid none after it; each ran in the lane with LANE and VERIFY_STOP=0; the lane is kept on red; nothing claimed or moved"
}

case37() {
  before=$(three)
  lane=$T/logs/preflight-gg37
  out37=std/dry37/regenerated.txt
  snap='echo dry-37-seam; echo dry-37-regenerated >std/dry37/regenerated.txt'
  h=$(mkhead dry-37 "$(main_of)" std/dry37/dry37.ergo 'func Dry37() Int { 37 }') || { report 37 fail 'mkhead'; return; }
  out=$(LAND_STDSNAP="$snap" sh "$LAND" preflight --group g37 --mode ordinary --head "dry-37=$h" \
    --done-for dry-37 "grep -q dry-37-regenerated $out37" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 37 fail "exit $r: $out"; return; }
  printf '%s\n' "$out" | grep -q '^-- stdsnap: inputs changed' || { report 37 fail "the std snapshot did not run: $out"; return; }
  a=$(printf '%s\n' "$out" | grep -n '^dry-37-seam$' | head -n 1 | cut -d: -f1)
  d=$(printf '%s\n' "$out" | grep -n '^== done-for dry-37: ' | head -n 1 | cut -d: -f1)
  [ -n "$a" ] && [ -n "$d" ] && [ "$a" -lt "$d" ] ||
    { report 37 fail "the std snapshot did not run before the Done (its line $a, Done line $d)"; return; }
  [ "$(git -C "$lane" show HEAD:$out37 2>/dev/null)" = dry-37-regenerated ] ||
    { report 37 fail 'the regenerated file is not in the trial lane'; return; }
  ! git -C "$T/hub" cat-file -e HEAD:$out37 2>/dev/null ||
    { report 37 fail 'the hub holds the regenerated file'; return; }
  [ -z "$(git -C "$T/hub" status --porcelain)" ] || { report 37 fail 'the hub is dirty'; return; }
  lane_clean || { report 37 fail 'the trial lane is dirty after the pre-flight'; return; }
  report 37 ok "pre-flight ran the candidate's regeneration (the std snapshot) on the trial tree before the Done; the file it wrote is in the kept lane, never in the hub"
}

# case38: the pre-flight lists every source conflict in one pass — heads 1
# and 3 conflict with main on different files, so both lines appear and the
# clean head between them is still merged — and it runs its Dones up to
# LAND_PREFLIGHT_JOBS at once: two Dones bar each other under 2 and both
# finish, while a red Done is still recorded in the summary.
case38() {
  before=$(main_of)
  a=$(mkhead dry-38-a "$before" README.md 'dry 38 a') || { report 38 fail 'mkhead a'; return; }
  m=$(mkhead dry-38-main "$before" README.md 'dry 38 main' GLOSSARY.md 'dry 38 main glossary') ||
    { report 38 fail 'mkhead main'; return; }
  advance "$m" || { report 38 fail 'advance main'; return; }
  b=$(mkhead dry-38-b "$(main_of)" docs/dry-38-b.md 'dry 38 b') || { report 38 fail 'mkhead b'; return; }
  c=$(mkhead dry-38-c "$before" GLOSSARY.md 'dry 38 c') || { report 38 fail 'mkhead c'; return; }
  moved=$(three)
  out=$(sh "$LAND" preflight --group g38c --mode ordinary \
    --head "dry-38-a=$a" --head "dry-38-b=$b" --head "dry-38-c=$c" 2>&1)
  r=$?
  [ "$r" != 0 ] || { report 38 fail "a batch with two source conflicts passed the pre-flight: $out"; return; }
  printf '%s\n' "$out" | grep -qF 'CONFLICT in source (dry-38-a): README.md' ||
    { report 38 fail "the first conflict is not named: $out"; return; }
  printf '%s\n' "$out" | grep -qF 'CONFLICT in source (dry-38-c): GLOSSARY.md' ||
    { report 38 fail "the pre-flight stopped at the first conflict, hiding the third head's: $out"; return; }
  printf '%s\n' "$out" | grep -q 'trial merge of main' ||
    { report 38 fail "no held trial merge line: $out"; return; }
  [ ! -e "$T/logs/preflight-gg38c" ] ||
    { report 38 fail 'a held batch made a trial lane'; return; }
  d=$(mkhead dry-38-d "$(main_of)" docs/dry-38-d.md 'dry 38 d') || { report 38 fail 'mkhead d'; return; }
  mark=$T/pf38
  out=$(LAND_PREFLIGHT_JOBS=2 sh "$LAND" preflight --group g38d --mode ordinary --head "dry-38-d=$d" \
    --done-for dry-38-p "touch $mark.p; i=0; until [ -f $mark.q ]; do i=\$((i+1)); [ \$i -lt 20000 ] || exit 1; done; touch $mark.p-saw-q" \
    --done-for dry-38-q "touch $mark.q; i=0; until [ -f $mark.p ]; do i=\$((i+1)); [ \$i -lt 20000 ] || exit 1; done; touch $mark.q-saw-p" \
    --done-for dry-38-red 'exit 3' 2>&1)
  r=$?
  [ "$r" != 0 ] || { report 38 fail "the red Done did not fail the pre-flight: $out"; return; }
  [ -f "$mark.p-saw-q" ] && [ -f "$mark.q-saw-p" ] ||
    { report 38 fail 'the two Dones did not run concurrently under LAND_PREFLIGHT_JOBS=2'; return; }
  printf '%s\n' "$out" | grep -q '^PREFLIGHT RED (dry-38-red): exit 3: --done-for dry-38-red: exit 3$' ||
    { report 38 fail "the red Done is not recorded with its branch: $out"; return; }
  first=$(printf '%s\n' "$out" | grep -n '^== done-for dry-38-p: ' | head -n 1 | cut -d: -f1)
  second=$(printf '%s\n' "$out" | grep -n '^== done-for dry-38-q: ' | head -n 1 | cut -d: -f1)
  third=$(printf '%s\n' "$out" | grep -n '^== done-for dry-38-red: ' | head -n 1 | cut -d: -f1)
  [ -n "$first" ] && [ -n "$second" ] && [ -n "$third" ] &&
    [ "$first" -lt "$second" ] && [ "$second" -lt "$third" ] ||
    { report 38 fail "the concurrent Dones' lines are not in input order: $out"; return; }
  [ "$(three)" = "$moved" ] || { report 38 fail "origin, hub or base moved: $moved -> $(three)"; return; }
  report 38 ok "one pass names both source conflicts and leaves no head out untested; two Dones bar each other under LAND_PREFLIGHT_JOBS=2 and both finish, a red Done is recorded, and their output reads in input order"
}

# case39: a head that changes std/native.externs runs the native row check
# in the candidate (its seam here), and a docs-only head beside it does not.
case39() {
  before=$(three)
  count=$T/native-39.count
  seam=$T/native-39.sh
  printf '%s\n' '#!/bin/sh' 'printf "%s\n" run >>"$LAND_DRY_ROOT/native-39.count"' >"$seam" ||
    { report 39 fail 'writing the stand-in'; return; }
  h=$(mkhead_edit dry-39-native "$(main_of)" std/native.externs) || { report 39 fail 'mkhead native'; return; }
  out=$(LAND_NATIVE_EXTERNS="sh $seam" sh "$LAND" preflight --group g39 --mode ordinary \
    --head "dry-39-native=$h" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 39 fail "exit $r: $out"; return; }
  n=$(grep -c . "$count" 2>/dev/null || true)
  [ "$n" = 1 ] || { report 39 fail "the native externs check ran $n time(s), want once: $out"; return; }
  printf '%s\n' "$out" | grep -q '^-- native externs: changed (std/native.externs' ||
    { report 39 fail "the step does not name the changed input: $out"; return; }
  printf '%s\n' "$out" | grep -qF "$seam" ||
    { report 39 fail "the seam did not run: $out"; return; }
  d=$(mkhead dry-39-docs "$(main_of)" docs/dry-39.md 'dry 39') || { report 39 fail 'mkhead docs'; return; }
  out=$(LAND_NATIVE_EXTERNS="sh $seam" sh "$LAND" preflight --group g39b --mode ordinary \
    --head "dry-39-docs=$d" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 39 fail "docs head exit $r: $out"; return; }
  n=$(grep -c . "$count" 2>/dev/null || true)
  [ "$n" = 1 ] || { report 39 fail "a docs-only head ran the native externs check: $out"; return; }
  printf '%s\n' "$out" | grep -q '^-- native externs: no input changed' ||
    { report 39 fail "the step does not say nothing changed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 39 fail "origin, hub or base moved: $before -> $(three)"; return; }
  report 39 ok "a head touching std/native.externs runs the native row check in the candidate; a docs-only head beside it runs none"
}

case40() {
  before=$(main_of)
  h=$(mkhead_edit dry-40 "$before" compiler/cmd/derivedump/main.ergo) || { report 40 fail 'mkhead'; return; }
  # The checker is killed in both arms, as the kernel's memory kill ends a
  # check: exit 137 there too proves nothing.
  printf '%s\n' '#!/bin/sh' 'exit 137' >"$T/reach-40.ergo" || { report 40 fail 'writing the killed checker'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH="$ROOT/bin/landreach" LAND_ERGO= \
    LAND_ERGO_BUILD='mkdir -p bin && cp "$LAND_DRY_ROOT/reach-40.ergo" bin/ergo && chmod +x bin/ergo' \
    sh "$LAND" precheck --head "dry-40=$h" 2>&1)
  [ $? != 0 ] || { report 40 fail "a killed reach line passed the pre-check: $out"; return; }
  printf '%s\n' "$out" | grep -q '^REFUSED reach (killed, exit 137): .*check compiler/cmd/derivedump' ||
    { report 40 fail "the killed line is not refused as killed: $out"; return; }
  printf '%s\n' "$out" | grep -q '^KNOWN' &&
    { report 40 fail "a killed run printed KNOWN: $out"; return; }
  report 40 ok "reach-a-killed-run-is-refused: a reach line killed in the trial (exit 137, the kernel's memory kill) is REFUSED, never KNOWN, whatever the base does"
}

case41() {
  before=$(main_of)
  m=$(cd "$ROOT" && go run ./scripts/land/unreachable -C "$T/hub" "$before") || { report 41 fail 'counting main'; return; }
  # The call's text in a comment, in a string, a raw string and an
  # interpolated one: no call, so the head passes main's ceiling.
  h=$(mkhead dry-41 "$before" compiler/dry41/dry41.ergo 'package dry41

// Unreachable("a comment")
func dry41(n int) string {
	let a = "Unreachable(\"a string\")"
	let b = `Unreachable("a raw string")`
	"\(a)\(b) Unreachable(\(n))"
}') || { report 41 fail 'mkhead'; return; }
  out=$(sh "$LAND" precheck --head "dry-41=$h" 2>&1)
  [ $? = 0 ] || { report 41 fail "the text of a call in a comment or string was counted: $out"; return; }
  printf '%s\n' "$out" | grep -q 'Unreachable ratchet' &&
    { report 41 fail "the ratchet refused a head with no new call: $out"; return; }
  have=$(cd "$ROOT" && go run ./scripts/land/unreachable -C "$T/hub" "$h") || { report 41 fail 'counting the head'; return; }
  [ "$have" = "$m" ] || { report 41 fail "the head counts $have calls, main $m"; return; }
  report 41 ok "unreachable-ratchet-counts-calls-not-text: a head that adds Unreachable( only in a comment and in strings (plain, raw, interpolated) counts main's $m calls and passes the pre-check"
}

# case42: the std law ledger is a merge gate. TestStdLawLedger reads trees no
# package check sees (the runner file internal/lawledger/testdata/runners.txt
# and the test trees that declare its runners): a head that edits only that
# file matched no reach row and, under LAND_STD_CHECKS=after, no std line
# either, and left main 508 red (Landing 518). The seam LAND_STD_LAW_LEDGER
# shows where the lander runs it.
case42() {
  before=$(three)
  seam=$T/sll-42.sh
  red=$T/sll-42-red.sh
  count=$T/sll-42.count
  printf '%s
' 'printf x >>"$LAND_DRY_ROOT/sll-42.count"' >"$seam" ||
    { report 42 fail 'writing the seam'; return; }
  printf '%s
' 'echo dry-42-std-law-ledger-red' 'exit 1' >"$red" ||
    { report 42 fail 'writing the red seam'; return; }
  h=$(mkhead_edit dry-42 "$(main_of)" internal/lawledger/testdata/runners.txt) ||
    { report 42 fail 'mkhead'; return; }
  n() { wc -c <"$count" 2>/dev/null || echo 0; }

  # (a) the pre-check: with reach off (LAND_REACH=true) the trial is not
  # regenerated, so reach and its law ledger pre-check are skipped; the
  # candidate judges the same ledger.
  out=$(LAND_REACH=true LAND_STD_CHECKS=after LAND_STD_LAW_LEDGER="sh $seam" \
    sh "$LAND" precheck --head "dry-42=$h" 2>&1)
  [ $? = 0 ] || { report 42 fail "the pre-check refused a runners-only head: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- reach: skipped (off)' ||
    { report 42 fail "the pre-check did not skip reach when off: $out"; return; }
  [ "$(n | tr -d ' ')" = 0 ] ||
    { report 42 fail "the pre-check ran the std law ledger check with reach off: $out"; return; }

  # The reach rows name the same command when reach runs.
  out=$(LAND_REACH="$ROOT/bin/landreach" LAND_ERGO=/bin/true \
    sh "$LAND" precheck --head "dry-42=$h" 2>&1)
  [ $? = 0 ] || { report 42 fail "the reach pre-check failed: $out"; return; }
  printf '%s\n' "$out" | grep -q "TestStdLawLedger" ||
    { report 42 fail "reach does not name TestStdLawLedger for the runners file: $out"; return; }
  [ "$(n | tr -d ' ')" = 0 ] ||
    { report 42 fail 'a reach run that named TestStdLawLedger also ran the lander check'; return; }

  # (a) a pre-flight of the same head runs it under LAND_STD_CHECKS=after.
  out=$(LAND_STD_CHECKS=after LAND_STD_LAW_LEDGER="sh $seam" \
    sh "$LAND" preflight --group g42 --mode ordinary --head "dry-42=$h" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 42 fail "preflight exit $r: $out"; return; }
  printf '%s\n' "$out" | grep -q '^-- std law ledger: inputs changed (internal/lawledger/testdata/runners.txt' ||
    { report 42 fail "the pre-flight does not see the runners file: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- "== sh $seam" ||
    { report 42 fail "the pre-flight did not run the std law ledger check: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- the std checks (skipped: LAND_STD_CHECKS=after)' ||
    { report 42 fail "LAND_STD_CHECKS=after still ran the std line: $out"; return; }
  [ "$(n | tr -d ' ')" = 1 ] ||
    { report 42 fail "the pre-flight did not run the std law ledger check once: $out"; return; }

  # (b) a red check refuses the candidate cleanly and moves nothing (also with reach off).
  hb=$(mkhead_edit dry-42b "$(main_of)" internal/lawledger/testdata/runners.txt) ||
    { report 42 fail 'mkhead red'; return; }
  out=$(LAND_REACH=true LAND_STD_CHECKS=after LAND_STD_LAW_LEDGER="sh $red" \
    sh "$LAND" run --group d42 --mode ordinary --head "dry-42b=$hb" 2>&1)
  r=$?
  [ "$r" != 0 ] || { report 42 fail "a red std law ledger landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 42 fail "the hashes moved: $before -> $(three)"; return; }
  ! lease_open || { report 42 fail 'the lease is still open'; return; }
  lane_clean || { report 42 fail 'the batch lane is dirty'; return; }
  grep -q '^dry-42-std-law-ledger-red$' "$T/logs/gd42.log" &&
    grep -q '^REFUSED std law ledger (exit 1)' "$T/logs/gd42.log" &&
    grep -q '^DONE FAILED' "$T/logs/gd42.log" ||
    { report 42 fail 'the landing log does not run, refuse and fail the red ledger check'; return; }

  # (c) an unrelated docs edit skips the check.
  hd=$(mkhead dry-42-docs "$(main_of)" docs/dry-42.md 'dry 42 docs') ||
    { report 42 fail 'mkhead docs'; return; }
  out=$(LAND_STD_CHECKS=after LAND_STD_LAW_LEDGER="sh $seam" \
    sh "$LAND" preflight --group g42c --mode ordinary --head "dry-42-docs=$hd" 2>&1)
  r=$?
  [ "$r" = 0 ] || { report 42 fail "docs preflight exit $r: $out"; return; }
  printf '%s\n' "$out" | grep -q '^-- std law ledger: no input changed' ||
    { report 42 fail "a docs-only head did not say the ledger check skipped: $out"; return; }
  [ "$(n | tr -d ' ')" = 1 ] ||
    { report 42 fail 'a docs-only head ran the std law ledger check'; return; }
  [ "$(three)" = "$before" ] || { report 42 fail "the hashes moved: $before -> $(three)"; return; }
  report 42 ok "std-law-ledger-gates-a-runners-only-merge: with reach off (LAND_REACH=true) the pre-check skips the law ledger check; reach on names TestStdLawLedger; the candidate judges it under LAND_STD_CHECKS=after; a red one refuses the landing and moves nothing; a docs-only head skips it"
}

# c43_verdict LOG prints a landing log's verdict lines: VERIFY OK, or VERIFY
# FAILED with each failed line, and DONE.
c43_verdict() {
  grep -a -E '^(VERIFY OK|VERIFY FAILED: |  exit [0-9]+: |DONE )' "$1"
}

# c43_seed S runs seed S of case 43; on a failure it prints the draw and both
# outputs, sets c43_why and returns 1.
c43_seed() {
  s=$1
  d=$T/c43.$s
  fb=$d/boxes
  mkdir -p "$fb" || { c43_why='mkdir'; return 1; }
  awk -v s="$s" 'BEGIN {
    srand(s); k = 1 + int(rand() * 5)
    for (i = 1; i <= k; i++) {
      e = 0; if (s == 1 || rand() < 0.4) e = 1 + int(rand() * 3)
      fx = (i == 2 && s % 2 == 1) ? ": nb2fixpoint.sh; " : ""
      printf "%secho s%d.L%d >>\"$LAND_DRY_ROOT/ran-43\"; exit %d\n", fx, s, i, e
    } }' >"$d/lines"
  sed -n 's/.*echo \(s[0-9]*\.L[0-9]*\) .*/\1/p' "$d/lines" | sort >"$d/want.ran"
  [ $((s % 3)) != 0 ] || echo fail >"$fb/create.faults"
  [ $((s % 2)) != 0 ] || echo fetchfail >"$fb/setup.faults"
  case $((s % 4)) in
    0) echo lose ;;
    1) echo oom ;;
    2) printf 'net\nkill\n' ;;
    3) printf 'lose\noom\n' ;;
  esac >"$fb/job.faults"
  : >"$fb/calls"
  : >"$fb/consumed"
  set --
  while IFS= read -r l; do set -- "$@" --verify "$l"; done <"$d/lines"
  : >"$T/ran-43"
  hs=$(mkhead "dry-43-$s-seq" "$(main_of)") || { c43_why='mkhead'; return 1; }
  PATH="$T/fake43:$PATH" FAKE_BOXES=$fb FAKE_ORIGIN=$T/origin.git \
    sh "$LAND" run --group "d43s$s" --mode ordinary --head "dry-43-$s-seq=$hs" "$@" >"$d/seq.out" 2>&1
  rs=$?
  sort "$T/ran-43" >"$d/seq.ran"
  seqcalls=$(grep -c . "$fb/calls")
  : >"$T/ran-43"
  hb=$(mkhead "dry-43-$s-box" "$(main_of)") || { c43_why='mkhead'; return 1; }
  LAND_VERIFY_BOXES=3 LAND_BOX_STAGGER=0 LAND_BOX_BUILD=true \
    PATH="$T/fake43:$PATH" FAKE_BOXES=$fb FAKE_ORIGIN=$T/origin.git \
    sh "$LAND" run --group "d43b$s" --mode ordinary --head "dry-43-$s-box=$hb" "$@" >"$d/box.out" 2>&1
  rb=$?
  sort "$T/ran-43" >"$d/box.ran"
  c43_verdict "$T/logs/gd43s$s.log" >"$d/seq.verdict"
  c43_verdict "$T/logs/gd43b$s.log" >"$d/box.verdict"
  c43_why=
  if [ "$seqcalls" != 0 ]; then
    c43_why='the landing without LAND_VERIFY_BOXES called instabox'
  elif [ ! -s "$d/seq.verdict" ] || ! cmp -s "$d/seq.verdict" "$d/box.verdict" || [ "$rs" != "$rb" ]; then
    c43_why="the verdict differs (exit $rs without boxes, $rb with)"
  elif ! cmp -s "$d/want.ran" "$d/seq.ran" || ! cmp -s "$d/want.ran" "$d/box.ran"; then
    c43_why='a line did not run to an exit exactly once'
  elif [ ! -s "$fb/consumed" ] || [ "$(grep -c '^BOX-RETRY ' "$T/logs/gd43b$s.log")" != "$(grep -c . "$fb/consumed")" ]; then
    c43_why="$(grep -c . "$fb/consumed") box failure(s) drawn, $(grep -c '^BOX-RETRY ' "$T/logs/gd43b$s.log") BOX-RETRY line(s)"
  elif ! grep -q '^create ' "$fb/calls"; then
    c43_why='LAND_VERIFY_BOXES=3 made no box'
  elif grep -q nb2fixpoint.sh "$d/lines" && ! grep -q -- '^create .*--vcpus 16' "$fb/calls"; then
    c43_why="nb2fixpoint's box was not made large"
  elif [ -n "$(ls "$fb/boxes")" ]; then
    c43_why="boxes are left: $(ls "$fb/boxes" | tr '\n' ' ')"
  elif [ -n "$(git -C "$T/origin.git" for-each-ref refs/heads/hel)" ]; then
    c43_why="the scratch ref is left: $(git -C "$T/origin.git" for-each-ref --format='%(refname)' refs/heads/hel)"
  fi
  [ -n "$c43_why" ] || return 0
  echo "case 43 seed $s: $c43_why"
  echo "draw (one --verify a line; consumed faults: $(tr '\n' ' ' <"$fb/consumed")):"
  sed 's/^/  /' "$d/lines"
  echo "without LAND_VERIFY_BOXES (exit $rs; ran $(tr '\n' ' ' <"$d/seq.ran")):"
  sed 's/^/  /' "$d/seq.verdict"
  echo "with LAND_VERIFY_BOXES=3 (exit $rb; ran $(tr '\n' ' ' <"$d/box.ran")):"
  sed 's/^/  /' "$d/box.verdict"
  echo "the box landing's log, from its LIGHT VERIFY:"
  sed -n '/^== LIGHT VERIFY/,$p' "$T/logs/gd43b$s.log" | tail -n 40 | sed 's/^/  /'
  echo "replay: DRY_BOX_SEEDS=$s sh scripts/land/dry.sh 43"
  return 1
}

case43() {
  mkdir -p "$T/fake43" && cp "$ROOT/scripts/land/testdata/instabox.sh" "$T/fake43/instabox" &&
    chmod +x "$T/fake43/instabox" || { report 43 fail 'the stand-in instabox'; return; }
  for s in ${DRY_BOX_SEEDS:-1 2 3 4 5 6}; do
    c43_seed "$s" || { report 43 fail "LAND_VERIFY_BOXES seed $s: $c43_why"; return; }
  done
  report 43 ok "light-verify-runs-in-boxes: with LAND_VERIFY_BOXES=3, seeds ${DRY_BOX_SEEDS:-1 2 3 4 5 6} of green and red caller lines against stand-in boxes that fail creates, fetches and jobs (lost, killed, killed by memory, red by a failed toolchain download) print the verdict and DONE lines of the sequential landing, each line ran to an exit once, each box failure is one BOX-RETRY line, nb2fixpoint's box is large, and no box or scratch ref is left"
}

case44() {
  before=$(three)
  db=modules/sqlite/csqlite
  h=$(mkhead dry-44 "$(main_of)" "$db/dry44.ergo" 'func dry44() {}' modules/sqlite/dry44/dry44.ergo 'func dry44() {}') ||
    { report 44 fail 'mkhead'; return; }
  # The stand-in landreach prints the lines bin/landreach prints for these heads,
  # so the case needs no built bin/; DRY44_REACH=$PWD/bin/landreach runs the real one.
  printf '%s\n' 'cd "$REACH_ROOT" || exit 2' 'echo "env CI=1 $REACH_ERGO check modules/sqlite/dry44"' \
    "git diff --name-only \"\$REACH_DIFF\" | grep -q '^$db/' || exit 0" \
    "echo 'native only: $db (extern c at $db/csqlite.ergo:1)'" \
    "echo 'native only: modules/sqlite/native/sqlite (imports $db)'" >"$T/reach-44.sh" ||
    { report 44 fail 'writing the stand-in landreach'; return; }
  reach=${DRY44_REACH:-sh $T/reach-44.sh}
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN=true LAND_REACH="$reach" LAND_ERGO= \
    LAND_ERGO_BUILD='mkdir -p bin && printf "#!/bin/sh\n" >bin/ergo && chmod +x bin/ergo' \
    sh "$LAND" precheck --head "dry-44=$h" 2>&1)
  [ $? = 0 ] || { report 44 fail "the pre-check failed: $out"; return; }
  printf '%s\n' "$out" | grep -q 'bin/ergo check modules/sqlite/dry44$' ||
    { report 44 fail "the plain package has no reach line: $out"; return; }
  printf '%s\n' "$out" | grep ' check ' | grep -qF "$db" &&
    { report 44 fail "a reach line names the native-only package: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- "-- reach: native only: $db (extern c at $db/" ||
    { report 44 fail "the pre-check does not name the native-only package: $out"; return; }
  # The stand-in checker keeps the packages it is given and is red.
  printf '%s\n' 'printf "%s\n" "$@" >"$LAND_DRY_ROOT/native-44"' 'exit 1' >"$T/native-44.sh" ||
    { report 44 fail 'writing the red checker'; return; }
  out=$(LAND_REACH="$reach" LAND_NATIVE_ONLY="sh $T/native-44.sh" \
    sh "$LAND" run --group d44 --mode ordinary --head "dry-44=$h" 2>&1)
  [ $? != 0 ] || { report 44 fail "a red native-only package landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 44 fail "the hashes moved: $before -> $(three)"; return; }
  [ -e "$T/native-44" ] || { report 44 fail "the verify never ran the checker: $out"; return; }
  grep -qx "$db" "$T/native-44" && grep -qx 'modules/sqlite/native/sqlite' "$T/native-44" && ! grep -q 'dry44' "$T/native-44" ||
    { report 44 fail "the verify line checks $(tr '\n' ' ' <"$T/native-44"), not the package and its importers alone"; return; }
  grep -q "^  exit 1: the native-only packages' Ergo check: .*$db" "$T/logs/gd44.log" ||
    { report 44 fail "the red line is not named: $(tail -n 20 "$T/logs/gd44.log")"; return; }
  rm -f "$T/native-44"
  h=$(mkhead dry-44-plain "$(main_of)" modules/sqlite/dry44/dry44.ergo 'func dry44() {}') || { report 44 fail 'mkhead plain'; return; }
  out=$(LAND_REACH="$reach" LAND_NATIVE_ONLY="sh $T/native-44.sh" \
    sh "$LAND" run --group d44p --mode ordinary --head "dry-44-plain=$h" 2>&1)
  [ $? = 0 ] || { report 44 fail "the plain head did not land: $out"; return; }
  [ ! -e "$T/native-44" ] && ! grep -q 'native-only packages' "$T/logs/gd44p.log" ||
    { report 44 fail 'a landing with no native-only package has the line'; return; }
  report 44 ok "native-only-packages-are-checked-in-the-verify: no reach line names an extern c package to bin/ergo; the Light verify checks it and its importers on one line, red there lands nothing, and a landing that reaches none has no such line"
}

case45() {
  before=$(main_of)
  h=$(mkhead dry-45 "$before" compiler/syntax/dry45.ergo 'func dry45() {}') ||
    { report 45 fail 'mkhead 45'; return; }

  # 45a: with reach off (both LAND_REACH=true and LAND_REACH_CHECKS=off) and
  # tools on, precheck skips the trial's regeneration and checker build.
  printf '%s\n' 'printf x >"$LAND_DRY_ROOT/regen-45-off"' >"$T/regen-45-off.sh" ||
    { report 45 fail 'writing regen-45-off'; return; }
  printf '%s\n' 'printf x >"$LAND_DRY_ROOT/build-45-off"' >"$T/build-45-off.sh" ||
    { report 45 fail 'writing build-45-off'; return; }
  out=$(LAND_TOOLS=run LAND_REACH=true LAND_DERIVED_REGEN="sh $T/regen-45-off.sh" \
    LAND_ERGO= LAND_ERGO_BUILD="sh $T/build-45-off.sh" \
    sh "$LAND" precheck --head "dry-45=$h" 2>&1)
  [ $? = 0 ] || { report 45 fail "45a (LAND_REACH=true) precheck failed: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- reach: skipped (off)' ||
    { report 45 fail "45a: LAND_REACH=true did not skip reach: $out"; return; }
  ! printf '%s\n' "$out" | grep -q 'regenerate the derived files in the trial' ||
    { report 45 fail "45a: LAND_REACH=true regenerated the trial: $out"; return; }
  [ ! -e "$T/regen-45-off" ] && [ ! -e "$T/build-45-off" ] ||
    { report 45 fail '45a: LAND_REACH=true ran trial regen or checker build'; return; }

  out=$(LAND_TOOLS=run LAND_REACH_CHECKS=off LAND_DERIVED_REGEN="sh $T/regen-45-off.sh" \
    LAND_ERGO= LAND_ERGO_BUILD="sh $T/build-45-off.sh" \
    sh "$LAND" precheck --head "dry-45=$h" 2>&1)
  [ $? = 0 ] || { report 45 fail "45a (LAND_REACH_CHECKS=off) precheck failed: $out"; return; }
  printf '%s\n' "$out" | grep -qF -- '-- reach: skipped (off)' ||
    { report 45 fail "45a: LAND_REACH_CHECKS=off did not skip reach: $out"; return; }
  [ ! -e "$T/regen-45-off" ] && [ ! -e "$T/build-45-off" ] ||
    { report 45 fail '45a: LAND_REACH_CHECKS=off ran trial regen or checker build'; return; }

  # 45b: with reach on, precheck still regenerates in the trial tree.
  printf '%s\n' 'printf "%s\n" "$PWD" >"$LAND_DRY_ROOT/regen-45-on"' ': >regen-45-made' >"$T/regen-45-on.sh" ||
    { report 45 fail 'writing regen-45-on'; return; }
  printf '%s\n' '#!/bin/sh' 'test -f regen-45-made || exit 1' \
    'mkdir -p bin && printf "#!/bin/sh\nexit 0\n" >bin/ergo && chmod +x bin/ergo' >"$T/build-45-on.sh" ||
    { report 45 fail 'writing build-45-on'; return; }
  out=$(LAND_TOOLS=run LAND_DERIVED_REGEN="sh $T/regen-45-on.sh" \
    LAND_REACH='printf "true\n"' LAND_ERGO= LAND_ERGO_BUILD="sh $T/build-45-on.sh" \
    sh "$LAND" precheck --head "dry-45=$h" 2>&1)
  [ $? = 0 ] || { report 45 fail "45b (reach on) precheck failed: $out"; return; }
  got_r=$(cat "$T/regen-45-on" 2>/dev/null)
  case $got_r in */tree) ;; *) report 45 fail "45b: reach-on regen did not run in the trial tree: $out"; return ;; esac
  printf '%s\n' "$out" | grep -q '^== regenerate the derived files in the trial' ||
    { report 45 fail "45b: reach-on precheck has no trial regeneration line: $out"; return; }

  # 45c: bump landing editing compiler/syntax, reach off, LAND_TOOLS=skip:
  # 0 trial regen, 0 build/generator lines before the candidate starts,
  # linked #1 before bodies, both bodies and stdsnap run, linked #2 after
  # stdsnap, and 1 build-ergo.sh after stdsnap.
  out=$(LAND_REACH=true \
    LAND_BODIES='touch "$LAND_DRY_ROOT/ran-45-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-45-stdsnap"' \
    sh "$LAND" run --group d45 --head "dry-45=$h" 2>&1)
  [ $? = 0 ] || { report 45 fail "45c: land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 45 fail "45c: $got"; return; }
  log=$T/logs/gd45.log
  grep -q '^# landing gd45 MODE bump' "$log" ||
    { report 45 fail '45c: syntax edit did not derive bump mode'; return; }
  [ "$(grep -c 'regenerate the derived files in the trial' "$log")" = 0 ] ||
    { report 45 fail '45c: log has trial regeneration with reach off'; return; }
  merge_line=$(grep -n '^== merge_tip ' "$log" | head -n 1 | cut -d: -f1)
  [ -n "$merge_line" ] || { report 45 fail '45c: no merge_tip line in log'; return; }
  [ "$(head -n "$merge_line" "$log" | grep -Ec '^== (go run \./scripts/linked|sh scripts/build-ergo\.sh|regenerate the derived|build the trial)')" = 0 ] ||
    { report 45 fail '45c: build or generator line appeared before the candidate started'; return; }
  [ -f "$T/ran-45-bodies" ] && [ -f "$T/ran-45-stdsnap" ] ||
    { report 45 fail '45c: syntax edit did not run both bodies and stdsnap'; return; }
  [ "$(grep -cx '== sh scripts/build-ergo.sh' "$log")" = 1 ] ||
    { report 45 fail "45c: expected 1 build-ergo.sh line, got $(grep -cx '== sh scripts/build-ergo.sh' "$log")"; return; }
  [ "$(grep -cx '== go run ./scripts/linked' "$log")" = 2 ] ||
    { report 45 fail "45c: expected 2 scripts/linked lines, got $(grep -cx '== go run ./scripts/linked' "$log")"; return; }
  l1=$(grep -nx '== go run ./scripts/linked' "$log" | sed -n '1p' | cut -d: -f1)
  l2=$(grep -nx '== go run ./scripts/linked' "$log" | sed -n '2p' | cut -d: -f1)
  b=$(grep -n '^-- bodies: inputs changed' "$log" | head -n 1 | cut -d: -f1)
  s=$(grep -n '^-- stdsnap: inputs changed' "$log" | head -n 1 | cut -d: -f1)
  be=$(grep -nx '== sh scripts/build-ergo.sh' "$log" | head -n 1 | cut -d: -f1)
  [ -n "$l1" ] && [ -n "$b" ] && [ -n "$s" ] && [ -n "$l2" ] && [ -n "$be" ] &&
    [ "$l1" -lt "$b" ] && [ "$b" -lt "$s" ] && [ "$s" -lt "$l2" ] && [ "$l2" -lt "$be" ] ||
    { report 45 fail "45c: wrong order (l1=$l1 bodies=$b stdsnap=$s l2=$l2 build=$be)"; return; }

  # 45d: a bump head whose internal/linked is stale and whose plain run asks
  # for -bootstrap falls back to -bootstrap, feeds fresh internal/linked to
  # bodies_make, and lands with internal/linked fresh in the regenerate commit.
  h2=$(mkhead dry-45b "$got" compiler/syntax/dry45b.ergo 'func dry45b() {}' internal/linked/dry45.txt 'stale-linked-45b') ||
    { report 45 fail 'mkhead 45b'; return; }
  printf '%s\n' \
    '#!/bin/sh' \
    'if [ "${1:-}" != -bootstrap ]; then' \
    '  if [ ! -f "$LAND_DRY_ROOT/linked-45-bootstrapped" ]; then' \
    '    echo "linked: node layout 1 behind layout 2: regenerate in two stages: go run ./scripts/linked -bootstrap" >&2' \
    '    exit 1' \
    '  fi' \
    '  printf "fresh-linked-run2\n" >internal/linked/dry45.txt' \
    '  exit 0' \
    'fi' \
    ': >"$LAND_DRY_ROOT/linked-45-bootstrapped"' \
    'printf "fresh-linked-bootstrapped\n" >internal/linked/dry45.txt' >"$T/linked-45.sh" ||
    { report 45 fail 'writing linked-45.sh'; return; }
  out=$(LAND_REACH_CHECKS=off \
    LAND_LINKED="sh $T/linked-45.sh" \
    LAND_BODIES='grep -qx fresh-linked-bootstrapped internal/linked/dry45.txt && touch "$LAND_DRY_ROOT/ran-45b-bodies"' \
    LAND_STDSNAP='touch "$LAND_DRY_ROOT/ran-45b-stdsnap"' \
    sh "$LAND" run --group d45b --head "dry-45b=$h2" 2>&1)
  [ $? = 0 ] || { report 45 fail "45d: bootstrap/stale-linked landing failed: $out"; return; }
  got2=$(landed_once "$got") || { report 45 fail "45d: $got2"; return; }
  [ -f "$T/linked-45-bootstrapped" ] ||
    { report 45 fail '45d: scripts/linked did not fall back to -bootstrap'; return; }
  [ -f "$T/ran-45b-bodies" ] && [ -f "$T/ran-45b-stdsnap" ] ||
    { report 45 fail '45d: bodies did not see fresh internal/linked from run 1 or stdsnap did not run'; return; }
  got_linked=$(git -C "$T/hub" show "$got2:internal/linked/dry45.txt" 2>/dev/null)
  [ "$got_linked" = fresh-linked-run2 ] ||
    { report 45 fail "45d: landed internal/linked is not fresh ($got_linked)"; return; }
  got_subj=$(git -C "$T/hub" log -1 --format=%s "$got2")
  [ "$got_subj" = "chore: regenerate after landing gd45b" ] ||
    { report 45 fail "45d: regenerate commit missing ($got_subj)"; return; }
  [ "$(grep -cx '== sh scripts/build-ergo.sh' "$T/logs/gd45b.log")" = 1 ] ||
    { report 45 fail '45d: expected 1 build-ergo.sh line'; return; }

  report 45 ok "reach-off-and-single-cli-build: reach off builds/regenerates nothing before the candidate, bump runs linked before bodies and after stdsnap with 1 build-ergo.sh after stdsnap, -bootstrap fallback works and stale internal/linked lands fresh; reach on still regenerates the trial"
}

for c in $cases; do
  case $c in
    1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 18 | 19 | 20 | 21 | 22 | 23 | 24 | 25 | 26 | 27 | 28 | 29 | 30 | 31 | 32 | 33 | 34 | 35 | 36 | 37 | 38 | 39 | 40 | 41 | 42 | 43 | 44 | 45) "case$c" ;;
    *) echo "dry: no case $c" >&2; exit 2 ;;
  esac
done
if [ "$fails" -gt 0 ]; then
  echo "dry: $fails case(s) failed; scratch kept at $T"
  exit 1
fi
case $T in */land-dry.??????) rm -rf "$T" ;; esac
exit 0
