R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
for p in ./xml ./json; do
(cd std && ERGO_STD=$R/std GOTRACEBACK=crash timeout -s QUIT 25 $R/bin/ergo-self test --fresh -j 1 $p > /tmp/stk.log 2>&1); echo "EXIT $p $?"
grep -a -E "^(ok|FAIL)" /tmp/stk.log | tail -n 2 | cut -c1-160
awk '/^goroutine .*running/{on=1} /^goroutine .*idle/{on=0} on' /tmp/stk.log | grep -a -E "^main\." | head -n 12 | cut -c1-140
done
(cd .bisect/5dc8048cdf/std && for p in ./xml ./json; do ERGO_STD=$PWD timeout 900 ../ergo-self test --fresh -j 1 $p > /tmp/s.log 2>&1; echo "PRE-HEAD 5dc8048cdf $p $? ok=$(grep -a -c '^ok' /tmp/s.log)"; done)
