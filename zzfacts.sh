R=$(pwd)
B=$(mktemp -d /tmp/fltbase.XXXXXX)
git archive 731b4cb84ac72eefc810875ee8e1cffbc9fced58 | tar -x -C "$B" || { echo "NO BASE ARCHIVE"; exit 3; }
(cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo "BASE BUILD FAILED"; exit 4; }
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo "HEAD BUILD FAILED"; exit 5; }
for pk in std/testing examples/admit/memory examples/backups/keeper examples/bookmarks/disk examples/csvreport/report examples/deps/resolve examples/download/domain examples/fetchpool/pool examples/quota/console examples/router/memory examples/station-stats/weather modules/aws/memory modules/domain/file modules/domain/memory modules/infra-local/local modules/infra/memory modules/orchestrate/memory modules/sqlite/sqlitetest modules/web modules/work/memory; do
  m=$pk; while [ ! -f "$m/ergo.mod" ] && [ "$m" != "." ]; do m=$(dirname "$m"); done
  rel=./$(echo "$pk" | sed "s#^$m##; s#^/##"); [ "$rel" = "./" ] && rel=.
  for side in base head; do
    if [ $side = base ]; then T=$B; else T=$R; fi
    out=$(cd "$T/$m" && ERGO_STD=$T/std timeout 1200 "$T/bin/ergo-self" test --fresh -j 1 "$rel" 2>&1); rc=$?
    okn=$(printf '%s\n' "$out" | grep -a -c '^ok ')
    fn=$(printf '%s\n' "$out" | grep -a -c '^FAIL [lt]')
    rn=$(printf '%s\n' "$out" | grep -a -c '^REFUSED ')
    echo "FACT $pk $side exit $rc ok $okn FAIL $fn REFUSED $rn"
    printf '%s\n' "$out" | grep -a -E '^(FAIL|REFUSED) (law|test) [A-Za-z]*(Faulty|Fault|Inject)' | cut -c1-260 | sed "s#^#  $side: #"
    if [ $side = head ]; then printf '%s\n' "$out" | grep -a -E '^FAIL (law|test)' | cut -c1-260 | sed "s#^#  HEADFAIL: #"; fi
  done
done
echo FACTS-END
