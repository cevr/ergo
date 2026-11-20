package check

import (
	"fmt"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/syntax"
)

// TestLawPlacement pins S115's text and position (diagnostics.md, S115;
// types.md, Laws 15), each row a package of named files. Mutants
// (testdata/mutants.json): lawloc-subject-drops-call (a dot-called
// function is no subject, so the placed row reports), lawloc-any-file
// (the file check accepts every file, so the misplaced rows pass) and
// lawloc-helper-is-subject (a helper pins the law to its own file) and
// lawloc-reports-over-errors (S115 beside another diagnostic),
// lawloc-nothing-misplaced (a law naming nothing of its package reports)
// and lawloc-dependency-reported (a required module's package reports). It
// checks through check, as every package is checked; a row marked dep
// checks as a required module's package does (ModuleImporter).
func TestLawPlacement(t *testing.T) {
	ints := "type Ints []int\n\nfunc New(n int) Ints { Ints{n} }\n"
	sum := "func Sum(xs Ints) int {\n\tlet mut s = 0\n\tfor x in xs {\n\t\ts = s + x\n\t}\n\ts\n}\n"
	for _, row := range []struct {
		name  string
		files [][2]string
		dep   bool
		want  string
	}{
		{
			// The law names Ints (a.ergo) by its parameter and Sum (b.ergo)
			// only by a dot call: b.ergo holds a subject.
			name:  "placed by a dot call",
			files: [][2]string{{"a.ergo", ints}, {"b.ergo", sum + "\nlaw SumOfOne(n int) { New(n).Sum() == n }\n"}},
		},
		{
			name:  "misplaced",
			files: [][2]string{{"a.ergo", ints}, {"b.ergo", sum}, {"laws.ergo", "law SumOfOne(xs Ints) { xs.Sum() == xs.Sum() }\n"}},
			want:  `laws.ergo:1:5+8 S115 law SumOfOne is about Ints (a.ergo) and Sum (b.ergo); state it in one of those files`,
		},
		{
			// A helper beside the law is no subject: what it names is.
			name:  "helper",
			files: [][2]string{{"a.ergo", ints + sum}, {"laws.ergo", "law SumOfOne(n int) { one(n) == n }\n\nfunc one(n int) int { New(n).Sum() }\n"}},
			want:  `laws.ergo:1:5+8 S115 law SumOfOne is about Sum (a.ergo); state it in that file`,
		},
		{
			// It names nothing of its package: not misplaced.
			name:  "nothing",
			files: [][2]string{{"a.ergo", ints}, {"b.ergo", "law AddCommutes(a int, b int) { a + b == b + a }\n"}},
		},
		{
			// The misplaced row in a required module's package: its user
			// cannot edit it, so no S115.
			name:  "in a dependency",
			files: [][2]string{{"a.ergo", ints}, {"b.ergo", sum}, {"laws.ergo", "law SumOfOne(xs Ints) { xs.Sum() == xs.Sum() }\n"}},
			dep:   true,
		},
		{
			// Another diagnostic first: no S115 beside it, though the law is
			// about Ints (a.ergo).
			name:  "over an error",
			files: [][2]string{{"a.ergo", ints}, {"b.ergo", "law LenIsLen(xs Ints) { len(xs) == len(xs) }\n\nfunc bad() int { \"s\" }\n"}},
			want:  `b.ergo:3:18+3 S108 a string literal takes only a string type, not int`,
		},
	} {
		var files []*syntax.File
		for _, nf := range row.files {
			f, err := syntax.Parse(nf[1])
			if err != nil {
				t.Fatalf("%s: %s: %v", row.name, nf[0], err)
			}
			f.Name = nf[0]
			files = append(files, f)
		}
		var imp Importer
		if row.dep {
			imp = ModuleImporter(moduleStub{})
		}
		_, ds := check("main", files, imp, nil, Options{})
		var got []string
		for _, d := range ds {
			got = append(got, fmt.Sprintf("%s:%d:%d+%d %s %s", files[d.File].Name, d.Line, d.Column, d.Length, d.Code, d.Message))
		}
		if strings.Join(got, "\n") != row.want {
			t.Errorf("%s:\n\tgot  %s\n\twant %s", row.name, strings.Join(got, "\n\t     "), row.want)
		}
	}
}

// moduleStub is the importer a required module's package is checked with
// in TestLawPlacement: std, no Go bindings, no embedded files.
type moduleStub struct{}

func (moduleStub) Import(path string) (*Package, error) { return Std.Import(path) }
func (moduleStub) GoBindings() *GoBindings              { return NewGoBindings(nil) }
func (moduleStub) ResolveEmbed(*syntax.File, string, bool) ([]EmbedFile, error) {
	return nil, fmt.Errorf("no embedded files")
}
