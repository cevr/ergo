#!/bin/sh
# item.sh I: run one line of the Light verify in a ready box (land.sh's
# lbx_run): ~/landbox/I.body in ~/ergo, input /dev/null, its output in
# ~/landbox/I.log, then "RC <exit> SECONDS <s>" in ~/landbox/I.rc, written
# last: no rc file means the line did not run to an exit.
i=$1
m=$HOME/landbox
. "$m/setup.env"
[ "$scope" = 1 ] || PATH=$m/bin:$PATH
export PATH
cd "$HOME/ergo" || exit 3
s=$(date +%s)
sh "$m/$i.body" >"$m/$i.log" 2>&1 </dev/null
r=$?
echo "RC $r SECONDS $(($(date +%s) - s))" >"$m/$i.rc.t" && mv "$m/$i.rc.t" "$m/$i.rc"
