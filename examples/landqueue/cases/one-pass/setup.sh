# This case runs the built binary: the providers are chosen only in package main, which no in-process test can import, and only the binary runs git, the lanework script and the flags together; internal/cases runs it in a fresh folder under the kernel memory bound of internal/proclimit (ERGO_PROGRAM_MEMORY, 2 GiB by default).
# A scratch hub: hub.git (bare) with main and two heads lq-a and lq-b that merge clean, its remote origin.git at the same main,
# workspaces as separate clones of the hub in the working folder (so a candidate a workspace commits is not in the hub until it
# fetches it; batch and land name a workspace's folder by its name, so -lanes is .), the trial at main, and a unit per head.
set -e
git init -q --bare -b main origin.git
git init -q --bare -b main hub.git
git init -q -b main src
cd src
echo base > README
git add README
git commit -q -m base
git checkout -q -b lq-a
echo a > a.txt
git add a.txt
git commit -q -m a
git checkout -q -b lq-b main
echo b > b.txt
git add b.txt
git commit -q -m b
git push -q ../hub.git main lq-a lq-b
git push -q ../origin.git main
cd ..
git -C hub.git remote add origin "$PWD/origin.git"
printf '%s\n' 'set -e' 'hub="$PWD/hub.git"' 'case "$1" in' 'create) git clone -q "$hub" "$PWD/$2" >&2; git -C "$PWD/$2" checkout -q --detach "$3" >&2; echo "./$2" ;;' 'remove) rm -rf "$PWD/$2" ;;' '*) exit 2 ;;' 'esac' > lanework.sh
git clone -q hub.git trial
for u in lq-a lq-b; do
  mkdir -p units/$u
  printf 'git log --oneline -1 >/dev/null\n' > units/$u/accept.lines
done
printf 'test -f a.txt\n' > units/lq-a/done.cmd
printf 'test -f b.txt\n' > units/lq-b/done.cmd
printf 'lq-a %s\nlq-b %s\n' "$(git -C hub.git rev-parse lq-a)" "$(git -C hub.git rev-parse lq-b)" > heads
