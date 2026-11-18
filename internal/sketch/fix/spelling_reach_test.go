package fix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/std"
)

// spellProbe is a long Option arm that reads its package's own Compare,
// so it checks only with its package (cmp), never as a file of its own.
const spellProbe = `// spellProbe is the spelling's probe.
func spellProbe(o Option[int]) int {
	match o {
	case Some[int] as s:
		Compare(s.Value, 0)
	case None:
		0
	}
}
`

// TestSpellingReadsStd: with StdRoot, a std package's files are read
// together, checked as the embedded library checks the package (a probe
// that names the package's own Compare checks only so), and respelled;
// the prelude, which no package check reads, is not read as a program
// of its own (it would not check, and its long arms would be reported).
func TestSpellingReadsStd(t *testing.T) {
	root := t.TempDir()
	for name, src := range std.Prelude() {
		writeTestFile(t, filepath.Join(root, name), src)
	}
	cmp, ok := std.Package("cmp")
	if !ok {
		t.Fatal("no std package cmp")
	}
	for name, src := range cmp {
		writeTestFile(t, filepath.Join(root, "cmp", name), src)
	}
	probe := filepath.Join(root, "cmp", "probe.ergo")
	writeTestFile(t, probe, spellProbe)
	rep, err := RunSpelling(Options{Paths: []string{root}, StdRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Unchecked) > 0 {
		t.Errorf("programs reported as not checking: %v", rep.Unchecked)
	}
	if len(rep.Sites) != 1 || rep.Sites[0].File != probe || !rep.Sites[0].Field {
		t.Fatalf("sites %+v, want the probe's arm as a field pattern\n%s", rep.Sites, rep.Text())
	}
	if got := rep.Files[probe]; !strings.Contains(got, "case Some{Value: s}:\n\t\tCompare(s, 0)") {
		t.Errorf("the probe reads\n%s", got)
	}
}

// TestSpellingReadsGoLiterals: with Go, an Ergo program a Go string
// literal holds is respelled and written back into its literal, the Go
// file's other text unchanged; a raw literal stays raw.
func TestSpellingReadsGoLiterals(t *testing.T) {
	dir := t.TempDir()
	prog := "type Box { N int }\n\nfunc get(o Option[Box]) int {\n\tmatch o {\n\tcase Some[Box] as b:\n\t\tb.Value.N\n\tcase None:\n\t\t0\n\t}\n}\n"
	head := "package probe\n\n// src is a program.\nconst src = "
	file := filepath.Join(dir, "probe_test.go")
	writeTestFile(t, file, head+"`"+prog+"`\n")
	rep, err := RunSpelling(Options{Paths: []string{dir}, Go: true, Write: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sites) != 1 || !rep.Sites[0].Field {
		t.Fatalf("sites %+v, want the literal's arm as a field pattern\n%s", rep.Sites, rep.Text())
	}
	want := strings.Replace(strings.Replace(prog, "case Some[Box] as b:", "case Some{Value: b}:", 1), "b.Value.N", "b.N", 1)
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != head+"`"+want+"`\n" {
		t.Errorf("the Go file reads\n%s\nwant\n%s", got, head+"`"+want+"`\n")
	}
}

func writeTestFile(t *testing.T, path, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}
