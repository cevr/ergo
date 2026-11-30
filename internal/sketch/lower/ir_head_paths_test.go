package lower

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/syntax"
)

var headPathsSeed = flag.Uint64("headpaths.seed", 0, "replay one seed of TestIRSpellsEachTypeByItsPath")

// headPathFailures are the one-record failures a generated function fails
// with: std's host failures (Go types of runtime/v1, the Go text's
// `ergo` import) and the program's own record.
var headPathFailures = []struct{ typ, lit string }{
	{"fs.Denied", `fs.Denied{Path: "p"}`},
	{"fs.NotFound", `fs.NotFound{Path: "p"}`},
	{"fs.Failed", `fs.Failed{Path: "p", Reason: "r"}`},
	{"os.NoWorkdir", `os.NoWorkdir{Message: "m"}`},
	{"io.ReadFailed", `io.ReadFailed{Reason: "r"}`},
	{"Missing", `Missing{Key: 1}`},
}

// headPathsProgram is seed's program: functions `T fails <one failure
// record>` in the forms the IR builder splits flat (a failure returned
// beside a value) and ones it does not (a loop), each called
// and caught by main.
func headPathsProgram(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x4e4d))
	var b strings.Builder
	b.WriteString("type Missing { Key int }\n\n")
	n := 2 + r.IntN(4)
	var calls []string
	for i := range n {
		f := headPathFailures[r.IntN(len(headPathFailures))]
		results := []struct{ typ, val string }{{"int", "x + 1"}, {"string", `"v"`}, {"", ""}}
		res := results[r.IntN(len(results))]
		sig := ""
		if res.typ != "" {
			sig = " " + res.typ
		}
		form := r.IntN(4)
		row := f.typ
		if form == 3 && f.typ != "Missing" {
			row += " | Missing" // two records: never split flat
		}
		fmt.Fprintf(&b, "func f%d(x int)%s fails %s {\n", i, sig, row)
		switch form {
		case 3: // a failure of a two-record row
			fmt.Fprintf(&b, "\tif x > %d {\n\t\treturn %s\n\t}\n", r.IntN(5), f.lit)
		case 0: // flat: a failure returned beside the value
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
	b.WriteString("func main() needs Console {\n")
	var head strings.Builder
	for _, p := range []string{"fs", "io", "os"} {
		if strings.Contains(b.String(), p+".") {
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
// beside `ergo.local/prototype/runtime/v1.Denied`), for seeded programs of
// functions failing with one record, a host failure of std or the
// program's own, split flat or not. A reader of the IR (compiler/native)
// resolves a type by its text: two spellings are two types, and the flat
// worker's out parameter, spelled from the Go text, was refused
// (`ir ir: type ergoFlat[string, ergo.Denied]`).
//
// Mutant: ir-head-import-spelling (headQualify leaves the import name).
func TestIRSpellsEachTypeByItsPath(t *testing.T) {
	seeds := []uint64{1, 2, 3, 4, 5, 6, 7, 8}
	if *headPathsSeed != 0 {
		seeds = []uint64{*headPathsSeed}
	}
	flats := 0
	for _, seed := range seeds {
		src := headPathsProgram(seed)
		replay := fmt.Sprintf("replay: go test -run '^TestIRSpellsEachTypeByItsPath$' ./internal/sketch/lower -args -headpaths.seed=%d", seed)
		o := mustLower(t, fmt.Sprintf("headpaths%d", seed), src)
		u := Unit{Package: o.pkg, Files: []*syntax.File{o.file}, Sources: []Source{{Path: testSourcePath, Text: src}}}
		files, _, err := LowerIR(u)
		if err != nil {
			t.Fatalf("seed %d: LowerIR: %v\n%s\n%s", seed, err, replay, src)
		}
		for _, f := range files {
			if f.Path != IRFileName {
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
						t.Fatalf("seed %d: the IR spells %q through the Go text's import name %s (%s), not by its path\n%s\n%s", seed, s, imp.Name, imp.Path, replay, src)
					}
				}
			}
			declared := map[string]bool{}
			for _, ht := range file.Head.Types {
				declared[ht.Name] = true
			}
			for _, s := range texts {
				if strings.Contains(s, "Flat[") || strings.HasPrefix(s, "*ergoFlat") {
					flats++
				}
				// A host record the file names is declared by the head.
				for _, m := range hostRecordRef.FindAllStringSubmatch(s, -1) {
					if rt, ok := hostRecords[m[1]]; ok {
						if _, ok := headRecordTypes(rt); ok && !declared[headSpell(rt)] {
							t.Fatalf("seed %d: the IR names %s and its head does not declare it\n%s\n%s", seed, headSpell(rt), replay, src)
						}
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

// TestHostRecordsCoverStd: every runtime/v1 type std declares as a record
// of basic fields (`extern go ergo.local/prototype/runtime/v1.X type T {
// F basic, ... }`) is in hostRecords, so the IR head declares it where a
// program names it (headHostTypes), and each entry is such a type.
//
// Mutant: ir-head-host-record-missing (Denied dropped from the table).
func TestHostRecordsCoverStd(t *testing.T) {
	re := regexp.MustCompile(`(?m)^extern go ergo\.local/prototype/runtime/v1\.([A-Za-z0-9_]+) type [A-Za-z0-9_]+ \{([^}]*)\}`)
	basic := regexp.MustCompile(`^[A-Za-z0-9_]+ (bool|int|int8|int16|int32|int64|uint|uint8|uint16|uint32|uint64|float32|float64|string|byte|rune|Code)$`)
	err := filepath.WalkDir("../std", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".ergo") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
	next:
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			for _, f := range strings.Split(m[2], ",") {
				if f = strings.TrimSpace(f); f != "" && !basic.MatchString(f) {
					continue next
				}
			}
			if _, ok := hostRecords[m[1]]; !ok && m[1] != "Exit" {
				t.Errorf("%s: std declares runtime/v1.%s as a record and hostRecords has no %s", p, m[1], m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, rt := range hostRecords {
		if _, ok := headRecordTypes(rt); !ok {
			t.Errorf("hostRecords %s: the head cannot declare it (a field of no basic kind)", name)
		}
	}
}
