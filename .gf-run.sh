SEL='^(TestSourceInputsAreKeyedByName|TestFormatAgreesWithSeed|TestSelfhostFormatLaws)$'
run() { n=$1; shift; "$@" >/tmp/o.txt 2>&1; e=$?; echo "== $n"; tail -8 /tmp/o.txt; echo "EXIT $e"; }
run accept2 sh -c 'test -z "$(gofmt -l internal/stage0/fixtures internal/stage0/syntax internal/hostsyntax)"'
run accept3 go run ./scripts/residue
I=$(mktemp -d /tmp/irc.XXXXXX)
run selfhost env ERGO_IRC="$I" go test -count=1 -timeout 0 -v -run "$SEL" ./internal/selfhostcheck
