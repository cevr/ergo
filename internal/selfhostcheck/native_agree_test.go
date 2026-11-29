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
// of a func main), and examples/native-hello's pure package, is built by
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
		if out, err := runCompiler(t, ctx, tool, append([]string{"ir", "-o", corpus}, irArgs...)...); err != nil {
			t.Fatalf("nativeagree ir: %v\n%s", err, out)
		}
	}
	linkArgs := append([]string{"link", "-o", corpus}, compileNativeRuntime(t, ctx, filepath.Join(corpus, "rt"))...)
	if out, err := runCompiler(t, ctx, tool, linkArgs...); err != nil {
		t.Fatalf("nativeagree link: %v\n%s", err, out)
	}

	goBin := buildGoRoute(t, ctx, cli, tmp, corpus, entries)

	t.Run("capability-call-cost", func(t *testing.T) { capabilityCallCost(t, ctx, cli, tool, tmp) })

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

// nativeLeak is "" unless the program's leak check (NAME.leak, the
// executable nativeagree ir builds with nativelower's EntrySpec Count:
// it runs main, drops its failure and exits 0 when no heap block is
// live, else 3) leaves a block live. A program that defects stops before
// the count and is not judged by it.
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
	return strings.Split(strings.ReplaceAll(row, " ", ""), "|"), true
}

func failsClause(types []string) string {
	if len(types) == 0 {
		return ""
	}
	return "fails " + strings.Join(types, " | ") + " "
}

// buildIRFiles builds each program of a kind the native route reads from
// the Go IR builder's IR file ("context", "escape") with `ergo build -work`, whose
// work directory holds that file (ergoir.json, with its head), and gives
// nativeagree ir's NAME=PATH arguments for them.
func buildIRFiles(t *testing.T, ctx context.Context, cli, tmp, corpus string, entries []nativeEntry) []string {
	t.Helper()
	var args []string
	for _, e := range entries {
		if e.Kind != "context" && e.Kind != "escape" {
			continue
		}
		dir := filepath.Join(tmp, "ir", e.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(readText(t, filepath.Join(corpus, e.Name+".ergo"))), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runCompiler(t, ctx, cli, "build", "-work", "-o", filepath.Join(dir, "go.bin"), dir)
		if err != nil {
			t.Fatalf("ergo build -work %s: %v\n%s", e.Name, err, out)
		}
		work := ""
		for _, line := range strings.Split(out, "\n") {
			if w, ok := strings.CutPrefix(line, "WORK="); ok {
				work = w
			}
		}
		if work == "" {
			t.Fatalf("ergo build -work %s printed no WORK=:\n%s", e.Name, out)
		}
		args = append(args, e.Name+"="+filepath.Join(work, "ergoir.json"))
	}
	return args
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
					fails = append(fails, e.Name+"."+ty)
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
// of stderr. Otherwise a defect is status 2 with a "panic: " report (both
// routes: runtime/v1's report, compiler/nativelower's defect routines),
// observed by its first line.
func observeRun(e nativeEntry, stdout, stderr string, status int) (nativeObs, bool) {
	first, _, _ := strings.Cut(stderr, "\n")
	switch {
	case e.Result == "main" && stdout == "":
		return nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s", status, first)}, true
	case e.Result != "main" && status == 2 && strings.HasPrefix(stderr, "panic: "):
		return nativeObs{Kind: "defect", Text: first}, true
	}
	return nativeObs{}, false
}

// compileNativeRuntime compiles each C file nativeagree wrote to rtDir
// (compiler/nativert's freestanding runtime) with the flags it wrote, to an
// object only: the link is nativeagree's, in process.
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
