package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// TestDiagnosticCases checks the cases of testdata/diagnostics: each is a
// package that a module of the repository refuses, with the diagnostics
// the checker must give. A case folder holds `module` (the module the
// package joins, a path from the repository root), the package's .ergo
// files, and `expected` (one diagnostic a line: `FILE:LINE:COLUMN: CODE
// MESSAGE`). The test copies the module's .ergo files and ergo.mod into a
// temporary tree, adds the package as the folder named after the case, and
// checks it in process. These rows are concrete because they pin a
// diagnostic's text and position (AGENTS.md, Tests).
//
// source-not-wire (wf10 RPX1) is a sync source whose state holds a server
// handle: replica.Source requires its state's codec (`S wire`), so the
// checker refuses it at the Source and names the field. It catches
// rpx1-source-without-codec (the constraint removed: the case checks).
//
// web-failure-without-status (wf10 SSR WEB1) is a site whose loader can
// fail with a variant its status table (modules/web Site.Status) has no
// case for: the site does not compile, so no typed failure reaches a
// user as a 200 or a bare 500. It catches web1-status-case-wildcard (the
// table answers every other failure with `case _`).
func TestDiagnosticCases(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := os.ReadDir("testdata/diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no case in testdata/diagnostics")
	}
	for _, c := range cases {
		t.Run(c.Name(), func(t *testing.T) {
			dir := filepath.Join("testdata/diagnostics", c.Name())
			module, err := os.ReadFile(filepath.Join(dir, "module"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(dir, "expected"))
			if err != nil {
				t.Fatal(err)
			}
			tree := t.TempDir()
			copyModule(t, filepath.Join(root, strings.TrimSpace(string(module))), tree)
			pkg := filepath.Join(tree, c.Name())
			if err := os.MkdirAll(pkg, 0o755); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(dir, "*.ergo"))
			if err != nil || len(files) == 0 {
				t.Fatalf("no .ergo file in %s (%v)", dir, err)
			}
			for _, f := range files {
				text, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(pkg, filepath.Base(f)), text, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			a, err := stage0front.CheckDir(pkg)
			if err != nil {
				t.Fatal(err)
			}
			var got strings.Builder
			for _, d := range a.Diagnostics {
				fmt.Fprintf(&got, "%s:%d:%d: %s %s\n", d.File, d.Span.Line, d.Span.Column, d.Code, d.Message)
			}
			if got.String() != string(want) {
				t.Errorf("diagnostics of %s:\n%s\nwant:\n%s", c.Name(), got.String(), want)
			}
		})
	}
}

// copyModule copies ergo.mod, go.mod (with relative replace targets resolved
// against from) and the .ergo files of the module at from into to, folder by
// folder.
func copyModule(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		name := d.Name()
		if name != "ergo.mod" && name != "go.mod" && !strings.HasSuffix(name, ".ergo") {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if name == "go.mod" {
			text = []byte(rewriteGoModReplaces(string(text), filepath.Dir(path)))
		}
		return os.WriteFile(filepath.Join(to, rel), text, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func rewriteGoModReplaces(text, dir string) string {
	lines := strings.Split(text, "\n")
	block := false
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		switch {
		case trimmed == "replace (":
			block = true
			continue
		case block && trimmed == ")":
			block = false
			continue
		case !block && !strings.HasPrefix(trimmed, "replace "):
			continue
		}
		before, after, ok := strings.Cut(raw, "=>")
		if !ok {
			continue
		}
		rest := strings.TrimLeft(after, " \t")
		lead := after[:len(after)-len(rest)]
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		target := fields[0]
		if !strings.HasPrefix(target, "./") && !strings.HasPrefix(target, "../") {
			continue
		}
		abs := filepath.Clean(filepath.Join(dir, filepath.FromSlash(target)))
		lines[i] = before + "=>" + lead + abs + rest[len(target):]
	}
	return strings.Join(lines, "\n")
}
