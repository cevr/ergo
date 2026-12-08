package main

import (
	"bytes"
	"encoding/json"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckApplyRefusesUnformattedRowWithFK7a: -check-apply refuses a row
// whose spliced to the formatter would rewrite, in an .ergo file (the
// checkout's formatter, stubbed here: no binary is built in a unit test)
// and in a .go file (go/format), and accepts a row whose to is what the
// formatter prints. A row that declares the refusal its point is not
// refused, and a from that only occurs in spacing the formatter rewrites
// is refused too, since reformatting the file would move it.
// Mutant (testdata/mutants.json): checkapply-fk7a-skipped.
func TestCheckApplyRefusesUnformattedRowWithFK7a(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// ergoStub is the test's .ergo formatter: it puts the one space the
	// formatter prints after the field's colon, so a row written without it
	// is not what the formatter would print.
	ergoStub := func(src []byte) ([]byte, error) {
		return bytes.ReplaceAll(src, []byte("{A:1}"), []byte("{A: 1}")), nil
	}
	goFormatted, err := format.Source([]byte("package sample\n\nfunc F() {\n\tx := 1\n\t_ = x\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	// G's body opens with a blank line the formatter removes: its base is
	// not formatted.
	write("src/a.ergo", "let Pair = {A: 1}\n")
	write("src/b.go", string(goFormatted))
	write("src/c.go", "package sample\n\nfunc G() {\n\tx  :=  1\n\t_ = x\n}\n")
	rows := []*Mutant{
		{Name: "ergo-unformatted-to", Origin: "test", File: "src/a.ergo", Decl: "Pair",
			From: "let Pair = {A: 1}", To: "let Pair = {A:1}", Rule: "r"},
		{Name: "go-unformatted-to", Origin: "test", File: "src/b.go", Decl: "F",
			From: "\tx := 1\n", To: "\tx:=1\n", Rule: "r"},
		{Name: "ergo-formatted-passes", Origin: "test", File: "src/a.ergo", Decl: "Pair",
			From: "let Pair = {A: 1}", To: "let Pair = {A: 2}", Rule: "r"},
		{Name: "go-formatted-passes", Origin: "test", File: "src/b.go", Decl: "F",
			From: "\tx := 1\n", To: "\tx := 2\n", Rule: "r"},
		{Name: "declared-refusal-passes", Origin: "test", File: "src/a.ergo", Decl: "Pair",
			From: "let Pair = {A: 1}", To: "let Pair = {A:1}", Rule: "r", Refused: "the diagnostic is the point"},
		{Name: "unformatted-base-from", Origin: "test", File: "src/c.go", Decl: "G",
			From: "\tx  :=  1", To: "\tx  :=  2", Rule: "r"},
	}
	data, err := json.Marshal(Ledger{Mutants: rows})
	if err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(root, "src", "testdata", "mutants.json")
	write("src/testdata/mutants.json", string(data))

	format := formatters{Ergo: ergoStub}
	for _, c := range []struct {
		name         string
		refused      bool
		wantInReason string
	}{
		{"ergo-unformatted-to", true, "write the row's to as ergo fmt prints it"},
		{"go-unformatted-to", true, "write the row's to as gofmt prints it"},
		{"ergo-formatted-passes", false, ""},
		{"go-formatted-passes", false, ""},
		{"declared-refusal-passes", false, ""},
		{"unformatted-base-from", true, "write the row's from as gofmt prints it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := checkApply(root, []string{ledger}, func(name string) bool { return name == c.name }, format, &out, &errOut)
			if !c.refused {
				if code != 0 || !strings.Contains(out.String(), "check-apply: 0 rows do not apply") {
					t.Fatalf("a row the formatter accepts: exit %d, want 0:\n%s", code, out.String())
				}
				return
			}
			if code != 1 {
				t.Fatalf("a row the formatter would rewrite: exit %d, want 1:\n%s", code, out.String())
			}
			line := out.String()
			if !strings.Contains(line, c.name) || !strings.Contains(line, c.wantInReason) {
				t.Errorf("the refusal does not name the row %q and its reason %q:\n%s", c.name, c.wantInReason, line)
			}
		})
	}
}
