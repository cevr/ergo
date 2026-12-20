# compiled probes at the base (HEAD's tree, git archive) and at the work tree with linux/amd64 prebuilt regenerated (restored after)
set -u
R=$(pwd)
b=$(mktemp -d /tmp/pbase.XXXXXX)
git archive f06420a6a3 | tar -x -C "$b"
cp -r .probe-popdl "$b/"
echo "#### BASE f06420a6a3"
(cd "$b" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && NOINTERP=1 PROBES="p6" sh .probe-popdl/run.sh)
echo "#### HEAD $(git log -1 --format=%h)"
PROBES="p6" sh .probe-popdl/run.sh
git status --short -- compiler/nativert/
