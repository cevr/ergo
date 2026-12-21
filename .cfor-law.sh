R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 2
cd compiler && ../bin/ergo fmt ./nb2/fromcheck >/dev/null; git -C .. diff --stat
timeout 3000 ../bin/ergo test --fresh -j 2 -k 'LawCaseHoldsTheForeignAuthorities|BareMemberLaw' ./nb2/fromcheck 2>&1 | tail -15
echo EXIT $?
