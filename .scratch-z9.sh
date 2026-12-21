R=$PWD
trap 'cd "$R" && git checkout -q -- compiler std examples && rm -f std/html/zz_scratch.ergo' EXIT
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; exit 9; }
for f in compiler/eval/compile_stmt.ergo compiler/eval/compile_expr.ergo; do git show f6d11756dc006ba13ba94d75ae89afa35ac217f3:$f > $f; done
(cd compiler && ../bin/ergo build -o ../bin/ergo-base ./cmd/ergo) > /tmp/b2.log 2>&1 || { echo BUILDFAIL2; exit 9; }
git checkout -q -- compiler
cp .scratch-zt.ergo std/html/zz_scratch.ergo
(cd std && ERGO_STD=$R/std CI=1 ../bin/ergo test --fresh -j 1 -k ZZT ./html 2>&1 | grep -a "ZZT" | cut -c1-250 | head -30)
rm -f std/html/zz_scratch.ergo
mkdir -p /tmp/cnt
run() { dir=$1; pkg=$2; tag=$(echo "$dir$pkg" | tr '/.' '__'); for b in ergo ergo-base ergo-self; do (cd "$R/$dir" && ERGO_STD=$R/std CI=1 timeout 1500 "$R/bin/$b" test --fresh -j 1 $pkg) > /tmp/cnt/$tag.$b 2>&1 < /dev/null; e=$?; f=/tmp/cnt/$tag.$b; echo "COUNT $dir $pkg $b exit $e ok $(grep -a -c '^ok ' $f) FAIL $(grep -a -c '^FAIL ' $f) REFUSED $(grep -a -c '^REFUSED ' $f)"; done
  grep -a '^FAIL ' /tmp/cnt/$tag.ergo-base | grep -v "^FAIL (" | sed 's/ (evaluated)//' | cut -c1-140 | sort > /tmp/cnt/fb; grep -a '^FAIL ' /tmp/cnt/$tag.ergo-self | grep -v "^FAIL (" | cut -c1-140 | sed 's/ (evaluated)//' | sort > /tmp/cnt/fh
  comm -13 /tmp/cnt/fb /tmp/cnt/fh | sed 's/^/NEWFAIL /'; comm -23 /tmp/cnt/fb /tmp/cnt/fh | sed 's/^/GONEFAIL /'
  grep -a '^REFUSED ' /tmp/cnt/$tag.ergo-base | cut -c1-120 | sort > /tmp/cnt/rb; grep -a '^REFUSED ' /tmp/cnt/$tag.ergo-self | cut -c1-120 | sort > /tmp/cnt/rh; comm -13 /tmp/cnt/rb /tmp/cnt/rh | sed 's/^/NEWREFUSED /'; }
for p in ./html ./fstest ./slices ./tasks ./queue ./fs ./xml; do run std $p; done
for e in fieldnotes gallery task-board todo-gui backups; do run examples/$e ./...; done
