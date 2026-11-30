package selfhostcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/internal/testwait"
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

// key is the observation the three routes are compared on. The native int
// entry reports its value as the exit status, so an int value is compared
// modulo 256; the Go route and eval are also compared on the whole value.
func (o nativeObs) key(result string) string {
	if o.Kind == "defect" {
		return "defect"
	}
	if o.Kind != "value" || result != "int" {
		return o.Kind + " " + o.Text
	}
	v, err := strconv.ParseInt(o.Text, 10, 64)
	if err != nil {
		return "value " + o.Text
	}
	return "exit " + strconv.FormatInt(((v%256)+256)%256, 10)
}

func (o nativeObs) String() string { return o.Kind + " " + strconv.Quote(o.Text) }

// TestNativeAgreesWithGoRoute is the native route's compliance gate
// (docs/specs/native-backend/architecture.md, the Go route as the
// compliance oracle; units.md, NB-4): each program of the seeded corpus
// compiler/nativelower/agree writes (arith, control, record, union, wide,
// slice; imports, programs of several packages; main and fail, programs
// of a func main; context, escape, extern and exit, func main programs read
// from the Go IR builder's IR file), and examples/native-hello's pure
// package and its real command (nativeHelloCmd), is built by
// the Go route (one dispatching binary, ergo build) and by the native
// route (compiler/nativelower's ELF64 objects, linked with
// compiler/nativert), and both run it: the entry Main(1), or the func
// main. Their observations, and compiler/eval's where it runs the
// program, must be equal: an int entry's value (the native exit status,
// compared modulo 256), a string entry's stdout, a defect (status 2 and a
// "panic: " report whose first line the native route and the Go route
// share), or a func main's exit status and first line of stderr. When
// two agree against one, the message names the faulty one. A failing
// program prints its Ergo source, the three observations and the replay
// command.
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
	linkArgs := append([]string{"link", "-o", corpus}, rtObjs...)
	if out, err := runCompiler(t, ctx, tool, linkArgs...); err != nil {
		t.Fatalf("nativeagree link: %v\n%s", err, out)
	}
	linkHosted(t, ctx, corpus, compileNativeRuntime(t, ctx, filepath.Join(corpus, "rtsched")))

	goBin := buildGoRoute(t, ctx, cli, tmp, corpus, entries)

	t.Run("capability-call-cost", func(t *testing.T) { capabilityCallCost(t, ctx, cli, tool, tmp) })
	t.Run("extern-absent-refused", func(t *testing.T) { externAbsentRefused(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("native-hello", func(t *testing.T) { nativeHelloCmd(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("extern-row", func(t *testing.T) { externRow(t, ctx, cli, tool, tmp, rtObjs) })
	t.Run("env-held-forms", func(t *testing.T) { envHeldForms(t, ctx, cli, tool, tmp) })
	t.Run("DefectFramesAgreeWithGoRoute", func(t *testing.T) { defectFramesAgree(t, ctx, cli, tool, tmp, rtObjs) })

	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			native := nativeObserve(t, ctx, corpus, e)
			goObs := goObserve(t, ctx, goBin, e)
			evalObs := evalObserve(t, filepath.Join(corpus, e.Name+".eval"))
			if msg := nativeLeak(t, ctx, corpus, e); msg != "" {
				t.Fatalf("%s\nsource:\n%s\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/%s$' (kind %s, seed %s)", msg, src, e.Name, e.Kind, e.Seed)
			}
			if msg := nativeVerdict(e, native, goObs, evalObs); msg != "" {
				t.Fatalf("%s\nsource:\n%s\nnative: %v\ngo route: %v\neval: %v\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/%s$' (kind %s, seed %s)",
					msg, src, native, goObs, evalObs, e.Name, e.Kind, e.Seed)
			}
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
// Mutants: nativelower-inline-none (Inlined returns p unchanged) and
// nativelower-poll-kept (an empty callee is not inlinable).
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
	if !strings.Contains(why, "extern ergo.local/prototype/runtime/v1.IOIsTerminal") {
		t.Fatalf("native route: %q, want a refusal that names the extern ergo.local/prototype/runtime/v1.IOIsTerminal", why)
	}
}

// externRowFixture is the extern table's seam (nativert.ExternsFile): a
// row of a file another lane owns adds an extern, here IOIsTerminal by
// nativert's ergo_io_is_terminal, without an edit of the code table; a
// row that implements it by an Ergo function is refused by name.
const externRowC = "ergo.local/prototype/runtime/v1.IOIsTerminal\tc\tergo_io_is_terminal\t\tbool\n"

const externRowErgo = "ergo.local/prototype/runtime/v1.IOIsTerminal\tio\tisTerminal\n"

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
	if msg := nativeLeak(t, ctx, dir, nativeEntry{Name: "hello", Kind: "extern", Result: "main"}); msg != "" {
		t.Fatal(msg)
	}
}

// nativeLeak is "" unless the program's leak check (NAME.leak, the
// executable nativeagree ir builds with nativelower's EntrySpec Count:
// it runs main, drops its failure and exits 0 when no heap block is
// live, else 3; 4 when its standard output, held as runtime/v1 holds it,
// reached the host in more writes than the buffer makes) leaves a block
// live or writes more often. A program that defects stops before the
// count and is not judged by it.
func nativeLeak(t *testing.T, ctx context.Context, corpus string, e nativeEntry) string {
	t.Helper()
	exe := filepath.Join(corpus, e.Name+".leak")
	if _, err := os.Stat(exe); err != nil {
		return ""
	}
	stdout, stderr, status, err := boundedRun(t, ctx, exe)
	switch {
	case err != nil:
		return "the leak check did not run: " + err.Error()
	case status == 0 || status == 2 && strings.HasPrefix(stderr, "panic: "):
		return ""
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
func nativeVerdict(e nativeEntry, native, goObs, evalObs nativeObs) string {
	if e.Kind == "escape" && native.Kind == "error" && strings.HasPrefix(native.Text, "NotLowered ") {
		return ""
	}
	if goObs.Kind == "error" {
		return "the Go route did not run the program"
	}
	nk, gk := native.key(e.Result), goObs.key(e.Result)
	if native.Kind == "defect" && goObs.Kind == "defect" && native.Text != goObs.Text {
		return "the native route reports the defect otherwise than the Go route"
	}
	if evalObs.Kind == "error" {
		if nk != gk {
			return "the native route disagrees with the Go route (eval cannot run the program)"
		}
		return ""
	}
	ek := evalObs.key(e.Result)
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
var headKinds = []string{"context", "escape", "extern", "exit", "env", "generic", "string", "scope", "float"}

// hostRows are the extern rows (nativert.ExternsFile) the corpus's IR
// programs are built with: the host streams' IsTerminal, by nativert's
// C functions, as STD-EXTERNS-NATIVE's rows would add them.
const hostRows = "ergo.local/prototype/runtime/v1.IOIsTerminal\tc\tergo_io_is_terminal\t\tbool\n" +
	"ergo.local/prototype/runtime/v1.IOStdinIsTerminal\tc\tergo_io_stdin_is_terminal\t\tbool\n"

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
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(readText(t, filepath.Join(corpus, e.Name+".ergo"))), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, e.Name+"="+singleIR(t, ctx, cli, dir, dir))
	}
	return args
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
	for _, e := range entries {
		writeGoRoutePackages(t, mod, corpus, e)
		fmt.Fprintf(&imports, "import agree/%s\n", e.Name)
		if e.Result == "main" {
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			call := e.Name + ".Run()"
			if row, ok := mainFailRow(src); ok {
				for _, ty := range row {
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
	case e.Result == "main" && (e.Kind == "extern" || e.Kind == "env" || e.Kind == "scope"):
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

// linkHosted links each program nativeagree link left to the harness (a
// NAME.hosted marker: it runs on the scheduler, which the in-process link
// refuses until a freestanding one exists, NB-5A), and its leak check,
// with the hosted runtime and scheduler objects rt: cc -static -pthread,
// libc's. Only this harness links so; ergo build refuses the program.
func linkHosted(t *testing.T, ctx context.Context, corpus string, rt []string) {
	t.Helper()
	marks, err := filepath.Glob(filepath.Join(corpus, "*.hosted"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range marks {
		name := strings.TrimSuffix(m, ".hosted")
		for _, exe := range []string{name, name + ".leak"} {
			if _, err := os.Stat(exe + ".o"); err != nil {
				continue
			}
			args := append([]string{"-static", "-pthread", "-o", exe, exe + ".o"}, rt...)
			if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
				t.Fatalf("cc -o %s: %v\n%s", exe, err, out)
			}
		}
	}
}

func nativeObserve(t *testing.T, ctx context.Context, corpus string, e nativeEntry) nativeObs {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(corpus, e.Name+".refused")); err == nil {
		return nativeObs{Kind: "error", Text: "NotLowered " + string(b)}
	}
	exe := filepath.Join(corpus, e.Name)
	stdout, stderr, status, err := boundedRun(t, ctx, exe)
	switch {
	case err != nil:
		return nativeObs{Kind: "error", Text: err.Error()}
	}
	if o, ok := observeRun(e, stdout, stderr, status); ok {
		return o
	}
	switch {
	case e.Result == "string" && status == 0:
		return nativeObs{Kind: "value", Text: stdout}
	case e.Result == "int" && stdout == "" && stderr == "":
		return nativeObs{Kind: "value", Text: strconv.Itoa(status)}
	}
	return nativeObs{Kind: "error", Text: fmt.Sprintf("status %d, stdout %q, stderr %q", status, stdout, stderr)}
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
	return nativeObs{Kind: kind, Text: text}
}
