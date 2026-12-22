sh scripts/build-ergo.sh >/dev/null 2>&1; bin/ergo fmt compiler/nb2/testdata/refcontend.ergo; echo "== TEXT"; cat compiler/nb2/testdata/refcontend.ergo; echo "== END"
sh zprobe/fin.sh
