# The race-detector runs of cmd/ergo: a mutant killer (make:cmd/ergo:TARGET in
# cmd/ergo/testdata/mutants.json) and the verify-runner step that runs it.

# The killer of cmd-fresh-stores-unlocked: freshStores is appended under
# freshStoresMu from parallel targets; only the race detector sees the race.
race-fresh-stores:
	cd ../.. && go test -race -count=1 -run '^TestFreshStoresOfParallelTargetsAreAllKept$$' ./cmd/ergo
