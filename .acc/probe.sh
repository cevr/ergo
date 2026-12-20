R=$PWD; (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
M=std/llm/memory
cp $M/held.ergo /tmp/held.keep; cp $M/contexts.ergo /tmp/ctx.keep
sed -i 's/ implements llm.Model$//; s/^\theardOf(h, r) == heardOf(s, r)$/\th.Open()\n\theardOf(s, r) == heardOf(s, r)/' $M/held.ergo
sed -i 's/^let lawHeldOpen = context { llm.Model: lawHeld() }$/let lawHeldOpen = context { llm.Model: lawScript() }/' $M/contexts.ergo
grep -c "implements" $M/held.ergo; grep -n "lawHeldOpen =" $M/contexts.ergo
cd std && ERGO_STD=$R/std $R/bin/ergo-self test --fresh -j 1 ./llm/memory > $R/.acc/probe.txt 2>&1; echo EXIT $? >> $R/.acc/probe.txt
cd $R; cp /tmp/held.keep $M/held.ergo; cp /tmp/ctx.keep $M/contexts.ergo; git status --short
