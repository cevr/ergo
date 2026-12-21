R=$PWD
cd compiler; ../bin/ergo fmt ./nb2/fromcheck; ../bin/ergo check ./nb2/fromcheck > /tmp/chk 2>&1; echo CHECK $?; grep -a "error\|S1[0-9][0-9]" /tmp/chk | cut -c1-300 | head -5
../bin/ergo lint ./nb2/fromcheck 2>&1 | tail -n 8 | cut -c1-300
timeout 900 ../bin/ergo test --fresh -k '^ControlFuncValueArgLends$' ./nb2/fromcheck 2>&1 | tail -n 8 | cut -c1-900
../bin/ergo build -o ../bin/nb2-head ./cmd/ergo-nb2 && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 9
cd "$R/.scratch/bp"
for p in bp mutp; do ERGO_STD="$R/std" "$R/bin/nb2-head" build -o /tmp/h-$p ./cmd/$p 2>&1 | tail -n 5 | cut -c1-500; echo "head $p:"; timeout 20 /tmp/h-$p; done
cd "$R/examples/model-paths/probe"; ERGO_STD="$R/std" timeout 900 "$R/bin/ergo-self" test --fresh -j 1 . 2>&1 | tail -n 3
cd "$R"; sh .scratch/kbh.sh
cd "$R/compiler"; timeout 2400 ../bin/ergo test --fresh -j 2 ./nb2/fromcheck > /tmp/full 2>&1; echo "FULL $? ok $(grep -a -c '^ok ' /tmp/full) FAIL $(grep -a -c '^FAIL ' /tmp/full)"; grep -a '^FAIL \|cannot tell' /tmp/full | cut -c1-500 | head -20
