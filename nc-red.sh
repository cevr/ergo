cd compiler && ../bin/ergo test --fresh -j 2 -k NamedContextEntriesSeeTheirSiblings ./nb2/fromcheck 2>&1 | tail -n 8 | cut -c1-400
