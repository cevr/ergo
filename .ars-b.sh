M=$(mktemp -d /tmp/arsmut.XXXXXX); cp .ars-mut/* "$M/"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
set -u
(cd std && ../bin/ergo fmt ./llm ./llm/recorded; cd ../modules/atlas && ../../bin/ergo fmt ./providers/direct ./direct) 2>&1 | grep -a -v "already\|proved"
(cd std && ../bin/ergo test --fresh -j 4 ./llm ./llm/recorded) > /tmp/a2.txt 2>&1; echo "STEP std $?"; grep -a -E "^(FAIL|PASS)|S[0-9][0-9][0-9]" /tmp/a2.txt | cut -c1-900 | head -20
(cd modules/atlas && ../../bin/ergo test --fresh -j 4 ./direct ./providers/direct) > /tmp/a3.txt 2>&1; echo "STEP atlas $?"; grep -a -E "^(FAIL|PASS)|S[0-9][0-9][0-9]" /tmp/a3.txt | cut -c1-900 | head -20
if grep -a -q "^FAIL" /tmp/a2.txt /tmp/a3.txt || ! grep -a -q "^PASS" /tmp/a3.txt; then exit 1; fi
while read -r name file mod pkg law; do
  cp "$file" "$M/orig"; cp "$M/$name.txt" "$file"
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo; b=$?
  (cd "$mod" && ../$( [ "$mod" = std ] || echo ../ )bin/ergo test --fresh --law "$law" "./$pkg") > "$M/out" 2>&1; rc=$?
  cp "$M/orig" "$file"
  echo "HAND $name build=$b exit=$rc $(grep -a -m1 -E "^(FAIL law|ok law)|error|S1" "$M/out" | cut -c1-260)"
done < "$M/list"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
