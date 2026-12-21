set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
R=$PWD
cd std
echo "== go route zzhdl"; timeout 600 ../bin/ergo test --fresh ./zzhdl 2>&1 | tail -n 20
echo "== ergo-self zzhdl"; ERGO_STD="$R/std" CI=1 timeout 600 ../bin/ergo-self test --fresh -j 1 ./zzhdl < /dev/null 2>&1 | tail -n 20
exit 0
