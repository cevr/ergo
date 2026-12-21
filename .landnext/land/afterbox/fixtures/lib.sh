# fixtures/lib.sh (afterbox, 2026-12-18): sourced by test.sh and prop.sh. Scratch repositories and the stubs' environment; nothing live.
# fx_env D: PATH with the stubs, HOME=D, a fixed git identity, the stub instabox's state under D (which is under /tmp/opencode), and
# after.sh's switches pointed at D: the hub D/hub, the origin D/origin.git, the record D/async, the results D/mq, the work D/work.
fx_env() { D=$1; FX=${FX:?}
  export PATH="$FX/bin:$PATH" HOME=$D GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_CONFIG_NOSYSTEM=1
  export GIT_AUTHOR_DATE='2026-12-18T00:00:00Z' GIT_COMMITTER_DATE='2026-12-18T00:00:00Z' XDG_RUNTIME_DIR=/nonexistent/loop-probe-x DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent/loop-probe-x
  export STUB_BOXES=$D/boxes STUB_DONE=$D/done STUB_FAULTS=$D/faults STUB_ORIGIN=$D/origin.git STUB_STOP_PID=$D/after.pid
  export AFTER_HUB=$D/hub AFTER_ORIGIN=$D/origin.git AFTER_OUT=$D/async AFTER_Q=$D/mq AFTER_WORK=$D/work AFTER_GAP_DIR=$D/gap AFTER_LINE_ASYNC='$HOME/la'
  export AFTER_ASYNC5=${AB_LAND:?}/v5/async5.sh STUB_BUILDS=$D/builds # AB_LAND: the land folder of the scripts under test
  export BOX_GOVER=go1.27.4 BOX_STAGGER=0 AFTER_AGREE_BODY='echo "agree 5 refused 0 disagree 0 of 5"; exit $(cat AGREE_RC 2> /dev/null || echo 0)'
  export AFTER_GAP_BODY='echo "full: packages 1 functions 2 lowered 2 refused 0"'
  chmod +x "$FX"/bin/*; git config --global init.defaultBranch main; git config --global protocol.file.allow always; : > "$D/faults"; : > "$D/done"
  git init -q --bare "$D/origin.git"; }
# fx_repo D [FILES...]: the hub D/hub with a base commit B and a main commit M (adding FILES, each a marker), B pushed to the origin;
# STUB_SNAP is ergo-main-<B 10>. Sets fxB and fxM.
fx_repo() { D=$1; shift; mkdir -p "$D/hub/cmd/ergo"
  ( cd "$D/hub" && git init -q . && echo base > f.txt && echo 'package main' > cmd/ergo/main.go && mkdir -p scripts compiler/nb2 && cp "$FX/build-ergo.sh" scripts/ && for s in agree gap; do echo 'bin/ergo; echo "agree 5 refused 0 disagree 0 of 5"' > compiler/nb2/nb2$s.sh; done && git add -A && git commit -q -m base && git remote add origin "$D/origin.git" && git push -q origin HEAD:refs/heads/main
    for f in "$@"; do echo m > "$f"; done; [ ! -e NOSCRIPT ] || rm scripts/build-ergo.sh; echo main > m.txt; git add -A && git commit -q -m main ) > /dev/null 2>&1
  fxB=$(git -C "$D/hub" rev-parse HEAD~1); fxM=$(git -C "$D/hub" rev-parse HEAD); export STUB_SNAP=ergo-main-$(echo $fxB | cut -c1-10); }
# fx_lines FILE J:EXIT...: the test lines (async5's ASYNC_TEST_LINES form "MEM<TAB>COMMAND"): line J fails 99 when its tree is dirty
# (another line's DIRTY file is there), else leaves DIRTY, counts "line J exit EXIT" (the stub carries it to STUB_DONE when its log is read)
fx_lines() { f=$1; shift; : > "$f"; for je in "$@"; do j=${je%%:*}; e=${je#*:}
  printf '8G\t[ -e DIRTY ] && { cat DIRTY; exit 99; }; echo line %s > DIRTY; echo "line %s exit %s" >> "$LINE_COUNTS"; echo "line %s ran"; exit %s\n' $j $j $e $j $e >> "$f"; done; }
