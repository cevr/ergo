set -e
mkdir base
cd base
git init -q -b main .
printf 'hello\n' > a.txt
git add a.txt
git -c user.email=case@ergo.invalid -c user.name=case commit -q -m init
cd ..
mkdir -p .work/base
printf '[work]\n' > base/work.toml
git -C base add work.toml
git -C base -c user.email=case@ergo.invalid -c user.name=case commit -q -m work
: > .work/base/.registry
mkdir -p .work/base/.work-trash .work/base/b
cp -a base .work/base/.work-trash/a.10
# An older work's new of b, cut in place after every working file and
# before .git, its maker gone an hour after it reserved; an agent's draft.
cp base/a.txt base/work.toml .work/base/b/
printf 'unsaved\n' > .work/base/b/draft.txt
printf 'put\t"a"\t".work/base/.work-trash/a.10"\t"base"\t"main"\t"copy"\ttrashed\t10\n' >> .work/base/.registry
printf 'put\t"b"\t".work/base/b"\t"base"\t"main"\t""\tcreating\t10\n' >> .work/base/.registry
