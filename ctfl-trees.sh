set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
for m in std compiler modules examples; do
  (cd $R/$m && CI=1 ERGO_STD=$R/std $R/bin/ergo-self check ./... > /tmp/chk-$m 2>&1; echo "TREE $m exit $?")
  grep -E ":[0-9]+:[0-9]+: (error|warning)" /tmp/chk-$m | sort > /tmp/chk-$m.diag
  echo "TREE $m diags $(wc -l < /tmp/chk-$m.diag) zz $(grep -c ZZROWASTYPE /tmp/chk-$m.diag)"
  grep -v ZZROWASTYPE /tmp/chk-$m.diag | head -60 | cut -c1-300
  grep ZZROWASTYPE /tmp/chk-$m.diag | head -60 | cut -c1-160
  tail -2 /tmp/chk-$m | cut -c1-300
done
I=$(mktemp -d /tmp/irc.XXXXXX)
ERGO_IRC=$I go test -count=1 -timeout 150m -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck -v > /tmp/agree 2>&1; echo "AGREE exit $?"
grep -E "corpus folders" /tmp/agree | cut -c1-400
grep -E "^\s+(site|[A-Z][0-9]+ missing)" /tmp/agree | head -40 | cut -c1-300
tail -6 /tmp/agree | cut -c1-300
