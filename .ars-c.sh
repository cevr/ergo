set -u
M=$(mktemp -d /tmp/arsmut.XXXXXX); cp .ars-mut/* "$M/"; grep part-forgets "$M/list" > "$M/l2"; cp "$M/l2" "$M/list"
R=$(pwd); st() { echo "STEP $1 exit $2"; }
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
while read -r name file mod pkg law; do
  cp "$file" "$M/orig"; cp "$M/$name.txt" "$file"
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo; b=$?
  (cd "$mod" && ../$( [ "$mod" = std ] || echo ../ )bin/ergo test --fresh --law "$law" "./$pkg") > "$M/out" 2>&1; rc=$?
  cp "$M/orig" "$file"
  echo "HAND $name build=$b exit=$rc $(grep -a -m1 -E "^(FAIL law|ok law)|error|S1" "$M/out" | cut -c1-260)"
done < "$M/list"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo

(cd std && ../bin/ergo lint ./llm && ../bin/ergo lint ./llm/memory && ../bin/ergo lint ./llm/recorded && ../bin/ergo fmt --check ./llm ./llm/memory ./llm/recorded && cd ../modules/atlas && ../../bin/ergo lint ./providers/direct && ../../bin/ergo lint ./direct && ../../bin/ergo lint ./pool && ../../bin/ergo fmt --check ./providers/direct ./direct ./pool) > /tmp/a1.txt 2>&1; st accept1 $?; grep -a -v "already\|proved" /tmp/a1.txt | cut -c1-300 | tail -8
(cd std && ../bin/ergo test --fresh -j 4 ./llm ./llm/memory ./llm/recorded) > /tmp/h1.txt 2>&1; st accept2 $?; grep -a -E "^(FAIL|PASS)" /tmp/h1.txt | cut -c1-300
(cd modules/atlas && ../../bin/ergo test --fresh -j 4 ./providers/direct ./direct ./pool) > /tmp/h2.txt 2>&1; st accept3 $?; grep -a -E "^(FAIL|PASS)" /tmp/h2.txt | cut -c1-300
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/bs.txt 2>&1; st selfbuild $?
(cd std && for p in ./llm ./llm/memory ./llm/recorded; do ../bin/ergo-self verify mutants --check-apply $p || exit 1; done; cd ../modules/atlas && for p in ./providers/direct ./direct; do ../../bin/ergo-self verify mutants --check-apply $p || exit 1; done) 2>&1 | grep -a "check-apply"; st accept5-see-lines 0
bin/ergo-self verify hygiene --root . > /tmp/hy.txt 2>&1; st hygiene $?; tail -2 /tmp/hy.txt | cut -c1-300
(cd modules/atlas && ../../bin/ergo check ./...) > /tmp/ck.txt 2>&1; st atlas-check $?; grep -a -c "check failed" /tmp/ck.txt
(cd benchmarks/llm && ../../bin/ergo check ./...) > /tmp/ck2.txt 2>&1; st bench-check $?
ls -a | grep ars-out
B=$(mktemp -d /tmp/arsbase.XXXXXX); git archive 13b4c07537b9f590880e2c8e3b866c38d3f168fd | tar -x -C "$B"
(cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)) > /tmp/bb.txt 2>&1; st base-build $?
(cd "$B/std" && ../bin/ergo test --fresh -j 4 ./llm ./llm/memory ./llm/recorded) > /tmp/b1.txt 2>&1
(cd "$B/modules/atlas" && ../../bin/ergo test --fresh -j 4 ./providers/direct ./direct ./pool) > /tmp/b2.txt 2>&1
nm() { cat "$@" | grep -a -E "^(ok|FAIL) (law|test) " | sed -E 's/ \(.*//' | sort; }
nm /tmp/b1.txt /tmp/b2.txt > /tmp/nb; nm /tmp/h1.txt /tmp/h2.txt > /tmp/nh
echo "NAMES base $(wc -l < /tmp/nb) head $(wc -l < /tmp/nh)"; echo "ONLY-BASE"; comm -23 /tmp/nb /tmp/nh | sed 's/^/  /'; echo "ONLY-HEAD"; comm -13 /tmp/nb /tmp/nh | sed 's/^/  /'
cnt() { echo "  ok $(grep -a -c '^ok ' $1) FAIL $(grep -a -c '^FAIL ' $1) REFUSED $(grep -a -c -i 'refused' $1)"; }
(cd "$B/std" && ../bin/ergo-self test ./llm) > /tmp/sb.txt 2>&1; st self-llm-base $?; cnt /tmp/sb.txt
(cd std && ../bin/ergo-self test ./llm) > /tmp/sh.txt 2>&1; st self-llm-head $?; cnt /tmp/sh.txt
K='SSEChunk|AReplys|Truncated|Framing|CompletedTurn|AppendedTurns|Endpoint'
(cd "$B/modules/atlas" && timeout 1500s ../../bin/ergo-self test -k "$K" ./providers/direct) > /tmp/ab.txt 2>&1; st self-atlas-base $?; cnt /tmp/ab.txt; tail -2 /tmp/ab.txt | cut -c1-300
(cd modules/atlas && timeout 1500s ../../bin/ergo-self test -k "$K" ./providers/direct) > /tmp/ah.txt 2>&1; st self-atlas-head $?; cnt /tmp/ah.txt; tail -2 /tmp/ah.txt | cut -c1-300
(cd std && timeout 900s ../bin/ergo-self verify mutants --fresh -k 'llm-reasoning-|llm-digest-' ./llm; timeout 600s ../bin/ergo-self verify mutants --fresh -k 'llm-digest-' ./llm/recorded) > /tmp/m1.txt 2>&1; st fresh-std $?; tail -12 /tmp/m1.txt | cut -c1-300
(cd modules/atlas && timeout 1500s ../../bin/ergo-self verify mutants --fresh -k 'atlas-openai-chat-|atlas-anthropic-(drops|thinking|moves|keeps)|atlas-compaction-budget|atlas-a-cut|atlas-no-cut|atlas-loop-message' ./providers/direct ./direct) > /tmp/m2.txt 2>&1; st fresh-atlas $?; tail -16 /tmp/m2.txt | cut -c1-300
