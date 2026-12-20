CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD
cd std
echo "== GO ROUTE (bin/ergo test)"
ERGO_STD=$R/std timeout 900 $R/bin/ergo test ./kv/memory 2>&1 | grep -a -i 'Scan\|GetAfterPut\|DeleteIsAbsent\|PutKeeps\|ok \|skip\|FAIL' | head -30
echo "== EMITTED"
ERGO_STD=$R/std timeout 900 $R/bin/ergo-self test --fresh --emitted -j 1 ./kv/memory 2>&1 | cut -c1-300 | head -40
