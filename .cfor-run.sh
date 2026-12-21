R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
cd "$R/compiler/nb2/laws/testdata/cforeign" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 . < /dev/null 2>&1 | cut -c1-600 | tail -60
echo EXIT $?
