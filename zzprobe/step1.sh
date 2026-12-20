(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd zzprobe && echo GO: && ../bin/ergo test --fresh ./app 2>&1 | tail -n 5; echo NATIVE: && ../bin/ergo-self test --fresh ./app 2>&1 | tail -n 5
