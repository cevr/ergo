R=$PWD
(cd compiler && ../bin/ergo fmt ./eval && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
(cd compiler && CI=1 ../bin/ergo test --fresh -j 2 --law CloseReleasesItsFieldsAfterItsBody ./eval 2>&1 | grep -v "runs: --fresh" | tail -n 5 | cut -c1-1500)
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -n 3)
go run ./scripts/mutants -fresh -workers 2 -run '^(eval-release-deps-recorded-in-compile-order|eval-release-operation-type-holds-nothing|eval-close-leaves-the-fields-open|eval-release-closes-the-fields-twice|eval-close-releases-fields-first)$' ./compiler/eval 2>&1 | tail -n 25
