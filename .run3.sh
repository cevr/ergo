set -u
date
cd compiler && ../bin/ergo fmt cmd/ergo/mutants_cmd.ergo mutants/report.ergo; echo fmt=$?
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo; echo build=$?; date
../bin/ergo-self test --fresh -k '(^|[.])KillerThatFailsUnderTheMutantIsAKill$' ./cmd/ergo 2>&1 | tail -5; date
../bin/ergo-self verify mutants --fresh -k ':fromcheck-instance-key-row-uses-layout ' ./nb2/fromcheck 2>&1 | grep -a -E '^(summary|unjudged|  TIMEOUT|  UNJUDGED)'; date
