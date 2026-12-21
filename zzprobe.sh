r() { echo "== $1"; shift; "$@"; echo "EXIT $?"; }
r A1 sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root . > /tmp/hy.out 2>&1; e=$?; tail -3 /tmp/hy.out; exit $e'
r A2 sh -c 'go run ./scripts/residue > /tmp/rs.out 2>&1; e=$?; tail -3 /tmp/rs.out; exit $e'
date
r A6 sh -c 'd=$(mktemp -d) && GOMAXPROCS=4 sh compiler/nb2/nb2fixpoint.sh "$d" > "$d/fx.out" 2>&1; rc=$?; tail -n 6 "$d/fx.out" | cut -c1-300; ls -la --time-style=+%T "$d"; [ $rc -eq 0 ] && grep -q "fixpoint: ok" "$d/fx.out"'
date
