package apigen_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/apigen"
	"github.com/cevr/ergo/internal/rpcgen"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0front"
)

// fleetSeedVariable replays one seed of TestFleetClientAgrees.
const fleetSeedVariable = "ERGO_FLEET_SEED"

// TestFleetClientAgrees is FLEET-REMOTE-CALL's generator property: for the
// contracts TestApiHubAgrees generates (several operations, unit values,
// failure rows of zero to three records) and for a contract of one
// operation, the client `ergo gen fleet` writes over the hub checks, and
// its law Agrees (a remote call over remote.Loopback answers the local
// call's outcome, modulo PeerUnreachable and OutcomeUnknown) runs at check
// time with more than zero cases and holds. It catches a generator that
// drops the sibling-reply arm of a contract of several operations, or
// writes it for a contract of one: the client does not check. A failing
// seed prints the Ergo source, the law's report and the replay command.
//
// It runs in process: the law needs no Go build.
func TestFleetClientAgrees(t *testing.T) {
	seeds := []uint64{1, 2, 3}
	if s := os.Getenv(fleetSeedVariable); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("%s=%q: %v", fleetSeedVariable, s, err)
		}
		seeds = []uint64{n}
	}
	for _, seed := range seeds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			fleetAgrees(t, seed, contractSource(rand.New(rand.NewPCG(seed, 0xa91)), seed))
		})
	}
	t.Run("one operation", func(t *testing.T) {
		fleetAgrees(t, 0, "type Bad0 { Name string }\n\ntype Svc {\n\tGet(key string) int fails Bad0,\n}\n")
	})
}

func fleetAgrees(t *testing.T, seed uint64, src string) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var mod strings.Builder
	mod.WriteString("module loop\n\ngo 1.27\n\nrequire (\n")
	for _, m := range []string{"aws", "fleet", "objstore"} {
		fmt.Fprintf(&mod, "\tgithub.com/cevr/ergo/modules/%s v0.0.0\n", m)
	}
	mod.WriteString(")\n")
	for _, m := range []string{"aws", "fleet", "objstore"} {
		fmt.Fprintf(&mod, "\nreplace github.com/cevr/ergo/modules/%s => %s\n", m, filepath.Join(root, "modules", m))
	}
	files := map[string]string{"ergo.mod": "module loop\n", "go.mod": mod.String(), "c0/contract.ergo": src}
	dir := t.TempDir()
	for name, text := range files {
		writeFile(t, filepath.Join(dir, name), text)
	}
	replay := fmt.Sprintf("replay: %s=%d go test -count=1 -run '^TestFleetClientAgrees$' ./internal/apigen", fleetSeedVariable, seed)
	a, err := stage0front.CheckDir(filepath.Join(dir, "c0"))
	if err != nil || a.Root().Package == nil || len(a.Diagnostics) > 0 {
		t.Fatalf("seed %d: the contract does not check: %v %v\n%s", seed, err, a.Diagnostics, sources(files))
	}
	hub, err := apigen.Generate(a.Root().Package, "loop/c0", "Svc")
	if err != nil {
		t.Fatalf("seed %d: ergo gen api: %v\n%s\n%s", seed, err, sources(files), replay)
	}
	client, err := rpcgen.GenerateFleet(a.Root().Package, "loop/c0", "Svc", "loop/c0/"+hub.Dir)
	if err != nil {
		t.Fatalf("seed %d: ergo gen fleet: %v\n%s\n%s", seed, err, sources(files), replay)
	}
	for _, out := range []rpcgen.Files{hub, client} {
		for name, text := range out.Files {
			writeFile(t, filepath.Join(dir, "c0", out.Dir, name), text)
			files["c0/"+out.Dir+"/"+name] = text
		}
	}
	fl, err := stage0front.CheckDir(filepath.Join(dir, "c0", client.Dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(fl.Diagnostics) > 0 {
		var ds []string
		for _, d := range fl.Diagnostics {
			ds = append(ds, fmt.Sprintf("%s:%d:%d: %s %s", d.File, d.Span.Line, d.Span.Column, d.Code, d.Message))
		}
		t.Fatalf("seed %d: the fleet client does not check:\n%s\n%s\n%s", seed, strings.Join(ds, "\n"), sources(files), replay)
	}
	b := eval.DefaultBudget()
	b.Seed = seed
	rep, err := fl.Evaluate(b)
	if err != nil {
		t.Fatalf("seed %d: evaluate: %v\n%s", seed, err, replay)
	}
	found := false
	for _, res := range rep.Results {
		if res.Name != "law Agrees" {
			continue
		}
		found = true
		if res.Status != eval.Passed || res.Cases == 0 {
			var args []string
			for _, a := range res.Arguments {
				args = append(args, a.Name+" = "+a.Value)
			}
			t.Errorf("seed %d: law Agrees: %s after %d cases: %s\n%s\n%s\n%s", seed, res.Status, res.Cases, res.Reason, strings.Join(args, "\n"), sources(files), replay)
		}
	}
	if !found {
		t.Errorf("seed %d: the fleet client has no law Agrees\n%s", seed, replay)
	}
}
