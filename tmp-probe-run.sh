R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
for f in json jsonc json5 csv tsv env toml yaml txt md; do
  g=$(cd tmp-probe-table/$f && $R/bin/ergo check ./... 2>&1); gr=$?
  echo "TABLE $f GO rc=$gr $(printf '%s' "$g" | grep -o -E '"code":"S1[0-9][0-9]"[^}]*"message":"[^"]*' | head -1 | sed 's/"file":"[^"]*",//')"
  s=$(cd tmp-probe-table/$f && ERGO_STD=$R/std $R/bin/ergo-self check ./... 2>&1); sr=$?
  echo "TABLE $f SELF rc=$sr $(printf '%s' "$s" | grep -E 'error' | head -1)"
done
