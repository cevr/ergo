package selfhostcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/experimental/irspike"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/lower"
)

// irWitnessSite names one function of one source file: its path, the
// declaration's byte offset, and its symbol. A generated symbol can be
// tied to its declaration by the offset.
type irWitnessSite struct{ path, offset, symbol string }

// irPathIDs gives each source path one id, the file index both sides'
// positions are mapped to.
type irPathIDs map[string]int

func (p irPathIDs) id(path string) int {
	if i, ok := p[path]; ok {
		return i
	}
	p[path] = len(p)
	return p[path]
}

type irKey struct{ file, line, col int }

type irIdentity struct {
	at   irKey
	name string
}

// irGoFunc is one Go function: its name unexported (irSplitName), its
// name in the program, and its text under the unexported names.
type irGoFunc struct {
	name, raw string
	data      []byte
}

// irGoIndex is the Go builder's functions by declaration position, each
// the distinct texts written there across the programs.
type irGoIndex map[irKey][]irGoFunc

func (x irGoIndex) functionCount() int {
	n := 0
	names := map[string]struct{}{}
	for _, fs := range x {
		if len(fs) == 1 {
			n++
			continue
		}
		clear(names)
		for _, f := range fs {
			names[f.name] = struct{}{}
		}
		n += len(names)
	}
	return n
}

// irProgramName is the Go builder's names that are program-wide rather
// than the function's: the split's export of a name two Go packages use
// (pkgsplit.go: X before an unexported name, again while taken) and a
// collision suffix (_N) of a field or a literal's key (irBaseFields).
// Declarations' names follow NAME-LOCAL (S4c/naming.md) and compare
// under irSplitName alone.
var irProgramName = regexp.MustCompile(`^X+([a-z_])|_[0-9]+$|_[0-9]+(\.)`)
var irCollisionSuffix = regexp.MustCompile(`_[0-9]+$`)

var irMethodExport = regexp.MustCompile(`\.X+([a-z_])`)

// irBaseName is name without its program-wide parts.
func irBaseName(name string) string {
	return irMethodExport.ReplaceAllString(irProgramName.ReplaceAllString(name, "${1}${2}"), ".${1}")
}

var irSplitExport = regexp.MustCompile(`^X+([a-z_])`)

// irSplitName is a declaration's name without the split's export (X
// before a name two Go packages use, pkgsplit.go), the one program-wide
// part of a declaration's Go name NAME-LOCAL leaves (NL-3).
func irSplitName(name string) string {
	return irMethodExport.ReplaceAllString(irSplitExport.ReplaceAllString(name, "${1}"), ".${1}")
}

// irBaseFields removes program-wide spelling from the Go side. Field
// and method exports come from this split; qualified type heads come
// from this IR file's split declarations, never a host import.
func irBaseFields(fn *irFunc, originals, typeHeads map[string]string) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			if loc, ok := v.Addr().Interface().(*irLocal); ok {
				elem := loc.Type
				for {
					if strings.HasPrefix(elem, "[]") {
						elem = elem[2:]
					} else if strings.HasPrefix(elem, "[") {
						if close := strings.IndexByte(elem, ']'); close > 1 {
							elem = elem[close+1:]
						} else {
							break
						}
					} else if strings.HasPrefix(elem, "map[") {
						if close := strings.IndexByte(elem, ']'); close > 4 {
							elem = elem[close+1:]
						} else {
							break
						}
					} else {
						break
					}
				}
				if head, args, generic := strings.Cut(elem, "["); generic {
					if name, ok := typeHeads[head]; ok {
						loc.Type = loc.Type[:len(loc.Type)-len(elem)] + name + "[" + args
					}
				} else if name, ok := originals[elem]; ok {
					loc.Type = loc.Type[:len(loc.Type)-len(elem)] + name
				}
				loc.Type = irBaseType(loc.Type, originals, typeHeads)
			}
			if c, ok := v.Addr().Interface().(*irCase); ok {
				for i, typ := range c.Types {
					c.Types[i] = irBaseType(typ, originals, typeHeads)
				}
			}
			if e, ok := v.Addr().Interface().(*irExpr); ok {
				switch e.K {
				case "field":
					if name, ok := originals[e.Name]; ok {
						e.Name = name
					}
					e.Name = irCollisionSuffix.ReplaceAllString(e.Name, "")
				case "call", "global":
					if orig, ok := originals[e.Name]; ok {
						e.Name = orig
					}
				case "mcall":
					if name, ok := originals[e.Name]; ok {
						e.Name = name
					}
				case "pcall":
					e.V = irBaseType(e.V, originals, typeHeads)
				case "of", "as", "tag", "assert", "conv", "cast", "make", "func", "type":
					e.T = irBaseType(e.T, originals, typeHeads)
				case "lit", "zero":
					elem := e.T
					for strings.HasPrefix(elem, "[]") {
						elem = elem[2:]
					}
					prefixLen := len(e.T) - len(elem)
					if head, args, generic := strings.Cut(elem, "["); generic {
						if name, ok := typeHeads[head]; ok {
							e.T = e.T[:len(e.T)-len(elem)] + name + "[" + args
						} else if name, ok := originals[head]; ok {
							e.T = e.T[:len(e.T)-len(elem)] + name + "[" + args
						}
						if restHead, restArgs, hasBracket := strings.Cut(e.T[prefixLen:], "["); hasBracket {
							e.T = e.T[:prefixLen] + restHead + "[" + irBaseType(restArgs, originals, typeHeads)
						}
					} else if name, ok := originals[elem]; ok {
						e.T = e.T[:len(e.T)-len(elem)] + name
					}
					for i, k := range e.Keys {
						e.Keys[i] = irBaseName(k)
					}
				}
			}
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		}
	}
	walk(reflect.ValueOf(fn))
}

func irBaseType(s string, originals, typeHeads map[string]string) string {
	isSpell := func(c byte) bool {
		return c == '_' || c == '.' || c == '/' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	var out strings.Builder
	changed := false
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && isSpell(s[j]) {
			j++
		}
		if j == i {
			out.WriteByte(s[i])
			i++
			continue
		}
		tok := s[i:j]
		if j < len(s) && s[j] == '[' {
			if name, ok := typeHeads[tok]; ok {
				out.WriteString(name)
				changed = true
				i = j
				continue
			}
		}
		if name, ok := originals[tok]; ok {
			out.WriteString(name)
			changed = true
		} else {
			out.WriteString(tok)
		}
		i = j
	}
	if !changed {
		return s
	}
	return out.String()
}

// TestIRAgreementKeepsUnrenamedOperands kills lower-agree-guess-split-export
// and lower-agree-zero-keeps-split-export: a difference in either operand,
// or in a zero row's type, is real unless that build exported it.
func TestIRAgreementKeepsUnrenamedOperands(t *testing.T) {
	body := func(typ, member string) *irFunc {
		return &irFunc{Body: []*irStmt{{K: "ret", X: &irExpr{
			K: "mcall", Name: member, X: &irExpr{K: "lit", T: typ},
		}}}}
	}
	want := body("[][]pkg__cell", "read")
	exports := map[string]string{"XXpkg__cell": "pkg__cell", "Xread": "read"}
	for _, tc := range []struct {
		name, typ, member string
		equal             bool
	}{
		{"proven exports", "[][]XXpkg__cell", "Xread", true},
		{"real element difference", "[][]Xpkg__cell", "Xread", false},
		{"real method difference", "[][]XXpkg__cell", "XXread", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := body(tc.typ, tc.member)
			irBaseFields(got, exports, nil)
			if equal := reflect.DeepEqual(got, want); equal != tc.equal {
				call := got.Body[0].X
				t.Errorf("normalized %s.%s, equality = %v, want %v", call.X.T, call.Name, equal, tc.equal)
			}
		})
	}
	zero := func(typ string) *irFunc {
		return &irFunc{Body: []*irStmt{{K: "ret", X: &irExpr{K: "zero", T: typ}}}}
	}
	for _, tc := range []struct {
		name, typ string
		equal     bool
	}{
		{"proven zero export", "XXpkg__cell", true},
		{"real zero difference", "Xpkg__cell", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := zero(tc.typ)
			irBaseFields(got, exports, nil)
			if equal := reflect.DeepEqual(got, zero("pkg__cell")); equal != tc.equal {
				t.Errorf("normalized zero %s, equality = %v, want %v", got.Body[0].X.T, equal, tc.equal)
			}
		})
	}
}

// TestIRAgreementKeepsUnprovenSplitNames kills lower-agree-guess-field-export
// and lower-agree-guess-qualified-type: a different field or generic type
// must not compare equal just because it has the same unqualified spelling.
func TestIRAgreementKeepsUnprovenSplitNames(t *testing.T) {
	body := func(field, typ string) *irFunc {
		return &irFunc{Body: []*irStmt{{K: "ret", X: &irExpr{
			K: "field", Name: field, X: &irExpr{K: "lit", T: typ},
		}}}}
	}
	want := body("tag", "[]Choice[int, bool]")
	members := map[string]string{"Xtag": "tag"}
	heads := map[string]string{"example.com/generated/model.Choice": "Choice"}
	for _, tc := range []struct {
		name, field, typ string
		equal            bool
	}{
		{"proven field and type", "Xtag", "[]example.com/generated/model.Choice[int, bool]", true},
		{"unrenamed field", "XXtag", "[]example.com/generated/model.Choice[int, bool]", false},
		{"host type with same suffix", "Xtag", "[]example.com/host/model.Choice[int, bool]", false},
		{"different type arguments", "Xtag", "[]example.com/generated/model.Choice[bool, int]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := body(tc.field, tc.typ)
			irBaseFields(got, members, heads)
			if equal := reflect.DeepEqual(got, want); equal != tc.equal {
				x := got.Body[0].X
				t.Errorf("normalized field %q, type %q; equality = %v, want %v", x.Name, x.X.T, equal, tc.equal)
			}
		})
	}
}

// names is the names of the Go functions at k.
func (x irGoIndex) names(k irKey) string {
	var ns []string
	for _, f := range x[k] {
		ns = append(ns, f.raw)
	}
	return strings.Join(ns, ", ")
}

// at is the Go functions at k of the Ergo side's name (its base name),
// one per distinct text the programs gave it; cause says why there is
// none to compare.
func (x irGoIndex) at(k irKey, name string) ([]irGoFunc, string) {
	fs := x[k]
	if len(fs) == 0 {
		return nil, "no Go IR body at the position"
	}
	var same []irGoFunc
	for _, f := range fs {
		if f.name == name {
			same = append(same, f)
		}
	}
	if len(same) == 0 {
		return nil, "Go IR bodies of another name at the position"
	}
	return same, ""
}

type irBodyComparison struct {
	wants   []irGoFunc
	cause   string
	match   int
	skipped bool
}

func (x irGoIndex) compare(k irKey, site irWitnessSite, got []byte, goUnlowered bool, receipt *strings.Builder) irBodyComparison {
	wants, cause := x.at(k, site.symbol)
	if cause != "" {
		return irBodyComparison{cause: cause, match: -1, skipped: goUnlowered}
	}
	// A body the programs lower differently agrees with one of them.
	match := slices.IndexFunc(wants, func(w irGoFunc) bool { return bytes.Equal(got, w.data) })
	if match >= 0 && receipt != nil {
		fmt.Fprintf(receipt, "F %s %s %s\n", site.path, site.offset, wants[match].name)
	}
	return irBodyComparison{wants: wants, match: match}
}

// TestIRAgreementMatchesReceipt kills lower-agree-record-differing-body:
// the receipt proves equality, not just the existence of a Go body.
func TestIRAgreementMatchesReceipt(t *testing.T) {
	start := irKey{line: 1}
	idx := irGoIndex{
		start: {
			{name: "read", raw: "Xread", data: []byte("different variant")},
			{name: "read", raw: "Xread", data: []byte("equal variant")},
		},
	}
	var receipt strings.Builder
	for _, tc := range []struct {
		key     irKey
		site    irWitnessSite
		body    string
		noGo    bool
		match   int
		skipped bool
	}{
		{start, irWitnessSite{"/corpus/reader.ergo", "12", "read"}, "equal variant", false, 1, false},
		{start, irWitnessSite{"/corpus/reader.ergo", "12", "read"}, "not an equal body", false, -1, false},
		{irKey{line: 2}, irWitnessSite{"/corpus/skipped.ergo", "20", "skipped"}, "no Go body", true, -1, true},
	} {
		result := idx.compare(tc.key, tc.site, []byte(tc.body), tc.noGo, &receipt)
		if result.match != tc.match || result.skipped != tc.skipped {
			t.Errorf("%s: match=%d skipped=%v, want %d/%v", tc.body, result.match, result.skipped, tc.match, tc.skipped)
		}
	}
	if want := "F /corpus/reader.ergo 12 read\n"; receipt.String() != want {
		t.Errorf("matches receipt = %q, want %q", receipt.String(), want)
	}
}

type irGoProgram struct {
	u      lower.Unit
	tests  bool
	dir    string
	module string
	reach  []*check.Func
}

// irGoTestOracle reads a production root's test build only when needed.
// Keep the test index separate: a test variant must not mask a real
// disagreement at a declaration for which production already wrote IR.
type irGoTestOracle struct {
	roots       map[string]irGoProgram
	cache       map[string]irGoIndex
	unavailable map[string]string
}

func (o irGoTestOracle) fill(t *testing.T, paths irPathIDs, idx irGoIndex, key irKey, source string) {
	t.Helper()
	if len(idx[key]) != 0 {
		return
	}
	dir := filepath.Dir(source)
	p, ok := o.roots[dir]
	if !ok {
		return
	}
	bodies, ready := o.cache[dir]
	if !ready {
		p.tests = true
		bodies = irGoIndex{}
		if err := indexGoIR(t, paths, bodies, p); err != nil {
			t.Logf("%s: Go test-build oracle unavailable: %v", rel(dir), err)
			if o.unavailable != nil {
				o.unavailable[dir] = err.Error()
			}
			bodies = nil
		}
		o.cache[dir] = bodies
	}
	if len(bodies[key]) != 0 {
		idx[key] = bodies[key]
	}
}

// TestIRAgreementTestOnlyOracle kills lower-agree-replace-production-oracle:
// a test build fills a genuine production hole, not a disagreement.
func TestIRAgreementTestOnlyOracle(t *testing.T) {
	const src = `func main() {}
func InTest(n int) int { n + 1 }
test ReachesInTest { assert InTest(2) == 3 }
`
	dir := t.TempDir()
	file := filepath.Join(dir, "main.ergo")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := irspike.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := irGoProgram{u: u, dir: dir, module: dir, reach: ownFuncs(u, map[string]bool{})}
	paths := irPathIDs{}
	idx := irGoIndex{}
	if err := indexGoIR(t, paths, idx, p); err != nil {
		t.Fatal(err)
	}
	key := irKey{paths.id(file), 2, 1}
	if len(idx[key]) != 0 {
		t.Fatal("fixture must be absent from production IR")
	}
	o := irGoTestOracle{roots: map[string]irGoProgram{dir: p}, cache: map[string]irGoIndex{}}
	o.fill(t, paths, idx, key, file)
	wants, cause := idx.at(key, "InTest")
	if cause != "" {
		t.Fatalf("test build did not supply InTest: %s (at %v; files %v)", cause, key, paths)
	}
	got := wants[0].data
	site := irWitnessSite{path: file, symbol: "InTest"}
	if result := idx.compare(key, site, got, false, nil); result.match < 0 {
		t.Fatal("test-only body was not compared")
	}
	idx[key] = []irGoFunc{{name: site.symbol, data: []byte("different production body")}}
	o.fill(t, paths, idx, key, file)
	if result := idx.compare(key, site, got, false, nil); result.match >= 0 {
		t.Fatal("test-only body hid a production difference")
	}
}

// irLowered is what the Go builder wrote for one program that the index
// reads: each IR file's bytes and its split's qualified type heads, and
// the split's exported names.
type irLowered struct {
	Files   []irLoweredFile   `json:"files"`
	Exports map[string]string `json:"exports"`
}

type irLoweredFile struct {
	Data  string            `json:"data"`
	Heads map[string]string `json:"heads"`
}

// lowerGoIR lowers pr with the Go IR builder.
func lowerGoIR(pr irGoProgram) (irLowered, error) {
	return recoverLowering(pr.dir, func() (irLowered, error) { return lowerGoIRUnguarded(pr) })
}

// irLowerPanic is a lowering of the Go route that panicked: stage 0's guard
// re-raises a fault that is no refusal of its own, and a panic on a
// lowering goroutine would end the whole test binary, hiding every test
// after it. It is reported as the program's error instead.
type irLowerPanic struct {
	dir   string
	value any
	stack string
}

func (p irLowerPanic) Error() string {
	return fmt.Sprintf("%s: the Go lowering panicked: %v\n%s", p.dir, p.value, p.stack)
}

// recoverLowering is lowerFn's result, or its panic as an irLowerPanic.
func recoverLowering(dir string, lowerFn func() (irLowered, error)) (l irLowered, err error) {
	defer func() {
		if r := recover(); r != nil {
			l, err = irLowered{}, irLowerPanic{dir: dir, value: r, stack: string(debug.Stack())}
		}
	}()
	return lowerFn()
}

// TestRecoverLoweringReportsAPanic: a lowering that panics is the
// program's error, an irLowerPanic, and the caller goes on; without the
// recover the panic ends the test binary (the Landing 432 crash, a panic in
// irBuilder.narrow on a lowering goroutine of goIRFuncs).
func TestRecoverLoweringReportsAPanic(t *testing.T) {
	_, err := recoverLowering("m/p", func() (irLowered, error) { panic("narrow: not a struct") })
	var crash irLowerPanic
	if !errors.As(err, &crash) || crash.value != "narrow: not a struct" || crash.dir != "m/p" {
		t.Fatalf("recoverLowering = %v, want the panic as an irLowerPanic", err)
	}
}

func lowerGoIRUnguarded(pr irGoProgram) (irLowered, error) {
	out, _, split, err := lower.LowerIRSplitReaching(pr.u, pr.tests, pr.reach)
	if err != nil {
		return irLowered{}, err
	}
	l := irLowered{Exports: split.IRExports}
	for _, file := range out {
		if filepath.Base(file.Path) == lower.IRFileName {
			l.Files = append(l.Files, irLoweredFile{Data: string(file.Data), Heads: split.IRTypeHeads[file.Path]})
		}
	}
	return l, nil
}

func indexGoIR(t *testing.T, paths irPathIDs, idx irGoIndex, pr irGoProgram) error {
	t.Helper()
	lowered, err := irLowerCache.lower(t, pr)
	if err != nil {
		return err
	}
	indexLowered(t, paths, idx, pr, lowered)
	return nil
}

// indexLowered adds lowered's functions to idx, positions mapped to paths
// and names to the ones the Ergo side spells.
func indexLowered(t *testing.T, paths irPathIDs, idx irGoIndex, pr irGoProgram, lowered irLowered) {
	t.Helper()
	std := stdDir()
	originals := make(map[string]string, len(lowered.Exports))
	for original, exported := range lowered.Exports {
		originals[exported] = original
	}
	module := pr.module
	for _, file := range lowered.Files {
		var f irFile
		if err := json.Unmarshal([]byte(file.Data), &f); err != nil {
			t.Fatalf("%s: %v", pr.dir, err)
		}
		abs := make([]string, len(f.Files))
		for i, p := range f.Files {
			if rest, ok := strings.CutPrefix(p, "std/"); ok {
				abs[i] = filepath.Join(std, rest)
			} else if filepath.IsAbs(p) {
				abs[i] = p
			} else {
				abs[i] = filepath.Join(module, p)
			}
		}
		for i := range f.Funcs {
			fn := &f.Funcs[i]
			if err := irMapFiles(fn, abs, paths); err != nil {
				t.Fatalf("%s: %s: %v", pr.dir, fn.Name, err)
			}
			raw := fn.Name
			fn.Name = irSplitName(raw)
			irBaseFields(fn, originals, file.Heads)
			data, err := json.Marshal(fn)
			if err != nil {
				t.Fatal(err)
			}
			k := irKey{file: fn.Pos[0], line: fn.Pos[1], col: fn.Pos[2]}
			seen := false
			for _, g := range idx[k] {
				seen = seen || g.name == fn.Name && bytes.Equal(g.data, data)
			}
			if !seen {
				idx[k] = append(idx[k], irGoFunc{name: fn.Name, raw: raw, data: data})
			}
		}
	}
}

// ownFuncs is every function with a body of u's packages and their
// imports that are not std, in import order; covered records their
// folders.
func ownFuncs(u lower.Unit, covered map[string]bool) []*check.Func {
	var out []*check.Func
	seen := map[*check.Package]bool{}
	var walk func(u lower.Unit)
	walk = func(u lower.Unit) {
		for _, i := range u.Imports {
			walk(i)
		}
		p := u.Package
		if p == nil || p.Std() || seen[p] {
			return
		}
		seen[p] = true
		for _, s := range u.Sources {
			covered[filepath.Dir(s.Path)] = true
		}
		for _, f := range p.Funcs {
			if f.Decl != nil && f.Decl.Body != nil {
				out = append(out, f)
			}
		}
	}
	walk(u)
	return out
}

// moduleRoot is the folder of the ergo.mod that holds dir.
func moduleRoot(dir string) string {
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "ergo.mod")); err == nil {
			return d
		}
	}
	return dir
}

// irMapFiles sets the file index of every position of fn to its path's id.
func irMapFiles(fn *irFunc, files []string, paths irPathIDs) error {
	var err error
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		case reflect.Array:
			if v.Type() != reflect.TypeFor[irPos]() {
				return
			}
			p := v.Addr().Interface().(*irPos)
			if *p == (irPos{}) {
				return // Go's zero position names no file
			}
			if p[0] < 0 || p[0] >= len(files) {
				err = fmt.Errorf("position %v names no file of %d", *p, len(files))
				return
			}
			p[0] = paths.id(files[p[0]])
		}
	}
	walk(reflect.ValueOf(fn))
	if err != nil {
		return err
	}
	return nil
}
