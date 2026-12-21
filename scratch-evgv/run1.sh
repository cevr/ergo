set -x
bin/ergo fmt compiler/eval/vm.ergo; echo FMT $?
(cd compiler && ../bin/ergo check ./... 2>&1 | tail -5; echo CHECK $?)
(cd compiler && ../bin/ergo test --fresh -j 2 ./eval --law TransformIsASliceOfTheCallbacksResultType 2>&1 | tail -5; echo LAW $?)
go run ./scripts/mutants -fresh -workers 2 -run '^eval-slices-transform-types-its-result-by-its-input$' compiler/eval 2>&1 | tail -8; echo MUT $?
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -3; echo CA $?)
(cd compiler && ../bin/ergo-self test --fresh -j 2 ./eval --law TransformIsASliceOfTheCallbacksResultType 2>&1 | tail -3; echo SELFLAW $?)
