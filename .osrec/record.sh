# From the lane root: record std/os/testdata/go-answers.txt on the Go route.
set -e
root=$(mktemp -d /tmp/osrec.XXXXXX)
(cd .osrec && ../bin/ergo build -o $root/osrec ./cmd/osrec)
cc -Wall -o $root/drive .osrec/drive.c
{
	echo "# $(go env GOVERSION)"
	cat .osrec/head.txt
	$root/drive $root $root/osrec
} > $root/out
mkdir -p std/os/testdata
cp $root/out std/os/testdata/go-answers.txt
rm -r $root
rm -f .osrec/ergo.cases
grep -vc '^#' std/os/testdata/go-answers.txt
