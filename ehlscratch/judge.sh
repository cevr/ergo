R=$(pwd)
export KBH_PKG='eval' KBH_ROWS='eval-derived-parse-fails-with-a-builtin-unsatisfied eval-unsatisfied-where-holds-the-value'; sh ehlscratch/kbh.sh
export KBH_PKG='syntax' KBH_ROWS='syntax-wheretext-spaces-after-a-sign'; sh ehlscratch/kbh.sh
cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 8
../bin/ergo-self verify mutants --check-apply ./eval 2>&1 | tail -n 1
../bin/ergo-self verify mutants --check-apply ./syntax 2>&1 | tail -n 1
cd $R
git status --short | grep -v ehlscratch
