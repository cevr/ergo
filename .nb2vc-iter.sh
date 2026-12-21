R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -20 /tmp/b.log; exit 9; }
cd compiler
../bin/ergo fmt ./nb2/interp ./nb2/fromcheck 2>&1 | grep -v "already formatted" | tail -5
for l in VirtualTimeEndsAParkedBodyAtItsDeadlineAsAnAdvanceDoes AfterEndsAParkedBodyAtItsDeadline InterpTaskExitRaisesTheDefectInTheJoiner InterpContainsFiberDefectWithZeroRCLeak InterpModelsSetPolicyAndRefPoisonAsTheRuntime VirtualSleepsOverlap; do timeout 1800 ../bin/ergo test --fresh -j 2 ./nb2/interp --law $l 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|DISAGREE|error|nb2)" | cut -c1-400; done
for l in TaskWaitOfAStoppedTaskIsNeverItsRowsFailure TaskStopStopsAParkedTask; do timeout 1800 ../bin/ergo test --fresh -j 2 ./nb2/fromcheck --law $l 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|DISAGREE|error|nb2)" | cut -c1-400; done
cd $R/scratchvc
echo Q-SELF; ERGO_STD=$R/std CI=1 timeout 600 ../bin/ergo-self test --fresh -j 1 ./q 2>&1 | grep -v "runs: --fresh" | tail -8
echo Q-GO; ERGO_STD=$R/std CI=1 timeout 600 ../bin/ergo test --fresh -j 1 ./q 2>&1 | grep -v "runs: --fresh" | tail -8
