package check_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// syntaxInventory derives the node universe of the syntax package
// independently of every hand-written list (round 7 review T2): it parses
// each non-test .go file of the package with go/parser and returns every
// struct type that has both a Pos and an End method (syntax.Node), with
// its exported fields that are not positions.
func syntaxInventory(t *testing.T) map[string][]string {
	t.Helper()
	dir := filepath.Join("..", "syntax")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	structs := map[string]*ast.StructType{}
	methods := map[string]map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						if st, ok := ts.Type.(*ast.StructType); ok {
							structs[ts.Name.Name] = st
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil || len(d.Recv.List) == 0 {
					continue
				}
				rt := d.Recv.List[0].Type
				if s, ok := rt.(*ast.StarExpr); ok {
					rt = s.X
				}
				if id, ok := rt.(*ast.Ident); ok {
					if methods[id.Name] == nil {
						methods[id.Name] = map[string]bool{}
					}
					methods[id.Name][d.Name.Name] = true
				}
			}
		}
	}
	out := map[string][]string{}
	for name, st := range structs {
		if !methods[name]["Pos"] || !methods[name]["End"] {
			continue
		}
		var fields []string
		for _, f := range st.Fields.List {
			if id, ok := f.Type.(*ast.Ident); ok && id.Name == "Pos" {
				continue
			}
			for _, n := range f.Names {
				if n.IsExported() {
					fields = append(fields, n.Name)
				}
			}
		}
		out[name] = fields
	}
	if len(out) < 60 {
		t.Fatalf("found only %d node types", len(out))
	}
	return out
}

// builtFields records, for each node type in the tree v, that it occurs,
// and each exported field that holds a value in some node of that type
// (not the zero value): "Type" and "Type.Field".
func builtFields(v reflect.Value, out map[string]bool, seen map[uintptr]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || seen[v.Pointer()] {
			return
		}
		seen[v.Pointer()] = true
		builtFields(v.Elem(), out, seen)
	case reflect.Interface:
		if !v.IsNil() {
			builtFields(v.Elem(), out, seen)
		}
	case reflect.Slice:
		for i := range v.Len() {
			builtFields(v.Index(i), out, seen)
		}
	case reflect.Struct:
		ty := v.Type()
		out[ty.Name()] = true
		for i := range v.NumField() {
			f := ty.Field(i)
			if !f.IsExported() {
				continue
			}
			if !v.Field(i).IsZero() {
				out[ty.Name()+"."+f.Name] = true
			}
			builtFields(v.Field(i), out, seen)
		}
	}
}

// A nodeEntry places one node type of the syntax package: the decided
// family whose rows build it, and the stage that rules it when no 196a
// check reads it (the S109 of every row that builds it names the stage).
// A type the decided parser never builds names notBuiltFamily.
type nodeEntry struct {
	family, stage string
}

const notBuiltFamily = "not built"

// nodeTable places every node type syntaxInventory finds. A type it does
// not list fails TestDecidedNodeInventory by name.
var nodeTable = map[string]nodeEntry{
	"ArrayType": {"core forms", ""}, "BasicLit": {"core forms", ""}, "BinaryExpr": {"core forms", ""},
	"BlockStmt": {"core forms", ""}, "CallExpr": {"core forms", ""}, "CompositeLit": {"core forms", ""},
	"DeclStmt": {"core forms", ""}, "DieStmt": {"core forms", ""}, "ExprStmt": {"core forms", ""}, "Field": {"core forms", ""},
	"FieldList": {"core forms", ""}, "File": {"core forms", ""}, "FuncDecl": {"core forms", ""},
	"FuncType": {"core forms", ""}, "Ident": {"core forms", ""}, "IfStmt": {"core forms", ""},
	"IndexExpr": {"core forms", ""}, "KeyValueExpr": {"core forms", ""}, "ParenExpr": {"core forms", ""},
	"ReturnStmt": {"core forms", ""}, "SelectorExpr": {"core forms", ""}, "SliceExpr": {"core forms", ""},
	"StarExpr": {"core forms", ""}, "UnaryExpr": {"core forms", ""},
	"Comment": {"doc comments", ""}, "CommentGroup": {"doc comments", ""},
	"ImportDecl": {"import path", ""}, "ImportSpec": {"import path", ""},
	"VarDecl": {"let", ""}, "VarSpec": {"let", ""}, "AssignStmt": {"assignment", ""},
	"BranchStmt": {"break and continue", ""}, "ForStmt": {"for condition", ""}, "RangeStmt": {"for in", ""},
	"SwitchStmt": {"value match", ""}, "CaseClause": {"value match", ""},
	"TypeSwitchStmt": {"type match", ""}, "TypeGuard": {"type match", ""}, "AsPattern": {"as pattern", ""}, "OrPattern": {"or pattern", ""},
	"CatchExpr": {"catch arm", ""}, "CatchArm": {"catch arm", ""}, "TryExpr": {"fails and needs", ""},
	"ErrorRow": {"fails and needs", ""}, "NeedsClause": {"fails and needs", ""},
	"FactClause": {"value-tied facts", "VF-1-FACTS-CHECK r2"},
	"TypeDecl":   {"record type", ""}, "StructType": {"record type", ""}, "InterfaceType": {"operation type", ""}, "TypeTerm": {"operation type", ""},
	"Harness": {"operation type", ""},
	"MapType": {"Map type", ""}, "FuncLit": {"function literal", ""}, "ExternSpec": {"extern", ""},
	"InterpolatedString": {"interpolation", ""},
	"MachineType":        {"machine", ""}, "MachineEntry": {"machine", ""},
	"ContextDecl": {"context declaration", ""}, "ContextBody": {"context declaration", ""}, "ContextEntry": {"context entries", ""},
	"ContextLit": {"context literal", ""},
	// A tuple is a value and a type (196t); an inline variant declares a
	// record in the package scope (196 fifth round).
	"TupleExpr":   {"tuple value", ""},
	"VariantSpec": {"variant in place", ""},
	"LawDecl":     {"law", ""}, "LawReach": {"machine", ""}, "TestDecl": {"test", ""}, "AssertStmt": {"assert", ""}, "SkipStmt": {"skip", ""},
	"AlwaysStmt": {"law", ""}, "SometimesStmt": {"law", ""},
	// The forms that left the language left the syntax package in
	// lower-v1 stage 5 (D10), so no type names notBuiltFamily today.
}

// notBuiltFields are the fields of built node types that the decided
// parser never sets, each with the rule that keeps it empty. Stage 5
// (D10) deleted every such field, so the map is empty; a field added
// later that no row sets fails TestDecidedNodeInventory by name.
var notBuiltFields = map[string]string{
	"File.Name":       "set by a caller that loads files from a directory, not by the parser; check.Check orders a package's files by it (pkg-lower round 9)",
	"File.Expansion":  "set by the checker's derive expansion (derive.go), not by the parser",
	"TypeDecl.Origin": "set on a bundle's declarations by the derive expansion (derive.go), not by the parser",
}

// TestDecidedNodeInventory (round 7 review T2): the decided families and
// their rows cover every node type and field of the syntax package, where
// the universe comes from the package's source (syntaxInventory), not from
// a list. Every node type is placed in nodeTable, and some row of its
// family builds it; a staged type gets an S109 naming its stage in every
// row that builds it; every field of a built type is set by some row, or
// is listed in notBuiltFields and set by none; a type the decided parser
// never builds is built by no row.
func TestDecidedNodeInventory(t *testing.T) {
	inv := syntaxInventory(t)
	families := map[string]bool{notBuiltFamily: true}
	for _, f := range decidedFamilies {
		families[f] = true
	}
	built := map[string]bool{}
	byFamily := map[string]map[string]bool{}
	for _, tc := range decidedCases {
		file, err := syntax.Parse(tc.src)
		if err != nil {
			t.Errorf("row %q does not parse: %v", tc.name, err)
			continue
		}
		b := map[string]bool{}
		builtFields(reflect.ValueOf(file), b, map[uintptr]bool{})
		if byFamily[tc.family] == nil {
			byFamily[tc.family] = map[string]bool{}
		}
		for k := range b {
			built[k] = true
			byFamily[tc.family][k] = true
		}
		_, diags := check.CheckSource(tc.src)
		for k := range b {
			e, ok := nodeTable[k]
			if !ok || e.stage == "" {
				continue
			}
			staged := false
			for _, d := range diags {
				if d.Code == "S109" && strings.Contains(d.Message, e.stage) {
					staged = true
				}
			}
			if !staged {
				t.Errorf("row %q builds %s, ruled by %s, with no S109 naming it: %v", tc.name, k, e.stage, diags)
			}
		}
	}
	var unplaced []string
	for name, fields := range inv {
		e, ok := nodeTable[name]
		if !ok {
			unplaced = append(unplaced, name)
			continue
		}
		if !families[e.family] {
			t.Errorf("%s names the family %q, which decidedFamilies does not list", name, e.family)
			continue
		}
		if e.family == notBuiltFamily {
			if built[name] {
				t.Errorf("%s is listed as never built, and a row builds it", name)
			}
			continue
		}
		if !byFamily[e.family][name] {
			t.Errorf("no row of the family %q builds %s", e.family, name)
		}
		for _, f := range fields {
			key := name + "." + f
			reason, exempt := notBuiltFields[key]
			switch {
			case exempt && built[key]:
				t.Errorf("%s is listed as never set (%s), and a row sets it", key, reason)
			case !exempt && !built[key]:
				t.Errorf("no row sets %s", key)
			}
		}
	}
	sort.Strings(unplaced)
	if len(unplaced) > 0 {
		t.Errorf("node types nodeTable does not place: %s", strings.Join(unplaced, ", "))
	}
	for name := range nodeTable {
		if _, ok := inv[name]; !ok {
			t.Errorf("nodeTable places %s, which the syntax package does not declare", name)
		}
	}
	for key := range notBuiltFields {
		name, field, _ := strings.Cut(key, ".")
		found := false
		for _, f := range inv[name] {
			found = found || f == field
		}
		if !found {
			t.Errorf("notBuiltFields lists %s, which the syntax package does not declare", key)
		}
	}
}

// inspectSkips are the fields Inspect does not walk by its contract: the
// comments (walk.go: comments are not visited), and the patterns as
// written, which only the formatter reads; the passes read the expansion
// in List (orpattern.go).
var inspectSkips = map[string]bool{
	"Doc": true, "Comments": true, "CaseClause.Written": true, "CatchArm.Written": true,
}

// TestInspectVisitsEveryNode: syntax.Inspect visits every node the parser
// builds. The rows of decidedCases build every node type and field
// (TestDecidedNodeInventory); each node reachable through a row's tree by
// reflection must be one Inspect calls its function on, so a walk that
// skips a node kind fails here by name, not as a panic of a pass that
// reports at it (the owner map is built by Inspect: ~comparable reported
// at a *TypeTerm of no file).
//
// Mutant: inspect-skips-type-term.
func TestInspectVisitsEveryNode(t *testing.T) {
	nodeType := reflect.TypeFor[syntax.Node]()
	missed := map[string]string{}
	for _, tc := range decidedCases {
		file, err := syntax.Parse(tc.src)
		if err != nil {
			continue // TestDecidedNodeInventory names it
		}
		visited := map[syntax.Node]bool{}
		syntax.Inspect(file, func(n syntax.Node) bool {
			visited[n] = true
			return true
		})
		var reach func(v reflect.Value, seen map[uintptr]bool)
		reach = func(v reflect.Value, seen map[uintptr]bool) {
			switch v.Kind() {
			case reflect.Pointer:
				if v.IsNil() || seen[v.Pointer()] {
					return
				}
				seen[v.Pointer()] = true
				if v.Type().Implements(nodeType) {
					n := v.Interface().(syntax.Node)
					if !visited[n] && missed[v.Type().String()] == "" {
						missed[v.Type().String()] = tc.name
					}
				}
				reach(v.Elem(), seen)
			case reflect.Interface:
				if !v.IsNil() {
					reach(v.Elem(), seen)
				}
			case reflect.Slice:
				for i := range v.Len() {
					reach(v.Index(i), seen)
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if f := v.Type().Field(i); f.IsExported() && !inspectSkips[f.Name] && !inspectSkips[v.Type().Name()+"."+f.Name] {
						reach(v.Field(i), seen)
					}
				}
			}
		}
		reach(reflect.ValueOf(file), map[uintptr]bool{})
	}
	var names []string
	for k := range missed {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		t.Errorf("syntax.Inspect does not visit the %s of row %q", k, missed[k])
	}
}

// fail statement row for ReturnStmt.Fail, registered here so the
// inventory covers fail e in the core forms family.
func init() {
	decidedCases = append(decidedCases, decidedCase{
		"core forms", "fail statement", `
type Boom {}
func f() int fails Boom {
	fail Boom
}
func main() {}
`, nil,
	})
}
