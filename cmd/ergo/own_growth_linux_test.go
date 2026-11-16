package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/proclimit"
)

// TestHandoverGrowsLinearly is the counted growth guard of OWN1's
// hand-over (internal/sketch/lower/handover.go): a program that grows one
// value step by step does work linear in its size, as hand Go's append
// does, never quadratic. Three programs, each at sizes n, 2n and 4n:
//
//   - examples/mdhtml on a document of n paragraphs: Read folds the
//     emitted blocks into doc with doc = slices.Concat(doc, closed)
//     (own-consume);
//   - examples/router on n messages: each Told step appends to the Idle
//     entry's log, Idle{..i, Log: i.Log.Append(d)} (own-lineage), and the
//     memory journal appends each signal (Ref.Update, own-lineage);
//   - testdata/ownring, GP's ring-copy repro (wf10 corpus GP) with n
//     slots and 20n pushes: r = push(r, i), whose push takes its
//     parameter over through its fields (fieldOwned) and writes one slot;
//   - testdata/ownvt, lane G's DT1 repro (examples/vt) on 3n bytes: a
//     []Event threaded through a per-byte step, ev = p.step(b, ev), whose
//     step owns its parameter (V5), so neither side copies the list (main
//     e02194103 cloned it at both);
//   - testdata/ownedit, GP2b's editor document on n edits: Make owns its
//     Doc through its fields (fieldOwned, with `return d`), threads
//     b = apply(b, e) through a match (V7, freshAll), and its caller takes
//     the result with no copy (own-fresh-call);
//   - testdata/ownwindow, lane PA's DF1 (flattree's scratch stack) on n
//     steps: the stack grows to n, and each step closes a two-item window
//     of it, kept and read, so the elements copied per step are the
//     window's, independent of the stack's length (gobody.go, goBodyView).
//   - testdata/owncache, std cache's shape (OWN1 LWR-REF-GENERIC) on n puts
//     and n gets: each sync.Modify of a generic body takes the table over
//     (refown.go, a T with type parameters) and hands it on through a
//     rebinding that reads u.next and a let pattern of a call (values.go,
//     plainReadIn, whole); the plain Modify copied the table at each.
//     The runtime mutant ref-modify-owned-unfresh (each owned Modify
//     leaves the table shared, so the next one copies it) gives d2/d1
//     4.00 in bytes, and the head 2.00 (2026-11-15).
//   - testdata/ownsince, lane C's C0b binder on n steps: each step reads
//     the window of every undo row so far while it writes only another
//     field of the binder, before a push and after a cut of the stack
//     (storeread.go, keptRead of a view's window, deadFor); the clone of
//     the window at each step allocated O(n²) bytes;
//   - testdata/ownarms, fk-chat's step (FK1) on n signals: two arms of one
//     step extend Online's log by turns, through a runner that reads the
//     old state after each step (own-lineage); with a token per site
//     (mutant own-lineage-token-per-site) each change of arm copied the
//     log, d2/d1 3.68 in bytes, and the head 2.00 (2026-11-15). Its base
//     size is one where Go's append growth steps give the head near 2.00
//     (at 4000 they give 2.84);
//   - testdata/ownledger, EX5a's credits ledger in the natural form of its
//     step functions on n applies: a refusal returns the state whole and
//     the end updates it, so the state is owned through its returns
//     (handover.go, wholeHandedBack); without that (mutant
//     v6-whole-return-never) sync.Modify copied every map of the ledger
//     at each apply, d2/d1 3.95 in bytes, and the head 2.00 (2026-11-16).
//
// The guard is a ratio of counts, never of time: with d1 = A(2n) - A(n)
// and d2 = A(4n) - A(2n), for A the heap allocations and, apart, their
// bytes, that the program's own code makes (ownHook), linear growth gives
// d2/d1 near 2 and a copy per step near 4; the bound is 3.0. The count is
// exact: the program runs with the collector off and one P, and a second
// run at n must count the same, or the test fails. It counted user-space
// instructions before (2026-11-15): the collector's pacer reads the
// clock, so one size counted 31.3M or 34.8M from run to run, and a row
// read 3.00 under load. It builds Go because the claim is about
// the allocations of the built program, which no in-process check of the
// lowered Go shows. Each program runs bounded by proclimit, and the test
// waits for its exit. A quadratic loop that allocates nothing is outside
// this guard: the hand-over's failure is a copy, and a copy allocates.
//
// Red on the reference: OWN_GROWTH_CLI=<an ergo binary> runs the guard on
// that binary's builds, and OWN_GROWTH_ROWS=<names, comma-separated> runs
// only those rows; an ergo built with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.valueLowering=copy
// (the copying lowering, which takes no hand-over) gives d2/d1 in bytes
// 3.96 (mdhtml), 3.84 (router) and 4.00 (ownring), and the head 2.09, 2.36
// and 1.96 (2026-11-15). The mutant it alone catches: a hand-over that keeps
// values right but copies anyway (own-lineage or own-consume never taken,
// fieldOwned never owning), which no value property sees. It builds with
// -report copies and checks the growing site's line, so a silent copy
// report fails too (mutant own-copy-report-silent).
func TestHandoverGrowsLinearly(t *testing.T) {
	needsBuild(t)
	cli := os.Getenv("OWN_GROWTH_CLI")
	if cli == "" {
		cli = buildTestCLI(t)
	}
	ws := smokeWorkspace(t, "examples/mdhtml", "examples/router", "cmd/ergo/testdata/ownring", "cmd/ergo/testdata/ownvt", "cmd/ergo/testdata/ownedit", "cmd/ergo/testdata/ownwindow", "cmd/ergo/testdata/owncache", "cmd/ergo/testdata/ownsince", "cmd/ergo/testdata/ownarms", "cmd/ergo/testdata/ownledger")
	dir := t.TempDir()
	type program struct {
		name string
		path string
		base int
		// site is a line the copy report must print: the growing site.
		site string
		// run is the command and the stdin of the program at size n.
		run func(bin string, n int) (*exec.Cmd, string)
	}
	programs := []program{
		{"mdhtml", filepath.Join(ws, "examples", "mdhtml", "cmd", "mdhtml"), 4000, "markdown/blocks.ergo:155:10 in place", func(bin string, n int) (*exec.Cmd, string) {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "Paragraph %d with *em* and `code`.\n\n", i)
			}
			return exec.Command(bin), b.String()
		}},
		{"router", filepath.Join(ws, "examples", "router", "cmd", "router"), 2000, "route/machine.ergo:289:38 one extender", func(bin string, n int) (*exec.Cmd, string) {
			lines := []string{"route 1 logs disk", "route 2 metrics socket", "route 3 alerts stdout"}
			topics := []string{"logs", "metrics", "alerts"}
			for i := range n {
				lines = append(lines, "send "+topics[i%3]+" hello")
			}
			return exec.Command(bin), strings.Join(lines, "\n") + "\n"
		}},
		{"ownring", filepath.Join(ws, "cmd", "ergo", "testdata", "ownring", "ring.ergo"), 1000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n), strconv.Itoa(20*n)), ""
		}},
		{"ownvt", filepath.Join(ws, "cmd", "ergo", "testdata", "ownvt", "vt.ergo"), 20000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"ownedit", filepath.Join(ws, "cmd", "ergo", "testdata", "ownedit", "edit.ergo"), 40000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"ownwindow", filepath.Join(ws, "cmd", "ergo", "testdata", "ownwindow", "window.ergo"), 20000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"owncache", filepath.Join(ws, "cmd", "ergo", "testdata", "owncache", "cache.ergo"), 20000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"ownsince", filepath.Join(ws, "cmd", "ergo", "testdata", "ownsince", "since.ergo"), 1000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"ownarms", filepath.Join(ws, "cmd", "ergo", "testdata", "ownarms", "arms.ergo"), 1000, "ownarms/arms.ergo:23:15 one extender", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
		{"ownledger", filepath.Join(ws, "cmd", "ergo", "testdata", "ownledger", "ledger.ergo"), 1000, "", func(bin string, n int) (*exec.Cmd, string) {
			return exec.Command(bin, strconv.Itoa(n)), ""
		}},
	}
	rows := os.Getenv("OWN_GROWTH_ROWS")
	for _, p := range programs {
		if rows != "" && !slices.Contains(strings.Split(rows, ","), p.name) {
			continue
		}
		build := exec.Command(cli, "build", "-report", "copies", "-work", "-o", filepath.Join(dir, p.name+"-plain"), p.path)
		var out bytes.Buffer
		build.Stdout, build.Stderr = &out, &out
		if err := proclimit.Run(build, 4<<30); err != nil {
			t.Fatalf("ergo build %s: %v\n%s", p.path, err, out.Bytes())
		}
		bin := ownHooked(t, out.String(), dir, p.name)
		// The copy report names the growing site's form (a report that
		// lists no site, or the wrong form, fails here).
		if p.site != "" && !strings.Contains(out.String(), p.site) {
			t.Errorf("ergo build -report copies %s: no line with %q in\n%s", p.name, p.site, out.Bytes())
		}
		var counts [3]ownAllocs
		for k, n := range []int{p.base, 2 * p.base, 4 * p.base} {
			cmd, stdin := p.run(bin, n)
			counts[k] = ownCount(t, cmd, stdin)
		}
		// The self-check: the count is the program's own, so a second run
		// at n counts the same allocations and bytes, exactly, whatever
		// the host's load.
		cmd, stdin := p.run(bin, p.base)
		if again := ownCount(t, cmd, stdin); again != counts[0] {
			t.Errorf("%s at %d counts %+v, then %+v: the count is not deterministic", p.name, p.base, counts[0], again)
		}
		for _, m := range []struct {
			what string
			of   func(ownAllocs) uint64
		}{{"allocations", func(a ownAllocs) uint64 { return a.objects }}, {"bytes", func(a ownAllocs) uint64 { return a.bytes }}} {
			d1 := float64(m.of(counts[1])) - float64(m.of(counts[0]))
			d2 := float64(m.of(counts[2])) - float64(m.of(counts[1]))
			ratio := d2 / d1
			t.Logf("%s at %d, %d, %d: d1 %.0f, d2 %.0f %s; d2/d1 %.2f", p.name, p.base, 2*p.base, 4*p.base, d1, d2, m.what, ratio)
			// A row whose count stops growing (d1 and d2 near 0, as
			// ownring's allocations) passes; growth past 3 d1 fails.
			if d2 > 0 && d2 > 3.0*d1 {
				t.Errorf("%s grows faster than linearly in %s: d2/d1 = %.2f (d1 %.0f, d2 %.0f), want at most 3.0", p.name, m.what, ratio, d1, d2)
			}
		}
	}
}

// ownAllocs is what a growth row counts of one run: the heap allocations,
// and their bytes, made by the program's own code (ownHook).
type ownAllocs struct{ objects, bytes uint64 }

// ownHookFile and ownHook are the growth rows' exit hook, added to the
// emitted package main by a go build overlay (ownHooked). It profiles
// every allocation (MemProfileRate 1 from its init) and at exit sums the
// records whose stack has a frame of the program (package main or the
// Ergo runtime), so neither the Go runtime's own work nor the hook's
// counts. Two kinds of record vary run to run and are left out:
//   - the Go runtime's allocations before and beside main (its background
//     workers; ownring at 1000 counted 484, 485 or 491 whole);
//   - internal/sync's HashTrieMap nodes (a sync.Map such as runtime/v1's
//     task owners): the trie's depth follows a hash seeded per process,
//     so router at 2000 counted 22,644 to 22,646, and the diff of the
//     records was those nodes alone.
//
// What is left is exact: two runs at the same size count the same, and the
// test checks that. It must be built with -ldflags=-checklinkname=0.
const ownHookFile = "zz_growth_hook.go"

const ownHook = `package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	_ "unsafe"
)

type growthExitHook struct {
	F            func()
	RunOnFailure bool
}

//go:linkname growthExithookAdd internal/runtime/exithook.Add
func growthExithookAdd(h growthExitHook)

func init() {
	out := os.Getenv("GROWTH_COUNTS")
	if out == "" {
		return
	}
	runtime.MemProfileRate = 1
	growthExithookAdd(growthExitHook{F: func() {
		// The profile shows the allocations as of the last completed
		// cycle but one: two cycles publish every allocation made so far.
		runtime.GC()
		runtime.GC()
		n, _ := runtime.MemProfile(nil, true)
		recs := make([]runtime.MemProfileRecord, n+64)
		n, _ = runtime.MemProfile(recs, true)
		var objects, bytes int64
		for _, r := range recs[:n] {
			ours, seeded := false, false
			frames := runtime.CallersFrames(r.Stack())
			for {
				f, more := frames.Next()
				ours = ours || strings.HasPrefix(f.Function, "main.") || strings.HasPrefix(f.Function, "ergo.local/")
				seeded = seeded || strings.HasPrefix(f.Function, "internal/sync.(*HashTrieMap")
				if !more {
					break
				}
			}
			if ours && !seeded {
				objects += r.AllocObjects
				bytes += r.AllocBytes
			}
		}
		os.WriteFile(out, []byte(fmt.Sprintf("allocs %d\nalloc_bytes %d\n", objects, bytes)), 0o644)
	}})
}
`

// ownHooked builds the module ergo build -work emitted (its WORK= line in
// out) again with the growth hook (ownHook) added by a go build
// overlay, as scripts/opcount does, so neither the checkout nor the
// emission cache is written, and returns the binary.
func ownHooked(t *testing.T, out, dir, name string) string {
	t.Helper()
	work := ""
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "WORK="); ok {
			work = v
		}
	}
	if work == "" {
		t.Fatalf("ergo build -work %s printed no WORK= line:\n%s", name, out)
	}
	hook := filepath.Join(dir, "hook-"+name+".go")
	if err := os.WriteFile(hook, []byte(ownHook), 0o644); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay-"+name+".json")
	data := fmt.Sprintf(`{"Replace":{%q:%q}}`, filepath.Join(work, ownHookFile), hook)
	if err := os.WriteFile(overlay, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, name)
	build := exec.Command("go", "build", "-trimpath", "-mod=readonly", "-buildvcs=false", "-ldflags=-checklinkname=0", "-overlay", overlay, "-o", bin, ".")
	build.Dir = work
	build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	var b bytes.Buffer
	build.Stdout, build.Stderr = &b, &b
	if err := proclimit.Run(build, 4<<30); err != nil {
		t.Fatalf("go build the hooked %s: %v\n%s", name, err, b.Bytes())
	}
	return bin
}

// ownCount runs cmd, a hooked build (ownHooked), with stdin, and returns
// the allocations the hook writes at its exit; a failed run, or one past
// its memory bound, fails the test.
func ownCount(t *testing.T, cmd *exec.Cmd, stdin string) ownAllocs {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte(stdin), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	// GOGC=off: a collection allocates in the runtime itself (its
	// workers start at the first cycle), and its cycles start by a pacer
	// that reads the clock, so with the collector on the count would move
	// with the load. Each program at 4n stays under 81 MB without it.
	// GOMEMLIMIT collects a copying reference, whose garbage grows as n²,
	// before the run's memory bound refuses it. GOMAXPROCS=1 runs the
	// tasks in one order.
	counts := filepath.Join(dir, "counts")
	cmd.Env = append(os.Environ(), "GOMAXPROCS=1", "GOGC=off", "GOMEMLIMIT=1GiB", "GROWTH_COUNTS="+counts)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f, out, out
	if err := proclimit.Run(cmd, 2<<30); err != nil {
		b, _ := os.ReadFile(out.Name())
		t.Fatalf("%v: %v\n%.2000s", cmd.Args, err, b)
	}
	data, err := os.ReadFile(counts)
	if err != nil {
		t.Fatalf("%v wrote no counts: %v", cmd.Args, err)
	}
	var a ownAllocs
	for _, line := range strings.Split(string(data), "\n") {
		name, v, _ := strings.Cut(line, " ")
		n, _ := strconv.ParseUint(v, 10, 64)
		switch name {
		case "allocs":
			a.objects = n
		case "alloc_bytes":
			a.bytes = n
		}
	}
	if a.objects == 0 {
		t.Fatalf("%v counted no allocation:\n%s", cmd.Args, data)
	}
	return a
}
