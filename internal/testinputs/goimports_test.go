package testinputs

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// goImportCovered maps each test package that compiles Effra sources with
// repository `import go` packages to the goImports its TestMain passes to
// Run. The compiler loads those packages in a go subprocess of its own, out
// of the guard's sight, so Run must name them.
var goImportCovered = map[string]string{
	"cmd/ef":            "examples/",
	"internal/compiler": "examples/",
}

// repositoryGoImport matches an `import go` of a package in this module.
var repositoryGoImport = regexp.MustCompile(`import go [A-Za-z_][A-Za-z0-9_]* "effra\.local/prototype/([^"]+)"`)

// TestGoImportsAreDeclared fails when an Effra source or a Go test imports a
// repository Go package through `import go` that no TestMain declares: a Go
// test outside the packages in goImportCovered, an imported package outside
// the pattern its package declares, or an .ef source outside examples/,
// which only the covered packages compile.
func TestGoImportsAreDeclared(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	Reads(t, root)
	for pkg, pattern := range goImportCovered {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pkg), "main_test.go"))
		if err != nil || !strings.Contains(string(source), `"./`+pattern+`..."`) {
			t.Errorf("%s/main_test.go must pass \"./%s...\" to testinputs.Run (%v)", pkg, pattern, err)
		}
	}
	output, err := Command(t, root, "git", "grep", "-n", "-E", `import go [A-Za-z_][A-Za-z0-9_]* "effra\.local/prototype/`, "--", "*.ef", "*_test.go", ":!docs", ":!internal/testinputs").Output()
	if err != nil && len(output) > 0 {
		t.Fatalf("git grep: %v", err)
	}
	found := 0
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue
		}
		file, _, _ := strings.Cut(line, ":")
		for _, match := range repositoryGoImport.FindAllStringSubmatch(line, -1) {
			found++
			imported := match[1] + "/"
			switch {
			case strings.HasSuffix(file, "_test.go"):
				pattern, ok := goImportCovered[filepath.ToSlash(filepath.Dir(file))]
				if !ok || !strings.HasPrefix(imported, pattern) {
					t.Errorf("%s imports go package %s; declare it to testinputs.Run in its package's TestMain and in goImportCovered", line, match[1])
				}
			case !strings.HasPrefix(file, "examples/") || !strings.HasPrefix(imported, "examples/"):
				t.Errorf("%s imports go package %s outside the examples/ the compiler tests declare to testinputs.Run", line, match[1])
			}
		}
	}
	// The covered packages import examples today; finding none means the
	// search broke, not that nothing needs declaring.
	if found == 0 {
		t.Fatal("git grep found no repository import go; the check cannot observe a missing declaration")
	}
}
