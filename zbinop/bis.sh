set -u
run() {
  (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null 2>&1 || { echo "build failed"; return; }
  (cd examples/logstat && ../../bin/ergo-self test -k 'FormatParses$' ./access 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-120)
  (cd examples/deps && ../../bin/ergo-self test -k 'ReadInvertsFormat$' ./manifest 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-120)
  (cd std && ../bin/ergo-self test -k 'NaturalIntIsAnOrder$' ./cmp 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-120)
  (cd examples/gent && ../../bin/ergo-self test -k 'SpinIsTheClock$' ./screen 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-120)
}
for c in "$@"; do
  echo "=== revert $c"
  git apply -R zbinop/$c.patch || { echo "no apply"; continue; }
  run
  git apply zbinop/$c.patch
done
