package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

// TestUnknownTargetRefused checks that an unknown target exits 2 (typed refusal,
// never mistaken for exit 1 "unchanged"). Catches mutant
// land-input-gate-changed-unknown-target-ok in scripts/land/testdata/mutants.json.
func TestUnknownTargetRefused(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"-base", "HEAD", "-dir", repoRoot(t), "bogus"}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("unknown target exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
}

// TestMatchesClosureHandlesDeletedAndTestGoFiles checks that a deleted .go/.s
// file or a _test.go generator file in a closure package directory still
// matches the closure while non-Go files in that directory do not. Catches
// mutant land-input-gate-changed-no-deleted-go in scripts/land/testdata/mutants.json.
func TestMatchesClosureHandlesDeletedAndTestGoFiles(t *testing.T) {
	files := map[string]bool{
		"runtime/v1/files.go": true,
	}
	dirs := map[string]bool{
		"runtime/v1": true,
	}
	got := matchesClosure([]string{
		"runtime/v1/deleted_old.go",
		"runtime/v1/files_gen_test.go",
		"runtime/v1/README.md",
		"docs/unrelated.md",
	}, files, dirs, nil)
	want := []string{
		"runtime/v1/deleted_old.go",
		"runtime/v1/files_gen_test.go",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("matchesClosure = %v, want %v", got, want)
	}
}

// TestLinkedTargetReadsTheGeneratorsInputs checks that the linked target is
// the linked generator's own input list: an existing C source under
// compiler/nativert (a folder go list cannot see), a new .ergo or C source in
// a linked module, a new or deleted .go file in the generator's Go closure,
// one of the linked packages the generator imports and go.mod match; a docs
// change and an unrelated .ergo do not. Catches mutant
// land-mode-derived-ignores-c-sources in scripts/land/testdata/mutants.json.
func TestLinkedTargetReadsTheGeneratorsInputs(t *testing.T) {
	spec := targets["linked"]
	if spec.match == nil {
		t.Fatal("the linked target has no match")
	}
	match, err := spec.match(repoRoot(t))
	if err != nil {
		t.Fatalf("linked match: %v", err)
	}
	var got []string
	for _, rel := range []string{
		"compiler/nativert/ergo_die.c",
		"compiler/nativert/dry-probe.c",
		"compiler/dry-probe.ergo",
		"internal/stage0/check/dry_probe.go",
		"internal/stage0/check/gone.go",
		"go.mod",
		"internal/linked/compiler/compiler.go",
		"docs/unrelated.md",
		"examples/dry/main.ergo",
	} {
		if match(rel) {
			got = append(got, rel)
		}
	}
	want := []string{
		"compiler/nativert/ergo_die.c",
		"compiler/nativert/dry-probe.c",
		"compiler/dry-probe.ergo",
		"internal/stage0/check/dry_probe.go",
		"internal/stage0/check/gone.go",
		"go.mod",
		"internal/linked/compiler/compiler.go",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("linked target matched %v, want %v", got, want)
	}
}

// TestASyntaxEditIsAnInputOfBothGenerators checks that an edit of an Ergo
// package the linked parser is made from is an input of the body table and of
// the std snapshot while internal/linked is not made again yet: on this tree,
// and through run on a small repository whose compiler/api reaches
// compiler/syntax by way of compiler/format. compiler/nb2, which compiler/api
// does not reach, is no input, and an import that names no folder exits 2,
// never 1. It is a Go test because its subject is this Go command. Catches
// the mutants land-changed-linked-ergo-* in scripts/land/testdata/mutants.json.
func TestASyntaxEditIsAnInputOfBothGenerators(t *testing.T) {
	both := []string{"bodies", "stdsnap"}
	root := repoRoot(t)
	for _, target := range both {
		files, dirs, err := goListClosure(root, targets[target].pkgs)
		if err != nil {
			t.Fatalf("%s goListClosure: %v", target, err)
		}
		ergo, err := linkedErgoMatch(root, dirs)
		if err != nil {
			t.Fatalf("%s linkedErgoMatch: %v", target, err)
		}
		got := matchesClosure([]string{
			"compiler/api/dump.ergo",
			"compiler/nb2/x.ergo",
			"compiler/syntax/README.md",
			"compiler/syntax/gone.ergo",
			"compiler/syntax/parse.ergo",
		}, files, dirs, ergo)
		want := []string{"compiler/api/dump.ergo", "compiler/syntax/gone.ergo", "compiler/syntax/parse.ergo"}
		if !slices.Equal(got, want) {
			t.Errorf("%s matched %v, want %v", target, got, want)
		}
	}

	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		args = append([]string{"--no-optional-locks", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// commit writes the files, name and text by turns, and is their commit.
	commit := func(files ...string) string {
		t.Helper()
		for i := 0; i < len(files); i += 2 {
			p := filepath.Join(dir, filepath.FromSlash(files[i]))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "-A")
		git("commit", "-q", "-m", "edit")
		return git("rev-parse", "HEAD")
	}
	check := func(base string, code int, says string) {
		t.Helper()
		for _, target := range both {
			var out, errBuf bytes.Buffer
			got := run([]string{"-base", base, "-dir", dir, target}, &out, &errBuf)
			if got != code || !strings.Contains(out.String()+errBuf.String(), says) {
				t.Errorf("%s exited %d and said %q %q, want exit %d and %q", target, got, out.String(), errBuf.String(), code, says)
			}
		}
	}
	const parser = "import _ \"github.com/cevr/ergo/internal/linked/compiler\"\n"
	git("init", "-q")
	at := commit(
		"go.mod", "module github.com/cevr/ergo\n\ngo 1.24\n",
		"internal/linked/compiler/compiler.go", "package compiler\n",
		"internal/stage0/syntax/decode.go", "package syntax\n\n"+parser,
		"internal/stage0front/front.go", "package stage0front\n\n"+parser,
		"std/strings/strings.ergo", "",
		"compiler/ergo.mod", "module compiler\n",
		"compiler/api/api.ergo", "/* Package\napi */\nimport go gobits math/bits\nimport layout compiler/format // the layout\nimport strings\n\nfunc A() {}\n",
		"compiler/format/format.ergo", "import compiler/syntax\n",
		"compiler/syntax/scan.ergo", "",
		"compiler/nb2/nb2.ergo", "",
	)
	next := commit("compiler/syntax/scan.ergo", "// edited\n")
	check(at, 0, "compiler/syntax/scan.ergo\n")
	at, next = next, commit("compiler/nb2/nb2.ergo", "// edited\n")
	check(at, 1, "")
	at = next
	commit("compiler/nb2/nb2.ergo", "", "compiler/format/format.ergo", "import compiler/gone\n")
	check(at, 2, "compiler/format/format.ergo: import compiler/gone names no folder")
}

// TestGoListClosures verifies that goListClosure computes each target's Go
// package closure from go list -deps (including exportgen's parsed packages
// and transitive deps) while excluding unrelated top-level directories. Catches
// mutant land-input-gate-changed-no-golist in scripts/land/testdata/mutants.json.
func TestGoListClosures(t *testing.T) {
	root := repoRoot(t)
	bodiesFiles, bodiesDirs, err := goListClosure(root, targets["bodies"].pkgs)
	if err != nil {
		t.Fatalf("bodies goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/exportgen", "internal/stage0/check", "internal/stage0/syntax", "runtime/v1"} {
		if !bodiesDirs[wantDir] {
			t.Errorf("bodies closure missing dir %s", wantDir)
		}
	}
	if !bodiesFiles["scripts/exportgen/main.go"] {
		t.Errorf("bodies closure missing scripts/exportgen/main.go")
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo", "compiler/nb2/x.ergo"}, bodiesFiles, bodiesDirs, targets["bodies"].extra)) != 0 {
		t.Errorf("bodies closure falsely matched docs/modules/compiler")
	}

	stdFiles, stdDirs, err := goListClosure(root, targets["stdsnap"].pkgs)
	if err != nil {
		t.Fatalf("stdsnap goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/stdlaws", "internal/stage0front"} {
		if !stdDirs[wantDir] {
			t.Errorf("stdsnap closure missing dir %s", wantDir)
		}
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo", "compiler/nb2/x.ergo"}, stdFiles, stdDirs, targets["stdsnap"].extra)) != 0 {
		t.Errorf("stdsnap closure falsely matched docs/modules/compiler")
	}

	dodFiles, dodDirs, err := goListClosure(root, targets["dodfloor"].pkgs)
	if err != nil {
		t.Fatalf("dodfloor goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/dodfloor", "scripts/dodfloor/static"} {
		if !dodDirs[wantDir] {
			t.Errorf("dodfloor closure missing dir %s", wantDir)
		}
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo"}, dodFiles, dodDirs, targets["dodfloor"].extra)) != 0 {
		t.Errorf("dodfloor closure falsely matched docs/modules")
	}
	if len(matchesClosure([]string{"compiler/nb2/x.ergo"}, dodFiles, dodDirs, targets["dodfloor"].extra)) != 1 {
		t.Errorf("dodfloor closure missed compiler/nb2/x.ergo")
	}
}
