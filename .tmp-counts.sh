sh .tmp-done.sh
R=$PWD
cnt() { echo "$1 ok $(grep -a -c '^ok ' $2) FAIL $(grep -a -c '^FAIL law\|^FAIL test' $2) REFUSED $(grep -a -c '^REFUSED' $2)"; grep -a -E '^(FAIL|REFUSED) (law|test)' $2 | cut -c1-220; }
for p in ./task ./tasks ./rpc ./workflow/memory ./supervise ./sync ./scope ./stm; do
 for b in ergo-self ergo; do (cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$b" test --fresh -j 1 $p) > /tmp/opencode-c.out 2>&1 < /dev/null; cnt "std $p $b" /tmp/opencode-c.out; done
done
for b in ergo-self ergo; do (cd "$R/modules/stm" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$b" test --fresh -j 1 ./stmcore) > /tmp/opencode-c.out 2>&1 < /dev/null; cnt "stm ./stmcore $b" /tmp/opencode-c.out; done
