(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
count() { f=$1; echo "$2: badk=$(grep -a -c 'bad -k pattern' $f) alsook=$(grep -a -c 'also refused: ok ' $f) ok=$(grep -a -c '^ok ' $f) refusedlines=$(grep -a -c 'refused' $f)"; }
cd std
../bin/ergo-self test --fresh -j 1 ./exec > /tmp/opencode/s-exec.log 2>&1; count /tmp/opencode/s-exec.log std/exec
../bin/ergo-self test --fresh -j 1 ./fs > /tmp/opencode/s-fs.log 2>&1; count /tmp/opencode/s-fs.log std/fs
cd ../compiler
../bin/ergo-self test --fresh -j 1 ./check/expr > /tmp/opencode/s-expr.log 2>&1; count /tmp/opencode/s-expr.log compiler/check/expr
../bin/ergo-self test --fresh -j 1 ./check/diag > /tmp/opencode/s-diag.log 2>&1; count /tmp/opencode/s-diag.log compiler/check/diag
for f in exec fs expr diag; do tail -n 2 /tmp/opencode/s-$f.log | cut -c1-300; done
