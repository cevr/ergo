#!/bin/sh
# setup.sh: run once in a new box by land.sh's pool (lbx_mk), from ~/landbox,
# where the kit is: box.env (REF, the scratch ref; C, its commit; GOVER, the
# lander's "go version"), build.sh (LAND_BOX_BUILD) and systemd-run.shim.
# It checks the box's Go is the lander's, checks out C in ~/ergo (the
# snapshot's checkout, caches warm), puts the shim first on PATH when the box
# has no user systemd scope (the box is the bound) and builds once. Exit 0: the
# box is ready; else it is a failed box, and its line goes to another box.
m=$HOME/landbox
. "$m/box.env"
mkdir -p /tmp/opencode "$m/bin" || exit 2
gv=$(GOTOOLCHAIN=local go version 2>/dev/null | awk '{ print $3 }')
[ -z "$GOVER" ] || [ "$gv" = "$GOVER" ] || { echo "SETUP go is $gv, not the lander's $GOVER"; exit 9; }
cd "$HOME/ergo" || { echo "SETUP no ~/ergo"; exit 3; }
git fetch -q origin "+refs/heads/$REF:refs/land-box/tree" || { echo "SETUP the fetch of $REF failed"; exit 4; }
git checkout -q -f --detach "$C" || { echo "SETUP the checkout of $C failed"; exit 5; }
[ "$(git rev-parse HEAD)" = "$C" ] || { echo "SETUP HEAD is not $C"; exit 6; }
scope=0
systemd-run --user --scope -q -- true >/dev/null 2>&1 && scope=1
if [ "$scope" = 0 ]; then
  cp "$m/systemd-run.shim" "$m/bin/systemd-run" && chmod +x "$m/bin/systemd-run" || exit 2
  PATH=$m/bin:$PATH
  export PATH
fi
echo "scope=$scope" >"$m/setup.env"
s=$(date +%s)
sh "$m/build.sh" >"$m/build.log" 2>&1 || { echo "SETUP the build failed: $(tail -n 3 "$m/build.log" | tr '\n' ' ')"; exit 7; }
echo "SETUP ok go=$gv scope=$scope build=$(($(date +%s) - s))s"
