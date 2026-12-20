R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
cd std
for t in 8 14; do (ERGO_STD=$R/std GOTRACEBACK=crash timeout -s QUIT $t $R/bin/ergo-self test --fresh -j 1 ./slices > /tmp/stk.log 2>&1); echo "EXIT $?"
grep -a -n "^goroutine" /tmp/stk.log | head -n 3
awk '/^goroutine .*running/{on=1} /^goroutine .*idle/{on=0} on' /tmp/stk.log | grep -a -E "^[a-zA-Z_].*\(" | grep -v "^runtime\." | head -n 45 | cut -c1-180; done
