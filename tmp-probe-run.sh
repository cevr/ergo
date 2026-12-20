R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
for f in json jsonc json5 csv tsv env toml yaml txt md; do
  g=$(cd tmp-probe-table/$f && $R/bin/ergo check ./... 2>&1 | grep -o -E 'S1[0-9][0-9][^,]*message":"[^"]*' | head -1); echo "TABLE $f GO rc=$? $g"
  s=$(cd tmp-probe-table/$f && ERGO_STD=$R/std $R/bin/ergo-self check ./... 2>&1 | grep -E 'error|ok' | head -2 | tr '\n' ' '); echo "TABLE $f SELF $s"
done
# mutant probe: does bin/ergo honor ERGO_STD?
M=$(mktemp -d)
cp -r std "$M/std"
sed -i 's|let want = json.AppendQuoted(\[\]byte{}, key, false).Text()|let want = json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, key)|' "$M/std/datafile/json5.ergo"
grep -c 'json.Encode(json.Codec\[string\]{MaxBytes: 0, MaxDepth: 0}, key)' "$M/std/datafile/json5.ergo"
for f in jsonc json5; do
 (cd conformance/check/accept/selfhostcheck/mapped_datafile/$f && $R/bin/ergo check ./... >/dev/null 2>&1); echo "FIXED GO $f $?"
 (cd conformance/check/accept/selfhostcheck/mapped_datafile/$f && ERGO_STD=$M/std $R/bin/ergo check ./... 2>&1 | grep -o 'S108[^}]*' | head -1); echo "MUT ERGO_STD GO $f"
 (cd conformance/check/accept/selfhostcheck/mapped_datafile/$f && ERGO_STD=$M/std ERGO_STD_SNAPSHOT=off $R/bin/ergo check ./... 2>&1 | grep -o 'S108[^}]*' | head -1); echo "MUT ERGO_STD+SNAPOFF GO $f"
done
