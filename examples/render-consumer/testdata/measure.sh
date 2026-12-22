# What a project outside this repository can do with modules/render today:
# get it, import it, build its binaries. README.md quotes the answers.
#
#	sh examples/render-consumer/testdata/measure.sh        (from the repository's root, after building bin/ergo)
#
# It reads no network: a Git repository on disk, holding a copy of modules/
# and examples/render, stands in for https://github.com/cevr/ergo through
# Git's url.insteadOf, and GOPROXY=direct makes the go command ask Git. The
# scratch folder it prints is left for a look.
R=$PWD
W=$(mktemp -d)
echo "scratch $W"
export ERGO_STD="$R/std"
M=github.com/cevr/ergo/modules
(cd compiler && ../bin/ergo build -o "$W/ergo-self" ./cmd/ergo) >/dev/null || exit 1
commit() { git add -A && git -c user.email=case@ergo.invalid -c user.name=case commit -q -m "$1"; }
mkdir -p "$W/repo/examples"
cp -r modules "$W/repo/modules"
cp -r examples/render "$W/repo/examples/render"
cd "$W/repo" && git init -q -b main . && commit init || exit 1
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="url.file://$W/repo.insteadOf" GIT_CONFIG_VALUE_0=https://github.com/cevr/ergo
export GIT_ALLOW_PROTOCOL=file GOPROXY=direct GOPRIVATE='*' GOMODCACHE="$W/modcache" GOFLAGS=-modcacherw

# run prints a command, what it said that matters, and its exit status.
run() {
	echo "\$ $*" | sed "s|$W/||g; s|$R/bin/||g"
	"$@" >"$W/said" 2>&1
	status=$?
	grep -E '"message"|error|S104|required|^ergo |unknown revision|source file|unknown command|_tag' "$W/said" | sed "s|$W/||g" | sort -u | cut -c1-400 | head -n 6
	grep -q '"message"' "$W/said" || [ $status = 0 ] || tail -n 6 "$W/said" | grep '^go: ' | cut -c1-500
	echo "exit $status"
}
# outside NAME starts a project whose program is standard input.
outside() {
	mkdir -p "$W/$1/cmd/app" && cd "$W/$1" || exit 1
	echo "module outside.example/$1" >ergo.mod
	cat >cmd/app/main.ergo
}
api() {
	cat <<'EOF'
import github.com/cevr/ergo/modules/render/api
import github.com/cevr/ergo/modules/render/api/apicli
import github.com/cevr/ergo/modules/render/raster
import io
import os

func main() needs os.Ambient {
	let e = with context { raster.Renderer: raster.CpuRef } { api.New() }
	with context { api.Api: e, io.Stdout: io.NewHost() } {
		io.Stdout.Println(apicli.Run(os.NewHost().Args(), apicli.Defaults()).Out)
	}
}
EOF
}
api >"$W/api.ergo"
NODES='[{"id":"p","prim":{"_tag":"Fill","bounds":{"x0":0,"y0":0,"x1":4,"y1":4},"color":"#1e1e2e"}}]'

echo "== a: by import, the Go route, no version tag"
outside a <"$W/api.ergo"
run "$R/bin/ergo" get $M/render
echo "-- ergo.mod" && cat ergo.mod && echo "-- go.mod" && cat go.mod && echo "-- go.sum" && cat go.sum
run "$R/bin/ergo" build -o "$W/app" ./cmd/app
run "$W/app" --json hit-test --scene.clear-json '"#000000"' --scene.nodes-json "$NODES" --w 4 --h 4 --x 1 --y 1

echo "== b: by import, the self-hosted route"
outside b <"$W/api.ergo"
run "$W/ergo-self" get $M/render
(cd "$W/repo" && git tag modules/render/v0.1.0)
run "$W/ergo-self" get $M/render@v0.1.0
echo "-- ergo.lock" && cat ergo.lock
run env CI=1 "$W/ergo-self" check ./...
run "$W/ergo-self" build -o "$W/app-b" ./cmd/app

echo "== c: the module's binaries"
cd "$W/a" || exit 1
run "$R/bin/ergo" build -o "$W/out-c" github.com/cevr/ergo/examples/render/cmd/render
run "$W/ergo-self" build -o "$W/out-c" github.com/cevr/ergo/examples/render/cmd/render
run "$R/bin/ergo" install $M/render
run "$W/ergo-self" install $M/render
cd "$W/repo/examples/render" || exit 1
run env -u GOMODCACHE "$R/bin/ergo" build -o "$W/out-c" ./cmd/render

echo "== d: what needs modules/image: render's own command line as an outside program"
outside d <"$R/examples/render/cmd/render/main.ergo"
run "$R/bin/ergo" get $M/render
run "$R/bin/ergo" build -o "$W/out-d" ./cmd/app
run "$R/bin/ergo" get $M/image
run "$R/bin/ergo" build -o "$W/out-d" ./cmd/app
echo "-- modules/image tagged v0.0.0, the version render's go.mod names"
(cd "$W/repo" && git tag modules/image/v0.0.0)
outside e <"$R/examples/render/cmd/render/main.ergo"
run "$R/bin/ergo" get $M/render $M/image@v0.0.0
run "$R/bin/ergo" build -o "$W/out-e" ./cmd/app
echo "-- its cmd/render inside the module, built in the fetched copy"
mkdir -p "$W/repo/modules/render/cmd" && cp -r "$R/examples/render/cmd/render" "$W/repo/modules/render/cmd/"
(cd "$W/repo" && commit cmd && git tag modules/render/v0.2.0)
outside f <"$W/api.ergo"
run "$R/bin/ergo" get $M/render@v0.2.0
cd "$W/modcache/$M/render@v0.2.0" || exit 1
run "$R/bin/ergo" build -o "$W/out-f" ./cmd/render
