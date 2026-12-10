package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// assetFixMapperSource compiles one SQL query asset against a schema
// companion into a FindUser function, the file asset mapper the repro
// module's ergo.mod names.
const assetFixMapperSource = `import content
import strings

// MapQuery compiles one SQL query asset against schema companion tables.
func MapQuery(input content.ContentInput) content.MappedErgo {
	let sql = input.Bytes.Text()
	if input.Companions.Len() == 0 {
		return content.MappedErgo{
			Source: "",
			Spans:  content.SourceSpanMap{Entries: []content.SpanMapping{}},
			Diags:  []content.MapperDiag{content.ErrorDiag(uint32(0), uint32(input.Bytes.Len()), "SQL001", "missing schema companion", "configure schema/*.sql in ergo.mod")},
			Digest: []byte{},
		}
	}
	let schemaText = input.Companions[0].Bytes.Text()
	if strings.Contains(sql, "bogus_col") {
		let idx = strings.Index(sql, "bogus_col")
		return content.MappedErgo{
			Source: "",
			Spans:  content.SourceSpanMap{Entries: []content.SpanMapping{}},
			Diags:  []content.MapperDiag{content.ErrorDiag(uint32(idx), uint32(idx+9), "SQL404", "column bogus_col does not exist in schema", "check "+input.Companions[0].Path)},
			Digest: []byte{},
		}
	}
	if strings.Contains(schemaText, "BROKEN_SCHEMA") {
		let idx = strings.Index(schemaText, "BROKEN_SCHEMA")
		return content.MappedErgo{
			Source: "",
			Spans:  content.SourceSpanMap{Entries: []content.SpanMapping{}},
			Diags: []content.MapperDiag{
				{
					Severity:  content.Error,
					Companion: Some[uint32]{Value: uint32(0)},
					Span:      content.NewSpan(uint32(idx), uint32(idx+13)),
					Code:      "SQL500",
					Message:   "invalid schema token BROKEN_SCHEMA",
					Hint:      "use CREATE TABLE",
				},
			},
			Digest: []byte{},
		}
	}
	let mut b = strings.NewBuilder()
	let typName = "UserRow"
	let prefix = "// " + typName + " holds queried user columns.\ntype " + typName + " { "
	b.WriteString(prefix)
	let gs = uint32(b.Len())
	b.WriteString("ID int, Name string")
	let ge = uint32(b.Len())
	b.WriteString(" }\n\n")
	b.WriteString("// FindUser executes query mapped from " + input.Target + ".\n")
	b.WriteString("func FindUser(id int) " + typName + " {\n\t" + typName + "{ID: id, Name: \"ada\"}\n}\n")
	let src = b.String()
	let spans = []content.SpanMapping{
		{
			Generated: content.NewSpan(gs, ge),
			Companion: Some[uint32]{Value: uint32(0)},
			Source:    content.NewSpan(uint32(0), uint32(schemaText.Len())),
			Label:     "columns",
		},
	}
	content.MappedErgo{
		Source: src,
		Spans:  content.SourceSpanMap{Entries: spans},
		Diags:  []content.MapperDiag{},
		Digest: []byte{},
	}
}
`

// TestFixPassesAFileAssetImport is the smallest repro of a fixed bug: ergo
// fix read the source a file asset's mapper generated, under the asset's
// path with ".ergo" appended, as a source file on disk, and the whole run
// ended with "open queries/users.sql.ergo: no such file or directory"
// before its later passes ran. The module holds the asset import beside one
// known fix (mid's missing fails row); the run reports that fix and no open
// error.
func TestFixPassesAFileAssetImport(t *testing.T) {
	// The command installs the embedded std before its first check
	// (cmd/ergo/main.go); a test process runs no main, so it does here.
	stage0front.UseEmbeddedStd(true)
	dir := t.TempDir()
	files := map[string]string{
		"ergo.mod":            "module app\nmap queries/*.sql app/sqlmap.MapQuery schema/*.sql\n",
		"sqlmap/sqlmap.ergo":  assetFixMapperSource,
		"schema/01_users.sql": "CREATE TABLE users (id INT, name TEXT);\n",
		"queries/users.sql":   "SELECT id, name FROM users WHERE id = $1;\n",
		"lib/lib.ergo":        "type LE {}\n\nfunc Get() int fails LE {\n\t0\n}\n",
		"mid/mid.ergo":        "import app/lib\n\nfunc Mid() int {\n\tlet v = try lib.Get()\n\tv\n}\n",
		"main.ergo":           "import ./queries/users.sql\nimport app/lib\nimport app/mid\n\nfunc main() fails lib.LE {\n\tlet u = users.FindUser(7)\n\tlet _ = u.Name\n\tlet _ = try mid.Mid()\n}\n",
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
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	out := filepath.Join(t.TempDir(), "stdout")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = f
	runErr := command([]string{"fix", "--check", dir})
	os.Stdout = old
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	mid := filepath.Join(dir, "mid", "mid.ergo")
	if !strings.Contains(text, mid+": func Mid() int fails lib.LE") {
		t.Fatalf("the run must report the module's known fix %s: func Mid() int fails lib.LE, got output:\n%s", mid, text)
	}
	var status exitStatusError
	if !errors.As(runErr, &status) || status.code != 1 || status.message != "fix: signatures would change" {
		t.Fatalf("fix --check of the module with one fix = %v, want exit status 1, fix: signatures would change", runErr)
	}
	if strings.Contains(text, "no such file or directory") || runErr != nil && strings.Contains(runErr.Error(), "no such file or directory") {
		t.Fatalf("the run read a file asset's generated source as a source file:\n%s", text)
	}
}
