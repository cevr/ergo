R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
cd compiler
../bin/ergo fmt --check ./nb2/fromcheck >/dev/null; echo "FMT $?"
../bin/ergo lint ./nb2/fromcheck 2>&1 | tail -2; echo "LINT $?"
timeout 3000 ../bin/ergo test --fresh -j 2 -k 'LawCaseHoldsTheForeignAuthorities|BareMemberLaw|ContextNeedingTestLoopback' ./nb2/fromcheck 2>&1 | tail -5
../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -2; echo "CHECKAPPLY $?"
cd "$R/compiler/nb2/laws/testdata/cforeign" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 . < /dev/null > /tmp/cf.out 2>&1; echo "CFOREIGN EXIT $?"; cut -c1-400 /tmp/cf.out
