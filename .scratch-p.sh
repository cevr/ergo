cd compiler && ../bin/ergo fmt ./eval | grep -v already; ../bin/ergo test --fresh -j 1 ./eval --law ALetBoundBorrowIsItsPlace 2>&1 | tail -n 12 | cut -c1-1500; echo HEADEXIT
(cd .. && git diff --stat)
