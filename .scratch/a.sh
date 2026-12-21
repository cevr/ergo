R=$PWD
(cd compiler && ../bin/ergo fmt ./nb2/fromcheck; ../bin/ergo check ./nb2/fromcheck; echo CHECK $?; ../bin/ergo lint ./nb2/fromcheck 2>&1 | tail -n 15) || true
(cd compiler && timeout 900 ../bin/ergo test --fresh -k '^ControlFuncValueArgLends$' ./nb2/fromcheck 2>&1 | tail -n 15 | cut -c1-900)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/nb2-head ./cmd/ergo-nb2) || exit 9
cp compiler/nb2/fromcheck/control.ergo /tmp/control.head
git show 4fc12c104c:compiler/nb2/fromcheck/control.ergo > compiler/nb2/fromcheck/control.ergo
(cd compiler && ../bin/ergo build -o ../bin/nb2-base ./cmd/ergo-nb2); echo BASEBUILD $?
cp /tmp/control.head compiler/nb2/fromcheck/control.ergo
cd "$R/.scratch/mp"; ERGO_STD="$R/std" timeout 600 "$R/bin/ergo-self" test --fresh -j 1 . 2>&1 | tail -n 12
cd "$R/examples/model-paths/probe"; ERGO_STD="$R/std" timeout 900 "$R/bin/ergo-self" test --fresh -j 1 . 2>&1 | tail -n 5
cd "$R/.scratch/bp"
"$R/bin/ergo" check ./...; echo MUTCHECK $?
for v in base head; do ERGO_STD="$R/std" "$R/bin/nb2-$v" build -o /tmp/bp-$v ./cmd/bp; echo "BUILD $v $?"; timeout 20 /tmp/bp-$v; echo "RUN $v $?"; done
"$R/bin/ergo" run ./cmd/bp; echo "RUN go $?"
cd "$R/compiler"
for v in base head; do for p in ./cmd/ergo-nb2 ./cmd/ergo; do ERGO_STD="$R/std" timeout 1200 "$R/bin/nb2-$v" self -by-cause $p > "/tmp/self-$v-$(basename $p)" 2>&1; echo "SELF $v $p $?"; head -n 3 "/tmp/self-$v-$(basename $p)" | cut -c1-300; done; done
for p in ergo-nb2 ergo; do diff /tmp/self-base-$p /tmp/self-head-$p | cut -c1-400 | head -n 30; done
