cd compiler && ../bin/ergo fmt ./nb2/emit/call_test.ergo; ../bin/ergo test --fresh -j 2 -k "(^|[.])(RefFieldNativeAgrees|RefFieldNativeRunsLikeTheInterpreter)\$" ./nb2/emit 2>&1 | tail -30
