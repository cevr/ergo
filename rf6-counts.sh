set -u
H=$PWD
B=$(mktemp -d /tmp/rf6base.XXXXXX)
git archive e4c402503c4c76983d286feae4a7579b7cc5b87f | tar -x -C "$B" || exit 4
for T in "$B" "$H"; do
  echo "=== TREE $T"
  cd "$T" || exit 3
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 5
  (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 6
  for spec in "std ./http" "std ./net" "std ./nettest" "std ./fs" "std ./fstest" "std ./exec" "std ./task" "examples/jobs-web ./..." "examples/limiter ./..." "examples/fetchpool ./..." "examples/jobq ./..."; do
    set -- $spec
    o=$(mktemp /tmp/rf6o.XXXXXX)
    (cd "$T/$1" && ERGO_STD="$T/std" CI=1 timeout 1500 "$T/bin/ergo-self" test --fresh -j 2 $2) > "$o" 2>&1 < /dev/null
    rc=$?
    echo "PKG $1 $2 exit $rc ok $(grep -a -c '^ok ' "$o") disagree $(grep -a -c '^DISAGREE' "$o") refused $(grep -a -c 'REFUSED' "$o") faillaw $(grep -a -c '^FAIL law\|^FAIL test' "$o") tapemismatch $(grep -a -c 'host tape mismatch' "$o") :: $(grep -a -E '^(PASS|FAIL) \(|ok [0-9]+ /' "$o" | tail -n 1 | cut -c1-160)"
    grep -a -E '^(DISAGREE|FAIL law|FAIL test)' "$o" | cut -c1-400 | sed 's/^/   /' | head -n 40
    grep -a -E '^ok ' "$o" | sed 's/ (.*//' | sort > "$o.ok"
    cp "$o.ok" "/tmp/rf6ok.$(echo $T | tr / _).$(echo $1$2 | tr /. __)"
    rm -f "$o"
  done
  cd "$H"
done
for f in /tmp/rf6ok._tmp_rf6base*; do
  h=/tmp/rf6ok.$(echo $H | tr / _).${f##*.}
  echo "LOST-OK ${f##*.}: $(comm -23 "$f" "$h" 2>/dev/null | tr '\n' ';' | cut -c1-600)"
done
