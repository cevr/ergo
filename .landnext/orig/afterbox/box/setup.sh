#!/bin/sh
# setup.sh REF M (afterbox, 2026-12-18, AFTER-LANDING-RUN-RUNS-IN-BOXES): run once in a fresh box. ~/ergo at M (fetched as origin REF),
# hel's Go (box.env GOVER: a box whose "go version" differs is a failed box, exit 10), the module cache of every go.mod filled (a go.mod
# whose modules do not download: a failed box, exit 9), bin/ergo built at M as an async5 stream builds it (exit 11: M's bin/ergo does not
# build; the caller stops every slot: no box can run a line, as no stream on hel could), and LA (the async folder named in the lines' text,
# hel's path) made writable. Writes ~/mq/setup.env (scope=1: "systemd-run --user --scope" works here; else ~/mq/bin/systemd-run is the shim).
ref=$1; M=$2; m=$HOME/mq; GOVER=; LA=; . "$m/box.env" 2> /dev/null
mkdir -p /tmp/opencode "$m/bin" || exit 2
cd "$HOME/ergo" || exit 3
git fetch -q origin "refs/heads/$ref" || exit 4
git checkout -q --detach FETCH_HEAD || exit 5
[ "$(git rev-parse HEAD)" = "$M" ] || exit 6
scope=0; systemd-run --user --scope -q -- true > /dev/null 2>&1 && scope=1
if [ $scope = 0 ]; then cp "$m/systemd-run.shim" "$m/bin/systemd-run" && chmod +x "$m/bin/systemd-run" || exit 2; fi
command -v go > /dev/null 2>&1 || exit 7
gv=$(go version 2> /dev/null | awk '{print $3}'); [ -z "$GOVER" ] || [ "$gv" = "$GOVER" ] || { echo "SETUP go is $gv, not hel's $GOVER"; exit 10; }
go mod download > "$m/moddl.log" 2>&1 || exit 9
for g in modules/*/go.mod modules/*/*/go.mod; do [ -f "$g" ] || continue; ( cd "$(dirname "$g")" && go mod download ) >> "$m/moddl.log" 2>&1 || exit 9; done
command -v python3 > /dev/null 2>&1 || exit 8
GOMAXPROCS=8 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo > "$m/build.log" 2>&1 || { echo "SETUP bin/ergo does not build at $M"; tail -n 20 "$m/build.log"; exit 11; }
if [ -n "$LA" ]; then mkdir -p "$LA" 2> /dev/null || { sudo -n mkdir -p "$LA" && sudo -n chown "$(id -u):$(id -g)" "$LA"; } || exit 12; fi
printf 'scope=%s\n' $scope > "$m/setup.env"
echo "SETUP ok scope=$scope go=$gv cpus=$(nproc 2> /dev/null)"
