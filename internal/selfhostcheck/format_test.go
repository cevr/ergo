package selfhostcheck

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	linked "ergo.local/prototype/internal/linked/compiler"

	"ergo.local/prototype/internal/sketch/sketchtest"
	"ergo.local/prototype/internal/sketch/syntax"
)

// runMode answers every case in process: in mode "laws" a case is a
// source, and its answer the verdict of compiler/api's Laws, which parses
// the source and the Ergo formatter's text in Ergo; in mode "steps" a
// command list and a limit, and its answer compiler/api's Steps.
func runMode(t *testing.T, mode string, cases [][]string) [][]string {
	t.Helper()
	ctx := context.Background()
	out := make([][]string, len(cases))
	for i, c := range cases {
		switch mode {
		case "laws":
			v, err := linked.Laws(ctx, c[0])
			out[i] = []string{ergoAnswer(v, err)}
		case "steps":
			limit, err := strconv.Atoi(c[1])
			if err != nil {
				t.Fatal(err)
			}
			v, err := linked.Steps(ctx, c[0], limit)
			out[i] = []string{ergoAnswer(v, err)}
		default:
			t.Fatalf("unknown mode %q", mode)
		}
	}
	return out
}

// selfhostSeed is the seed of the generated inputs; the default is
// deterministic.
func selfhostSeed(t *testing.T) uint64 {
	t.Helper()
	s := os.Getenv(seedVariable)
	if s == "" {
		return 1
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		t.Fatalf("%s=%q: %v", seedVariable, s, err)
	}
	return n
}

// formatInputs is the input domain of TestFormatAgreesWithSeed (the
// laws' is compiler/format/formattest's, TP-PROP): the repository's sources and their edits
// (sourceInputs), the superseded corpus, the formatter's fuzz seeds and
// generated grammar inputs with their perturbations and edits.
func formatInputs(t *testing.T, seed uint64) []sketchtest.Input {
	t.Helper()
	inputs := sourceInputs(t, seed)
	_, superseded, err := sketchtest.Corpus()
	if err != nil {
		t.Fatal(err)
	}
	inputs = append(inputs, superseded...)
	inputs = append(inputs, fuzzSeeds(t)...)
	inputs = append(inputs, formatterRows(t)...)
	inputs = append(inputs, alignInputs()...)
	r := rand.New(rand.NewPCG(seed, 0x6f72))
	for i := range generatedInputs {
		src := generate(r)
		name := "generated/" + strconv.Itoa(i)
		inputs = append(inputs, sketchtest.Input{Name: name, Src: src})
		if p, ok := sketchtest.Perturb(src, seed+uint64(i)); ok {
			inputs = append(inputs, sketchtest.Input{Name: name + "/perturbed", Src: p})
		}
		inputs = append(inputs, sketchtest.Input{Name: name + "/edited", Src: edit(r, src)})
	}
	return inputs
}

// generatedInputs is the number of generated grammar inputs per seed.
const generatedInputs = 400

// fuzzSeeds are the formatter's checked-in fuzz inputs.
func fuzzSeeds(t *testing.T) []sketchtest.Input {
	t.Helper()
	dir := filepath.Join(repoRoot(), "internal", "hostsyntax", "testdata", "fuzz", "FuzzFormat")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []sketchtest.Input
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if q, ok := strings.CutPrefix(line, "string("); ok {
				s, err := strconv.Unquote(strings.TrimSuffix(q, ")"))
				if err != nil {
					t.Fatalf("fuzz seed %s: %v", e.Name(), err)
				}
				out = append(out, sketchtest.Input{Name: "fuzz/" + e.Name(), Src: s})
			}
		}
	}
	return out
}

// formatterRows are the string literals of the formatter's own tests
// (internal/hostsyntax, where the Go formatter's tests moved at S1c): its
// regression rows reach layout branches (a space before a comma, a comment
// between clauses, a one-line body) that well-formatted programs never
// take.
func formatterRows(t *testing.T) []sketchtest.Input {
	t.Helper()
	dir := filepath.Join(repoRoot(), "internal", "hostsyntax")
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	var out []sketchtest.Input
	fset := token.NewFileSet()
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || s == "" {
				return true
			}
			out = append(out, sketchtest.Input{Name: "rows/" + filepath.Base(file) + ":" + strconv.Itoa(fset.Position(lit.Pos()).Line), Src: s})
			return true
		})
	}
	if len(out) == 0 {
		t.Fatalf("no string literals in %s", dir)
	}
	return out
}

// checkFamiliesReached fails when a node type of the parser (a type of
// package syntax with a Pos method) occurs in no parsed input, so a new
// construct cannot go untested.
func checkFamiliesReached(t *testing.T, inputs []sketchtest.Input) {
	t.Helper()
	want := syntaxFamilies(t)
	seen := map[string]bool{}
	for _, in := range inputs {
		f, err := syntax.Parse(in.Src)
		if err != nil {
			var se *syntax.Error
			if !errors.As(err, &se) {
				t.Fatalf("input %s: %v", in.Name, err)
			}
			continue
		}
		reachTypes(reflect.ValueOf(f), seen)
	}
	var missing []string
	for name := range want {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("no input reaches the syntax node types %s: add them to generate_test.go", strings.Join(missing, ", "))
	}
}

// syntaxFamilies reads the parser's node types from its source: every type
// with a Pos method.
func syntaxFamilies(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join(repoRoot(), "internal", "sketch", "syntax")
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv == nil || fd.Name.Name != "Pos" {
					continue
				}
				if star, ok := fd.Recv.List[0].Type.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok {
						out[id.Name] = true
					}
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no node types found in the syntax package")
	}
	return out
}

// reachTypes records the struct type of every node reached from v.
func reachTypes(v reflect.Value, seen map[string]bool) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.Kind() == reflect.Pointer && v.Elem().Kind() == reflect.Struct {
			seen[v.Elem().Type().Name()] = true
		}
		reachTypes(v.Elem(), seen)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				reachTypes(v.Field(i), seen)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			reachTypes(v.Index(i), seen)
		}
	}
}
