package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// needsBuild marks a test that starts a go command: the fast tier (-short)
// skips it, and the full tier runs it, as lower's needsBuild does.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
}

// TestSidesAnswerAsTheModel: the program of benchmarks/server/registry
// answers seeded mixed scripts (refusals included, on one connection) and
// every route kind's script (over four connections) with the model's status
// and body. Its hand Go rivals are built and checked only where servercount
// measures them: a wrong answer there refuses the receipt. It builds Go
// because the property is about the bytes a server binary sends over a
// socket, which no in-process check of the lowered Go sees. A failing seed
// replays with
// SERVERCOUNT_SEED=N go test -run TestSidesAnswerAsTheModel ./scripts/servercount.
func TestSidesAnswerAsTheModel(t *testing.T) {
	needsBuild(t)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	b, err := newBuilder(root, work, os.Getenv("SERVERCOUNT_ERGO"), 4<<30, t.Output())
	if err != nil {
		t.Fatal(err)
	}
	program, _, err := b.program(filepath.Join("benchmarks", "server", "registry", "cmd", "registry"))
	if err != nil {
		t.Fatal(err)
	}
	seeds := []uint64{1, 2, 3, 4, 5, 6}
	if s := os.Getenv("SERVERCOUNT_SEED"); s != "" {
		seed, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("SERVERCOUNT_SEED=%q: %v", s, err)
		}
		seeds = []uint64{seed}
	}
	check := func(tag string, script Script) {
		got, err := serve(program, work, "program-"+tag, script, 4<<30, 0)
		if err != nil {
			t.Fatalf("%s: %v", tag, err)
		}
		if got.wrong != nil {
			t.Errorf("%s: %v", tag, got.wrong)
		} else if got.checked != script.Len() || got.run.Incomplete != "" {
			t.Errorf("%s: %d of %d answers checked, run %q", tag, got.checked, script.Len(), got.run.Incomplete)
		}
	}
	for _, seed := range seeds {
		check("mixed", MixedScript(seed, 300))
	}
	for _, kind := range Kinds {
		check(kind, KindScript(kind, 40, 4))
	}
}
