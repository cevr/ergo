package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/opcount"
	"github.com/cevr/ergo/internal/opcount/hooked"
	"github.com/cevr/ergo/internal/proclimit"
)

// TestEventsStreamCounts is the counted guard of json.Elements' per-value
// cost (corpus-wave SJ2s) on examples/events: `events stream`, which reads
// a JSON array of events one at a time through a json.Stream, makes at
// most eventsAllocs heap allocations per event, an exact count. It builds
// Go because the claim is about the machine code gc makes of the lowered
// std json, which no in-process check of the lowered Go shows.
//
// Method: the program built with internal/opcount's exit hook reports the
// runtime's Mallocs, one worker, GOMAXPROCS=1: a run on 20,000 events is
// subtracted from one on 220,000, which leaves 200,000 events and none of
// the start-up or the report. Each program runs bounded by proclimit, and
// the test waits for its exit.
//
// The bound is 1.1 (2026-12-13: 1.03 allocations; 2.07 on 2026-11-12, when
// the bound was 2.1; 43.8 before SJ2s) and comes down as the lowering does.
// The instructions per event against hand Go are a measured claim, not a
// gate's: benchmarks/rivals/README.md holds the ratio and its command.
//
// The four sj2s mutants live in std/json's ledger, where the member law
// allocs.StreamAllocatesAtMostPerEvent is their named killer (the
// allocation slope of the std law, not of this program). This test stays
// for the allocation count of the built program's machine code. The
// cmd/ergo ledger row opc-hooked-build-host-goroot (the hooked program
// built with the host GOROOT's compile) is a gap row: on a host whose go is
// ergo's patched release the mutant changes nothing, and this test passes
// under it.
func TestEventsStreamCounts(t *testing.T) {
	needsBuild(t)
	const eventsAllocs = 1.1
	program := filepath.Join(smokeWorkspace(t, "examples/events"), "examples", "events", "cmd", "events")
	work := t.TempDir()
	ergoBin := filepath.Join(work, "events")
	command := exec.Command(buildTestCLI(t), "build", "-work", "-o", ergoBin, program)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := proclimit.Run(command, 4<<30); err != nil {
		t.Fatalf("ergo build: %v\n%s%s", err, stdout.Bytes(), stderr.Bytes())
	}
	work2 := workDir(t, stderr.String())
	hooked := buildEventsHooked(t, work2, work)
	low, high := 20_000, 220_000
	inputs := map[int]string{}
	for _, n := range []int{low, high} {
		path := filepath.Join(work, strconv.Itoa(n)+".json")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		gen := exec.Command(ergoBin, "gen", strconv.Itoa(n))
		gen.Stdout = f
		err = proclimit.Run(gen, 1<<30)
		f.Close()
		if err != nil {
			t.Fatalf("events gen %d: %v", n, err)
		}
		inputs[n] = path
	}
	allocs := (eventsAllocations(t, hooked, inputs[high], work) - eventsAllocations(t, hooked, inputs[low], work)) / float64(high-low)
	t.Logf("per event: events stream %.2f allocations", allocs)
	if allocs > eventsAllocs {
		t.Errorf("events stream makes %.2f allocations per event; want at most %.1f", allocs, eventsAllocs)
	}
}

// buildEventsHooked builds the emitted module in work again with
// internal/opcount's exit hook (go build -overlay, as scripts/opcount
// does), into dir.
func buildEventsHooked(t *testing.T, work, dir string) string {
	t.Helper()
	hook := filepath.Join(dir, "hook.go")
	writeFile(t, hook, opcount.Hook)
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {filepath.Join(work, opcount.HookFile): hook}})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(dir, "overlay.json")
	writeFile(t, overlayFile, string(overlay))
	bin := filepath.Join(dir, "events-hooked")
	command, err := hooked.Build(work, overlayFile, bin)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	command.Stdout, command.Stderr = &out, &out
	if err := proclimit.Run(command, 4<<30); err != nil {
		t.Fatalf("go build of events with the hook: %v\n%s", err, out.Bytes())
	}
	return bin
}

// eventsAllocations runs the hooked bin on the input at path and is the
// heap allocations its hook reports.
func eventsAllocations(t *testing.T, bin, path, dir string) float64 {
	t.Helper()
	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	report := filepath.Join(dir, "allocs.txt")
	command := exec.Command(bin, "stream")
	command.Env = append(os.Environ(), "GOMAXPROCS=1", opcount.HookVariable+"="+report)
	command.Stdin = in
	var out bytes.Buffer
	command.Stdout, command.Stderr = &out, &out
	if err := proclimit.Run(command, 1<<30); err != nil {
		t.Fatalf("%s stream < %s: %v\n%s", bin, path, err, out.Bytes())
	}
	text, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(text), "\n") {
		if v, ok := strings.CutPrefix(line, "allocs "); ok {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	t.Fatalf("the hook wrote no allocs line:\n%s", text)
	return 0
}
