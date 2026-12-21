R=$PWD
trap 'cd "$R" && rm -f std/html/zz_scratch.ergo; git -C "$R" checkout -q -- compiler/ergo.cases' EXIT
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; exit 9; }
cp .scratch-zt.ergo std/html/zz_scratch.ergo; echo "== TABLE GO"; (cd std && ERGO_FALLBACK=on ERGO_STD=$R/std CI=1 ../bin/ergo test --fresh -j 1 -k ZZT ./html 2>&1 | grep -a "ZZT" | tail -n 25 | cut -c1-250); rm -f std/html/zz_scratch.ergo
echo "== MUTANTS"; cd compiler && ../bin/ergo-self verify mutants --fresh -k '^(eval-match-arm-binding-shares-its-cell-across-turns|eval-catch-arm-binding-shares-its-cell-across-turns|eval-let-pattern-binding-shares-its-cell-across-turns)$' ./eval > /tmp/mut.log 2>&1; echo "MUT EXIT $?"; tail -n 15 /tmp/mut.log | cut -c1-400
