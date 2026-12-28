package selfhostcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// TestCompilerTreeChecksClean holds every package of the compiler tree clean
// under the tree check: no diagnostic, and every package checked (the
// lint's own rule, lint.InputOf), but those native only, which it logs. A
// root the tree check leaves unchecked is linted as a second corpus by
// TestCompilerLintAgrees, which no other gate reads; this names the root
// and its diagnostics instead. It checks in process and builds no Go
// program.
func TestCompilerTreeChecksClean(t *testing.T) {
	dir := filepath.Join(repoRoot(), "compiler")
	as, left, _, err := stage0front.CheckTree(dir)
	if err != nil {
		t.Fatalf("CheckTree(%s): %v", dir, err)
	}
	for _, n := range left {
		t.Log(n.Line())
	}
	for _, a := range as {
		if len(a.Diagnostics) == 0 && a.Checked() != nil {
			continue
		}
		root := a.Root().Path
		if root == "" {
			if d, _, _, ok := a.RootPackage(); ok {
				root = d
			}
		}
		var lines []string
		for i, d := range a.Diagnostics {
			if i == 10 {
				lines = append(lines, fmt.Sprintf("  … and %d more", len(a.Diagnostics)-10))
				break
			}
			msg := strings.ReplaceAll(d.Message, "\n", " ")
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			lines = append(lines, fmt.Sprintf("  %s %s:%d:%d: %s", d.Code, d.File, d.Span.Line, d.Span.Column, msg))
		}
		if a.Checked() == nil {
			lines = append(lines, "  a package of the program did not check")
		}
		t.Errorf("%s does not check clean under the tree check:\n%s", root, strings.Join(lines, "\n"))
	}
}

// TestTreeCheckReportsADiagnosticAndDoesNotDie holds the tree check of a
// module with one S103 (a union arm no match of another package handles)
// to return that diagnostic, of its package's file, from one shared load
// of the module. On 2026-12-15 TestCompilerTreeChecksClean on such a
// compiler tree ended with exit 143 and no output, on two hosts: a
// diagnostic refused CheckTree's shared load, its fallback loaded each
// package alone, checking every package below the broken one again in
// each program and keeping every program's loader, the test binary grew
// past 24 GB, the kernel's OOM killer ended it and systemd stopped its
// scope with SIGTERM (OOMPolicy=stop). The load count (WorkDone) is the
// work a fallback adds; it checks in process and builds no Go program.
func TestTreeCheckReportsADiagnosticAndDoesNotDie(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"ergo.mod":           "module treediag\n",
		"target/target.ergo": "type Target = Amd{} | Arm{} | Darwin{}\n",
		"name/name.ergo":     "import treediag/target\n\nfunc Of(t target.Target) string {\n\tmatch t {\n\tcase target.Amd:\n\t\treturn \"amd\"\n\tcase target.Arm:\n\t\treturn \"arm\"\n\t}\n}\n",
		"top/top.ergo":       "import treediag/name\nimport treediag/target\n\nfunc Label() string {\n\treturn name.Of(target.Amd{})\n}\n",
	}
	for rel, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := stage0front.WorkDone().Loads
	as, left, _, err := stage0front.CheckTree(dir)
	loads := stage0front.WorkDone().Loads - before
	if err != nil {
		t.Fatalf("CheckTree(%s): %v", dir, err)
	}
	for _, n := range left {
		t.Log(n.Line())
	}
	var got []string
	found := false
	for _, a := range as {
		for _, d := range a.Diagnostics {
			got = append(got, fmt.Sprintf("%s %s:%d", d.Code, d.File, d.Span.Line))
			found = found || d.Code == "S103" && d.File == "name/name.ergo"
		}
	}
	if !found {
		t.Errorf("the tree check did not report the seeded S103 in name/name.ergo; diagnostics: %v", got)
	}
	if loads != 1 {
		t.Errorf("the tree check loaded the module %d times, want 1: a diagnostic sent it to a load of each package alone", loads)
	}
}
