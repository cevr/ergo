set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cd compiler
../bin/ergo-self verify mutants --fresh -k ':fromcheck-instance-key-row-uses-layout ' ./nb2/fromcheck 2>&1 | grep -a -E '^(summary|unjudged|  TIMEOUT|  UNJUDGED)'
cp nb2/fromcheck/calls.ergo /tmp/calls.orig
sed -i 's/^\t\tif i < exact.Len() \&\& exact\[i\] {$/\t\tif i < exact.Len() \&\& exact[i] \&\& false {/' nb2/fromcheck/calls.ergo
grep -n 'exact\[i\] && false' nb2/fromcheck/calls.ergo
../bin/ergo-self test -k RowArgInstancesKeepTypeIdentity ./nb2/fromcheck > /tmp/o.txt 2> /tmp/e.txt; echo status=$?
echo == stdout; tail -n 15 /tmp/o.txt | cut -c1-300
echo == stderr; tail -n 15 /tmp/e.txt | cut -c1-300
../bin/ergo test -k RowArgInstancesKeepTypeIdentity ./nb2/fromcheck > /tmp/o2.txt 2> /tmp/e2.txt; echo bin-ergo-status=$?
tail -n 5 /tmp/o2.txt | cut -c1-300; tail -n 5 /tmp/e2.txt | cut -c1-300
cp /tmp/calls.orig nb2/fromcheck/calls.ergo
