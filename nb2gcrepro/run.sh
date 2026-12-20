R=$PWD
git diff HEAD~1 HEAD -- compiler > /tmp/fix.patch
for side in base head; do
  cd $R
  if [ $side = base ]; then git apply -R /tmp/fix.patch || exit 4; fi
  (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
  cd $R/nb2gcrepro
  echo "== $side Go route"; ../bin/ergo test --fresh ./demo 2>&1 | tail -n 4
  echo "== $side self route"; ERGO_STD=$R/std ../bin/ergo-self test --fresh -j 1 ./demo 2>&1 | tail -n 6
  cd $R
  if [ $side = base ]; then git apply /tmp/fix.patch || exit 5; fi
done
