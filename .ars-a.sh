set -u
M=$(mktemp -d /tmp/arsmut.XXXXXX); cp .ars-mut/* "$M/"
R=$(pwd)
sh_ok() { echo "STEP $1 exit $2"; }
(cd std && ../bin/ergo fmt ./llm ./llm/memory ./llm/recorded; cd ../modules/atlas && ../../bin/ergo fmt ./providers/direct ./direct ./pool) 2>&1 | grep -a "^formatted"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo; sh_ok build $?
(cd std && ../bin/ergo test --fresh -j 4 ./llm ./llm/memory ./llm/recorded) > /tmp/a2.txt 2>&1; sh_ok std $?; grep -a -E "^(FAIL|PASS)" /tmp/a2.txt | cut -c1-500
(cd modules/atlas && ../../bin/ergo test --fresh -j 4 ./providers/direct ./direct ./pool) > /tmp/a3.txt 2>&1; sh_ok atlas $?; grep -a -E "^(FAIL|PASS)" /tmp/a3.txt | cut -c1-500
while read -r name file mod pkg law; do
  cp "$file" "$M/orig"; cp "$M/$name.txt" "$file"
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo; b=$?
  (cd "$mod" && ../$( [ "$mod" = std ] || echo ../ )bin/ergo test --fresh --law "$law" "./$pkg") > "$M/out" 2>&1; rc=$?
  cp "$M/orig" "$file"
  echo "HAND $name build=$b exit=$rc $(grep -a -m1 -E "^(FAIL law|ok law)|error|S1" "$M/out" | cut -c1-260)"
done < "$M/list"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
git status --short
