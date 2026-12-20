(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
count() { f=$1; echo "$2: badk=$(grep -a -c 'bad -k pattern' $f) alsook=$(grep -a -c 'also refused: ok ' $f) ok=$(grep -a -c '^ok ' $f) REFUSED=$(grep -a -c '^REFUSED ' $f) FAIL=$(grep -a -c '^FAIL ' $f)"; tail -n 3 $f | cut -c1-200; }
cd std
../bin/ergo-self test --fresh -j 1 ./exec > /tmp/opencode/s-exec.log 2>&1; count /tmp/opencode/s-exec.log std/exec
../bin/ergo-self test --fresh -j 1 ./fs > /tmp/opencode/s-fs.log 2>&1; count /tmp/opencode/s-fs.log std/fs
cd ../compiler
../bin/ergo-self test --fresh -j 1 ./check/expr > /tmp/opencode/s-expr.log 2>&1; count /tmp/opencode/s-expr.log compiler/check/expr
../bin/ergo-self test --fresh -j 1 ./check/diag > /tmp/opencode/s-diag.log 2>&1; count /tmp/opencode/s-diag.log compiler/check/diag
echo "REASONS (runner side of REFUSED lines, first 70 chars, all four packages):"
cat /tmp/opencode/s-*.log | grep -a '^REFUSED ' | sed 's/.*the nb2 runner also refused: //' | sed 's/[0-9][0-9]*/N/g' | cut -c1-70 | sort | uniq -c | sort -rn | head -25
echo "FAIL reasons:"
cat /tmp/opencode/s-*.log | grep -a '^FAIL [^(]' | sed 's/^FAIL [^:]*: //' | sed 's/[0-9][0-9]*/N/g' | cut -c1-70 | sort | uniq -c | sort -rn | head -10
