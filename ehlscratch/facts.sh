R=$(pwd)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 8
cd $R/examples/domain-search && ERGO_STD=$R/std $R/bin/ergo-self test --fresh -j 1 ./domains > /tmp/p1 2>&1; echo "domains exit $?"
grep -a -c "^ok" /tmp/p1; grep -a -v -E "^ok|runs:" /tmp/p1 | cut -c1-300 | head -20
cd $R/examples/signup-form && ERGO_STD=$R/std $R/bin/ergo-self test --fresh -j 1 ./subscribe > /tmp/p2 2>&1; echo "subscribe exit $?"
grep -a -c "^ok" /tmp/p2; grep -a -v -E "^ok|runs:" /tmp/p2 | cut -c1-300 | head -20
cd $R/modules && ERGO_STD=$R/std timeout 1500 $R/bin/ergo-self test --fresh -j 1 ./infra/memory > /tmp/p3 2>&1; echo "memory exit $?"
grep -a -c "^ok" /tmp/p3; grep -a -v -E "^ok|runs:" /tmp/p3 | cut -c1-300 | head -20
cd $R; git status --short | grep -v ehlscratch
