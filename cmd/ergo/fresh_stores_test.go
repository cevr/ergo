package main

import (
	"sync"
	"testing"
)

// TestFreshStoresOfParallelTargetsAreAllKept opens law stores from parallel
// goroutines in a --fresh run, as ergo test DIR/... does for its targets
// (runTargetsParallel), and every store is kept for endFresh. It kills the
// mutant cmd-fresh-stores-unlocked (the append without freshStoresMu) when
// run under the race detector: go test -race -run
// '^TestFreshStoresOfParallelTargetsAreAllKept$' ./cmd/ergo.
func TestFreshStoresOfParallelTargetsAreAllKept(t *testing.T) {
	freshRun = true
	t.Cleanup(endFresh)
	const n = 8
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if lawStoreOf("fresh-stores-test") == nil {
				t.Error("lawStoreOf opened no store")
			}
		}()
	}
	wg.Wait()
	freshStoresMu.Lock()
	kept := len(freshStores)
	freshStoresMu.Unlock()
	if kept != n {
		t.Fatalf("%d of %d fresh stores kept", kept, n)
	}
}
