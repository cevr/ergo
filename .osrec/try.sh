sh .osrec/record.sh || exit 1
bin/ergo fmt std/os/recorded_test.ergo .osrec/cmd/osrec/main.ergo || exit 2
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cp std/os/testdata/go-answers.txt /tmp/keep.txt
echo "== empty corpus"; : > std/os/testdata/go-answers.txt
(cd std && CI=1 ../bin/ergo-self test --fresh -k AgreesWithRecordedGo ./os 2>&1 | tail -15 | cut -c1-300)
cp /tmp/keep.txt std/os/testdata/go-answers.txt
echo "== native"; (cd std && CI=1 ../bin/ergo-self test --fresh -k AgreesWithRecordedGo ./os 2>&1 | tail -25 | cut -c1-600)
echo "== go route"; (cd std && ../bin/ergo test --fresh ./os 2>&1 | tail -45 | cut -c1-300)
(cd std && ../bin/ergo lint ./os 2>&1 | tail -20)
git diff --stat; git status --short
true
