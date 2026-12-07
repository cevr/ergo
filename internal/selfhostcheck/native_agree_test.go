package selfhostcheck

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
	v1exec "github.com/cevr/ergo/runtime/v1/exec"
)

// nativeProgramMemory is the kernel memory bound of each program the
// compliance check runs, native and Go-built alike.
const nativeProgramMemory uint64 = 1 << 30

// nativeEntry is one program of the native compliance corpus, a line of
// nativeagree's manifest.
type nativeEntry struct {
	Name, Kind, Seed, Result string
}

// nativeObs is one route's observable result of a program: a defect, a
// value (the int entry's value, or what the string entry wrote to stdout),
// or a failure of the route itself.
type nativeObs struct {
	Kind string // "defect", "value" or "error"
	Text string
}

// key is the observation the three routes are compared on: a value whole
// (an int entry's value as the native route shows it a byte at a time,
// nativeShownValue), a defect by its kind (its first line is compared
// apart, between the native route and the Go route).
func (o nativeObs) key() string {
	if o.Kind == "defect" {
		return "defect"
	}
	return o.Kind + " " + o.Text
}

func (o nativeObs) String() string { return o.Kind + " " + strconv.Quote(o.Text) }

// TestNativeAgreesWithGoRoute is the native route's compliance gate
// (docs/specs/native-backend/architecture.md, the Go route as the
// compliance oracle; units.md, NB-4): each program of the seeded corpus
// compiler/nativelower/agree writes (arith, control, record, union, wide,
// slice; imports, programs of several packages; the frontier kinds of
// agree.Frontiers; main and fail, programs of a func main; context,
// escape, extern, exit and the rest of headKinds, func main programs read
// from the Go IR builder's IR file), and examples/native-hello's pure
// package and its real command (nativeHelloCmd), is built by
// the Go route (one dispatching binary, ergo build) and by the native
// route (compiler/nativelower's ELF64 objects, linked with
// compiler/nativert), and both run it: the entry Main(1), or the func
// main. Their observations, and compiler/eval's where it runs the
// program, must be equal: an int entry's whole value (the native route
// shows it a byte at a time, nativeShownValue), a string entry's stdout,
// a defect (status 2 and a "panic: " report whose first line the native
// route and the Go route share), or a func main's exit status and first
// line of stderr. When two agree against one, the message names the
// faulty one. A failing program prints its Ergo source, the three
// observations and the replay command. A native refusal is its own
// outcome, never agreement: each kind's line of the ratchet
// (nativeKindsPath) says whether its programs lower and agree, may be
// refused, or may disagree for a named reason; a program worse than its
// kind's line fails, and a kind better than its line fails until the tool
// rewrites the line, so the lines only get better. The Go route and eval
// agree on a refused program too.
//
// It builds Go because the Go-built program is the oracle: the claim is
// that two executables behave alike, which no in-process check runs.
func TestNativeAgreesWithGoRoute(t *testing.T) {
	needsBuild(t)
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the native route targets linux/amd64 (NB-4)")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc to link compiler/nativert")
	}
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	cli := ergoCLI(t, ctx)
	tmp := t.TempDir()

	tool := filepath.Join(tmp, "nativeagree")
	if out, err := runCompiler(t, ctx, cli, "build", "-o", tool, "./cmd/nativeagree"); err != nil {
		t.Fatalf("ergo build ./cmd/nativeagree: %v\n%s", err, out)
	}
	corpus := filepath.Join(tmp, "corpus")
	hello := filepath.Join(repoRoot(), "examples", "native-hello", "hello", "hello.ergo")
	if out, err := runCompiler(t, ctx, tool, "corpus", "-o", corpus, "-pkg", "hello="+hello); err != nil {
		t.Fatalf("nativeagree corpus: %v\n%s", err, out)
	}
	entries := readNativeManifest(t, filepath.Join(corpus, "manifest.txt"))
	if irArgs := buildIRFiles(t, ctx, cli, tmp, corpus, entries); len(irArgs) > 0 {
		rows := filepath.Join(tmp, "native.externs")
		if err := os.WriteFile(rows, []byte(hostRows), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runCompiler(t, ctx, tool, append([]string{"ir", "-o", corpus, "-rows", rows}, irArgs...)...); err != nil {
			t.Fatalf("nativeagree ir: %v\n%s", err, out)
		}
	}
	rtObjs := compileNativeRuntime(t, ctx, filepath.Join(corpus, "rt"))
	linkArgs := append(append(append([]string{"link", "-o", corpus}, rtObjs...), "-sched"), compileNativeRuntime(t, ctx, filepath.Join(corpus, "rtsched"))...)
	if out, err := runCompiler(t, ctx, tool, linkArgs...); err != nil {
		t.Fatalf("nativeagree link: %v\n%s", err, out)
	}

	goBin := buildGoRoute(t, ctx, cli, tmp, corpus, entries)

	t.Run("capability-call-cost", func(t *testing.T) { capabilityCallCost(t, ctx, cli, tool, tmp) })
	t.Run("result-registers", func(t *testing.T) { resultRegisters(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("scratch-registers", func(t *testing.T) { scratchRegisters(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("error-registers", func(t *testing.T) { errorRegisters(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("extern-absent-refused", func(t *testing.T) { externAbsentRefused(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("native-hello", func(t *testing.T) { nativeHelloCmd(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("extern-row", func(t *testing.T) { externRow(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("env-held-forms", func(t *testing.T) { envHeldForms(t, ctx, cli, tool, tmp) })
	t.Run("DefectFramesAgreeWithGoRoute", func(t *testing.T) { defectFramesAgree(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("host", func(t *testing.T) { hostCorpus(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("self-built-build", func(t *testing.T) { selfBuiltBuild(t, ctx, cli, tmp, corpus, goBin, entries) })

	routes := readNativeRoutes(t, ctx, cli, tmp)
	names := []string{"native", "self"}
	for _, r := range routes {
		names = append(names, r.name)
	}
	ratchet := readNativeRatchet(t, entries, names)
	defer ratchet.judge(t)
	for _, r := range routes {
		t.Run("route-"+r.name, func(t *testing.T) { judgeRoute(t, ctx, r, tmp, corpus, goBin, entries, ratchet) })
	}
	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			native := nativeObserve(t, ctx, corpus, e)
			goObs := goObserve(t, ctx, goBin, e)
			evalObs := evalObserve(t, filepath.Join(corpus, e.Name+".eval"))
			replay := fmt.Sprintf("replay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/%s$' (kind %s, seed %s)", e.Name, e.Kind, e.Seed)
			if msg := oracleVerdict(goObs, evalObs); msg != "" {
				t.Fatalf("%s\nsource:\n%s\ngo route: %v\neval: %v\n%s", msg, src, goObs, evalObs, replay)
			}
			leak := ""
			if !refusedObs(native) {
				leak = nativeLeak(t, ctx, corpus, e, native)
			}
			judgeOutcome(t, ratchet, "native "+e.Kind, native, goObs, evalObs, leak, src, replay)
		})
	}
}

// refusedObs is whether a route's observation is its refusal.
func refusedObs(o nativeObs) bool {
	return o.Kind == "error" && strings.HasPrefix(o.Text, "NotLowered ")
}

// judgeOutcome records a route's outcome on one program under key (ROUTE
// KIND) and fails the program when the key's line does not admit it: a
// refusal, an agreement, or a disagreement (with the Go route and eval,
// or the leak check's message leak).
func judgeOutcome(t *testing.T, ratchet *nativeRatchet, key string, obs, goObs, evalObs nativeObs, leak, src, replay string) {
	t.Helper()
	if refusedObs(obs) {
		ratchet.record(key, nativeRefused)
		if why := ratchet.allows(key, nativeRefused); why != "" {
			t.Fatalf("%s\nthe route refused: %s\nsource:\n%s\n%s", why, obs.Text, src, replay)
		}
		return
	}
	msg := nativeVerdict(obs, goObs, evalObs)
	if msg == "" {
		msg = leak
	}
	if msg == "" {
		ratchet.record(key, nativeLowers)
		return
	}
	ratchet.record(key, nativeDisagrees)
	report := fmt.Sprintf("%s\nsource:\n%s\n%s: %v\ngo route: %v\neval: %v\n%s", msg, src, key, obs, goObs, evalObs, replay)
	if why := ratchet.allows(key, nativeDisagrees); why != "" {
		t.Fatalf("%s\n%s", why, report)
	}
	t.Logf("disagrees (%s, listed): %s", key, report)
}

// nativeRoute is a consumer of nativeRoutesPath: its name and its built
// command.
type nativeRoute struct {
	name, bin string
}

// nativeRoutesPath is the registry of the routes judged beside native
// (its header says what a route's command does).
var nativeRoutesPath = filepath.Join("testdata", "native_routes.txt")

// readNativeRoutes builds each route of the registry.
func readNativeRoutes(t *testing.T, ctx context.Context, cli, tmp string) []nativeRoute {
	t.Helper()
	var routes []nativeRoute
	for _, l := range strings.Split(readText(t, nativeRoutesPath), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 2 || f[0] == "native" {
			t.Fatalf("%s: line %q: want NAME PACKAGE, NAME not native", nativeRoutesPath, l)
		}
		bin := filepath.Join(tmp, "route-"+f[0])
		if out, err := runCompiler(t, ctx, cli, "build", "-o", bin, "./"+strings.TrimPrefix(f[1], "./")); err != nil {
			t.Fatalf("ergo build %s (route %s): %v\n%s", f[1], f[0], err, out)
		}
		routes = append(routes, nativeRoute{name: f[0], bin: bin})
	}
	return routes
}

// judgeRoute runs route r on every corpus program, from its module
// (writeSelfModule), and judges each outcome as the native route's is
// judged, under the key "r.name KIND".
func judgeRoute(t *testing.T, ctx context.Context, r nativeRoute, tmp, corpus, goBin string, entries []nativeEntry, ratchet *nativeRatchet) {
	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			mod := filepath.Join(tmp, "routes", r.name, e.Name)
			writeSelfModule(t, mod, corpus, e)
			obs := exeObserve(t, ctx, e, r.bin, []string{mod})
			if obs.Kind != "value" {
				// The route's own refusal: status 1 and "refused: ".
				if _, stderr, status, err := boundedRun(t, ctx, r.bin, mod); err == nil && status == 1 && strings.HasPrefix(stderr, "refused: ") {
					first, _, _ := strings.Cut(stderr, "\n")
					obs = nativeObs{Kind: "error", Text: "NotLowered " + strings.TrimPrefix(first, "refused: ")}
				}
			}
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			replay := fmt.Sprintf("replay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/route-%s/%s$' (kind %s, seed %s)", r.name, e.Name, e.Kind, e.Seed)
			judgeOutcome(t, ratchet, r.name+" "+e.Kind, obs, goObserve(t, ctx, goBin, e), evalObserve(t, filepath.Join(corpus, e.Name+".eval")), "", src, replay)
		})
	}
}

// capabilityFixture is a capability called in a loop under one provider:
// the benchmark of docs/receipts/native-capability-call.md, small.
const capabilityFixture = `type Counter {
	Next(n int) int,
}

type Adder { Step int } implements Counter

func Next(a Adder, n int) int {
	n + a.Step
}

func spin(n int) int needs Counter {
	let mut acc = 0
	for i in 0..n {
		acc = Counter.Next(acc) + i % 2
	}
	acc
}

func run(n int) int {
	with context { Counter: Adder{Step: 3} } {
		spin(n)
	}
}

type Stop { Code int }

func main() fails Stop {
	let mut v = 0
	for i in 0..1 {
		v = run(i + 9)
	}
	if v % 7 != 5 {
		return Stop{Code: v}
	}
}
`

// capabilityCallCost is the counted guard of a capability call's cost on
// the native route (docs/receipts/native-capability-call.md): in the
// function that calls the capability in its loop, the ops nativelower
// emits code for (nativeagree ops: after dispatch, inlining and
// coalescing) hold no call, so the call through the provider's adapter
// and the task's poll cost no call and no frame, as on the Go route,
// where Go inlines both. It counts ops; it never times.
//
// Mutants: ssaopt-inline-none (no callee may be inlined) and
// ssaopt-poll-kept (an empty callee is not inlinable).
func capabilityCallCost(t *testing.T, ctx context.Context, cli, tool, tmp string) {
	dir := filepath.Join(tmp, "ir", "capability-call-cost")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(capabilityFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runCompiler(t, ctx, cli, "build", "-work", "-o", filepath.Join(dir, "go.bin"), dir)
	if err != nil {
		t.Fatalf("ergo build -work: %v\n%s", err, out)
	}
	work := ""
	for _, line := range strings.Split(out, "\n") {
		if w, ok := strings.CutPrefix(line, "WORK="); ok {
			work = w
		}
	}
	ops, err := runCompiler(t, ctx, tool, "ops", filepath.Join(work, "ergoir.json"))
	if err != nil {
		t.Fatalf("nativeagree ops: %v\n%s", err, ops)
	}
	for _, line := range strings.Split(ops, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "spin" {
			continue
		}
		calls := 0
		for _, op := range f[1:] {
			if op == "Call" || op == "CallIface" || op == "CallClosure" {
				calls++
			}
		}
		if calls != 0 {
			t.Fatalf("spin's capability call lowers to %d calls, want 0 (the adapter and the poll inline):\n%s", calls, line)
		}
		return
	}
	t.Fatalf("nativeagree ops printed no spin:\n%s", ops)
}

// resultFixture is genb's shape, seeded: a search that loops (so the
// native route calls it rather than inlining it) returns an Option of a
// record, and a loop matches the result of each call.
func resultFixture(seed int) string {
	r := rand.New(rand.NewPCG(uint64(seed), 7))
	xs := make([]string, 4+r.IntN(5))
	for i := range xs {
		xs[i] = strconv.Itoa(r.IntN(12))
	}
	return fmt.Sprintf(`import option

type Pair[A, B] { First A, Second B }

type Stop { Code int }

type Missing { Key int }

func lookup(xs []int, k int) int fails Missing {
	if k >= xs.Len() {
		return Missing{Key: k}
	}
	xs[k]
}

func pick(xs []int, k int) option.Option[Pair[int, bool]] {
	for i, x in xs {
		if x == k {
			return option.Some[Pair[int, bool]]{Value: Pair[int, bool]{First: i, Second: x %% 2 == 0}}
		}
	}
	option.None
}

func main() fails Stop {
	let xs = []int{%s}
	let mut v = 0
	for r in 0..%d {
		let got = lookup(xs, r %% 11) catch {
		case Missing as m:
			m.Key
		}
		v = v + got
		match pick(xs, r %% %d) {
		case option.Some[Pair[int, bool]] as s:
			v = v + s.Value.First
			if s.Value.Second {
				v = v + 3
			}
		case option.None:
			v = v + 1
		}
	}
	return Stop{Code: v %% 200 + 1}
}
`, strings.Join(xs, ", "), 20+r.IntN(200), 5+r.IntN(9))
}

// resultRegisters holds result coalescing. For seeded programs of
// resultFixture the native route agrees with the Go route (the exit
// status and stderr of the failing main), and in each the counted guard
// holds (nativeagree moves: the result moves the allocation leaves):
// pick builds its Option in the result registers (no move at either
// return), and main_1's results (what arrives from pick, and the error it
// returns) take no more moves than pick returns words. A word left in its
// frame word counts as a move: a store and a load cost at least that.
// main_1 drops xs at its return, so its error waits out that call in
// callee-saved registers (two moves); the tag arrives and is copied while
// the Option is still live (one). Without the result registers both of
// pick's returns moved every register word. It counts
// moves; it never times. Dead-store elimination leaves pick one Zero
// (the None's payload, which its Option carries); the zeroing of its
// result on both paths is gone (nativeagree ops).
//
// Mutants: ssaopt-copy-partners-not-joined, nativelower-result-hints-dropped
// (no Return or Call hint), nativelower-result-pool-dropped (the second
// allocation never kept), nativelower-dead-store-kept.
func resultRegisters(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	for seed := 1; seed <= 4; seed++ {
		dir := filepath.Join(tmp, "ir", "result-registers-"+strconv.Itoa(seed))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		src := resultFixture(seed)
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		ir := singleIR(t, ctx, cli, dir, dir)
		moves, err := runCompiler(t, ctx, tool, "moves", ir)
		if err != nil {
			t.Fatalf("nativeagree moves: %v\n%s", err, moves)
		}
		got := map[string]int{}
		pickWords := -1
		for _, line := range strings.Split(moves, "\n") {
			f := strings.Fields(line)
			if len(f) != 4 || strings.HasPrefix(line, " ") {
				continue
			}
			n, _ := strconv.Atoi(f[1])
			got[f[0]] = n
			if f[0] == "pick" {
				pickWords, _ = strconv.Atoi(f[3])
			}
		}
		if _, ok := got["main_1"]; !ok || pickWords < 0 {
			t.Fatalf("seed %d: nativeagree moves printed no main_1 or pick:\n%s", seed, moves)
		}
		if got["pick"] != 0 || got["main_1"] > pickWords {
			t.Fatalf("seed %d: pick's returns take %d moves, want 0; main_1's results take %d, want at most pick's %d result words:\n%s\nsource:\n%s", seed, got["pick"], got["main_1"], pickWords, moves, src)
		}
		ops, err := runCompiler(t, ctx, tool, "ops", ir)
		if err != nil {
			t.Fatalf("nativeagree ops: %v\n%s", err, ops)
		}
		for _, line := range strings.Split(ops, "\n") {
			f := strings.Fields(line)
			if len(f) > 0 && f[0] == "pick" {
				if zeros := slices.Index(f, "Zero"); zeros >= 0 && slices.Contains(f[zeros+1:], "Zero") {
					t.Fatalf("seed %d: pick keeps more than one Zero (only the None's payload is read):\n%s", seed, line)
				}
			}
		}
		if why := nativeIRProgram(t, ctx, tool, dir, "results", ir, rt); why != "" {
			t.Fatalf("seed %d: native route refused: %s\nsource:\n%s", seed, why, src)
		}
		nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "results"))
		if err != nil {
			t.Fatal(err)
		}
		gout, gerr, gst, err := boundedRun(t, ctx, filepath.Join(dir, "single.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if nout != gout || nerr != gerr || nst != gst {
			t.Fatalf("seed %d: native: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q\nsource:\n%s\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/result-registers$'", seed, nst, nout, nerr, gst, gout, gerr, src)
		}
	}
}

// failFixture is a func main that fails with a boxed record and holds no
// counted value of its own: nothing is dropped at its return. It has no
// loop: at a loop's label the counting plan drops the boxed slot, which
// keeps it in memory, until the plan knows the slot is still zero there.
func failFixture(seed int) string {
	r := rand.New(rand.NewPCG(uint64(seed), 13))
	return fmt.Sprintf(`type Stop { Code int }

func step(k int) int {
	if k %% %d == 0 { k / %d } else { k * 2 + %d }
}

func main() fails Stop {
	let v = step(%d) + step(%d) * %d
	return Stop{v %% 200 + 1}
}
`, 2+r.IntN(4), 2+r.IntN(3), r.IntN(5), r.IntN(30), r.IntN(30), 1+r.IntN(5))
}

// errorRegisters holds the coalescing of a failure's words: for seeded
// programs of failFixture, main_1's boxed Stop is built in the result
// registers (the boxing writes its words after its allocation's call,
// and the prologue zeroes a counted register word in place), so its
// return moves nothing (nativeagree moves), and the native route agrees
// with the Go route. A function that drops a counted value at its return
// keeps what it returns in callee-saved registers across the drop.
//
// Mutants: nativelower-iface-scratch-all, nativelower-iface-not-reused,
// nativelower-prologue-rax-always.
func errorRegisters(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	for seed := 1; seed <= 4; seed++ {
		dir := filepath.Join(tmp, "ir", "error-registers-"+strconv.Itoa(seed))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		src := failFixture(seed)
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		ir := singleIR(t, ctx, cli, dir, dir)
		moves, err := runCompiler(t, ctx, tool, "moves", ir)
		if err != nil {
			t.Fatalf("nativeagree moves: %v\n%s", err, moves)
		}
		found := false
		for _, line := range strings.Split(moves, "\n") {
			f := strings.Fields(line)
			if len(f) == 4 && f[0] == "main_1" {
				found = true
				if f[1] != "0" {
					t.Fatalf("seed %d: main_1's results take %s moves, want 0:\n%s\nsource:\n%s", seed, f[1], moves, src)
				}
			}
		}
		if !found {
			t.Fatalf("seed %d: nativeagree moves printed no main_1:\n%s", seed, moves)
		}
		if why := nativeIRProgram(t, ctx, tool, dir, "fail", ir, rt); why != "" {
			t.Fatalf("seed %d: native route refused: %s\nsource:\n%s", seed, why, src)
		}
		nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "fail"))
		if err != nil {
			t.Fatal(err)
		}
		gout, gerr, gst, err := boundedRun(t, ctx, filepath.Join(dir, "single.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if nout != gout || nerr != gerr || nst != gst {
			t.Fatalf("seed %d: native: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q\nsource:\n%s\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/error-registers$'", seed, nst, nout, nerr, gst, gout, gerr, src)
		}
	}
}

// scratchFixture is a loop that reads a string's bytes (each read loads
// its index and the length through the scratch registers rax and rcx)
// while the sum the function returns, which would rather be in rax, lives
// across every read.
func scratchFixture(seed int) string {
	r := rand.New(rand.NewPCG(uint64(seed), 11))
	words := []string{"native", "scratch registers", "rax rcx rdx", "result"}
	return fmt.Sprintf(`type Stop { Code int }

func sum(s string, m int) int {
	let mut acc = %d
	let mut i = 0
	for i < s.Len() {
		acc = acc * m + int(s[i])
		i = i + 1
	}
	acc
}

func main() fails Stop {
	let mut v = 0
	for r in 0..%d {
		v = v + sum(%q, r %% 5 + 2) %% 1000
	}
	return Stop{Code: v %% 200 + 1}
}
`, r.IntN(17), 10+r.IntN(40), words[r.IntN(len(words))])
}

// scratchRegisters holds the per-op scratch model (nativelower's
// scratchOf): for seeded programs of scratchFixture, a value held in a
// result register across ops whose forms write that register as scratch
// keeps its value, and the native route agrees with the Go route.
//
// Mutant: nativelower-scratch-unreserved (a form scratchOf does not read
// reserves nothing).
func scratchRegisters(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	for seed := 1; seed <= 4; seed++ {
		dir := filepath.Join(tmp, "ir", "scratch-registers-"+strconv.Itoa(seed))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		src := scratchFixture(seed)
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		ir := singleIR(t, ctx, cli, dir, dir)
		if why := nativeIRProgram(t, ctx, tool, dir, "scratch", ir, rt); why != "" {
			t.Fatalf("seed %d: native route refused: %s\nsource:\n%s", seed, why, src)
		}
		nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "scratch"))
		if err != nil {
			t.Fatal(err)
		}
		gout, gerr, gst, err := boundedRun(t, ctx, filepath.Join(dir, "single.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if nout != gout || nerr != gerr || nst != gst {
			t.Fatalf("seed %d: native: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q\nsource:\n%s\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/scratch-registers$'", seed, nst, nout, nerr, gst, gout, gerr, src)
		}
	}
}

// nativeIRProgram builds the IR file ir natively as the program name in
// dir (nativeagree ir, then link with the runtime objects rt) and is its
// refusal, or "" when it built name and name.leak.
func nativeIRProgram(t *testing.T, ctx context.Context, tool, dir, name, ir string, rt []string, rows ...string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "manifest.txt"), []byte(name+" extern 0 main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"ir", "-o", dir}
	for _, r := range rows {
		args = append(args, "-rows", r)
	}
	if out, err := runCompiler(t, ctx, tool, append(args, name+"="+ir)...); err != nil {
		t.Fatalf("nativeagree ir: %v\n%s", err, out)
	}
	if b, err := os.ReadFile(filepath.Join(dir, name+".refused")); err == nil {
		return string(b)
	}
	if out, err := runCompiler(t, ctx, tool, append([]string{"link", "-o", dir}, rt...)...); err != nil {
		t.Fatalf("nativeagree link: %v\n%s", err, out)
	}
	return ""
}

// externAbsentFixture calls an extern compiler/nativert's table does not
// hold: std io's IsTerminal, runtime/v1's IOIsTerminal.
const externAbsentFixture = `import io

func main() needs Ambient {
	with context { io.Stdout: io.NewHost() } {
		if io.Stdout.IsTerminal() {
			io.Stdout.Print("terminal\n")
		}
	}
}
`

// externAbsentRefused holds the extern table's refusal: a program that
// calls an extern the table does not hold is refused by the extern's
// name, before any link, never left to a link error.
//
// Mutant: nativelower-extern-absent-linked (externsUsed skips an extern
// absent from the table).
func externAbsentRefused(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	dir := filepath.Join(tmp, "ir", "extern-absent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(externAbsentFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	why := nativeIRProgram(t, ctx, tool, dir, "absent", singleIR(t, ctx, cli, dir, dir), rt)
	if !strings.Contains(why, "extern github.com/cevr/ergo/runtime/v1.IOIsTerminal") {
		t.Fatalf("native route: %q, want a refusal that names the extern github.com/cevr/ergo/runtime/v1.IOIsTerminal", why)
	}
}

// externRowFixture is the extern table's seam (nativert.ExternsFile): a
// row of a file another lane owns adds an extern, here IOIsTerminal by
// nativert's ergo_io_is_terminal, without an edit of the code table; a
// row that implements it by an Ergo function is refused by name.
const externRowC = "github.com/cevr/ergo/runtime/v1.IOIsTerminal\tc\tergo_io_is_terminal\t\tbool\n"

const externRowErgo = "github.com/cevr/ergo/runtime/v1.IOIsTerminal\tio\tisTerminal\n"

// externRow holds the seam: externAbsentFixture with the c row lowers and
// agrees with the Go route (standard output is a pipe: no line); with the
// Ergo row it is refused, naming the row's function.
//
// Mutants: nativelower-extern-rows-ignored (externsUsed skips the rows),
// nativelower-extern-ergo-row-linked (an Ergo row is taken as a c row).
func externRow(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	dir := filepath.Join(tmp, "ir", "extern-row")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(externAbsentFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	ir := singleIR(t, ctx, cli, dir, dir)
	ergoRows := filepath.Join(dir, "ergo.externs")
	cRows := filepath.Join(dir, "native.externs")
	if err := os.WriteFile(ergoRows, []byte(externRowErgo), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cRows, []byte(externRowC), 0o644); err != nil {
		t.Fatal(err)
	}
	if why := nativeIRProgram(t, ctx, tool, dir, "ergorow", ir, rt, ergoRows); !strings.Contains(why, "Ergo function io.isTerminal") {
		t.Fatalf("native route with an Ergo row: %q, want a refusal naming io.isTerminal", why)
	}
	if why := nativeIRProgram(t, ctx, tool, dir, "crow", ir, rt, cRows); why != "" {
		t.Fatalf("native route with the c row refused: %s", why)
	}
	nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "crow"))
	if err != nil {
		t.Fatal(err)
	}
	gout, gerr, gst, err := boundedRun(t, ctx, filepath.Join(dir, "single.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if nout != gout || nerr != gerr || nst != gst {
		t.Fatalf("native: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q", nst, nout, nerr, gst, gout, gerr)
	}
}

// envHeldFixture holds a row (InForce), so its environment carries the
// owning with's scope field (the head's scope role), and forwards an
// operation type's failing method through its adapter (a multi-result
// call returned as it is).
const envHeldFixture = `type Counter {
	Next(n int) int,
}

type Adder { Step int } implements Counter

func Next(a Adder, n int) int {
	n + a.Step
}

type Missing { Key int }

type Store {
	Get(k int) int fails Missing,
}

type Table { Size int } implements Store

func Get(t Table, k int) int fails Missing {
	if k >= t.Size {
		return Missing{Key: k}
	}
	k * 2
}

func use(x int) int needs Counter {
	Counter.Next(x)
}

func look(k int) int fails Missing needs Store {
	try Store.Get(k)
}

func keep() Context[Counter] needs Counter {
	InForce[Counter]()
}

type Stop { Code int }

func main() fails Stop | Missing {
	let c = with context { Counter: Adder{Step: 4}, Store: Table{Size: 9} } {
		let _ = try look(3)
		keep()
	}
	let v = with c {
		use(3)
	}
	if v % 3 != 0 {
		return Stop{Code: v}
	}
}
`

// envHeldForms holds the environment's form where the scope it reads is
// not lowered yet (ergo.Scope's form: InForce's HeldLive): by the native
// route's judgement of each function (nativeagree forms), the functions
// that take the environment with its scope field lower, and so does the
// adapter that returns its method's two results.
//
// Mutants: nativelower-scope-role-ignored (the scope field's type left
// undeclared), native-ret-forward-refused (retAll never forwards).
func envHeldForms(t *testing.T, ctx context.Context, cli, tool, tmp string) {
	dir := filepath.Join(tmp, "ir", "env-held")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(envHeldFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	ir := singleIR(t, ctx, cli, dir, dir)
	out, err := runCompiler(t, ctx, tool, "forms", ir)
	if err != nil {
		t.Fatalf("nativeagree forms: %v\n%s", err, out)
	}
	want := map[string]bool{"use": false, "ergo__opsTableAsStore.Get": false, "Table.Get": false}
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 3 {
			continue
		}
		if _, ok := want[f[1]]; ok {
			if f[2] != "" {
				t.Errorf("%s is refused: %s", f[1], f[2])
			}
			want[f[1]] = true
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("nativeagree forms printed no %s:\n%s", name, out)
		}
	}
}

// nativeHelloCmd is examples/native-hello's real command, its func main
// (imports, a main row of os.Exit and os.Ambient, a provider of
// io.Stdout, and the extern table's IOPrint), built natively from its IR
// file and by ergo build: stdout, stderr and status are equal, and the
// native program leaves no heap block.
func nativeHelloCmd(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	dir := filepath.Join(tmp, "ir", "native-hello")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(repoRoot(), "examples", "native-hello", "cmd", "native-hello")
	goBin := filepath.Join(dir, "go.bin")
	if out, err := runCompiler(t, ctx, cli, "build", "-o", goBin, src); err != nil {
		t.Fatalf("ergo build %s: %v\n%s", src, err, out)
	}
	if why := nativeIRProgram(t, ctx, tool, dir, "hello", singleIR(t, ctx, cli, src, dir), rt); why != "" {
		t.Fatalf("the native route refused native-hello's command: %s", why)
	}
	nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	gout, gerr, gst, err := boundedRun(t, ctx, goBin)
	if err != nil {
		t.Fatal(err)
	}
	if nout != gout || nerr != gerr || nst != gst {
		t.Fatalf("native: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q", nst, nout, nerr, gst, gout, gerr)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello.leak")); err != nil {
		t.Fatalf("no leak check was linked: %v", err)
	}
	if msg := nativeLeak(t, ctx, dir, nativeEntry{Name: "hello", Kind: "extern", Result: "main"}, nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s", nst, strings.SplitN(nerr, "\n", 2)[0])}); msg != "" {
		t.Fatal(msg)
	}
}

// nativeLeak is "" unless the program's leak check (NAME.leak, the
// executable nativeagree ir builds with nativelower's EntrySpec Count:
// it runs main, drops its failure and exits 0 when no heap block is
// live, else 3; 4 when its standard output, held as runtime/v1 holds it,
// reached the host in more writes than the buffer makes) leaves a block
// live or writes more often. A defect ends the leak check where it
// stands, before the count, as it ends the program and as Go's unrecovered
// panic does: no frame's values are dropped on either route, so the
// blocks live then are no leak (docs/specs/native-backend/architecture.md,
// the compliance oracle's Not observed). The leak check's
// defect must be the program's own: the native run (native) ended by the
// same defect, its first line equal.
func nativeLeak(t *testing.T, ctx context.Context, corpus string, e nativeEntry, native nativeObs) string {
	t.Helper()
	exe := filepath.Join(corpus, e.Name+".leak")
	if _, err := os.Stat(exe); err != nil {
		return ""
	}
	stdout, stderr, status, err := boundedRun(t, ctx, exe)
	first, _, _ := strings.Cut(stderr, "\n")
	switch {
	case err != nil:
		return "the leak check did not run: " + err.Error()
	case status == 0:
		return ""
	case status == 2 && strings.HasPrefix(first, "panic: "):
		if native.Kind == "defect" && native.Text == first || native.Kind == "exit" && (native.Text == "2 "+first || strings.HasPrefix(native.Text, "2 "+first+", stdout ")) {
			return ""
		}
		return fmt.Sprintf("the leak check ended by the defect %q, which the program's own run (%v) does not", first, native)
	case status == 3:
		return "a heap block the runtime allocated is live after main returns (the leak check)"
	case status == 4:
		return "standard output reached the host in more writes than runtime/v1's buffer makes (the leak check's counted writes)"
	}
	return fmt.Sprintf("the leak check ended with status %d, stdout %q, stderr %q", status, stdout, stderr)
}

// nativeVerdict is "" when the routes agree, else what disagrees and, when
// two agree against one, which one is faulty. Eval is an oracle only where
// it can run the program; where it cannot, the Go route is the oracle alone.
// A native refusal is no observation: the caller judges it by the kind's
// line of the ratchet (nativeRefused), never here.
func nativeVerdict(native, goObs, evalObs nativeObs) string {
	if goObs.Kind == "error" {
		return "the Go route did not run the program"
	}
	nk, gk := native.key(), goObs.key()
	if native.Kind == "defect" && goObs.Kind == "defect" && native.Text != goObs.Text {
		return "the native route reports the defect otherwise than the Go route"
	}
	if evalObs.Kind == "error" {
		if nk != gk {
			return "the native route disagrees with the Go route (eval cannot run the program)"
		}
		return ""
	}
	ek := evalObs.key()
	if goObs.Kind == "value" && evalObs.Kind == "value" && goObs.Text != evalObs.Text {
		return "the Go route and eval give different values: one of them is faulty"
	}
	switch {
	case nk == gk && gk == ek:
		return ""
	case gk == ek:
		return "the native route is the faulty one: the Go route and eval agree against it"
	case nk == ek:
		return "the Go route is the faulty one: the native route and eval agree against it"
	case nk == gk:
		return "eval is the faulty one: the native route and the Go route agree against it"
	}
	return "all three routes disagree"
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readNativeManifest(t *testing.T, path string) []nativeEntry {
	t.Helper()
	var out []nativeEntry
	for _, l := range strings.Split(readText(t, path), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if len(f) != 4 {
			t.Fatalf("manifest line %q: want NAME KIND SEED RESULT", l)
		}
		out = append(out, nativeEntry{Name: f[0], Kind: f[1], Seed: f[2], Result: f[3]})
	}
	if len(out) == 0 {
		t.Fatal("nativeagree wrote an empty corpus")
	}
	return out
}

// writeGoRoutePackages writes e's packages into the Go route's module:
// package agree/NAME, and for a program of several packages (NAME.pkgs,
// paths under "prog") each package below it, its imports of prog
// renamed. A func main's program has its main renamed Run, which the
// dispatching main calls, so the Go route's own main reports what Run
// returns (runtime/v1 report).
func writeGoRoutePackages(t *testing.T, mod, corpus string, e nativeEntry) {
	t.Helper()
	type pkg struct{ path, text string }
	var pkgs []pkg
	if listing, err := os.ReadFile(filepath.Join(corpus, e.Name+".pkgs")); err == nil {
		for i, p := range strings.Fields(string(listing)) {
			pkgs = append(pkgs, pkg{p, readText(t, filepath.Join(corpus, fmt.Sprintf("%s.p%d.ergo", e.Name, i)))})
		}
	} else {
		pkgs = []pkg{{"prog", readText(t, filepath.Join(corpus, e.Name+".ergo"))}}
	}
	for _, p := range pkgs {
		rel := strings.TrimPrefix(strings.TrimPrefix(p.path, "prog"), "/")
		dir := filepath.Join(mod, e.Name, filepath.FromSlash(rel))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(p.text, "import prog/", "import agree/"+e.Name+"/")
		if e.Result == "main" {
			text = strings.Replace(text, "func main()", "func Run()", 1)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(dir)+".ergo"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// mainFailRow is the failure row of src's func main, when it has one.
func mainFailRow(src string) ([]string, bool) {
	_, rest, ok := strings.Cut(src, "func main() fails ")
	if !ok {
		return nil, false
	}
	row, _, _ := strings.Cut(rest, " {")
	row, _, _ = strings.Cut(row, " needs ")
	return strings.Split(strings.ReplaceAll(row, " ", ""), "|"), true
}

func failsClause(types []string) string {
	if len(types) == 0 {
		return ""
	}
	return "fails " + strings.Join(types, " | ") + " "
}

// headKinds are the corpus kinds the native route reads from the Go IR
// builder's IR file (compiler/nativelower/agree: Contexts, Escapes,
// Externs, Exits).
var headKinds = []string{"context", "escape", "extern", "exit", "env", "generic", "string", "scope", "float", "floatexpr", "share", "tuple", "bytes", "ifacepkg"}

// frontierKinds are the corpus kinds of agree.Frontiers: pure programs of
// what the native route is growing into, most refused today (the ratchet
// holds each kind's state).
var frontierKinds = []string{"map", "closure", "append", "reslice", "global", "alias", "rcslice"}

// hostRows are the extern rows (nativert.ExternsFile) the corpus's IR
// programs are built with: the host streams' IsTerminal, by nativert's
// C functions, as STD-EXTERNS-NATIVE's rows would add them, and std's
// rows (std/native.externs) for math's Sqrt and FMA,
// which compiler/nativelower lowers as the instruction, and the tuple
// kind's rows of several results.
const hostRows = "github.com/cevr/ergo/runtime/v1.IOIsTerminal\tc\tergo_io_is_terminal\t\tbool\n" +
	"github.com/cevr/ergo/runtime/v1.IOStdinIsTerminal\tc\tergo_io_stdin_is_terminal\t\tbool\n" +
	"math.Sqrt\tc\tergo_std_sqrt\tfloat64\tfloat64\n" +
	"math.FMA\tc\tergo_std_fma\tfloat64,float64,float64\tfloat64\n" +
	// The tuple kind's: results in rax:rdx and through memory.
	"github.com/cevr/ergo/runtime/v1.BitsMul64\tc\tergo_std_mul64\tuint64,uint64\tuint64,uint64\n" +
	"github.com/cevr/ergo/runtime/v1.BitsDiv64\tc\tergo_std_div64\tuint64,uint64,uint64\tuint64,uint64\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostReadFile\tc\tergo_fs_read_file\tstring\tstring,int\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostStat\tc\tergo_fs_stat\tstring\tint,int,int,int,int\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostLstat\tc\tergo_fs_lstat\tstring\tint,int,int,int,int\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostReadDir\tc\tergo_fs_read_dir\tstring\t[]string,int\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostConfine\tc\tergo_fs_confine\tstring,string\tstring,bool\n" +
	"github.com/cevr/ergo/runtime/v1.FSHostConfineLast\tc\tergo_fs_confine_last\tstring,string\tstring,bool\n"

// buildIRFiles builds each program of a kind of headKinds with
// `ERGO_LOWER=single ergo build -work` (singleIR), whose work directory
// holds that file (ergoir.json, with its head), and gives nativeagree
// ir's NAME=PATH arguments for them.
func buildIRFiles(t *testing.T, ctx context.Context, cli, tmp, corpus string, entries []nativeEntry) []string {
	t.Helper()
	var args []string
	for _, e := range entries {
		if !slices.Contains(headKinds, e.Kind) {
			continue
		}
		dir := filepath.Join(tmp, "ir", e.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeIRModule(t, dir, corpus, e)
		args = append(args, e.Name+"="+singleIR(t, ctx, cli, dir, dir))
	}
	return args
}

// writeIRModule writes e's program into dir for singleIR: its one file as
// NAME.ergo, or, for a program of several packages (NAME.pkgs, paths
// under "prog"), the module prog writeSelfModule writes.
func writeIRModule(t *testing.T, dir, corpus string, e nativeEntry) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(corpus, e.Name+".pkgs")); err != nil {
		if err := os.WriteFile(filepath.Join(dir, e.Name+".ergo"), []byte(readText(t, filepath.Join(corpus, e.Name+".ergo"))), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	writeSelfModule(t, dir, corpus, e)
}

// singleIR is the IR file of the program in dir, as the Go IR builder
// writes it for the one-package module (ERGO_LOWER=single, the package
// split's reference; docs/tooling.md, Package split): one ergoir.json
// that holds every function the program reaches, std's included, so an
// extern is a "pcall" of the Go package that implements it.
func singleIR(t *testing.T, ctx context.Context, cli, src, dir string) string {
	t.Helper()
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, cli, "build", "-work", "-o", filepath.Join(dir, "single.bin"), src)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = filepath.Join(repoRoot(), "compiler")
	cmd.Env = append(os.Environ(), "ERGO_LOWER=single")
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("ERGO_LOWER=single ergo build -work %s: %v\n%s", src, err, out.String())
	}
	for _, line := range strings.Split(out.String(), "\n") {
		if w, ok := strings.CutPrefix(line, "WORK="); ok {
			return filepath.Join(w, "ergoir.json")
		}
	}
	t.Fatalf("ergo build -work %s printed no WORK=:\n%s", src, out.String())
	return ""
}

// buildGoRoute builds every corpus program on the Go route into one
// binary: package agree/NAME per program, and a main that, for its one
// argument NAME, runs NAME.Main with argc 1 and prints the value, or runs
// a func main's program.
func buildGoRoute(t *testing.T, ctx context.Context, cli, tmp, corpus string, entries []nativeEntry) string {
	t.Helper()
	mod := filepath.Join(tmp, "goroute")
	var imports, cases strings.Builder
	var fails []string
	// A failure of a std package (fs.NotFound) in a program's row needs its
	// package imported by the main that names it.
	std := []string{"io", "os"}
	for _, e := range entries {
		writeGoRoutePackages(t, mod, corpus, e)
		fmt.Fprintf(&imports, "import agree/%s\n", e.Name)
		if e.Result == "main" {
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			call := e.Name + ".Run()"
			if row, ok := mainFailRow(src); ok {
				for _, ty := range row {
					if pkg, _, ok := strings.Cut(ty, "."); ok && !slices.Contains(std, pkg) {
						std = append(std, pkg)
						fmt.Fprintf(&imports, "import %s\n", pkg)
					}
					if !strings.Contains(ty, ".") {
						ty = e.Name + "." + ty
					}
					if !slices.Contains(fails, ty) {
						fails = append(fails, ty)
					}
				}
				call = "try " + call
			}
			fmt.Fprintf(&cases, "\t\tif args[0] == %q {\n\t\t\t%s\n\t\t}\n", e.Name, call)
		} else if e.Result == "string" {
			fmt.Fprintf(&cases, "\t\tif args[0] == %q {\n\t\t\tio.Stdout.Print(%s.Main(args.Len()))\n\t\t}\n", e.Name, e.Name)
		} else {
			fmt.Fprintf(&cases, "\t\tif args[0] == %q {\n\t\t\tio.Stdout.Println(\"\\(%s.Main(args.Len()))\")\n\t\t}\n", e.Name, e.Name)
		}
	}
	main := "import io\nimport os\n" + imports.String() +
		"\nfunc main() " + failsClause(fails) + "needs os.Ambient {\n\twith context { io.Stdout: io.NewHost(), os.Process: os.NewHost() } {\n\t\tlet args = os.Process.Args()\n" +
		cases.String() + "\t}\n}\n"
	if err := os.WriteFile(filepath.Join(mod, "ergo.mod"), []byte("module agree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "main.ergo"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "goroute.bin")
	if out, err := runCompiler(t, ctx, cli, "build", "-o", bin, mod); err != nil {
		t.Fatalf("ergo build of the Go route: %v\n%s\nmain.ergo:\n%s", err, out, main)
	}
	return bin
}

// boundedRun runs prog under the kernel memory bound and returns its
// stdout, stderr and exit status (128 plus the signal for a signalled end).
func boundedRun(t *testing.T, ctx context.Context, prog string, args ...string) (string, string, int, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = filepath.Dir(prog)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err := proclimit.Run(cmd, nativeProgramMemory)
	status := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return stdout.String(), stderr.String(), -1, err
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			status = 128 + int(ws.Signal())
		} else {
			status = ee.ExitCode()
		}
	}
	return stdout.String(), stderr.String(), status, nil
}

// observeRun is a route's observation of one run. A func main's program
// ("main" result) is observed as its exit: the status and the first line
// of stderr, with its stdout for the kinds that print (extern, env, scope).
// Otherwise a defect is status 2 with a "panic: " report (both
// routes: runtime/v1's report, compiler/nativelower's defect routines),
// observed by its first line.
func observeRun(e nativeEntry, stdout, stderr string, status int) (nativeObs, bool) {
	first, _, _ := strings.Cut(stderr, "\n")
	switch {
	case e.Result == "main" && stdout == "":
		return nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s", status, first)}, true
	case e.Result == "main" && (e.Kind == "extern" || e.Kind == "env" || e.Kind == "scope" || e.Kind == "share" || e.Kind == "tuple" || e.Kind == "bytes"):
		return nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s, stdout %q", status, first, stdout)}, true
	case e.Result != "main" && status == 2 && strings.HasPrefix(stderr, "panic: "):
		return nativeObs{Kind: "defect", Text: first}, true
	}
	return nativeObs{}, false
}

// compileNativeRuntime compiles each C file nativeagree wrote to rtDir
// (compiler/nativert's freestanding runtime, or under rtsched the hosted
// runtime with the scheduler) with the flags it wrote, to an object only:
// the link is nativeagree's, in process, or linkHosted's.
func compileNativeRuntime(t *testing.T, ctx context.Context, rtDir string) []string {
	t.Helper()
	flags := strings.Fields(readText(t, filepath.Join(rtDir, "flags")))
	srcs, err := filepath.Glob(filepath.Join(rtDir, "*.c"))
	if err != nil || len(srcs) == 0 {
		t.Fatalf("no runtime sources in %s: %v", rtDir, err)
	}
	var objs []string
	for _, src := range srcs {
		obj := strings.TrimSuffix(src, ".c") + ".o"
		args := append(append([]string{}, flags...), "-c", "-o", obj, src)
		if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
			t.Fatalf("cc %s: %v\n%s", src, err, out)
		}
		objs = append(objs, obj)
	}
	return objs
}

func nativeObserve(t *testing.T, ctx context.Context, corpus string, e nativeEntry) nativeObs {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(corpus, e.Name+".refused")); err == nil {
		return nativeObs{Kind: "error", Text: "NotLowered " + string(b)}
	}
	return exeObserve(t, ctx, e, filepath.Join(corpus, e.Name), nil)
}

// exeObserve is the observation of one run of e's executable exe, given
// the arguments pre before any of its own.
func exeObserve(t *testing.T, ctx context.Context, e nativeEntry, exe string, pre []string) nativeObs {
	t.Helper()
	stdout, stderr, status, err := boundedRun(t, ctx, exe, pre...)
	if err != nil {
		return nativeObs{Kind: "error", Text: err.Error()}
	}
	if o, ok := observeRun(e, stdout, stderr, status); ok {
		return o
	}
	switch {
	case e.Result == "string" && status == 0:
		return nativeObs{Kind: "value", Text: stdout}
	case e.Result == "int" && stdout == "" && stderr == "":
		return nativeShownValue(t, ctx, exe, pre, status)
	}
	return nativeObs{Kind: "error", Text: fmt.Sprintf("status %d, stdout %q, stderr %q", status, stdout, stderr)}
}

// nativeShownValue is the whole value of the int entry exe (given pre
// first), whose run with no argument of its own exited with low, its low byte: the corpus tool gives
// such a Main agree.Shown's form, so a run with 8b more arguments exits
// with the value's byte b. The eight bytes are the value, as the Go route
// prints it and eval gives it.
func nativeShownValue(t *testing.T, ctx context.Context, exe string, pre []string, low int) nativeObs {
	t.Helper()
	v := uint64(low)
	for b := 1; b < 8; b++ {
		stdout, stderr, status, err := boundedRun(t, ctx, exe, append(slices.Clone(pre), make([]string, 8*b)...)...)
		if err != nil || stdout != "" || stderr != "" || status > 255 {
			return nativeObs{Kind: "error", Text: fmt.Sprintf("byte %d: status %d, stdout %q, stderr %q, %v", b, status, stdout, stderr, err)}
		}
		v |= uint64(status) << (8 * b)
	}
	return nativeObs{Kind: "value", Text: strconv.FormatInt(int64(v), 10)}
}

func goObserve(t *testing.T, ctx context.Context, bin string, e nativeEntry) nativeObs {
	t.Helper()
	stdout, stderr, status, err := boundedRun(t, ctx, bin, e.Name)
	switch {
	case err != nil:
		return nativeObs{Kind: "error", Text: err.Error()}
	}
	if o, ok := observeRun(e, stdout, stderr, status); ok {
		return o
	}
	switch {
	case status == 0 && e.Result == "string":
		return nativeObs{Kind: "value", Text: stdout}
	case status == 0 && strings.HasSuffix(stdout, "\n"):
		return nativeObs{Kind: "value", Text: strings.TrimSuffix(stdout, "\n")}
	}
	return nativeObs{Kind: "error", Text: fmt.Sprintf("status %d, stdout %q, stderr %q", status, stdout, stderr)}
}

func evalObserve(t *testing.T, path string) nativeObs {
	t.Helper()
	kind, text, _ := strings.Cut(readText(t, path), "\n")
	if kind == "defect" && strings.HasPrefix(text, "eval defect: unsupported ") {
		// compiler/eval's own refusal of a form it does not run, reported
		// as a defect: eval cannot run the program.
		return nativeObs{Kind: "error", Text: text}
	}
	return nativeObs{Kind: kind, Text: text}
}

// oracleVerdict is "" when the Go route ran the program and eval, where it
// runs it, agrees with it: the program a native refusal leaves unjudged
// is still a program both oracles run alike.
func oracleVerdict(goObs, evalObs nativeObs) string {
	if goObs.Kind == "error" {
		return "the Go route did not run the program"
	}
	if evalObs.Kind != "error" && (goObs.key() != evalObs.key() || goObs.Kind == "value" && goObs.Text != evalObs.Text) {
		return "the Go route and eval disagree: one of them is faulty"
	}
	return ""
}

// hostSources are the C files the host primitives' driver is built from
// (compiler/nativert's Makefile, HOST_SRCS and host_test.c).
var hostSources = []string{"ergo_sys.c", "ergo_thread.c", "ergo_alloc.c", "ergo_rc.c", "ergo_rc_alloc.c", "ergo_io.c", "ergo_sys_fs.c", "ergo_fs.c", "ergo_os.c", "ergo_exec.c", "host_test.c"}

// TestNativeHostPrimitivesAgreeWithGo is the law of the native host
// primitives (compiler/nativert ergo_fs.c, ergo_os.c; HOST-EXTERNS-NATIVE):
// on a seeded tree of files (names with spaces and non-UTF-8 bytes, an
// embedded NUL, links that resolve, dangle, loop and lead out, a directory
// of 10,000 entries, a denied file, a 4 KiB and a 1 MiB file, a name past
// PATH_MAX), each primitive's answer equals the Go route's: os.ReadFile,
// os.Stat, os.Lstat and os.ReadDir with their errno, runtime/v1's
// FSConfine and FSConfineLast, and, from this test binary re-run as the
// oracle in the driver's environment and folder (hostOracle),
// os.LookupEnv, os.Getenv, os.Environ, syscall.Getwd and os.Args. Standard
// input's ReadAll and lines are held to the lineReader's contract on
// empty, one byte, 1 MiB, lines with and without a last line feed, and a
// pipe its writer closes mid-read.
//
// It builds C because the primitives make direct system calls: no
// in-process check reaches them. The driver runs with a kernel memory
// bound, which ASan's shadow mapping cannot run under: make -C
// compiler/nativert test-host runs its laws under ASan and UBSan.
func TestNativeHostPrimitivesAgreeWithGo(t *testing.T) {
	needsBuild(t)
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the host primitives make x86-64 Linux system calls")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc")
	}
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	tmp := t.TempDir()
	drv := filepath.Join(tmp, "host_test_bin")
	rtDir := filepath.Join(repoRoot(), "compiler", "nativert")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-O2", "-o", drv}
	for _, s := range hostSources {
		args = append(args, filepath.Join(rtDir, s))
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cc host_test.c: %v\n%s", err, out)
	}
	root := filepath.Join(tmp, "tree")
	paths := seedHostTree(t, root, 1)

	t.Run("fs", func(t *testing.T) {
		var in strings.Builder
		for _, p := range paths {
			for _, op := range []string{"readfile", "stat", "lstat", "readdir"} {
				fmt.Fprintf(&in, "%s %s\n", op, hex.EncodeToString([]byte(p)))
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("confine", func(t *testing.T) {
		var in strings.Builder
		rel := []string{"", ".", "..", "../x", "sub", "sub/../plain", "link", "dirlink/inner", "esc", "esc/etc", "dangling", "dangling/x", "loop1", "loop1/x", "missing/deeper/x", "/", root, root + "/sub", root + "x", "a//b/./../c/", "sub/", "with space", "\xff\xfe", "plain/x", "uplink", "uplink/x"}
		for _, p := range append(rel, paths...) {
			for _, op := range []string{"confine", "confinelast"} {
				fmt.Fprintf(&in, "%s %s %s\n", op, hex.EncodeToString([]byte(root)), hex.EncodeToString([]byte(p)))
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("eprint", func(t *testing.T) {
		// Go's IOEprint writes its text as it is on standard error, after
		// what standard output holds: the driver's two streams are that.
		for _, text := range []string{"", "a line\n", "\xff\x00 no feed", strings.Repeat("z", 60000)} {
			cmd := exec.CommandContext(ctx, drv, "eprint", hex.EncodeToString([]byte(text)))
			var out, errb bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &errb
			if err := cmd.Run(); err != nil {
				t.Fatalf("eprint: %v", err)
			}
			if out.String() != "out" || errb.String() != text {
				t.Errorf("eprint %q: stdout %q, stderr %q", text, out.String(), errb.String())
			}
		}
	})
	t.Run("writes", func(t *testing.T) {
		// The writes (fs.Writes' twins) change the tree, so the driver
		// and the oracle each run the script in a tree of their own.
		var in strings.Builder
		for _, l := range hostWriteScript {
			fmt.Fprintf(&in, "%s", l[0])
			for _, a := range l[1:] {
				fmt.Fprintf(&in, " %s", hex.EncodeToString([]byte(a)))
			}
			in.WriteString("\n")
		}
		mine, theirs := filepath.Join(tmp, "wc"), filepath.Join(tmp, "wgo")
		seedWriteTree(t, mine)
		seedWriteTree(t, theirs)
		got := runHostDriver(t, ctx, drv, mine, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], theirs, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("exec", func(t *testing.T) {
		// std exec's Run (ergo_exec_run against ExecHostRun): each answer,
		// then whether a child is left unreaped (wait4 WNOHANG: ECHILD).
		// The last request starts a program that leaves a process in its
		// group holding the output: the call ends at the delay after the
		// leader's exit, kills the group and reaps the leader. The test
		// waits on the driver's exit; the context only stops a hang.
		var in strings.Builder
		for _, r := range hostExecRequests() {
			fmt.Fprintf(&in, "exec %s\n", hex.EncodeToString([]byte(r)))
		}
		got := runHostDriver(t, ctx, drv, root, nil, in.String(), "batch")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=batch"}, in.String(), "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
	t.Run("args", func(t *testing.T) {
		for _, as := range [][]string{{}, {""}, {"a b", "\xff", "--x=1", strings.Repeat("y", 5000)}} {
			got := runHostDriver(t, ctx, drv, root, nil, "", append([]string{"args"}, as...)...)
			oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=args"}, "", append([]string{"-test.run=^TestNativeHostOracle$", "--"}, as...)...)
			compareHostAnswers(t, got, oracle)
		}
	})
	t.Run("env", func(t *testing.T) {
		// os/exec keeps a duplicate name's last entry, so the raw
		// environment travels hex-encoded: the driver reads it as its
		// envp, and the oracle execs itself with it (hostOracleEnv).
		env := []string{"A=1", "B=", "A=2", "NOEQ", "=empty", "C==x", "D=\xff", "E=a=b"}
		raw := hex.EncodeToString([]byte(strings.Join(env, "\x00")))
		keys := []string{"A", "B", "C", "D", "E", "NOEQ", "", "A=1", "missing", "C="}
		for _, k := range keys {
			for _, op := range []string{"has", "get"} {
				got := runHostDriver(t, ctx, drv, root, nil, "", op, raw, hex.EncodeToString([]byte(k)))
				oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=" + op, "ERGO_HOST_KEY=" + hex.EncodeToString([]byte(k)), "ERGO_HOST_ENV=" + raw}, "", "-test.run=^TestNativeHostOracle$")
				compareHostAnswers(t, got, oracle)
			}
		}
		got := runHostDriver(t, ctx, drv, root, nil, "", "environ", raw)
		var want []string
		for _, e := range env {
			want = append(want, fmt.Sprintf("%d:%s", len(e), e))
		}
		compareHostAnswers(t, got, append([]string{strconv.Itoa(len(env))}, want...))
		// std os's Environ keeps a name's first entry and skips one with
		// no '=' or an empty name: the Go route's map from the same envp.
		var oracle []string
		for _, l := range runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=environ", "ERGO_HOST_ENV=" + raw}, "", "-test.run=^TestNativeHostOracle$") {
			// The test binary's own start sets variables of its own.
			_, kv, _ := strings.Cut(l, ":")
			k, _, _ := strings.Cut(kv, "=")
			if slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, k+"=") }) {
				oracle = append(oracle, l)
			}
		}
		first := map[string]string{}
		for _, e := range env {
			if k, v, ok := strings.Cut(e, "="); ok && k != "" {
				if _, seen := first[k]; !seen {
					first[k] = v
				}
			}
		}
		var model []string
		for k, v := range first {
			model = append(model, fmt.Sprintf("%d:%s=%s", len(k)+1+len(v), k, v))
		}
		slices.Sort(model)
		compareHostAnswers(t, oracle, model)
	})
	t.Run("getwd", func(t *testing.T) {
		for _, dir := range []string{root, filepath.Join(root, "sub"), filepath.Join(root, "with space")} {
			got := runHostDriver(t, ctx, drv, dir, nil, "", "getwd", "--")
			oracle := runHostDriver(t, ctx, os.Args[0], dir, []string{"ERGO_HOST_ORACLE=getwd"}, "", "-test.run=^TestNativeHostOracle$", "--")
			compareHostAnswers(t, got, oracle)
		}
		// A working directory over PATH_MAX: getcwd fails with
		// ENAMETOOLONG and Go walks up through "..": found, and failing
		// at an ancestor that cannot be read.
		for _, deny := range []int{-1, 7} {
			comps := deepFolder(t, root, fmt.Sprintf("deep%d", deny+1), 20, deny)
			got := runHostDriver(t, ctx, drv, root, nil, "", append([]string{"getwd", "--"}, comps...)...)
			oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=getwd"}, "", append([]string{"-test.run=^TestNativeHostOracle$", "--"}, comps...)...)
			compareHostAnswers(t, got, oracle)
			if deny < 0 && !strings.HasPrefix(got[0], "T 0 ") {
				t.Fatalf("the deep folder's Getwd failed: %.300q", got[0])
			}
		}
	})
	t.Run("stdin", func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 2))
		big := make([]byte, 1<<20)
		for i := range big {
			big[i] = byte('a' + r.IntN(27))
			if big[i] == 'a'+26 {
				big[i] = '\n'
			}
		}
		for _, in := range []string{"", "x", "\n", "a\nb", "a\nb\n", "\n\n", "a\r\n\xff\n", string(big)} {
			got := runHostDriver(t, ctx, drv, root, nil, in, "stdin-all")
			compareHostAnswers(t, got, []string{fmt.Sprintf("T 0 %d:%s", len(in), in)})
			got = runHostDriver(t, ctx, drv, root, nil, in, "stdin-lines")
			compareHostAnswers(t, got, linesOf(in))
			// Read (IOHostRead) gives what has landed, at most max bytes:
			// how a pipe splits the input is the host's, so the chunks
			// are held to their bound and their join, then the end.
			for _, max := range []int{1, 3, 65536, 0} {
				bound := max
				if bound <= 0 {
					bound = 65536
				}
				got = runHostDriver(t, ctx, drv, root, nil, in, "stdin-read", strconv.Itoa(max))
				var joined strings.Builder
				for i, l := range got {
					n, text, _ := strings.Cut(strings.TrimPrefix(l, "T 0 "), ":")
					if !strings.HasPrefix(l, "T 0 ") || n != strconv.Itoa(len(text)) || len(text) > bound || (len(text) == 0) != (i == len(got)-1) {
						t.Fatalf("stdin-read %d of %d bytes: answer %d is %.80q", max, len(in), i, l)
					}
					joined.WriteString(text)
				}
				if joined.String() != in {
					t.Errorf("stdin-read %d: the chunks join to %d bytes, want %d", max, joined.Len(), len(in))
				}
			}
		}
		// A pipe whose writer closes mid-read: the bytes before are the input.
		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, drv, "stdin-lines")
		cmd.Stdin = pr
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		pr.Close()
		if _, err := pw.Write([]byte("one\ntw")); err != nil {
			t.Fatal(err)
		}
		pw.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("stdin-lines on a closed pipe: %v", err)
		}
		compareHostAnswers(t, strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"), linesOf("one\ntw"))
		// IsTerminal of a pipe (no terminal here to hold the other answer).
		got := runHostDriver(t, ctx, drv, root, nil, "x", "tty")
		oracle := runHostDriver(t, ctx, os.Args[0], root, []string{"ERGO_HOST_ORACLE=tty"}, "x", "-test.run=^TestNativeHostOracle$")
		compareHostAnswers(t, got, oracle)
	})
}

// TestNativeHostOracle is the Go route's answer for
// TestNativeHostPrimitivesAgreeWithGo when that test re-runs this binary
// with ERGO_HOST_ORACLE set; otherwise it does nothing.
func TestNativeHostOracle(t *testing.T) {
	op := os.Getenv("ERGO_HOST_ORACLE")
	if op == "" {
		t.Skip("run only as TestNativeHostPrimitivesAgreeWithGo's oracle")
	}
	key, _ := hex.DecodeString(os.Getenv("ERGO_HOST_KEY"))
	if raw := os.Getenv("ERGO_HOST_ENV"); raw != "" {
		// Exec this binary again with the raw environment, as the
		// process's own: the oracle's answers then read it.
		b, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		env := append(strings.Split(string(b), "\x00"), "ERGO_HOST_ORACLE="+op, "ERGO_HOST_KEY="+os.Getenv("ERGO_HOST_KEY"))
		t.Fatal(syscall.Exec(os.Args[0], os.Args, env))
	}
	var out strings.Builder
	switch op {
	case "batch":
		in, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(in), "\n"), "\n") {
			f := strings.Fields(line)
			var a [2]string
			for i, h := range f[1:] {
				b, err := hex.DecodeString(h)
				if err != nil {
					t.Fatal(err)
				}
				a[i] = string(b)
			}
			out.WriteString(goHostAnswer(f[0], a[0], a[1]) + "\n")
		}
	case "environ":
		var lines []string
		for k, v := range v1.OSEnviron() {
			if !strings.HasPrefix(k, "ERGO_HOST_") {
				lines = append(lines, fmt.Sprintf("%d:%s=%s", len(k)+1+len(v), k, v))
			}
		}
		slices.Sort(lines)
		for _, l := range lines {
			out.WriteString(l + "\n")
		}
	case "args":
		as := os.Args[slices.Index(os.Args, "--")+1:]
		fmt.Fprintf(&out, "%d\n", len(as))
		for _, a := range as {
			fmt.Fprintf(&out, "%d:%s\n", len(a), a)
		}
	case "has":
		_, ok := os.LookupEnv(string(key))
		fmt.Fprintf(&out, "%d\n", map[bool]int{false: 0, true: 1}[ok])
	case "get":
		v := os.Getenv(string(key))
		fmt.Fprintf(&out, "%d:%s\n", len(v), v)
	case "tty":
		b := map[bool]int{false: 0, true: 1}
		fmt.Fprintf(&out, "T %d %d\n", b[v1.IOStdinIsTerminal()], b[v1.IOStderrIsTerminal()])
	case "getwd":
		for _, c := range os.Args[slices.Index(os.Args, "--")+1:] {
			if err := os.Chdir(c); err != nil {
				t.Fatal(err)
			}
		}
		os.Unsetenv("PWD")
		d, e := v1.OSHostGetwd()
		fmt.Fprintf(&out, "T %d %d:%s\n", e, len(d), d)
	}
	os.Stdout.WriteString(out.String())
	os.Exit(0)
}

// linesOf is what the driver's stdin-lines writes for input in: the
// lineReader's lines (each without its line feed, a last one without a
// feed included), then the end.
func linesOf(in string) []string {
	var out []string
	for in != "" {
		line, rest, _ := strings.Cut(in, "\n")
		out = append(out, fmt.Sprintf("L %d:%s", len(line), line))
		in = rest
	}
	return append(out, "E 0")
}

// errnoOf is err's errno, 0 for nil; any other error fails the law, since
// every failure the host primitives answer is an errno.
func errnoOf(err error) int {
	if err == nil {
		return 0
	}
	var e syscall.Errno
	if errors.As(err, &e) {
		return int(e)
	}
	return -1
}

// goHostAnswer is the Go route's answer to the driver's op on p (and q,
// the path a confinement takes in the folder p), in the driver's form.
func goHostAnswer(op, p, q string) string {
	switch op {
	case "exec":
		status, out, errText, kind, e := v1exec.ExecHostRun(rt.Root("host oracle"), p)
		_, werr := syscall.Wait4(-1, nil, syscall.WNOHANG, nil)
		return fmt.Sprintf("X %d %d %d %d:%s %d:%s\nZ %d", status, kind, e, len(out), out, len(errText), errText, errnoOf(werr))
	case "mkdir", "chmod":
		perm, _ := strconv.ParseInt(q, 8, 64)
		if op == "mkdir" {
			return fmt.Sprintf("E %d", v1.FSHostMkdir(p, int(perm)))
		}
		return fmt.Sprintf("E %d", v1.FSHostChmod(p, int(perm)))
	case "remove":
		return fmt.Sprintf("E %d", v1.FSHostRemove(p))
	case "rename":
		return fmt.Sprintf("E %d", v1.FSHostRename(p, q))
	case "write", "writemode", "append":
		how := map[string]int{"write": 0, "writemode": 1, "append": 2}[op]
		return fmt.Sprintf("E %d", v1.FSHostWriteFile(p, q, 0o640, how))
	case "perm":
		fi, err := os.Lstat(p)
		if err != nil {
			return fmt.Sprintf("P %d 0", errnoOf(err))
		}
		return fmt.Sprintf("P 0 %o", fi.Sys().(*syscall.Stat_t).Mode&0o7777)
	case "confine", "confinelast":
		f := v1.FSConfine
		if op == "confinelast" {
			f = v1.FSConfineLast
		}
		s, err := f(p, q)
		if err != nil {
			return "C 0 0:"
		}
		return fmt.Sprintf("C 1 %d:%s", len(s), s)
	case "readfile":
		b, err := os.ReadFile(p)
		return fmt.Sprintf("T %d %d:%s", errnoOf(err), len(b), b)
	case "stat", "lstat":
		f := os.Stat
		if op == "lstat" {
			f = os.Lstat
		}
		fi, err := f(p)
		if err != nil {
			return fmt.Sprintf("S %d 0 0 0 0", errnoOf(err))
		}
		st := fi.Sys().(*syscall.Stat_t)
		return fmt.Sprintf("S 0 %d %d %d %d", st.Size, st.Mode, st.Dev, st.Ino)
	}
	es, err := os.ReadDir(p)
	if err != nil {
		return fmt.Sprintf("D %d 0", errnoOf(err))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "D 0 %d", len(es))
	for _, e := range es {
		fmt.Fprintf(&b, "\n%d:%s", len(e.Name()), e.Name())
	}
	return b.String()
}

// hostExecRequests are the exec subtest's requests, in ergo_exec.c's
// shape: output on both streams and a status, input read in full and
// left unread past a pipe's buffer, a signal's status, a directory (there,
// missing, a file), a lookup (found, none, a relative PATH entry skipped,
// a file found that may not run), a start the kernel refuses, a NUL in an
// argument, the environment as given, and a process outliving the leader.
func hostExecRequests() []string {
	req := func(name, dir, stdin, path string, args []string, env ...string) string {
		var b strings.Builder
		for _, f := range append(append([]string{name, dir, stdin, path, strconv.Itoa(len(args))}, args...), env...) {
			fmt.Fprintf(&b, "%d:%s", len(f), f)
		}
		return b.String()
	}
	const bin = "/usr/bin:/bin"
	big := strings.Repeat("0123456789", 6000)
	return []string{
		req("/bin/sh", "", "", bin, []string{"-c", "echo out; echo err >&2; exit 3"}),
		req("cat", "", "hello\nno feed", bin, nil),
		req("cat", "", big, bin, nil),
		req("sh", "", big, bin, []string{"-c", "exit 0"}),
		req("sh", "", "", bin, []string{"-c", "kill -9 $$"}),
		req("pwd", "/tmp", "", bin, nil),
		req("pwd", "/no/such/dir", "", bin, nil),
		req("pwd", "/etc/hostname", "", bin, nil),
		req("no-such-program", "", "", bin, nil),
		req("sh", "", "", "relative:"+bin, []string{"-c", "echo found"}),
		req("hostname", "", "", "/etc", nil),
		req("/etc/hostname", "", "", bin, nil),
		req("/no/such/program", "", "", bin, nil),
		req("echo", "", "", bin, []string{"a\x00b"}),
		req("env", "", "", bin, nil, "A=a=b", "B=", "PATH=/x"),
		req("sh", "", "", bin, []string{"-c", "sleep 1000 & echo started"}),
	}
}

// hostWriteScript is the writes subtest's script, run from an empty tree
// with the links seedWriteTree makes: each op's errno, then the tree it
// leaves (contents, modes, names). Each failure the twins name is here:
// EEXIST, ENOENT, ENOTDIR, EISDIR, ELOOP, EINVAL, ENOTEMPTY, EACCES.
var hostWriteScript = [][]string{
	{"write", "plain", "hello"}, {"perm", "plain"}, {"readfile", "plain"},
	{"writemode", "plain", "x"}, {"perm", "plain"}, {"chmod", "plain", "600"}, {"write", "plain", "y"}, {"perm", "plain"},
	{"write", "link", "via"}, {"readfile", "plain"}, {"perm", "link"}, {"write", "dangling", "made"}, {"readfile", "newfile"}, {"write", "loop1", "x"},
	{"mkdir", "d", "755"}, {"mkdir", "d", "755"}, {"mkdir", "missing/x", "755"}, {"mkdir", "plain/x", "755"}, {"perm", "d"},
	{"write", "d", "x"}, {"write", "dirlink", "x"}, {"write", "missing/x", "x"}, {"write", "", "x"}, {"write", "a\x00b", "x"},
	{"append", "log", "a"}, {"append", "log", "b"}, {"readfile", "log"}, {"perm", "log"}, {"append", "d", "x"}, {"chmod", "missing", "700"},
	{"rename", "plain", "d"}, {"rename", "plain", "p2"}, {"rename", "missing", "p3"}, {"rename", "p2", "d/p2"}, {"readdir", "d"},
	{"mkdir", "d/e", "755"}, {"rename", "d/p2", "d/e"}, {"rename", "d/e", "d/e"}, {"rename", "d", "d/e/f"},
	{"mkdir", "ro", "500"}, {"write", "ro/f", "x"}, {"mkdir", "ro/g", "755"}, {"chmod", "ro", "700"}, {"write", "ro/f", "x"},
	{"remove", "d"}, {"remove", "d/e"}, {"remove", "d/p2"}, {"remove", "d"}, {"remove", "missing"}, {"remove", "link"}, {"remove", "plain/x"},
	{"readdir", "."}, {"readdir", "ro"},
}

// seedWriteTree makes the writes subtest's tree at root: an empty folder
// but for links (to a file the script makes, to nothing, a loop, and to a
// folder it makes).
func seedWriteTree(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"link": "plain", "dangling": "newfile", "loop1": "loop2", "loop2": "loop1", "dirlink": "d"} {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// seedHostTree makes the law's tree at root and gives the paths it asks
// about, relative to root (the driver runs there) and absolute.
func seedHostTree(t *testing.T, root string, seed uint64) []string {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	text := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.IntN(256))
		}
		return b
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"", "sub", "sub/inner", "with space", "big dir", "denied dir"} {
		must(os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	files := map[string][]byte{"plain": text(4096), "big": text(1 << 20), "empty": nil, "with space/f g": text(10), "\xff\xfe": text(3), "sub/inner/deep": text(1), "denied": text(5)}
	for name, b := range files {
		must(os.WriteFile(filepath.Join(root, name), b, 0o644))
	}
	for i := 0; i < 10000; i++ {
		must(os.WriteFile(filepath.Join(root, "big dir", fmt.Sprintf("e%05d-%d", r.IntN(100000), i)), nil, 0o644))
	}
	links := map[string]string{"link": "plain", "dangling": "missing", "loop1": "loop2", "loop2": "loop1", "dirlink": "sub", "esc": "/", "uplink": "..", "abslink": filepath.Join(root, "sub")}
	for name, to := range links {
		must(os.Symlink(to, filepath.Join(root, name)))
	}
	must(os.Chmod(filepath.Join(root, "denied"), 0))
	must(os.Chmod(filepath.Join(root, "denied dir"), 0))
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Join(root, "denied dir"), 0o755)
	})
	paths := []string{"", ".", "..", "plain", "big", "empty", "with space", "with space/f g", "\xff\xfe", "sub", "sub/", "sub/inner/deep", "sub/../plain", "big dir", "denied", "denied dir", "denied dir/x", "missing", "plain/x", "a\x00b", "link", "dangling", "loop1", "dirlink", "dirlink/inner", "esc", "uplink", "abslink/inner", strings.Repeat("n", 256), strings.Repeat("d/", 2100), "/proc/self/root/" + root[1:] + "/plain"}
	var all []string
	for _, p := range paths {
		all = append(all, p)
		if p != "" && !strings.HasPrefix(p, "/") {
			all = append(all, filepath.Join(root, p))
		}
	}
	return all
}

// hostProgramSeeds are the corpus kind "host"'s seeds: one program each.
var hostProgramSeeds = []uint64{1, 2, 3}

// hostProgram is seed's program of the corpus kind "host": a func main
// that reads its arguments, the environment, standard input and, for each
// argument, the file or folder it names, and prints what it saw. Numbers
// are printed by the program's own decimal (no interpolation: a native
// program has no strconv), failures end the program by its row (the exit
// report both routes write).
func hostProgram(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x686f7374))
	var b strings.Builder
	b.WriteString(`import fs
import io
import option
import os

func main() fails io.ReadFailed | fs.NotFound | fs.Denied | fs.Failed | os.NoWorkdir needs os.Ambient {
	with context { os.Process: os.NewHost(), fs.Files: fs.NewHost(), io.Stdout: io.NewHost(), io.Stdin: io.NewStdin() } {
		try run()
	}
}

func dec(n int) string {
	if n < 0 { "-" + neg(n) } else { neg(0 - n) }
}

func neg(n int) string {
	let k = 0 - n%10
	let d = "0123456789"[k : k+1]
	if n > -10 { d } else { neg(n/10) + d }
}

func yes(v bool) string {
	if v { "true" } else { "false" }
}

func run() fails io.ReadFailed | fs.NotFound | fs.Denied | fs.Failed | os.NoWorkdir needs os.Process | fs.Files | io.Stdout | io.Stdin {
	let args = os.Process.Args()
	io.Stdout.Print("args " + dec(args.Len()) + "\n")
`)
	for _, k := range []string{"HOSTK", "PATH", "EMPTY", "UNSET"}[:1+r.IntN(4)] {
		fmt.Fprintf(&b, "\tif os.Process.Getenv(%q) == option.None {\n\t\tio.Stdout.Print(%q)\n\t} else {\n\t\tio.Stdout.Print(%q)\n\t}\n", k, k+" unset\n", k+" set\n")
	}
	if r.IntN(2) == 0 {
		b.WriteString("\tlet input = try io.Stdin.ReadAll()\n\tio.Stdout.Print(\"stdin \" + dec(input.Len()) + \" \" + input + \"\\n\")\n")
	}
	if r.IntN(3) == 0 {
		b.WriteString("\tio.Stdout.Print(\"wd \" + (try os.Process.Getwd()) + \"\\n\")\n")
	}
	b.WriteString("\tfor a in args {\n\t\tio.Stdout.Print(\"arg \" + a + \"\\n\")\n")
	ops := []string{
		"\t\tlet i = try fs.Files.Stat(a)\n\t\tio.Stdout.Print(\"stat \" + i.Name + \" \" + dec(i.Size) + \" \" + yes(i.Dir) + \" \" + dec(i.Perm) + \"\\n\")\n",
		"\t\tlet l = try fs.Files.Lstat(a)\n\t\tio.Stdout.Print(\"lstat \" + l.Name + \" \" + dec(l.Size) + \" \" + yes(l.Dir) + \" \" + dec(l.Perm) + \"\\n\")\n",
		"\t\tlet t = try fs.Files.ReadFile(a)\n\t\tio.Stdout.Print(\"file \" + dec(t.Len()) + \"\\n\")\n\t\tif t.Len() < 5000 {\n\t\t\tio.Stdout.Print(t + \"\\n\")\n\t\t}\n",
		"\t\tlet names = try fs.Files.ReadDir(a)\n\t\tio.Stdout.Print(\"dir \" + dec(names.Len()) + \"\\n\")\n\t\tfor n in names {\n\t\t\tio.Stdout.Print(n + \"\\n\")\n\t\t}\n",
	}
	r.Shuffle(len(ops), func(i, j int) { ops[i], ops[j] = ops[j], ops[i] })
	for _, op := range ops[:1+r.IntN(len(ops))] {
		b.WriteString(op)
	}
	b.WriteString("\t}\n}\n")
	return b.String()
}

// hostRun is one run of a host program: its arguments, environment and
// standard input.
type hostRun struct {
	args []string
	env  []string
	in   string
}

// hostRuns are seed's runs over the seeded tree's paths: each takes up to
// three of them (NUL-free: exec passes no NUL), an environment of the
// shapes Getenv tells apart (set, set empty, unset), and a stdin shape.
func hostRuns(seed uint64, paths []string) []hostRun {
	r := rand.New(rand.NewPCG(seed, 0x72756e73))
	var usable []string
	for _, p := range paths {
		if !strings.ContainsRune(p, 0) {
			usable = append(usable, p)
		}
	}
	ins := []string{"", "x", "\n", "a\nb\n", "a\r\n\xff", strings.Repeat("line\n", 3000)}
	var out []hostRun
	for k := range 6 {
		var args []string
		for range r.IntN(4) {
			args = append(args, usable[r.IntN(len(usable))])
		}
		env := []string{"PATH=/usr/bin:/bin"}
		switch k % 3 {
		case 0:
			env = append(env, "HOSTK=v"+strconv.Itoa(k), "EMPTY=")
		case 1:
			env = append(env, "HOSTK=", "HOSTK=second")
		}
		out = append(out, hostRun{args: args, env: env, in: ins[r.IntN(len(ins))]})
	}
	return out
}

// hostCorpus is the corpus kind "host": seeded programs that read their
// arguments, environment, standard input and files (hostProgram), built by
// the Go route and natively (the IR's native route with std's extern rows,
// linked in process), each run in a seeded tree (seedHostTree: spaces,
// non-UTF-8 names, links, a denied file, a folder of 10,000 entries) with
// seeded arguments, environments and stdin shapes (hostRuns): stdout,
// stderr and status are the Go route's. A program the native route refuses
// for a form of hostWaits is logged and its native half waits on it; any
// other refusal fails, and so does a line of hostWaits no program meets
// (the list only shrinks as the lowering lane lowers its forms).
// hostHeadAgrees holds the host program's cached IR file (ir, the JSON
// form the Go route's single build writes) to its binary form: irpack
// packs it into bin and reads both back equal (heads whole: Ergo, Text,
// Entry.Failures and Tabs included). It returns how many of the head's
// Entry.Failures name a declared type with an Ergo name, and fails a
// failure the head does not declare.
func hostHeadAgrees(t *testing.T, ctx context.Context, irpack, ir, bin string, seed uint64) int {
	t.Helper()
	if out, err := runCompiler(t, ctx, irpack, "pack", ir, bin); err != nil {
		t.Fatalf("seed %d: irpack pack %s: %v\n%s", seed, ir, err, out)
	}
	if out, err := runCompiler(t, ctx, irpack, "agree", ir, bin); err != nil {
		t.Fatalf("seed %d: the IR file's JSON and binary forms read back differently: %v\n%s", seed, err, out)
	}
	data, err := os.ReadFile(ir)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Head struct {
			Types []struct {
				Name string `json:"name"`
				Ergo string `json:"ergo"`
			} `json:"types"`
			Entry *struct {
				Failures []string `json:"failures"`
			} `json:"entry"`
		} `json:"head"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Head.Entry == nil {
		return 0
	}
	ergo := map[string]string{}
	for _, ty := range f.Head.Types {
		ergo[ty.Name] = ty.Ergo
	}
	n := 0
	for _, name := range f.Head.Entry.Failures {
		e, ok := ergo[name]
		if !ok {
			t.Fatalf("seed %d: the head names the failure %s and declares no such type", seed, name)
		}
		if e != "" {
			n++
		}
	}
	return n
}

func hostCorpus(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	root := filepath.Join(tmp, "host-tree")
	paths := seedHostTree(t, root, 2)
	rows := filepath.Join(repoRoot(), "std", "native.externs")
	met := make([]bool, len(hostWaits))
	waiting := make([]int, len(hostWaits))
	irpack := filepath.Join(tmp, "irpack")
	if out, err := runCompiler(t, ctx, cli, "build", "-o", irpack, "./cmd/irpack"); err != nil {
		t.Fatalf("ergo build ./cmd/irpack: %v\n%s", err, out)
	}
	reports := 0
	defer func() {
		if reports == 0 && !t.Failed() {
			t.Errorf("no host program's IR head names a failure report: the binary agreement reaches no Entry.Failures")
		}
	}()
	defer func() {
		for i, m := range met {
			t.Logf("%d of %d host seeds wait on %q", waiting[i], len(hostProgramSeeds), hostWaits[i])
			if !m && !t.Failed() {
				t.Errorf("no host program is refused for %q any more: delete its line of hostWaits", hostWaits[i])
			}
		}
	}()
	for _, seed := range hostProgramSeeds {
		src := hostProgram(seed)
		replay := fmt.Sprintf("replay: go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/host$' (seed %d)", seed)
		dir := filepath.Join(tmp, "ir", fmt.Sprintf("host%d", seed))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		goBin := filepath.Join(dir, "go.bin")
		if out, err := runCompiler(t, ctx, cli, "build", "-o", goBin, dir); err != nil {
			t.Fatalf("seed %d: ergo build: %v\n%s\n%s\n%s", seed, err, out, src, replay)
		}
		native := filepath.Join(dir, "host")
		irFile := singleIR(t, ctx, cli, dir, dir)
		reports += hostHeadAgrees(t, ctx, irpack, irFile, filepath.Join(dir, "ergoir.bin"), seed)
		why := nativeIRProgram(t, ctx, tool, dir, "host", irFile, rt, rows)
		waits := -1
		for i, w := range hostWaits {
			if why != "" && strings.Contains(why, w) {
				waits = i
			}
		}
		if why != "" && waits < 0 {
			t.Fatalf("seed %d: the native route refused the host program: %s\n%s\n%s", seed, why, src, replay)
		}
		if why != "" {
			met[waits] = true
			waiting[waits]++
			t.Logf("seed %d: native half waits on a form the lowering lane owes: %s", seed, why)
		}
		for i, run := range hostRuns(seed, paths) {
			gout, gerr, gst := hostProgramRun(t, ctx, goBin, root, run)
			if gst == -1 {
				t.Fatalf("seed %d run %d: the Go route did not run: %s\n%s", seed, i, gerr, replay)
			}
			if why != "" {
				continue
			}
			nout, nerr, nst := hostProgramRun(t, ctx, native, root, run)
			if nout != gout || nerr != gerr || nst != gst {
				t.Fatalf("seed %d run %d (args %q, env %q, stdin %d bytes):\nnative: status %d stdout %q stderr %q\ngo route: status %d stdout %q stderr %q\n%s\n%s", seed, i, run.args, run.env, len(run.in), nst, nout, nerr, gst, gout, gerr, src, replay)
			}
		}
	}
}

// hostWaits are the refusals (their texts) of the forms the host programs
// reach that the native route does not lower yet, which the lowering lane
// owes (NB-4): a program's first refusal is one of them or the test fails.
// A seed that waits is counted (logged by line) and the run goes on to the
// next seed.
// The route names a program's first refusal only, so the list holds one
// line for each frontier some program stops at first, and only frontiers
// named in advance (orchestrator, 2026-11-30 and 2026-12-01). A record's
// and an option's ==, []string, the exit report of runtime/v1's failure
// records and the Go IR's memo tables (folded by the head's Tabs,
// nativelower's TabsFolded) are lowered, and so is the escape of a
// function value's call (its known targets' summaries). One frontier is
// left: a slot of a function type (os.Process.Getwd's os__getwdWith takes
// its capture-free func literals as parameters), which the native route
// does not lower yet. Another text needs the orchestrator's ruling.
var hostWaits = []string{
	"lower type func", // a slot of a function type: os__getwdWith's func literal parameters
}

// hostProgramRun runs prog in dir with run's arguments, environment and
// standard input, under the native programs' memory bound: stdout, stderr
// and the status (-1 and the error's text when it did not run).
func hostProgramRun(t *testing.T, ctx context.Context, prog, dir string, run hostRun) (string, string, int) {
	t.Helper()
	cmd := exec.CommandContext(ctx, prog, run.args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = dir
	cmd.Env = run.env
	cmd.Stdin = strings.NewReader(run.in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err := proclimit.Run(cmd, nativeProgramMemory)
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return "", err.Error(), -1
	}
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return stdout.String(), stderr.String(), 128 + int(ws.Signal())
	}
	return stdout.String(), stderr.String(), ee.ExitCode()
}

// runHostDriver runs bin with args in dir (env, when given, its whole
// environment), stdin in, under the kernel memory bound, and gives its
// output's lines.
func runHostDriver(t *testing.T, ctx context.Context, bin, dir string, env []string, in string, args ...string) []string {
	t.Helper()
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdin = strings.NewReader(in)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("%s %q: %v\n%s", filepath.Base(bin), args, err, errb.String())
	}
	return splitHostAnswers(out.String())
}

// splitHostAnswers splits the driver's output into answers: a text is
// its length, ':' and its bytes, so a line feed inside one is no break.
func splitHostAnswers(s string) []string {
	var out []string
	var cur strings.Builder
	for len(s) > 0 {
		i := strings.IndexAny(s, ":\n")
		if i < 0 {
			cur.WriteString(s)
			break
		}
		if s[i] == '\n' {
			cur.WriteString(s[:i])
			out = append(out, cur.String())
			cur.Reset()
			s = s[i+1:]
			continue
		}
		start := strings.LastIndexByte(s[:i], ' ') + 1
		n, err := strconv.Atoi(s[start:i])
		if err != nil || i+1+n > len(s) {
			cur.WriteString(s[:i+1])
			s = s[i+1:]
			continue
		}
		cur.WriteString(s[:i+1+n])
		s = s[i+1+n:]
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func compareHostAnswers(t *testing.T, got, want []string) {
	t.Helper()
	var flat []string
	for _, w := range want {
		flat = append(flat, splitHostAnswers(w+"\n")...)
	}
	if len(got) != len(flat) {
		t.Fatalf("%d answers, want %d\ngot  %.2000q\nwant %.2000q", len(got), len(flat), got, flat)
	}
	for i := range got {
		if got[i] != flat[i] {
			t.Fatalf("answer %d: native %.500q, go route %.500q", i, got[i], flat[i])
		}
	}
}
