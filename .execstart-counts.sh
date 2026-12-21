set +e
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
o=$(mktemp -d /tmp/execstart-counts.XXXXXX)
run() { (cd "$R/$1" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 "$2") > "$o/$3" 2>&1 < /dev/null; echo "EXIT $3 $?"; }
run std ./exec exec
run std ./process process
run modules/git ./oracle oracle
run modules/git ./revisions revisions
run modules/work ./git workgit
for f in exec process oracle revisions workgit; do
  echo "== $f ok=$(grep -a -c '^ok ' $o/$f) FAIL=$(grep -a -c '^FAIL' $o/$f) REFUSED=$(grep -a -c '^REFUSED' $o/$f)"
  grep -a -E '^(FAIL|REFUSED)' $o/$f | cut -c1-400 | head -12
done
