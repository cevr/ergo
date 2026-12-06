package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommandsOfAnUncheckedProgramPrintItsDiagnostic: a map line whose
// mapper package is in a module the go.mod beside ergo.mod does not require
// makes `ergo check`, `ergo build` and `ergo test` print the one S104 in
// ergo.mod at the mapper name, naming the require and replace lines to add,
// and exit 1. `ergo test` read the nil root package of that unchecked
// program and panicked before the diagnostic existed.
//
// It builds Go because the panic and the exit status belong to the CLI
// process: only the binary shows that each command refuses the program with
// the diagnostic instead of dereferencing a package that did not check.
func TestCommandsOfAnUncheckedProgramPrintItsDiagnostic(t *testing.T) {
	needsBuild(t)
	binary := buildTestCLI(t)
	root := physicalTempDir(t)
	app := filepath.Join(root, "app")
	smokeWrite(t, filepath.Join(root, "mapper"), "ergo.mod", "module example.com/mapper\n")
	smokeWrite(t, filepath.Join(root, "mapper"), "mapper.ergo", `import content

func MapQuery(input content.ContentInput) content.MappedErgo {
	content.MappedErgo{Source: "type Row string\n", Spans: content.SourceSpanMap{Entries: []content.SpanMapping{}}, Diags: []content.MapperDiag{}, Digest: []byte{}}
}
`)
	const mapLine = "map queries/*.sql example.com/mapper.MapQuery"
	smokeWrite(t, app, "ergo.mod", "module app\n"+mapLine+"\n")
	smokeWrite(t, app, "go.mod", "module app\n\ngo 1.27\n\ntoolchain go1.27.4\n")
	smokeWrite(t, app, "queries/users.sql", "SELECT 1;\n")
	smokeWrite(t, app, "main.ergo", "import ./queries/users.sql\n\nfunc main() {}\n")

	where := fmt.Sprintf("ergo.mod:2:%d:", strings.Index(mapLine, "example.com/mapper.MapQuery")+1)
	for _, command := range []string{"check", "build", "test"} {
		stdout, stderr, code := runSmokeCLI(t, binary, app, "", command, ".")
		out := string(stdout) + string(stderr)
		if code != 1 {
			t.Fatalf("ergo %s: exit %d, want 1\nstdout: %s\nstderr: %s", command, code, stdout, stderr)
		}
		if strings.Contains(out, "panic:") || strings.Contains(out, "nil pointer") {
			t.Fatalf("ergo %s panicked:\n%s", command, out)
		}
		// build and check print the check envelope, whose JSON writes =>
		// as \u003e; the text report of test carries it plain.
		for _, want := range []string{"example.com/mapper", "require MODULE v0.0.0", "replace MODULE "} {
			if !strings.Contains(out, want) {
				t.Fatalf("ergo %s output lacks %q:\nstdout: %s\nstderr: %s", command, want, stdout, stderr)
			}
		}
		if command == "test" && (!strings.Contains(out, where) || !strings.Contains(out, "replace MODULE => DIR")) {
			t.Fatalf("ergo test output lacks the mapper's position %q or the replace line:\n%s", where, out)
		}
	}
}
