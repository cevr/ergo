package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// fakeErgo writes a Go route whose build copies the fake program: the nb2
// "run" of the compiler itself refuses with two lines on stderr, the nb2
// "run" of a subject builds it, and nb2rccost prints its rc_ops row.
func fakeErgo(t *testing.T) string {
	t.Helper()
	return fakeScript(t, "ergo", `#!/bin/sh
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
`)
}

// fakeNative writes a native compiler binary that builds the subject.
func fakeNative(t *testing.T) string {
	t.Helper()
	return fakeScript(t, "native", `#!/bin/sh
out=
prev=
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out=$a; fi
  prev=$a
done
if [ -z "$out" ]; then exit 2; fi
cp "$OOM_FAKE_PROGRAM" "$out"
`)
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
