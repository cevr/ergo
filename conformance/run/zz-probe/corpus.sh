export CI=1
R=$(pwd); T=/tmp/corpus-tree; H=82ba7bbea422dbf804a8409e7a6bb64ab249df32
rm -rf /tmp/corpus-tree; mkdir -p $T; cp -r std ergo.work bin $T/ 2>/dev/null
git fetch -q origin $H || echo "no fetch"
for f in $(git ls-tree -r --name-only $H std/tasks | grep -v mutants.json); do mkdir -p $T/$(dirname $f); git show $H:$f > $T/$f; done
cd $T/std/tasks
sed -i '/^law AgreesWithRecordedGo/,$d' recorded_test.ergo
i=0; grep -v '^#' testdata/go-answers.txt | grep -v '^$' > /tmp/rows.txt
n=$(wc -l < /tmp/rows.txt); echo "rows $n"
cat >> recorded_test.ergo <<'E'
func recordedRow(n int) (string, string) {
	let mut seen = 0
	for line in strings.Split(recordedAnswers, "\n") {
		if line.Len() == 0 || line[0] == '#' {
			continue
		}
		seen = seen + 1
		if seen == n {
			let f = strings.Split(line, "\t")
			let got = recordedRace(if f[1] == "-" { "" } else { f[1] }, recordedSleeps(f[2]))
			return (got, "\(f[3])\t\(f[4])\t\(f[5])")
		}
	}
	("", "no row")
}

E
while [ $i -lt $n ]; do i=$((i+1)); printf 'test Row%02d {\n\tlet (got, want) = recordedRow(%d)\n\tassert got == want\n}\n\n' $i $i >> recorded_test.ergo; done
cat > /tmp/onerow.sh <<'E'
b=$1; r=$2; ERGO_STD=/tmp/corpus-tree/std timeout 600 $b/ergo-self test --fresh --run $r . > /tmp/row.$3.$r 2>&1
echo "$r $3 $(grep -a -E "^(ok|FAIL|REFUSED|panic)|deadlock" /tmp/row.$3.$r | head -1 | cut -c1-300)" >> /tmp/rows.$3
E
rm -f /tmp/rows.head /tmp/rows.base
seq -f 'Row%02g' 1 $n | xargs -P 6 -I{} sh /tmp/onerow.sh $R/bin {} head
seq -f 'Row%02g' 1 $n | xargs -P 6 -I{} sh /tmp/onerow.sh /tmp/basebin {} base
sort /tmp/rows.base /tmp/rows.head
