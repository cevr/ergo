(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd compiler
../bin/ergo fmt ./nb2/interp/tokens.ergo ./nb2/interp/timeline.ergo ./nb2/fromcheck/timeout.ergo; echo fmt $?
../bin/ergo test --fresh -j 2 --law AnAlarmWithNoTimeLeftIsDueAtOnce ./nb2/interp 2>&1 | tail -20; echo law1 $?
../bin/ergo test --fresh -j 2 --law NoTimeLeftLowersAsTheRuntime ./nb2/fromcheck 2>&1 | tail -20; echo law2 $?
