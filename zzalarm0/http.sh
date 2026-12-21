(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd std && timeout 3600 ../bin/ergo-self test --fresh -j 2 ./http 2>&1 | grep -aE '^(ok|FAIL|REFUSED|PASS)' | cut -c1-200 > ../zzalarm0/http-$1.txt; echo "exit $?"; grep -ac '^ok' ../zzalarm0/http-$1.txt
