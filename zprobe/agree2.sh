sh zprobe/selfget.sh
bin/ergo fmt --check compiler/nb2/testdata/refcontend.ergo compiler/nb2/testdata/refwaitstop.ergo compiler/nb2/testdata/refselfuse.ergo compiler/nb2/testdata/refcross.ergo compiler/nativert/stop_waits_test.ergo; echo "fmt $?"
go run ./scripts/residue; echo "residue $?"
bin/ergo-self verify hygiene --root .; echo "hygiene $?"
sh compiler/nb2/nb2agree.sh $(mktemp -d)/r > /tmp/ah 2>&1; echo "head exit $?"; grep -a "DISAGREE\|^agree\|native agree\|^record\|oracle wrong\|^RECORD" /tmp/ah | cut -c1-260
patch -p1 -R -s < zprobe/unit.patch; echo "to base $?"
sh scripts/build-ergo.sh > /dev/null 2>&1
sh compiler/nb2/nb2agree.sh $(mktemp -d)/r > /tmp/ab 2>&1; echo "base exit $?"; grep -a "DISAGREE\|^agree\|native agree\|^record\|oracle wrong\|^RECORD" /tmp/ab | cut -c1-260
patch -p1 -s < zprobe/unit.patch; echo "to head $?"
rm -f compiler/nativert/*_bin; true
