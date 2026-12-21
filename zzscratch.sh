R=$PWD; (cd "$R/compiler" && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 4
cd "$R/std" || exit 3
echo "== go route"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh -j 1 ./zzscratch 2>&1 | grep -a -v "^\s*$" | grep -v "runs: --fresh" | cut -c1-260 | head -40
echo "== self route"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./zzscratch 2>&1 | grep -a -v "^\s*$" | cut -c1-260 | head -40
cd "$R/compiler" || exit 3
echo "== law"; "$R/bin/ergo" test --fresh -j 2 --law ReturnOfARowTypeParameterFailsAsTheGoRoute ./eval 2>&1 | tail -n 8
