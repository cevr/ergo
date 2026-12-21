(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
R=$PWD
for route in ergo-self ergo; do
  echo "=== ROUTE $route"
  (cd modules/stm && for p in ./zzscr $(ls -d */ | grep -v zzscr | grep -v testdata | sed 's,^,./,;s,/$,,'); do echo "--- stm $p"; ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test --fresh -j 1 $p 2>&1 | grep -a -E "^(ok|FAIL|REFUSED) " | cut -c1-260; done)
  (cd std && for p in ./task ./scope ./sync; do echo "--- std $p"; ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test --fresh -j 1 $p 2>&1 | grep -a -E "^(ok|FAIL|REFUSED) " | cut -c1-260; done)
done
