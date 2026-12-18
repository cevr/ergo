cd compiler && ../bin/ergo test --fresh -j 2 -k "(^|[.])(RefFieldNativeRunsLikeTheInterpreter)\$" ./nb2/emit 2>&1 | tail -40
