R=$PWD
B=c3e2cea9e7b8305285e6e8f5e6e010e06f71a8bd
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
for v in v1 v2; do rm -rf /tmp/c$v && cp -r compiler /tmp/c$v && cp .scratch/$v.ergo /tmp/c$v/eval/release.ergo && (cd /tmp/c$v && ERGO_STD=$R/std $R/bin/ergo check ./eval >/tmp/chk$v 2>&1; echo "CHECK $v exit $?"; tail -n 3 /tmp/chk$v); done
rm -rf /tmp/cb && cp -r compiler /tmp/cb && git show $B:compiler/eval/release.ergo > /tmp/cb/eval/release.ergo && (cd /tmp/cb && ERGO_STD=$R/std $R/bin/ergo build -o $R/bin/ergo-self-base ./cmd/ergo) || exit 1
cnt() { printf "ok %s FAIL %s REFUSED %s" "$(grep -c '^ok ' $1)" "$(grep -c '^FAIL ' $1)" "$(grep -c '^REFUSED ' $1)"; }
run() { d=$1; p=$2; tag=$(echo "$d $p" | tr '/ .' '___')
  (cd $d && ERGO_STD="$R/std" CI=1 $R/bin/ergo test --fresh -j 2 $p > /tmp/g_$tag 2>&1 < /dev/null)
  (cd $d && ERGO_STD="$R/std" CI=1 $R/bin/ergo-self-base test --fresh -j 2 $p > /tmp/b_$tag 2>&1 < /dev/null)
  (cd $d && ERGO_STD="$R/std" CI=1 $R/bin/ergo-self test --fresh -j 2 $p > /tmp/h_$tag 2>&1 < /dev/null)
  echo "== $d $p | go: $(cnt /tmp/g_$tag) | self base: $(cnt /tmp/b_$tag) | self head: $(cnt /tmp/h_$tag)"
  grep '^ok ' /tmp/b_$tag | sed 's/ (.*//' | sort > /tmp/okb; grep '^FAIL ' /tmp/h_$tag | cut -c1-220 > /tmp/fh
  while read -r l; do n=$(echo "$l" | sed 's/^ok //'); grep -F "FAIL $n" /tmp/fh | head -n 1 | sed 's/^/  OK->FAIL: /'; done < /tmp/okb
  grep '^FAIL \|^REFUSED ' /tmp/h_$tag | cut -c1-260 | sed 's/^/  head: /' | head -n 12
}
run examples/fetchpool ./...
run examples/model-paths/probe ./...
run std ./queue
run std ./core
run std ./scope
run std ./fs
run std ./sync
git checkout -q -- compiler/ergo.cases std/ergo.cases 2>/dev/null; true
