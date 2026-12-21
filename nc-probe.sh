(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd std && CI=1 ERGO_STD=$PWD timeout 2400 ../bin/ergo-self test --fresh -j 1 ./actor > /tmp/nc-self.out 2>&1; echo "EXIT $?"
grep -a -E "StopIsFinal|LatestChangesStops|not in scope" /tmp/nc-self.out | cut -c1-300
grep -a -c "^ok" /tmp/nc-self.out; grep -a -v "^ok" /tmp/nc-self.out | tail -n 15 | cut -c1-300
