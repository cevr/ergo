echo "== done"; sh .unit/done.cmd; echo "done exit $?"
echo "== all rows naming the law"
bin/ergo-self verify mutants --fresh -k '^(os-home-body-ignores-home|gapos-host-getwd-fixed|os-recorded-.*)$' std/os 2>&1 | tail -15 | cut -c1-250
echo "== go route judge"; bin/ergo verify mutants --fresh -k '^(os-home-body-ignores-home|gapos-host-getwd-fixed|os-recorded-.*)$' ./std/os 2>&1 | tail -9 | cut -c1-250
echo "== hygiene"; bin/ergo-self verify hygiene --root . > /tmp/hy 2>&1; echo "exit $?"; tail -3 /tmp/hy
(cd std && ../bin/ergo-self verify mutants --check-apply ./os 2>&1 | tail -3; CI=1 ../bin/ergo check ./... > /tmp/ck 2>&1; echo "check exit $?"; grep -v '^{' /tmp/ck | grep -v gostd | cut -c1-300; CI=1 ../bin/ergo check ./os > /tmp/ck2 2>&1; echo "check ./os exit $?")
echo "== residue"; go run ./scripts/residue > /tmp/re 2>&1; echo "exit $?"; tail -3 /tmp/re
git diff --check; echo "diff check $?"
echo "== the three new mutants at once, every native law of std/os"
cp std/os/errno.ergo /tmp/e; cp std/os/os.ergo /tmp/o
sed -i '0,/"no such file or directory"/s//"no such file"/' std/os/errno.ergo
sed -i -e 's/^\t\tif env.Get(name) == option.None {/\t\tif true {/' -e 's/^\t\tif pe == 0 && dev == dotDev && ino == dotIno {/\t\tif pe == 0 \&\& dev == dotDev \&\& ino > 0 {/' std/os/os.ergo
git diff --stat
(cd std && CI=1 ../bin/ergo-self test --fresh ./os 2>&1 | cut -c1-110)
cp /tmp/e std/os/errno.ergo; cp /tmp/o std/os/os.ergo
git status --short

