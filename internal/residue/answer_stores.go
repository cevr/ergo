package residue

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// answerStoreCall is a call that opens a store of kept answers or reads a
// kept result: the verdict store (lawcache), the warm answers and the
// test result cache.
var answerStoreCall = regexp.MustCompile(`lawcache\.(Open|Memory)\(|WarmLookup\(|[cC]ache\.Result\(`)

// AnswerStoresHaveARow is the guard of testdata/answer-stores.txt, "Every
// store an answer can come from" (AFFECTED-BY-DEFAULT r6): every Go file
// outside the tests that opens a store of kept answers or reads a kept
// result is named in that table, so a new store gets a row, its key and
// what --fresh does with it, before it can answer a request.
func AnswerStoresHaveARow(t TB) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	table, err := readFile("testdata/answer-stores.txt")
	if err != nil {
		t.Fatal(err)
	}
	var stores []string
	for _, name := range worktreeFiles(t, repo, "*.go") {
		if name == "" || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "internal/linked/") || strings.HasPrefix(name, Dir+"/") {
			continue
		}
		calls := perFile(t, repo, "answer-stores", name, func(src []byte) []string {
			if !bytes.Contains(src, []byte("lawcache.")) && !bytes.Contains(src, []byte("WarmLookup(")) && !bytes.Contains(src, []byte("ache.Result(")) || !answerStoreCall.Match(src) {
				return nil
			}
			return []string{name}
		})
		stores = append(stores, calls...)
	}
	if len(stores) == 0 {
		t.Error("no store call found: the guard's pattern no longer matches the code")
	}
	for _, problem := range answerStoreRowsProblems(string(table), stores) {
		t.Error(problem)
	}
}

// answerStoreRowsProblems reports each store-opening file that the answer
// store table does not name. A store with no row could answer a request
// with its store, its key and what --fresh does with it recorded nowhere.
func answerStoreRowsProblems(table string, stores []string) []string {
	var problems []string
	for _, name := range stores {
		if !strings.Contains(table, "`"+name+"`") {
			problems = append(problems, fmt.Sprintf("%s opens a store of kept answers or reads a kept result, and internal/residue/testdata/answer-stores.txt names no row for it: add its store, key and what --fresh does", name))
		}
	}
	return problems
}
