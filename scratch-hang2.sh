(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd modules/cells
for l in MultilineReturnInsertsALine InputCaretEditsAtCaret; do
  s=$(date +%s); timeout 900 ../../bin/ergo test --fresh -j 2 --law $l ./host > /tmp/g.out 2>&1; echo "GO ROUTE $l exit $? $(( $(date +%s) - s ))s: $(tail -n 2 /tmp/g.out | tr '\n' ' ' | cut -c1-200)"
  s=$(date +%s); timeout 900 ../../bin/ergo test --fresh -j 2 --law $l ./host > /tmp/g.out 2>&1; echo "GO ROUTE again (built packages kept) exit $? $(( $(date +%s) - s ))s"
done
for l in MultilineReturnInsertsALine InputCaretEditsAtCaret; do
  CI=1 ../../bin/ergo-self test --fresh -j 2 --law $l ./host > /tmp/h.out 2>&1 &
  j=$!
  sleep 300; kill -QUIT $j; wait $j
  echo "STACK $l at 300 s"; grep -a -n "^goroutine" /tmp/h.out | wc -l; grep -a -A46 "runFiber" -B40 /tmp/h.out | cut -c1-260 | head -75; echo "ENDSTACK"
done
