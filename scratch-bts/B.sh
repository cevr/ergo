R=$PWD
mkdir -p /tmp/basec && git archive c3e2cea9e7 compiler | tar -x -C /tmp/basec || exit 2
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
(cd /tmp/basec/compiler && "$R/bin/ergo" build -o /tmp/basec/ergo-self ./cmd/ergo) || { echo "base self build failed"; exit 2; }
run() { # dir pkg
  for route in go base head; do
    case $route in go) B="$R/bin/ergo";; base) B=/tmp/basec/ergo-self;; head) B="$R/bin/ergo-self";; esac
    o=$(cd "$R/$1" && ERGO_STD="$R/std" CI=1 timeout 1500 "$B" test --fresh -j 1 "$2" 2>&1 < /dev/null)
    ok=$(printf '%s\n' "$o" | grep -a -c "^ok ")
    fl=$(printf '%s\n' "$o" | grep -a -c "^FAIL ")
    rf=$(printf '%s\n' "$o" | grep -a -c -i "refused")
    echo "== $1 $2 [$route] ok=$ok FAIL=$fl refused=$rf"
    printf '%s\n' "$o" | grep -a -o -E "^(ok|FAIL) (law )?[A-Za-z0-9_.]+ \((proved: [0-9]+ states|[^)]*)" | grep -a -E "proved: |^FAIL" | cut -c1-160
  done
}
run modules/board ./models/boardtree
run . ./models/contentmapper
run . ./models/supervise
run . ./models/checkinc
run examples/jobq ./...
run examples/idle-timer ./display
run examples/deps ./graph
run examples/lru ./cache
run examples/tally-board ./board
run modules/stm ./stmcore
