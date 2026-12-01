package lower

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

var headPathsSeed = flag.Uint64("headpaths.seed", 0, "replay one seed of TestIRSpellsEachTypeByItsPath")

// headPathFailures are the one-record failures a generated function fails
// with: std's host failures (Go types of runtime/v1, the Go text's
// `ergo` import), a record of a user package the program imports, and the
// program's own record. ir is the type's IR spelling, which the head must
// declare wherever the file names it ("" for the program's own).
var headPathFailures = []struct{ typ, lit, ir string }{
	{"fs.Denied", `fs.Denied{Path: "p"}`, "github.com/cevr/ergo/runtime/v1.Denied"},
	{"fs.NotFound", `fs.NotFound{Path: "p"}`, "github.com/cevr/ergo/runtime/v1.NotFound"},
	{"fs.Failed", `fs.Failed{Path: "p", Reason: "r"}`, "github.com/cevr/ergo/runtime/v1.Failed"},
	{"os.NoWorkdir", `os.NoWorkdir{Message: "m"}`, "github.com/cevr/ergo/runtime/v1.NoWorkdir"},
	{"io.ReadFailed", `io.ReadFailed{Reason: "r"}`, "github.com/cevr/ergo/runtime/v1.ReadFailed"},
	{"lib.Gone", `lib.Gone{Key: 1, Why: "w"}`, "lib__Gone"},
	{"Missing", `Missing{Key: 1}`, ""},
}

// headPathsLib is the user package lib: a record a program fails with.
const headPathsLib = "type Gone { Key int, Why string }\n"

// headPathsGoRecords are functions over a Go package's record, one of
// which each program holds: pkg is the `import go` it needs.
var headPathsGoRecords = []struct{ pkg, fn string }{
	{"net/url", "func goRecord(u go.Ref[url.URL]) int needs go.Foreign {\n\tlet q = u.Query()\n\tlen(q)\n}\n\n"},
	{"net/http", "func goRecord(r go.Ref[http.Request]) int needs go.Foreign {\n\tlen(r.Method)\n}\n\n"},
	{"database/sql", "func goRecord(n sql.NullInt64) int {\n\tif n.Valid {\n\t\t1\n\t} else {\n\t\t0\n\t}\n}\n\n"},
	{"net/url", "func goRecord(u url.URL) int {\n\tlen(u.Path)\n}\n\n"},
	{"bufio", "func goRecord(r go.Ref[bufio.Reader]) int fails go.Error needs go.Foreign {\n\tlet (b, more) = try r.ReadLine()\n\tif more {\n\t\t0\n\t} else {\n\t\tlen(b)\n\t}\n}\n\n"},
}

// headPathsProgram is seed's program: functions `T fails <one failure
// record>` in the forms the IR builder splits flat (a failure returned
// beside a value) and ones it does not (a two-record row), each called and
// caught by main.
func headPathsProgram(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x4e4d))
	var b strings.Builder
	b.WriteString("type Missing { Key int }\n\n")
	n := 2 + r.IntN(4)
	var calls []string
	for i := range n {
		f := headPathFailures[r.IntN(len(headPathFailures))]
		if i == 0 {
			f = headPathFailures[5] // every program names the user package's record
		}
		results := []struct{ typ, val string }{{"int", "x + 1"}, {"string", `"v"`}, {"", ""}}
		res := results[r.IntN(len(results))]
		sig := ""
		if res.typ != "" {
			sig = " " + res.typ
		}
		form := r.IntN(4)
		if i == 0 {
			form = 0 // a flat split
		}
		row := f.typ
		if form == 3 && f.typ != "Missing" {
			row += " | Missing" // two records: never split flat
		}
		fmt.Fprintf(&b, "func f%d(x int)%s fails %s {\n", i, sig, row)
		switch form {
		case 0, 3: // a failure returned beside the value
			fmt.Fprintf(&b, "\tif x > %d {\n\t\treturn %s\n\t}\n", r.IntN(5), f.lit)
		case 1: // a loop before the failure
			fmt.Fprintf(&b, "\tfor i in 0..x {\n\t\tif i > %d {\n\t\t\treturn %s\n\t\t}\n\t}\n", r.IntN(5), f.lit)
		default: // a failure in a match arm
			fmt.Fprintf(&b, "\tmatch x {\n\tcase %d:\n\t\treturn %s\n\tcase _:\n\t}\n", r.IntN(5), f.lit)
		}
		if res.val != "" {
			fmt.Fprintf(&b, "\t%s\n", res.val)
		}
		b.WriteString("}\n\n")
		calls = append(calls, fmt.Sprintf("\tf%d(%d) catch {\n\tcase %s:\n\t\tConsole.Println(\"failed %d\")\n\t\treturn\n\t}\n", i, r.IntN(8), strings.ReplaceAll(row, " | ", ", "), i))
	}
	// A Go package's record (a host type the Go text imports and Go
	// declares): its fields name what the program never does (an
	// Option, an io import), so the head records none of it.
	goRef := headPathsGoRecords[seed%uint64(len(headPathsGoRecords))] // the seeds reach each
	b.WriteString(goRef.fn)
	b.WriteString("func main() needs Console {\n")
	var head strings.Builder
	head.WriteString("import go " + goRef.pkg + "\n")
	for _, p := range []string{"fs", "io", "lib", "os"} {
		if regexp.MustCompile(`\b` + p + `\.`).MatchString(b.String()) {
			head.WriteString("import " + p + "\n")
		}
	}
	for _, c := range calls {
		b.WriteString(c)
	}
	b.WriteString("}\n")
	return head.String() + "\n" + b.String()
}

// TestIRSpellsEachTypeByItsPath: the IR file names a Go package's type one
// way, path.Name, in its bodies, locals and head alike: no string of the
// file spells a type through an import name of the Go text (`ergo.Denied`
// beside `github.com/cevr/ergo/runtime/v1.Denied`). And the head declares
// each record of another package the file names (a host failure of std, a
// user package's record), from the checker's resolution of it: a reader of
// the IR (compiler/native) resolves a type by its text and lays a record
// out by its declaration. Seeded programs of functions failing with one
// record, split flat or not; the first function of each fails with the
// user package's record and is split flat.
//
// Mutants: ir-head-import-spelling (headQualify leaves the import name),
// ir-head-record-undeclared (headRecord records nothing),
// ir-head-record-go-package (headRecord walks an `import go` record's
// fields: an internal compiler error from the naming pass).
func TestIRSpellsEachTypeByItsPath(t *testing.T) {
	seeds := []uint64{1, 2, 3, 4, 5, 6, 7, 8}
	if *headPathsSeed != 0 {
		seeds = []uint64{*headPathsSeed}
	}
	lib := checkPackage(t, "lib", []pkgSource{{"/ergo-test/lib/lib.ergo", headPathsLib}}, nil)
	flats := 0
	for _, seed := range seeds {
		src := headPathsProgram(seed)
		replay := fmt.Sprintf("replay: go test -run '^TestIRSpellsEachTypeByItsPath$' ./internal/stage0/lower -args -headpaths.seed=%d", seed)
		root := checkPackage(t, "main", []pkgSource{{"/ergo-test/main/main.ergo", src}}, pkgImporter{"lib": lib.Package})
		root.Imports = []Unit{lib}
		files, _, err := LowerIR(root)
		if err != nil {
			t.Fatalf("seed %d: LowerIR: %v\n%s\n%s", seed, err, replay, src)
		}
		for _, f := range files {
			if f.Path != IRFileName && !strings.HasSuffix(f.Path, "/"+IRFileName) {
				continue
			}
			var file struct {
				Head struct {
					Imports []irHeadImport `json:"imports"`
					Types   []irHeadType   `json:"types"`
				} `json:"head"`
			}
			if err := json.Unmarshal(f.Data, &file); err != nil {
				t.Fatal(err)
			}
			var all any
			if err := json.Unmarshal(f.Data, &all); err != nil {
				t.Fatal(err)
			}
			var texts []string
			collectStrings(all, &texts)
			for _, imp := range file.Head.Imports {
				if imp.Name == imp.Path {
					continue
				}
				alias := regexp.MustCompile(`(^|[^A-Za-z0-9_./-])` + regexp.QuoteMeta(imp.Name) + `\.[A-Za-z_][A-Za-z0-9_]*($|[^A-Za-z0-9_./])`)
				for _, s := range texts {
					if alias.MatchString(s) {
						t.Fatalf("seed %d: %s: the IR spells %q through the Go text's import name %s (%s), not by its path\n%s\n%s", seed, f.Path, s, imp.Name, imp.Path, replay, src)
					}
				}
			}
			declared := func(name string) bool {
				for _, ht := range file.Head.Types {
					if ht.Name == name {
						return true
					}
				}
				return false
			}
			for _, s := range texts {
				if strings.Contains(s, "Flat[") || strings.HasPrefix(s, "*ergoFlat") {
					flats++
				}
				for _, fl := range headPathFailures {
					if fl.ir != "" && strings.Contains(s, fl.ir) && !declared(fl.ir) {
						t.Fatalf("seed %d: %s: the IR names %q and its head declares no %s\n%s\n%s", seed, f.Path, s, fl.ir, replay, src)
					}
				}
			}
		}
	}
	if flats == 0 {
		t.Fatal("no seed's IR holds a flat worker: the property no longer reaches the out parameter")
	}
}

// collectStrings appends every string value of the decoded JSON v.
func collectStrings(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, x)
	case []any:
		for _, e := range x {
			collectStrings(e, out)
		}
	case map[string]any:
		for _, e := range x {
			collectStrings(e, out)
		}
	}
}
