package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/opcount"
)

// TestOOMTableReadsCountersAndToolRefusalText is the OOM table's law: a
// refused native tool leaves its own stderr in each compiler cell, verbatim
// (never prose written in the table), with no number and ratio "-", while a
// tool that builds leaves measured counters; and the emitted-program rows
// use the nb2 tool even when the self-hosted compiler cannot be built. The
// tools are shell scripts, so the test builds no Go binary and runs the
// same oomMeasure the command runs.
//
// It alone kills buildcost-oom-hardcodes-refusal and
// buildcost-oom-zero-for-refused.
func TestOOMTableReadsCountersAndToolRefusalText(t *testing.T) {
	program := fakeScript(t, "program", "#!/bin/sh\necho fake\n")
	t.Setenv("OOM_FAKE_PROGRAM", program)

	// A tool that refuses to build the compiler but still builds the
	// subject: the compiler rows carry its stderr, the program rows count.
	mod := fakeModule(t)
	table, err := oomMeasure(runner{work: t.TempDir(), ergo: fakeErgo(t)}, oomOptions{Subject: mod, Rounds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != oomRCWork {
		t.Fatalf("the table has %d rows, want %d", len(table.Rows), oomRCWork)
	}
	for _, number := range []int{oomCompileCold, oomCompileEdit, oomCompilerPeak, oomCache} {
		row := oomRowOf(t, table, number)
		if !strings.Contains(row.Native.Refused, "FakeFn: refused on purpose [lane FAKE]") {
			t.Errorf("row %d: refused %q is not the tool's stderr", number, row.Native.Refused)
		}
		if !strings.Contains(row.Native.Summary, "nb2 refused 3 construct(s)") {
			t.Errorf("row %d: summary %q is not the tool's summary line", number, row.Native.Summary)
		}
		if row.Native.Value != nil {
			t.Errorf("row %d: a refused tool has value %d; a refusal is not a number", number, *row.Native.Value)
		}
		if row.Ratio != "-" {
			t.Errorf("row %d: ratio %q, want - when the native side has no number", number, row.Ratio)
		}
	}
	for _, number := range []int{oomRun, oomProgramPeak, oomBinarySize, oomStartup} {
		row := oomRowOf(t, table, number)
		if row.Native.Refused != "" {
			t.Errorf("row %d: the native tool built the program, but the row is refused: %s", number, row.Native.Refused)
		}
	}
	if row := oomRowOf(t, table, oomBinarySize); row.Native.Value == nil || *row.Native.Value == 0 {
		t.Errorf("emitted program size: native %+v, want a measured size", row.Native)
	}
	if row := oomRowOf(t, table, oomRCWork); row.Native.Value == nil || *row.Native.Value != 7 {
		t.Errorf("rc ops: native %+v, want nb2rccost's rc_ops=7", row.Native)
	}
	text := table.render()
	if !strings.Contains(text, "REFUSED (") || !strings.Contains(text, "FakeFn: refused on purpose") {
		t.Errorf("the table does not print the tool's refusal verbatim:\n%s", text)
	}
	if strings.Contains(text, "closure gap") || strings.Contains(text, "not self-hosted") {
		t.Errorf("the table says prose of its own about the refusal:\n%s", text)
	}

	// A native compiler binary that builds the subject: every compiler row
	// is a measured counter, and a zero-byte cache is a measured zero.
	mod = fakeModule(t)
	table, err = oomMeasure(runner{work: t.TempDir(), ergo: fakeErgo(t)}, oomOptions{Subject: mod, NB2Bin: fakeNative(t), Rounds: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, number := range []int{oomCompileCold, oomCompileEdit, oomCompilerPeak, oomCache} {
		row := oomRowOf(t, table, number)
		if row.Native.Refused != "" || row.Native.Missing != "" {
			t.Errorf("row %d: native %+v, want a measured counter from the succeeding tool", number, row.Native)
		}
	}
	if row := oomRowOf(t, table, oomCompilerPeak); row.Native.Value == nil || *row.Native.Value == 0 {
		t.Errorf("compiler peak RSS: native %+v, want a measured peak", row.Native)
	}
	if row := oomRowOf(t, table, oomBinarySize); row.Native.Value == nil || *row.Native.Value == 0 {
		t.Errorf("binary size: native %+v, want a measured size", row.Native)
	}
	if row := oomRowOf(t, table, oomRCWork); row.Native.Value == nil || *row.Native.Value != 7 {
		t.Errorf("rc ops: native %+v, want nb2rccost's rc_ops=7", row.Native)
	}
}

// fakeScript writes an executable script and answers its path.
func fakeScript(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeModule writes the smallest subject module: one main package whose
// oomBodyEdit can append to.
func fakeModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module fake\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "main.ergo"), []byte("func main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const fakeErgoScript = `#!/bin/sh
out=
prev=
last=
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out=$a; fi
  prev=$a
  last=$a
done
case "$1" in
  run)
    case "$last" in
      *"compiler/cmd/ergo-nb2")
        echo "ergo-nb2 build: counted native: FakeFn: refused on purpose [lane FAKE]" >&2
        echo "nb2 refused 3 construct(s)" >&2
        exit 1
        ;;
    esac
    case "$2" in
      *nb2rccost)
        echo "pkg=fake funcs=1 rc_ops=7 dups=2 drops=5 refdrops=0 touches=9 ins=3"
        exit 0
        ;;
    esac
    ;;
esac
if [ -n "$out" ]; then
  cp "$OOM_FAKE_PROGRAM" "$out"
fi
exit 0
`

const fakeNativeScript = `#!/bin/sh
out=
prev=
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out=$a; fi
  prev=$a
done
if [ -z "$out" ]; then exit 2; fi
cp "$OOM_FAKE_PROGRAM" "$out"
`

// fakeErgo writes a Go route whose build copies the fake program: the nb2
// "run" of the compiler itself refuses with two lines on stderr, the nb2
// "run" of a subject builds it, and nb2rccost prints its rc_ops row.
func fakeErgo(t *testing.T) string {
	t.Helper()
	return fakeScript(t, "ergo", fakeErgoScript)
}

// fakeNative writes a native compiler binary that builds the subject.
func fakeNative(t *testing.T) string {
	t.Helper()
	return fakeScript(t, "native", fakeNativeScript)
}

// oomRowOf is the row numbered n, or a fatal error.
func oomRowOf(t *testing.T, table oomTable, n int) oomRow {
	t.Helper()
	for _, row := range table.Rows {
		if row.Number == n {
			return row
		}
	}
	t.Fatalf("the table has no row %d", n)
	return oomRow{}
}

// TestOOMRatioRefusesMismatchedUnitsAndMeasuresChildRSS is the table's
// measurement law: two counts in different units (or with no unit) have no
// ratio, and a program's peak resident set is the program's own, not the Go
// process that started it. Only a real child shows the kernel's peak: at
// the base, wait4's Maxrss carried the 24 MiB test process's peak into a
// 1.7 MiB program (the 2026-12-09 oom table printed 20,295,680 bytes on
// both sides of its program-peak row), and VmHWM exists only while the
// process does. The program is /bin/true, a tiny ELF; no Go binary is built.
//
// It alone kills buildcost-oom-ratio-ignores-unit,
// opcount-peak-rss-from-wait4 and opcount-peak-rss-no-trace.
func TestOOMRatioRefusesMismatchedUnitsAndMeasuresChildRSS(t *testing.T) {
	// Counts of different things are never divided: row 9's objects cell
	// against its ops cell is "-", not 1566952.00x.
	if got := ratio(measuredCell(1566952, "objects"), measuredCell(1, "ops")); got != "-" {
		t.Errorf("ratio(1566952 objects, 1 ops) = %q, want -", got)
	}
	if got := ratio(measuredCell(10, ""), measuredCell(2, "")); got != "-" {
		t.Errorf("ratio(10 unitless, 2 unitless) = %q, want -", got)
	}
	if got := ratio(measuredCell(10, "ops"), measuredCell(2, "ops")); got != "5.00x" {
		t.Errorf("ratio(10 ops, 2 ops) = %q, want 5.00x", got)
	}

	if runtime.GOOS != "linux" {
		t.Skip("the child's post-exec peak is only traced on Linux")
	}
	tiny, err := exec.LookPath("true")
	if err != nil {
		t.Skipf("no tiny program: %v", err)
	}
	// The parent's own peak is what wait4 reported in the child's Maxrss.
	hold := make([]byte, 24<<20)
	for i := range hold {
		hold[i] = byte(i)
	}
	run, err := opcount.Count(exec.Command(tiny), 0)
	runtime.KeepAlive(hold)
	if err != nil {
		t.Fatalf("count %s: %v", tiny, err)
	}
	if run.Incomplete != "" {
		t.Fatalf("%s did not finish: %s", tiny, run.Incomplete)
	}
	if run.MaxRSSKiB <= 0 {
		t.Fatalf("%s: no peak RSS measured", tiny)
	}
	if run.MaxRSSKiB >= 8<<10 {
		t.Errorf("%s peak RSS %d KiB: the Go parent's >=24 MiB peak is in the child's number", tiny, run.MaxRSSKiB)
	}
}

// TestOOMWorkloadReadsStdin is the OOM table's workload-stdin and header law:
// -stdin feeds the file to every run of the workload on both routes (opened
// fresh per run, not shared across rounds, and never fed to startupCell), the
// table's header names the -args and -stdin it ran, and a run cell whose least
// instructions are within startup's is marked "workload ~ startup".
//
// A Go test because scripts/buildcost is a Go harness measuring commands with
// opcount and shell-script test fixtures (fakeScript) in process; an Ergo test
// cannot exercise oomMeasure or oomExecute directly.
//
// It alone kills buildcost-oom-stdin-dropped.
func TestOOMWorkloadReadsStdin(t *testing.T) {
	stdinPath := filepath.Join(t.TempDir(), "input.bin")
	const wantBytes = "workload-stdin-bytes"
	if err := os.WriteFile(stdinPath, []byte(wantBytes), 0o644); err != nil {
		t.Fatal(err)
	}
	program := fakeScript(t, "program", "#!/bin/sh\ngot=$(cat; printf '.')\nif [ \"$got\" != \""+wantBytes+".\" ]; then\n  exit 3\nfi\necho ok\n")
	t.Setenv("OOM_FAKE_PROGRAM", program)

	mod := fakeModule(t)
	table, err := oomMeasure(runner{work: t.TempDir(), ergo: fakeErgo(t)}, oomOptions{
		Subject: mod,
		NB2Bin:  fakeNative(t),
		Args:    []string{"decode", "10"},
		Stdin:   stdinPath,
		Rounds:  2,
	})
	if err != nil {
		t.Fatal(err)
	}
	row := oomRowOf(t, table, oomRun)
	if row.Go.Refused != "" || row.Go.Missing != "" || row.Go.Value == nil {
		t.Errorf("row %d Go: %+v, want a measured count (not refused or incomplete)", oomRun, row.Go)
	}
	if row.Native.Refused != "" || row.Native.Missing != "" || row.Native.Value == nil {
		t.Errorf("row %d Native: %+v, want a measured count (not refused or incomplete)", oomRun, row.Native)
	}
	rendered := table.render()
	if !strings.Contains(rendered, "-args") || !strings.Contains(rendered, "decode 10") {
		t.Errorf("table header missing -args:\n%s", rendered)
	}
	if !strings.Contains(rendered, "-stdin") || !strings.Contains(rendered, stdinPath) {
		t.Errorf("table header missing -stdin:\n%s", rendered)
	}

	if !withinStartup(measuredCell(1000, "instructions"), measuredCell(1000, "instructions")) {
		t.Errorf("withinStartup(1000, 1000) = false, want true")
	}
	if !withinStartup(measuredCell(1040, "instructions"), measuredCell(1000, "instructions")) {
		t.Errorf("withinStartup(1040, 1000) = false, want true")
	}
	if withinStartup(measuredCell(2000, "instructions"), measuredCell(1000, "instructions")) {
		t.Errorf("withinStartup(2000, 1000) = true, want false")
	}
	c := measuredCell(1234, "instructions")
	c.Note = "workload ~ startup"
	if got := c.text(); got != "1,234 (workload ~ startup)" {
		t.Errorf("cell text with note = %q, want 1,234 (workload ~ startup)", got)
	}
}

// TestOOMResolvesRelativeToolPaths is the OOM table's relative-path law:
// setUp and oomMeasure resolve relative -ergo and -nb2-bin paths against the
// caller's working directory before opcount executes commands with cmd.Dir set
// to the subject's module or tree directory.
//
// A Go test because scripts/buildcost is a Go harness measuring commands with
// opcount and shell-script test fixtures (fakeScript) in process; an Ergo test
// cannot exercise setUp or oomMeasure directly.
//
// It alone kills buildcost-relative-ergo-left-relative,
// buildcost-relative-ergo-oom-ergo-left-relative and
// buildcost-relative-ergo-nb2-left-relative.
func TestOOMResolvesRelativeToolPaths(t *testing.T) {
	program := fakeScript(t, "program", "#!/bin/sh\necho fake\n")
	t.Setenv("OOM_FAKE_PROGRAM", program)

	baseDir := t.TempDir()
	subDir := filepath.Join(baseDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(baseDir, "compiler"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "compiler", "ergo.mod"), []byte("module compiler\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "ergo"), []byte(fakeErgoScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "nb2"), []byte(fakeNativeScript), 0o755); err != nil {
		t.Fatal(err)
	}

	mod := fakeModule(t)
	t.Chdir(baseDir)

	r, code := setUp(t.TempDir(), "./sub/ergo", false, true)
	if code != 0 {
		t.Fatalf("setUp exited %d, want 0", code)
	}
	if !filepath.IsAbs(r.ergo) {
		t.Fatalf("setUp left ergo relative: %q", r.ergo)
	}
	table, err := oomMeasure(r, oomOptions{Subject: mod, NB2Bin: "./sub/nb2", Rounds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(table.NativeCompiler) {
		t.Fatalf("table.NativeCompiler left relative: %q", table.NativeCompiler)
	}
	for _, number := range []int{oomCompileCold, oomCompileEdit, oomCompilerPeak, oomCache} {
		row := oomRowOf(t, table, number)
		if row.Native.Refused != "" || row.Native.Missing != "" || row.Native.Value == nil {
			t.Errorf("row %d: native %+v, want a measured counter", number, row.Native)
		}
	}
	if row := oomRowOf(t, table, oomBinarySize); row.Native.Value == nil || *row.Native.Value == 0 {
		t.Errorf("binary size: native %+v, want a measured size", row.Native)
	}
	if row := oomRowOf(t, table, oomRCWork); row.Native.Value == nil || *row.Native.Value != 7 {
		t.Errorf("rc ops: native %+v, want nb2rccost's rc_ops=7", row.Native)
	}

	// Direct oomMeasure call without setUp also resolves relative r.ergo and NB2Bin.
	directTable, err := oomMeasure(runner{work: t.TempDir(), ergo: "./sub/ergo"}, oomOptions{Subject: mod, NB2Bin: "./sub/nb2", Rounds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(directTable.NativeCompiler) {
		t.Fatalf("direct table.NativeCompiler left relative: %q", directTable.NativeCompiler)
	}
	if row := oomRowOf(t, directTable, oomCompileCold); row.Native.Value == nil || row.Native.Refused != "" || row.Native.Missing != "" {
		t.Errorf("direct compile cold: native %+v, want a measured counter", row.Native)
	}
	if row := oomRowOf(t, directTable, oomBinarySize); row.Native.Value == nil || *row.Native.Value == 0 {
		t.Errorf("direct binary size: native %+v, want a measured size", row.Native)
	}
	if row := oomRowOf(t, directTable, oomRCWork); row.Native.Value == nil || *row.Native.Value != 7 {
		t.Errorf("direct rc ops: native %+v, want nb2rccost's rc_ops=7", row.Native)
	}
}
