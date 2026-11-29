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
// compiler/nativelower/agree writes (arith, control, record, union, wide), and
// examples/native-hello's pure package, is built by the Go route (one
// dispatching binary, ergo build) and by the native route
// (compiler/nativelower's ELF64 object, linked with compiler/nativert), and
// both run the entry Main(1). Their observations, and compiler/eval's,
// must be equal: an int entry's value (the native exit status, compared
// modulo 256), a string entry's stdout, or a defect (the native ud2 trap,
// the Go route's panic report, eval's defect). When two agree against one,
// the message names the faulty one. A failing program prints its Ergo
// source, the three observations and the replay command.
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
	linkArgs := append([]string{"link", "-o", corpus}, compileNativeRuntime(t, ctx, filepath.Join(corpus, "rt"))...)
	if out, err := runCompiler(t, ctx, tool, linkArgs...); err != nil {
		t.Fatalf("nativeagree link: %v\n%s", err, out)
	}

	goBin := buildGoRoute(t, ctx, cli, tmp, corpus, entries)

	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
			native := nativeObserve(t, ctx, corpus, e)
			goObs := goObserve(t, ctx, goBin, e)
			evalObs := evalObserve(t, filepath.Join(corpus, e.Name+".eval"))
			if msg := nativeVerdict(e, native, goObs, evalObs); msg != "" {
				t.Fatalf("%s\nsource:\n%s\nnative: %v\ngo route: %v\neval: %v\nreplay (from the repository root): go test ./internal/selfhostcheck -run 'TestNativeAgreesWithGoRoute/%s$' (kind %s, seed %s)",
					msg, src, native, goObs, evalObs, e.Name, e.Kind, e.Seed)
			}
		})
	}
}

// nativeVerdict is "" when the routes agree, else what disagrees and, when
// two agree against one, which one is faulty. Eval is an oracle only where
// it can run the program; where it cannot, the Go route is the oracle alone.
func nativeVerdict(e nativeEntry, native, goObs, evalObs nativeObs) string {
	if goObs.Kind == "error" {
		return "the Go route did not run the program"
	}
	nk, gk := native.key(e.Result), goObs.key(e.Result)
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

// buildGoRoute builds every corpus program on the Go route into one
// binary: package agree/NAME per program, and a main that runs NAME.Main
// with argc 1 for its one argument NAME and prints the value.
func buildGoRoute(t *testing.T, ctx context.Context, cli, tmp, corpus string, entries []nativeEntry) string {
	t.Helper()
	mod := filepath.Join(tmp, "goroute")
	var imports, cases strings.Builder
	for _, e := range entries {
		dir := filepath.Join(mod, e.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name+".ergo"), []byte(readText(t, filepath.Join(corpus, e.Name+".ergo"))), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&imports, "import agree/%s\n", e.Name)
		if e.Result == "string" {
			fmt.Fprintf(&cases, "\t\tif args[0] == %q {\n\t\t\tio.Stdout.Print(%s.Main(args.Len()))\n\t\t}\n", e.Name, e.Name)
		} else {
			fmt.Fprintf(&cases, "\t\tif args[0] == %q {\n\t\t\tio.Stdout.Println(\"\\(%s.Main(args.Len()))\")\n\t\t}\n", e.Name, e.Name)
		}
	}
	main := "import io\nimport os\n" + imports.String() +
		"\nfunc main() needs os.Ambient {\n\twith context { io.Stdout: io.NewHost(), os.Process: os.NewHost() } {\n\t\tlet args = os.Process.Args()\n" +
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

// nativeTrap is the status of a native program that hit a defect: its ud2
// raises SIGILL.
const nativeTrap = 128 + int(syscall.SIGILL)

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
	case status == nativeTrap:
		return nativeObs{Kind: "defect", Text: "ud2"}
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
	case status == 2 && strings.Contains(stderr, "panic: "):
		return nativeObs{Kind: "defect", Text: strings.SplitN(stderr, "\n", 2)[0]}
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
