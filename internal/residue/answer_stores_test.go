package residue_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// answerStoreCall is a call that opens a store of kept answers or reads a
// kept result: the verdict store (lawcache), the warm answers and the
// test result cache.
var answerStoreCall = regexp.MustCompile(`lawcache\.(Open|Memory)\(|WarmLookup\(|[cC]ache\.Result\(`)

// TestAnswerStoresHaveARow is the guard of docs/testing.md's table, "Every
// store an answer can come from" (AFFECTED-BY-DEFAULT r6): every Go file
// outside the tests that opens a store of kept answers or reads a kept
// result is named in that table, so a new store gets a row, its key and
// what --fresh does with it, before it can answer a request.
func TestAnswerStoresHaveARow(t *testing.T) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	doc, err := os.ReadFile(filepath.Join(repo, "docs", "testing.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(doc), "### Every store an answer can come from")
	if !ok {
		t.Fatal(`docs/testing.md has no section "Every store an answer can come from"`)
	}
	table, _, _ = strings.Cut(table, "\n## ")
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", "*.go")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	found := 0
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name == "" || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "internal/linked/") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			continue
		}
		if !answerStoreCall.Match(src) {
			continue
		}
		found++
		if !strings.Contains(table, "`"+name+"`") {
			t.Errorf("%s opens a store of kept answers or reads a kept result, and docs/testing.md's table of stores names no row for it: add its store, key and what --fresh does", name)
		}
	}
	if found == 0 {
		t.Error("no store call found: the guard's pattern no longer matches the code")
	}
}
