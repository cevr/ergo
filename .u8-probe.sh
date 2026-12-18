d=$(mktemp -d /tmp/u8p.XXXXXX)
cd compiler && ../bin/ergo build -o "$d/ergo-nb2" ./cmd/ergo-nb2 || exit 3
cd ../std && "$d/ergo-nb2" test -k "(^|[.])(DefectInMaskNeverCutsCleanupAndUnlocksRef|SetPoliciesDecideRestartLogAndStopSiblings)\$" ./tasks ./sync > "$d/out.log" 2>&1
echo rc=$?
grep -a -v '^ok' "$d/out.log" | cut -c1-600 | tail -40
cd ../compiler && ../bin/ergo test -k InterpModelsSetPolicyAndRefPoisonAsTheRuntime ./nb2/interp 2>&1 | cut -c1-600 | tail -30
