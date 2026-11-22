package stdlib_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"ergo.local/prototype/internal/sketch/check"
)

// recordFieldsFile lists, one line each, every exported std record that a
// program may build with a literal (all its fields exported; types.md,
// Zero values 6) and its fields in declaration order: "pkg.Type F1 F2 …".
const recordFieldsFile = "testdata/std-record-fields.txt"

// TestStdRecordFieldsAreListed: a field added to an exported std record
// that programs build with a literal breaks every such literal (types.md,
// Zero values 2: a literal names every field). So each such record's
// fields are listed in testdata/std-record-fields.txt, and a tip that adds
// one adds it to the record's line; the message says what else it owes:
// a constructor that sets the field (as http.NewRequest sets RawPath),
// which callers update, and the repository's literals moved to it. A new
// record, a removed one and a removed field update the file the same way.
// ERGO_WRITE_STD_RECORD_FIELDS=1 writes the file from the head.
// Mutant only it kills (testdata/mutants.json): rf-unexported-counted.
func TestStdRecordFieldsAreListed(t *testing.T) {
	pkgs, _ := stdSurface(t)
	have := literalRecords(pkgs)
	if os.Getenv("ERGO_WRITE_STD_RECORD_FIELDS") == "1" {
		if err := os.WriteFile(recordFieldsFile, []byte(recordFieldsText(have)), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(recordFieldsFile)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := parseRecordFields(string(data))
	if err != nil {
		t.Fatalf("%s: %v", recordFieldsFile, err)
	}
	if problems := recordFieldProblems(listed, have); len(problems) > 0 {
		t.Errorf("%s (%s):\n%s", recordFieldsFile, filepath.Base(recordFieldsFile), strings.Join(problems, "\n"))
	}
}

// TestRecordFieldProblemsNameTheAddedField: the guard's message for a
// field added to a listed record names the record and the field, and the
// work the author owes (the smallest repro of the RawPath break: http's
// Request gained RawPath and broke literals in other repositories).
// Mutant only it kills (testdata/mutants.json): rf-added-field-passes.
func TestRecordFieldProblemsNameTheAddedField(t *testing.T) {
	listed := map[string][]string{"http.Request": {"Method", "Path"}}
	have := map[string][]string{"http.Request": {"Method", "Path", "RawPath"}}
	got := strings.Join(recordFieldProblems(listed, have), "\n")
	for _, want := range []string{"http.Request gained RawPath", "constructor", "std-record-fields.txt"} {
		if !strings.Contains(got, want) {
			t.Errorf("message %q lacks %q", got, want)
		}
	}
	if p := recordFieldProblems(have, have); len(p) != 0 {
		t.Errorf("no change gives %v", p)
	}
}

// literalRecords are the exported records of pkgs whose fields are all
// exported, by "pkg.Type", with their fields in order.
func literalRecords(pkgs []*check.Package) map[string][]string {
	out := map[string][]string{}
	for _, p := range pkgs {
		for _, tn := range p.Types {
			n, ok := tn.Type.(*check.Named)
			if !ok || !exported(tn.Name) {
				continue
			}
			s, ok := n.Underlying().(*check.Struct)
			if !ok || len(s.Fields) == 0 {
				continue
			}
			var fields []string
			for _, f := range s.Fields {
				fields = append(fields, f.Name)
			}
			if !slices.ContainsFunc(fields, func(f string) bool { return !exported(f) }) {
				out[p.Path+"."+tn.Name] = fields
			}
		}
	}
	return out
}

func exported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

func recordFieldsText(have map[string][]string) string {
	var b strings.Builder
	for _, k := range sortedNames(have) {
		fmt.Fprintf(&b, "%s %s\n", k, strings.Join(have[k], " "))
	}
	return b.String()
}

func parseRecordFields(text string) (map[string][]string, error) {
	out := map[string][]string{}
	for i, line := range strings.Split(text, "\n") {
		w := strings.Fields(line)
		if len(w) == 0 {
			continue
		}
		if _, dup := out[w[0]]; dup {
			return nil, fmt.Errorf("line %d: %s listed twice", i+1, w[0])
		}
		out[w[0]] = w[1:]
	}
	return out, nil
}

// recordFieldProblems compares the listed fields with the head's.
func recordFieldProblems(listed, have map[string][]string) []string {
	var out []string
	for _, k := range sortedNames(have) {
		old, ok := listed[k]
		if !ok {
			out = append(out, fmt.Sprintf("%s is a new record that programs build with a literal: add its line %q", k, k+" "+strings.Join(have[k], " ")))
			continue
		}
		for _, f := range have[k] {
			if !slices.Contains(old, f) {
				out = append(out, fmt.Sprintf("%s gained %s: every literal of %s outside std stops checking (types.md, Zero values 2). Give its package a constructor that sets %s, which a caller updates (%s{..New(…), …}), move the repository's literals of %s to it, then add %s to its line in std-record-fields.txt", k, f, k, f, k, k, f))
			}
		}
		if len(old) == len(have[k]) && !slices.Equal(old, have[k]) && sameSet(old, have[k]) {
			out = append(out, fmt.Sprintf("%s's fields moved: its line lists %v, the head %v", k, old, have[k]))
		}
		for _, f := range old {
			if !slices.Contains(have[k], f) {
				out = append(out, fmt.Sprintf("%s lost %s: every program that names it stops checking; drop it from its line", k, f))
			}
		}
	}
	for _, k := range sortedNames(listed) {
		if _, ok := have[k]; !ok {
			out = append(out, fmt.Sprintf("%s is listed but is no longer a record programs build with a literal: drop its line", k))
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}
	return true
}

func sortedNames(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
