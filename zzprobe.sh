r() { echo "== $1"; shift; "$@"; echo "EXIT $?"; }
r A1 sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root . 2>&1 | tail -3'
go build -o /tmp/zzapply ./zzapply || exit 9
L=compiler/nb2/fromcheck/testdata/mutants.json
for pair in fromcheck-lent-closer-argument-leaks:LentCloserIsClosedByItsFrame fromcheck-task-capture-closed-by-its-binding-frame:CaptureMovedIntoATaskClosesAtItsEnd fromcheck-close-releases-its-own-operand:LentCloserIsClosedByItsFrame; do
  row=${pair%%:*}; law=${pair##*:}
  echo "== MUTANT $row"
  /tmp/zzapply $L $row || exit 8
  (cd compiler && ../bin/ergo test --fresh -k "^$law\$" ./nb2/fromcheck 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-260)
  /tmp/zzapply $L $row -undo || exit 8
done
echo "== MUTANTS OUT"
(cd compiler && ../bin/ergo test --fresh -k '^(LentCloserIsClosedByItsFrame|CaptureMovedIntoATaskClosesAtItsEnd)$' ./nb2/fromcheck 2>&1 | grep -a -E '^(ok|FAIL|PASS)' | cut -c1-260)
rm -r zzapply
git status --short
r DONE sh zzdone.sh
r FROMCHECK-LAWS sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck ./nb2/laws > /tmp/fl.out 2>&1; e=$?; grep -a -E "^(FAIL|REFUSED|PASS|error)" /tmp/fl.out | cut -c1-300 | tail -8; exit $e'
r CHECKAPPLY sh -c 'cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -2'
r A3 sh -c 'go test -count=1 -timeout 0 -run "^(TestSealingIsTheVisibilityRule|TestStdOperationTypesHaveLaws|TestExternArgumentClauses|TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)\$" ./internal/stage0/check ./internal/stage0/stdlib 2>&1 | tail -3'
r A4 sh -c 'go test -count=1 -timeout 0 -run "^TestNativeExternRowsResolve\$" ./std 2>&1 | tail -2'
r A5 sh -c 'go test -count=1 -timeout 0 -run "^TestStdSnapshotIsCurrent\$" ./internal/stage0front -update-std-snapshot 2>&1 | tail -2; e=$?; git checkout -q -- internal/stage0front/stdsnap internal/stage0front/stdsnap_gen.go; exit $e'
