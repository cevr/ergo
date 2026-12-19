T=compiler/nb2/interp/timeline.ergo
B=$(mktemp /tmp/opencode/immcb.XXXXXX)
cp "$T" "$B"
n=$(grep -c '^		try taskAlarmSettle(m, c)$' "$T"); echo "mutant sites $n"
sed -i '/^		try taskAlarmSettle(m, c)$/d' "$T"
(cd compiler && ../bin/ergo test -k "TaskAlarmStopsAParkedTaskAtAdvance" ./nb2/fromcheck 2>&1 | grep -E "^(ok|FAIL|PASS|---)|law" | cut -c1-300 | head -8)
cp "$B" "$T"
git diff --quiet -- "$T" && echo restored
(cd compiler && ../bin/ergo test -k "TaskAlarmStopsAParkedTaskAtAdvance" ./nb2/fromcheck 2>&1 | tail -2)
systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 7200s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp' > /tmp/opencode/acc2.log 2>&1
echo "ACCEPT2 exit $?"
grep -E "^(PASS|FAIL)" /tmp/opencode/acc2.log | tail -3
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 1800s go run ./scripts/residue > /tmp/opencode/acc5.log 2>&1
echo "ACCEPT5 exit $?"
tail -2 /tmp/opencode/acc5.log
d=$(mktemp -d /tmp/opencode/immc.XXXXXX) && { systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o "$1/ergo-nb2" ./cmd/ergo-nb2) && cd std && "$1/ergo-nb2" test -k "(^|[.])(CancelBeforeFireNeverStops|AlarmOutlivesItsTask|StopOfWaiterStillInterrupts|SleepAdvancesNow)\$" ./task > "$1/out.log" 2>&1' sh "$d"; rc=0; grep -a -E '^(ok|FAIL|REFUSED|DISAGREE|panic)' "$d/out.log" | cut -c1-200; for n in CancelBeforeFireNeverStops AlarmOutlivesItsTask StopOfWaiterStillInterrupts SleepAdvancesNow; do grep -q -E "^ok (law |test )?([A-Za-z0-9_]+[.])*$n([[:space:]]|$)" "$d/out.log" || { echo "ergo-nb2 test did not pass $n"; rc=1; }; done; rm -rf "$d"; [ $rc -eq 0 ]; }
echo "DONE exit $?"
