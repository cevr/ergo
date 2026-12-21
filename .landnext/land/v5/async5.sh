#!/bin/sh
# async5.sh = async4.sh with its ledger loop judging one line per package (below). async4.sh's own words follow.
# async4.sh N MAIN BASE [WIDTH] = async3.sh's table with its lines run WIDTH at a time (default 4), each stream in a lane of its own (a fresh mutant row edits its tree),
# and one line per added ledger row. Why (2026-12-09, owner: the loop faster by orders of magnitude): Landing 495's table ran 40 lines one after another in 5 h 22 m;
# their sum is the same work, the wait is now the widest stream. Same record: async/N.tsv (exit TAB seconds TAB line, in line order), async/N-logs/K.log.
# Every line always runs; a red here is a known-reds row and a fix unit, never a rollback (a wrong value is: revert the head).
# A line is taken with the shell's noclobber (O_EXCL), NOT mkdir: this host's mkdir is uutils coreutils 0.10.0 and two processes both "succeed" on one directory (measured 2026-12-09: 21 of 400 takes doubled; noclobber and ln -s: 0).
# ASYNC_LIST_ONLY=1 with WIDTH 1: print the derived lines (MEM TAB COMMAND) and stop; nothing runs.
# Test switches (never set in a real run): ASYNC_TEST_LINES=FILE (lines "MEM<TAB>COMMAND" instead of the derived list) and ASYNC_TEST_DIR=DIR (streams run in DIR/sI, no lanes, no build;
# with ASYNC_TEST_BUILD=1 each stream builds as a real one does).
V5=$(cd "$(dirname "$0")" && pwd)
n=$1; main=$2; base=$3; W=${4:-4}; H0=/home/exedev/Developer/personal/ergo; A=${ASYNC_OUT:-$H0/tmp/orchestrate/wf10-hel/land/async}; out=$A/$n.tsv; L=$A/$n-logs; Q=$A/$n-queue
[ -n "$n" ] && [ -n "$main" ] && [ -n "$base" ] || { echo "usage: async5.sh N MAIN BASE [WIDTH]"; exit 9; }
[ ! -e "$Q" ] || { echo "ASYNC $n: $Q exists: a table of this landing ran or is running; remove it to run again"; exit 9; }
mkdir -p $L $Q; : > $out
lane_of() { if [ -n "$ASYNC_TEST_DIR" ]; then echo "$ASYNC_TEST_DIR/s$1"; else echo "/workspaces/.work/ergo/async-$n-s$1"; fi; }
i=1; while [ $i -le $W ]; do d=$(lane_of $i)
  if [ -n "$ASYNC_TEST_DIR" ]; then mkdir -p "$d"; else t=0; while [ ! -d "$d" ] && [ $t -lt 3 ]; do (cd / && sh $H0/scripts/lanework/lanework.sh create async-$n-s$i $main) 2>&1 | tail -1; t=$((t+1)); [ -d "$d" ] || sleep 20; done; [ "$(git -C "$d" rev-parse HEAD 2>/dev/null)" = "$main" ] || { echo "ASYNC $n: stream lane $d is not at $main"; exit 9; }; fi
  i=$((i+1)); done
k=0
line() { mem=$1; shift; k=$((k+1)); printf '%s\n' "$mem" > $Q/$k.mem; printf '%s\n' "$*" > $Q/$k.cmd; }
if [ -n "$ASYNC_TEST_LINES" ]; then while IFS="$(printf '\t')" read -r m c; do [ -n "$c" ] && line "$m" "$c"; done < "$ASYNC_TEST_LINES"; else cd "$(lane_of 1)" || exit 9
line 8G "go run ./scripts/residue"
line 8G "go test -count=1 -timeout 30m ./internal/residue"
line 8G "go vet ./cmd/... ./internal/selfhostcheck/... ./scripts/..."
line 16G "go test -count=1 -short -timeout 40m ./internal/stage0/check"
line 8G "go test -count=1 -timeout 20m ./internal/stage0/fix"
line 16G "go test -count=1 -short -timeout 60m ./internal/stage0/lower"
line 16G "go test -count=1 -timeout 15m -run '^(TestFormsAgree|TestConstFoldPlaces)\$' ./internal/stage0/lower"
line 16G "go test -count=1 -timeout 60m ./internal/stage0/stdlib"
line 16G "go test -count=1 -short -timeout 40m ./internal/stage0/lint"
line 16G "go run ./scripts/examples"
# async5 (2026-12-13): ONE judged line per package, not one per added row (the table of main 513 held 440 single-row lines, each
# rebuilding its package: about ten hours). The rows judged are the rows whose name is new OR whose from, to or file text changed
# (rows-to-judge.py; a row that only moved is not judged). The line passes only on "mutants: N judged: N killed", N the rows named.
for l in $(git diff --name-only $base $main | grep 'testdata/mutants.json$'); do
  p=$(dirname $(dirname $l)); [ -f "$l" ] || continue; rm=24G
  # (the root, 2026-12-18) A ledger with no .go row is judged by the Ergo runner from the repository root: since b84745384b (on main 575) the Go runner refuses it
  # ("no row names a .go file": 66 of table 575's 81 red lines were this script's own). The stream builds bin/ergo-self once, at its first such line.
  if grep -q '\.go"' "$l"; then eo=0; else eo=1; fi
  SELF='{ [ -x bin/ergo-self ] || sh scripts/build-ergo.sh > bin/ergo-self.build.log 2>&1; }'
  if [ $eo = 1 ]; then line 16G "$SELF && bin/ergo-self verify mutants --check-apply ./$p"; else line 16G "go run ./scripts/mutants -check-apply $p"; fi
  git show "$base:$l" > $Q/ledger.base 2>/dev/null || : > $Q/ledger.base
  git show "$main:$l" > $Q/ledger.main || { echo "ASYNC $n: git cannot show $l at $main"; exit 9; }
  names=$(python3 $V5/rows-to-judge.py $Q/ledger.base $Q/ledger.main) || { echo "ASYNC $n: the ledger $l does not parse (rows-to-judge.py)"; exit 9; }
  # (the root, 2026-12-20, own-scripts 9) THE JUDGE IS PICKED PER ROW in a ledger the Go runner judges: a row whose killer is a form only the Ergo judge reads
  # (fixture:, command:, refute:) gets its own line on bin/ergo-self; the Go runner is never asked for it (table 597 line 81: "names no suite", exit 2, the whole std/fs line red).
  spec=""; if [ $eo = 0 ]; then spec=$(python3 $V5/rows-to-judge.py $Q/ledger.base $Q/ledger.main ergo-form) || { echo "ASYNC $n: rows-to-judge.py ergo-form failed on $l"; exit 9; }; names=$(python3 $V5/rows-to-judge.py $Q/ledger.base $Q/ledger.main rest) || { echo "ASYNC $n: rows-to-judge.py rest failed on $l"; exit 9; }; fi
  rm -f $Q/ledger.base $Q/ledger.main
  ns=$(echo $spec | wc -w); if [ "$ns" -gt 0 ]; then line $rm "$SELF && bin/ergo-self verify mutants --fresh -k ':($(echo $spec | tr ' ' '|')) ' ./$p 2>&1 | tee $L/rows-$(echo $p | tr / _)-ergoform.log | grep -a '^summary:' | grep -Eq '^summary: $ns killed, 0 survived, 0 invalid, 0 unjudged'"; fi
  nr=$(echo $names | wc -w); [ "$nr" -gt 0 ] || continue
  if [ $eo = 1 ]; then line $rm "$SELF && bin/ergo-self verify mutants --fresh -k ':($(echo $names | tr ' ' '|')) ' ./$p 2>&1 | tee $L/rows-$(echo $p | tr / _).log | grep -a '^summary:' | grep -Eq '^summary: $nr killed, 0 survived, 0 invalid, 0 unjudged'"; continue; fi
  line $rm "go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^($(echo $names | tr ' ' '|'))$' $p 2>&1 | tee $L/rows-$(echo $p | tr / _).log | grep -a '^mutants:' | grep -Eq '^mutants: $nr judged: $nr killed([^0-9]|\$)'"
done
for d in $(git diff --name-only $base $main -- 'compiler/*.ergo' 'compiler/**/*.ergo' | grep -v '/testdata/' | sed 's#/[^/]*$##' | sort -u); do
  [ -d "$d" ] || continue; line 16G "cd compiler && ../bin/ergo test --fresh -j 2 ./${d#compiler/}" 2>/dev/null || true
done
for m in $(git diff --name-only $base $main -- modules examples | cut -d/ -f1,2 | sort -u); do [ -f $m/ergo.mod ] && line 8G "cd $m && \$LANE_ROOT/bin/ergo test -j 4 ./..."; done
line 24G "go test -count=1 -timeout 60m -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck"
line 24G "go test -count=1 -timeout 90m -run '^TestCompilerFactsAgree$' ./internal/selfhostcheck"
# The two copy guards of the lowered Go (since 2026-12-14: TestNb2FbSharesItsPackage was red on main 537 and 538 and only a batch showed it).
line 16G "go test -count=1 -timeout 110m -run '^(TestNb2FbSharesItsPackage|TestCheckLoadSharesInterfaces)$' ./internal/selfhostcheck"
line 24G "go test -count=1 -timeout 60m -run '^TestCompilerEvalAgrees$' ./internal/selfhostcheck"
line 16G "go test -count=1 -timeout 40m -run '^TestSelfHostedLintHoldsCeilings$' ./internal/selfhostcheck"
# A changed Go directory is tested in ITS Go module (the nearest go.mod above it): Landing 498's table ran ./modules/atlas/kernel/luauvm/shim from the main module ("main module does not contain package": a red line that was the table's own).
gomod() { gm=$1; while [ "$gm" != . ] && [ ! -f "$gm/go.mod" ]; do gm=$(dirname "$gm"); done; echo "$gm"; }
git diff --name-only --diff-filter=d $base $main -- '*.go' | grep -v '^internal/stage0/\|^internal/linked/' | while IFS= read -r gf; do gd=$(dirname "$gf"); echo "$(gomod "$gd") $gd"; done | sort -u > $Q/godirs
for gm in $(cut -d' ' -f1 $Q/godirs | sort -u); do if [ "$gm" = . ]; then line 16G "go test -count=1 -short -timeout 75m $(awk '$1=="."{print "./" $2}' $Q/godirs | tr '\n' ' ')"; else line 16G "cd $gm && go test -count=1 -short -timeout 75m $(awk -v m="$gm" '$1==m{d=substr($2,length(m)+2); print (d=="" ? "." : "./" d)}' $Q/godirs | tr '\n' ' ')"; fi; done
fi
[ $k -gt 0 ] || { echo "ASYNC $n: no lines derived"; exit 9; }
if [ -n "$ASYNC_LIST_ONLY" ]; then j=1; while [ $j -le $k ]; do printf '%s\t%s\n' "$(cat $Q/$j.mem)" "$(cat $Q/$j.cmd)"; j=$((j+1)); done; rm -rf "$Q"; [ -n "$ASYNC_TEST_DIR" ] || (cd /workspaces/ergo && sh $H0/scripts/lanework/lanework.sh remove "$(lane_of 1)" --force > /dev/null 2>&1); exit 0; fi
echo "$k" > $Q/count; echo "ASYNC $n at $main: $k lines, $W streams, started $(date -u +%FT%TZ)"
stream() { i=$1; d=$(lane_of $i); cd "$d" || exit 9; export LANE_ROOT="$d"
  if [ -z "$ASYNC_TEST_DIR" ]; then . .git/lane.env; unset GOMEMLIMIT GOFLAGS; export GOMAXPROCS=4; fi
  if [ -z "$ASYNC_TEST_DIR" ] || [ -n "$ASYNC_TEST_BUILD" ]; then sh "$V5/../build-tree-ergo.sh" --only-stage0 > $L/build-s$i.log 2>&1 || { echo "stream $i: bin/ergo does not build: it takes no line"; return 1; }; fi
  j=1; while [ $j -le $k ]; do
    if ( set -C; : > $Q/$j.taken ) 2>/dev/null; then mem=$(cat $Q/$j.mem); c=$(cat $Q/$j.cmd); s=$(date +%s)
      (cd "$d" && systemd-run --user --scope -q -p MemoryMax=$mem -p MemorySwapMax=0 -- nice -n 19 timeout 7200 sh -c "$c" > $L/$j.log 2>&1 < /dev/null); r=$?
      printf '%s\t%s\t%s\n' "$r" "$(( $(date +%s) - s ))" "$c" > $Q/$j.row; echo "line $j (stream $i) exit $r in $(( $(date +%s) - s )) s: $(echo "$c" | cut -c1-110)"; fi
    j=$((j+1)); done; }
t0=$(date +%s); i=1; while [ $i -le $W ]; do stream $i & i=$((i+1)); done; wait
j=1; miss=0; while [ $j -le $k ]; do if [ -f $Q/$j.row ]; then cat $Q/$j.row >> $out; else miss=$((miss+1)); printf '%s\t%s\t%s\n' "NOT-RUN" "0" "$(cat $Q/$j.cmd)" >> $out; fi; j=$((j+1)); done
dirty=0; i=1; while [ $i -le $W ]; do d=$(lane_of $i); if [ -z "$ASYNC_TEST_DIR" ]; then x=$(git -C "$d" status --short | grep -vc '^?? bin'); dirty=$((dirty+x)); [ "$x" = 0 ] && (cd /workspaces/ergo && sh $H0/scripts/lanework/lanework.sh remove "$d" --force > /dev/null 2>&1) || echo "stream lane KEPT (dirty $x): $d"; fi; i=$((i+1)); done
echo "ASYNC $n at $main: lines $k, red $(awk -F'\t' '$1!=0' $out | grep -c .), not run $miss, dirty $dirty, wall $(( $(date +%s) - t0 )) s, sum of lines $(awk -F'\t' '{s+=$2} END{print s+0}' $out) s"
awk -F'\t' '$1!=0 {print "RED line " NR " exit " $1 " (" $2 " s): " $3}' $out | cut -c1-260
j=1; while [ $j -le $k ]; do f=$(grep -a -E '^--- FAIL' $L/$j.log 2>/dev/null | awk '{print $3}' | sort -u | tr '\n' ' '); [ -n "$f" ] && echo "line $j failing: $f" | cut -c1-600; j=$((j+1)); done
[ $miss = 0 ] || exit 8
