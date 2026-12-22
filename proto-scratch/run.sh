set -u
mkdir -p proto-scratch
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cp modules/work/work/api.ergo /tmp/api.orig; cp -r modules/work/work/workcli /tmp/cli.orig; cp -r modules/work/work/workapi /tmp/hub.orig
cd modules/work
gen() { ERGO_STD=../../std ../../bin/ergo-self gen cli ./work.Api; echo "gen $1 exit $?"; cp work/workcli/cli.ergo ../../proto-scratch/$1.gen; cp work/workcli/ergo.gen ../../proto-scratch/$1.marker; cp /tmp/api.orig work/api.ergo; }
gen v1
sed -i 's/^\tShellInit() string,$/\tShellInit() string,\n\tStats(o ListOptions) []Listed fails NoBase | Unkept,/' work/api.ergo; gen c1
sed -i 's/Archive bool, Dry bool }/Archive bool, Dry bool, Keep bool }/' work/api.ergo; gen c2
sed -i 's/^\tUnpin(name string) /\tUnpin(name string, note string) /' work/api.ergo; gen c3
cd ../..
cp /tmp/cli.orig/* modules/work/work/workcli/; cp /tmp/hub.orig/* modules/work/work/workapi/
cp proto-scratch/v2.ergo.txt /tmp/v2.ergo; mkdir -p /tmp/fm; printf 'module m\n' > /tmp/fm/ergo.mod; cp /tmp/v2.ergo /tmp/fm/a.ergo; (cd /tmp/fm && $OLDPWD/bin/ergo fmt a.ergo; echo "fmt exit $?"); cp /tmp/fm/a.ergo proto-scratch/v2fmt.txt
git status --short | head
