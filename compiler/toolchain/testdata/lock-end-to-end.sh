#!/bin/sh
# The end-to-end of ergo.lock (docs/specs/packages.md, row 9): get writes
# the lock and the store, and check reads them with no go.mod and no
# network. usage: lock-end-to-end.sh PATH-TO-ERGO-SELF
# The host github.com is a git repository in a temporary folder
# (url.insteadOf), and git may speak no protocol but file.
set -u
ergo=$1
std=$(cd "$(dirname "$0")/../../../std" && pwd) || exit 1
w=$(mktemp -d /tmp/ergo-lock-e2e.XXXXXX) || exit 1
clean() {
	chmod -R u+w "$w"
	rm -rf "$w"
}
trap clean EXIT
trap 'exit 1' HUP INT TERM

fail() {
	echo "lock-end-to-end: $1"
	[ -f "$w/out" ] && cat "$w/out"
	exit 1
}

mkdir -p "$w/repo" "$w/app" "$w/home" || exit 1
export HOME="$w/home" ERGO_CACHE="$w/store" ERGO_STD="$std"
unset CI # check may record its lint ratchet in the temporary app
export GIT_CONFIG_NOSYSTEM=1 GIT_ALLOW_PROTOCOL=file GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0="url.file://$w/repo.insteadOf" GIT_CONFIG_VALUE_0="https://github.com/lock-e2e/geo"

printf 'module github.com/lock-e2e/geo\n' > "$w/repo/ergo.mod"
printf '// Package geo is the locked module.\n\n// Double is n twice.\nfunc Double(n int) int { n * 2 }\n' > "$w/repo/geo.ergo"
(cd "$w/repo" && git init -q -b main . && git add -A &&
	git -c user.name=e2e -c user.email=e2e@example.invalid commit -q -m geo &&
	git tag v1.0.0) > "$w/out" 2>&1 || fail "the repository was not made"

printf 'module app\n' > "$w/app/ergo.mod"
printf '// Package app reads the locked module.\n\nimport github.com/lock-e2e/geo\n\n// Four is two doubled.\nfunc Four() int { geo.Double(2) }\n' > "$w/app/app.ergo"
cd "$w/app" || exit 1

"$ergo" get github.com/lock-e2e/geo@v1.0.0 > "$w/out" 2>&1 || fail "get did not exit 0"
[ -f ergo.lock ] || fail "get wrote no ergo.lock"
[ ! -e go.mod ] || fail "get wrote a go.mod"
"$ergo" check > "$w/out" 2>&1 || fail "check with the module in the store did not exit 0"
echo "lock: checked with no go.mod"

chmod -R u+w "$w/store" && rm -rf "$w/store/pkgs/mods" || fail "the store folder was not removed"
if "$ergo" check > "$w/out" 2>&1; then
	fail "check with the store folder missing exited 0"
fi
grep -q S104 "$w/out" && grep -q 'github.com/lock-e2e/geo@v1.0.0 is not in the store: run ergo get' "$w/out" ||
	fail "check with the store folder missing does not say S104 is not in the store"
echo "lock: the missing store folder is S104"
