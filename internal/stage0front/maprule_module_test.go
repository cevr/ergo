package stage0front

import (
	"path/filepath"
	"strings"
	"testing"
)

// unrequiredMapperSrc is a mapper package of another module, minimal: the
// file asset mapper's shape, returning one generated type and no
// diagnostic.
const unrequiredMapperSrc = `import content

func MapQuery(input content.ContentInput) content.MappedErgo {
	content.MappedErgo{Source: "type Row { Name string }\n", Spans: content.SourceSpanMap{Entries: []content.SpanMapping{}}, Diags: []content.MapperDiag{}, Digest: []byte{}}
}
`

// TestMapRuleOfUnrequiredModuleIsLocated: a map line whose mapper package
// is in a module the go.mod beside ergo.mod does not require is one S104 in
// ergo.mod at the mapper name, naming the require and replace lines that
// add the module; with those lines added the program checks. It kills
// mutant front-maprule-unrequired-silent, which drops the diagnostic and
// leaves the program unchecked with none (no other asset test maps a
// package of another module).
func TestMapRuleOfUnrequiredModuleIsLocated(t *testing.T) {
	root := t.TempDir()
	app, mapper := filepath.Join(root, "app"), filepath.Join(root, "mapper")
	writeAssetTree(t, mapper, map[string]string{
		"ergo.mod":    "module example.com/mapper\n",
		"go.mod":      "module example.com/mapper\n\ngo 1.27\n\ntoolchain go1.27.4\n",
		"mapper.ergo": unrequiredMapperSrc,
	})
	const mapLine = "map queries/*.sql example.com/mapper.MapQuery"
	writeAssetTree(t, app, map[string]string{
		"ergo.mod":          "module app\n" + mapLine + "\n",
		"go.mod":            "module app\n\ngo 1.27\n\ntoolchain go1.27.4\n",
		"queries/users.sql": "SELECT 1;\n",
		"main.ergo":         "import ./queries/users.sql\n\nfunc main() {\n\tlet _ = users.Row{Name: \"ada\"}\n}\n",
	})

	a, err := CheckDir(app)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Diagnostics) != 1 {
		t.Fatalf("unrequired mapper: want 1 diagnostic, got %d: %+v", len(a.Diagnostics), a.Diagnostics)
	}
	d := a.Diagnostics[0]
	col := strings.Index(mapLine, "example.com/mapper.MapQuery") + 1
	if d.File != ModFile || d.Code != "S104" || d.Span.Line != 2 || d.Span.Column != col || d.Span.Length != len("example.com/mapper.MapQuery") {
		t.Fatalf("unrequired mapper: got %s:%d:%d (%d bytes) %s %q; want %s:2:%d (the mapper name) S104", d.File, d.Span.Line, d.Span.Column, d.Span.Length, d.Code, d.Message, ModFile, col)
	}
	for _, want := range []string{"\"example.com/mapper\"", "require MODULE v0.0.0", "replace MODULE => DIR"} {
		if !strings.Contains(d.Message, want) {
			t.Fatalf("the diagnostic does not name %q: %q", want, d.Message)
		}
	}

	writeAssetTree(t, app, map[string]string{
		"go.mod": "module app\n\ngo 1.27\n\ntoolchain go1.27.4\n\nrequire example.com/mapper v0.0.0\n\nreplace example.com/mapper => ../mapper\n",
	})
	checked, err := CheckDir(app)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked.Diagnostics) > 0 {
		t.Fatalf("with the require and replace lines: want no diagnostic, got %+v", checked.Diagnostics)
	}
}
