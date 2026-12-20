R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo BUILD-FAILED
O=$(mktemp -d /tmp/evalrt.XXXXXX)
(cd std && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 ./testing) > "$O/t" 2>&1; echo "SELF-TESTING exit $?"
grep -a -E "HeldCallWaitsForRelease|ReleaseAnswersOldestFirst|ScriptNamesTheHeldCall" "$O/t" | cut -c1-260
echo "COUNTS ok=$(grep -a -c '^ok ' "$O/t") fail=$(grep -a -c '^FAIL ' "$O/t") refused=$(grep -a -c -i 'refused' "$O/t")"
grep -a -E "^FAIL|^PASS|nb2 " "$O/t" | cut -c1-220 | tail -12
(cd std && timeout 1200 ../bin/ergo test --fresh ./testing --law HeldCallWaitsForRelease 2>&1 | tail -2; ../bin/ergo test --fresh ./testing --law ReleaseAnswersOldestFirst 2>&1 | tail -1; ../bin/ergo test --fresh ./testing --law ScriptNamesTheHeldCall 2>&1 | tail -1)
(cd compiler && ../bin/ergo check ./... > "$O/c" 2>&1; echo "CHECK exit $?"; tail -n 3 "$O/c")
i=0
while IFS= read -r line; do
  i=$((i+1))
  sh -c "$line" > "$O/a$i" 2>&1; e=$?
  echo "ACCEPT $i exit $e"; tail -n 3 "$O/a$i" | cut -c1-240
done < ACCEPT_LINES
