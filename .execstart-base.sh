set +e
R0=$PWD
B=$(mktemp -d /tmp/execstart-base.XXXXXX)
git archive d91e0d0917 | tar -x -C "$B" || exit 4
cd "$B" || exit 5
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 6
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
o=$(mktemp -d /tmp/execstart-bc.XXXXXX)
run() { (cd "$R/$1" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$4" test --fresh -j 1 "$2") > "$o/$3" 2>&1 < /dev/null; echo "EXIT $3 $?"; }
for p in "std ./exec exec" "std ./process process" "modules/git ./oracle oracle" "modules/git ./revisions revisions" "modules/work ./git workgit"; do
  set -- $p
  run $1 $2 n-$3 ergo-self
  run $1 $2 g-$3 ergo
done
for f in exec process oracle revisions workgit; do
  for t in n g; do
    echo "== $t-$f ok=$(grep -a -c '^ok ' $o/$t-$f) FAIL=$(grep -a -c '^FAIL' $o/$t-$f) REFUSED=$(grep -a -c '^REFUSED' $o/$t-$f)"
    grep -a -E '^FAIL' $o/$t-$f | cut -c1-300 | head -6
  done
done
echo "== go-route verdicts of the start laws"
grep -a -h -E 'AgreeWithGo|AgreesWithGo|StartAgreesWithRun|StartMergedInterleavesRun|Runner\.(CleanupRunsBeforeReturn|DefectIsCrashed|ModelAgrees|StepsIsExceeded|TimeIsExpired)' $o/g-exec $o/g-process $o/g-oracle | cut -c1-200
