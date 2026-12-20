set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
: > /tmp/summary
for m in std compiler modules examples; do
  (cd $R/$m && CI=1 ERGO_STD=$R/std $R/bin/ergo-self check ./... > /tmp/chk-$m 2>&1; echo "TREE $m exit $?" >> /tmp/summary)
  grep -E ":[0-9]+:[0-9]+: (error|warning)" /tmp/chk-$m | sort > /tmp/chk-$m.diag
  echo "TREE $m diags $(wc -l < /tmp/chk-$m.diag) zz $(grep -c ZZROWASTYPE /tmp/chk-$m.diag)" >> /tmp/summary
  sed -E 's/^.*: (error|warning) ([A-Z][0-9]+).*$/\1 \2/' /tmp/chk-$m.diag | sort | uniq -c | sed "s/^/  $m /" >> /tmp/summary
  grep -E ": error " /tmp/chk-$m.diag | grep -v ZZROWASTYPE | head -20 | cut -c1-250 | sed "s/^/  ERR $m /" >> /tmp/summary
  grep ZZROWASTYPE /tmp/chk-$m.diag | head -60 | cut -c1-140 | sed "s/^/  ZZ /" >> /tmp/summary
done
I=$(mktemp -d /tmp/irc.XXXXXX)
ERGO_IRC=$I go test -count=1 -timeout 150m -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck -v > /tmp/agree 2>&1; echo "AGREE exit $?" >> /tmp/summary
grep -E "corpus folders" /tmp/agree | cut -c1-400 >> /tmp/summary
grep -E "^\s+(site|[A-Z][0-9]+ missing)" /tmp/agree | head -40 | cut -c1-260 >> /tmp/summary
cat /tmp/pkgsum 2>/dev/null
cat /tmp/summary
