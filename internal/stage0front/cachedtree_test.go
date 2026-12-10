package stage0front

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// The law: a check that reads a tree an earlier check rewrote gives what a
// check of a fresh parse gives (ERGO-FIX-PARSES-EACH-FILE-ONCE r2).
//
// The checker writes into a package's syntax in two rewrites that it then
// checks again: the provider-Map forms (mapprovider.go: len(m), a for over
// the Map, a store, == and !=, a literal) and a test body the harness
// rewrites (harness.go). parsedFiles keeps the decoded tree by path and
// text, so a later check of the same text reads the rewritten tree, not a
// fresh parse. The law runs, for each fixture, every sequence of two and of
// three checks in the modes the tools check a folder with, and requires the
// last check's result to equal the same mode run alone on an emptied cache:
// the same diagnostics (text and position) and the same lowered Go.
//
// The fixtures assert their own premise: each one's first check really
// leaves the rewritten form at its site, so the law cannot pass on a
// fixture the rewrites never touch.
//
// It counts work at small sizes and never times.

func TestCheckOfACachedTreeEqualsAFreshCheck(t *testing.T) {
	modes := cachedTreeModes()
	for _, fx := range cachedTreeFixtures {
		t.Run(fx.name, func(t *testing.T) {
			root := t.TempDir()
			fx.write(t, root)
			dir := filepath.Join(root, filepath.FromSlash(fx.dir))

			// The premise: a check of a fresh parse rewrites the tree at
			// the fixture's site.
			resetParsedSourceForTest()
			a, err := CheckDir(dir)
			if err != nil {
				t.Fatalf("the premise: %v", err)
			}
			if len(a.Diagnostics) > 0 {
				t.Fatalf("the premise: the fixture does not check clean: %s", diagnosticLines(a))
			}
			fx.rewritten(t, a)

			// The reference: each mode alone on an emptied parse cache.
			ref := make([]string, len(modes))
			for i, m := range modes {
				resetParsedSourceForTest()
				a, err := m.check(dir)
				if err != nil {
					t.Fatalf("%s alone: %v", m.name, err)
				}
				if len(a.Diagnostics) > 0 {
					t.Fatalf("%s alone: the fixture does not check clean: %s", m.name, diagnosticLines(a))
				}
				ref[i] = cachedTreeResult(a)
			}

			for n := 2; n <= 3; n++ {
				for _, seq := range cachedTreeSequences(len(modes), n) {
					var last Analysis
					for _, i := range seq {
						a, err := modes[i].check(dir)
						if err != nil {
							t.Fatalf("sequence %s: %s: %v", cachedTreeSeqNames(modes, seq), modes[i].name, err)
						}
						last = a
					}
					lastMode := seq[len(seq)-1]
					if got := cachedTreeResult(last); got != ref[lastMode] {
						t.Fatalf("fixture %s, modes %s: the cached tree gives what a fresh parse does not:\n-- read\n%s\n-- %s alone on a fresh parse\n%s",
							fx.name, cachedTreeSeqNames(modes, seq), got, modes[lastMode].name, ref[lastMode])
					}
				}
			}
		})
	}
}

// cachedTreeMode is one way the tools check a folder in process.
type cachedTreeMode struct {
	name  string
	check func(dir string) (Analysis, error)
}

// cachedTreeModes are the modes: the plain check (ergo check, code, inspect),
// the check of a module's packages as ergo test asks for it (CheckPackages),
// and each mode of ergo fix's shared session: the plain check, the check
// with the old rule's recorder (the implements pass), and the clause
// writer's (check.Options.Infer).
func cachedTreeModes() []cachedTreeMode {
	return []cachedTreeMode{
		{"check", CheckDir},
		{"test", func(dir string) (Analysis, error) {
			as, err := CheckPackages([]string{dir}, hostPlatform())
			if err != nil {
				return Analysis{}, err
			}
			return as[0], nil
		}},
		{"session", func(dir string) (Analysis, error) {
			return NewCheckSession().CheckDir(dir)
		}},
		{"session-probe", func(dir string) (Analysis, error) {
			s := NewCheckSession()
			restore := s.RecordLegacy(func(check.LegacyPair, string) {})
			defer restore()
			return s.CheckDir(dir)
		}},
		{"session-infer", func(dir string) (Analysis, error) {
			return NewCheckSession().CheckDirOptions(dir, nil, check.Options{Infer: true})
		}},
	}
}

// cachedTreeResult is what a check gives: its diagnostics, by text and
// position, and the lowered Go where the program lowers.
func cachedTreeResult(a Analysis) string {
	var b strings.Builder
	b.WriteString(diagnosticLines(a))
	if a.program == nil {
		return b.String()
	}
	for _, lowering := range []struct {
		name string
		run  func(lower.Unit) ([]lower.File, error)
	}{{"Lower", lower.Lower}, {"LowerTests", lower.LowerTests}} {
		fs, err := lowering.run(a.program.unit())
		fmt.Fprintf(&b, "== %s %v\n", lowering.name, err)
		for _, f := range fs {
			fmt.Fprintf(&b, "-- %s\n%s\n", f.Path, f.Data)
		}
	}
	return b.String()
}

// cachedTreeSequences is every sequence of n mode indexes.
func cachedTreeSequences(modes, n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, rest := range cachedTreeSequences(modes, n-1) {
		for i := 0; i < modes; i++ {
			out = append(out, append([]int{i}, rest...))
		}
	}
	return out
}

// cachedTreeSeqNames names a sequence's modes.
func cachedTreeSeqNames(m []cachedTreeMode, seq []int) string {
	names := make([]string, len(seq))
	for i, k := range seq {
		names[i] = m[k].name
	}
	return strings.Join(names, " -> ")
}

// cachedTreeFixture is one package whose check rewrites its tree.
type cachedTreeFixture struct {
	name  string
	dir   string            // the package folder, below the module root
	files map[string]string // module-relative path -> text
	// rewritten fails unless the check left the fixture's site rewritten.
	rewritten func(t *testing.T, a Analysis)
}

// write writes the fixture's module to root.
func (fx cachedTreeFixture) write(t *testing.T, root string) {
	t.Helper()
	for rel, text := range fx.files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// cachedTreeFixtures are the smallest packages of each rewriting shape: one
// with every provider-Map form rewriteMapSites handles, one with a harness
// test, one file with both.
var cachedTreeFixtures = []cachedTreeFixture{
	{
		name: "provider-map",
		dir:  "p",
		files: map[string]string{
			"ergo.mod": "module example/maps\n",
			"p/p.ergo": providerMapSource,
		},
		rewritten: cachedTreeProviderMapRewrites,
	},
	{
		name: "harness",
		dir:  "h",
		files: map[string]string{
			"ergo.mod": "module example/harness\n",
			"h/p.ergo": harnessSource,
		},
		rewritten: cachedTreeHarnessRewrite,
	},
	{
		name: "both-in-one-file",
		dir:  "b",
		files: map[string]string{
			"ergo.mod": "module example/both\n",
			"b/p.ergo": bothSource,
		},
		rewritten: func(t *testing.T, a Analysis) {
			t.Helper()
			cachedTreeProviderMapRewrites(t, a)
			cachedTreeHarnessRewrite(t, a)
		},
	},
}

// cachedTreeProviderMapRewrites fails unless the check left every
// provider-Map form rewriteMapSites handles rewritten.
func cachedTreeProviderMapRewrites(t *testing.T, a Analysis) {
	t.Helper()
	if cachedTreeCallSel(t, a, "Size", "Len") == nil {
		t.Fatalf("len(m) is not rewritten to m.Len()")
	}
	if cachedTreeCallSel(t, a, "Same", "Equal") == nil {
		t.Fatalf("a == b is not rewritten to a.Equal(b)")
	}
	if cachedTreeCallSel(t, a, "Diff", "Equal") == nil {
		t.Fatalf("a != b is not rewritten to !a.Equal(b)")
	}
	if cachedTreeCallSel(t, a, "Put", "Put") == nil {
		t.Fatalf("m[k] = v is not rewritten to m = m.Put(k, v)")
	}
	if cachedTreeCallSel(t, a, "Over", "Stored") == nil {
		t.Fatalf("for k, v in m is not rewritten to m.Stored()")
	}
	if cachedTreeCallSel(t, a, "Lit", "Put") == nil {
		t.Fatalf("a Map literal is not rewritten to .Put calls")
	}
}

// cachedTreeHarnessRewrite fails unless the check left the test body
// rewritten into a caught call of the harness.
func cachedTreeHarnessRewrite(t *testing.T, a Analysis) {
	t.Helper()
	_, pkg, _, ok := a.RootPackage()
	if !ok || len(pkg.Tests) == 0 {
		t.Fatalf("the fixture's test is not in its checked package")
	}
	body := pkg.Tests[0].Decl.Body
	if len(body.List) != 1 {
		t.Fatalf("the test body is not rewritten: %#v", body.List)
	}
	es, _ := body.List[0].(*syntax.ExprStmt)
	if es == nil {
		t.Fatalf("the test body is not rewritten: %#v", body.List)
	}
	caught, _ := es.X.(*syntax.CatchExpr)
	if caught == nil {
		t.Fatalf("the test body is not a caught call: %#v", es.X)
	}
	call, _ := caught.X.(*syntax.CallExpr)
	if call == nil {
		t.Fatalf("the test body is not a caught call: %#v", es.X)
	}
	if sel, _ := call.Fun.(*syntax.SelectorExpr); sel == nil || sel.Sel.Name != "Toss" {
		t.Fatalf("the test body is not a call of Toss: %#v", call.Fun)
	}
}

// cachedTreeCallSel finds in the checked root's function name the first call
// whose selector is sel and returns that selector, or nil.
func cachedTreeCallSel(t *testing.T, a Analysis, name, sel string) *syntax.SelectorExpr {
	t.Helper()
	f := cachedTreeFunc(t, a, name)
	var found *syntax.SelectorExpr
	syntax.Inspect(f.Body, func(n syntax.Node) bool {
		if found != nil {
			return false
		}
		call, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		if s, ok := call.Fun.(*syntax.SelectorExpr); ok && s.Sel != nil && s.Sel.Name == sel {
			found = s
		}
		return true
	})
	return found
}

// cachedTreeFunc is the checked root's function named name.
func cachedTreeFunc(t *testing.T, a Analysis, name string) *syntax.FuncDecl {
	t.Helper()
	_, _, files, ok := a.RootPackage()
	if !ok {
		t.Fatalf("the fixture's package is not checked")
	}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*syntax.FuncDecl)
			if ok && fd.Name != nil && fd.Name.Name == name {
				return fd
			}
		}
	}
	t.Fatalf("the fixture has no function %s", name)
	return nil
}

// providerMapSource is the fixture of every provider-Map form
// rewriteMapSites handles: len(m), m[k] = v, a for over the Map, == and !=,
// and a literal with entries.
const providerMapSource = `import strings

type Fold {} implements Hashing[string]

func Hash(_ Fold, k string) uint64 { hash(strings.ToLower(k)) }

func Equal(_ Fold, a string, b string) bool { strings.ToLower(a) == strings.ToLower(b) }

func Size(m Map[string, int, Fold]) int { len(m) }

func Put(m Map[string, int, Fold], k string, v int) Map[string, int, Fold] {
	let mut m2 = m
	m2[k] = v
	m2
}

func Same(a Map[string, int, Fold], b Map[string, int, Fold]) bool { a == b }

func Diff(a Map[string, int, Fold], b Map[string, int, Fold]) bool { a != b }

func Lit() Map[string, int, Fold] { Map[string, int, Fold]{"a": 1} }

func Over(m Map[string, int, Fold]) int {
	let mut t = 0
	for k, v in m {
		t = t + v + len(k)
	}
	t
}
`

// harnessSource is the fixture of a capability with a harness (check
// harness.go) and a test its rewrite admits.
const harnessSource = `// Coin is a source of flips.
type Coin {
	Flip() bool,

	test Toss,
}

type Run { Name string, Seed uint64, Site string, Source string }

type Failed { Message string }

type always {} implements Coin

func Flip(a always) bool { true }

// Heads is a flip.
func Heads() bool needs Coin { Coin.Flip() }

// Toss runs a test body that flips.
func Toss(run Run, body func() fails Failed needs Coin) fails Failed {
	with context { Coin: always } { body() } catch {
	case Failed as f:
		return Failed{Message: run.Name + " seed \(run.Seed) at " + run.Site + ": " + f.Message}
	}
}

test Flips {
	assert Heads()
	assert Heads() == true
}
`

// bothSource is one file holding each rewriting shape: a harness test and
// the provider-Map forms.
const bothSource = `import strings

// Coin is a source of flips; a test body that flips runs under Toss.
type Coin {
	Flip() bool,

	test Toss,
}

type Run { Name string, Seed uint64, Site string, Source string }

type Failed { Message string }

type always {} implements Coin

func Flip(a always) bool { true }

func Heads() bool needs Coin { Coin.Flip() }

func Toss(run Run, body func() fails Failed needs Coin) fails Failed {
	with context { Coin: always } { body() } catch {
	case Failed as f:
		return Failed{Message: run.Name + " seed \(run.Seed) at " + run.Site + ": " + f.Message}
	}
}

type Fold {} implements Hashing[string]

func Hash(_ Fold, k string) uint64 { hash(strings.ToLower(k)) }

func Equal(_ Fold, a string, b string) bool { strings.ToLower(a) == strings.ToLower(b) }

func Size(m Map[string, int, Fold]) int { len(m) }

func Put(m Map[string, int, Fold], k string, v int) Map[string, int, Fold] {
	let mut m2 = m
	m2[k] = v
	m2
}

func Same(a Map[string, int, Fold], b Map[string, int, Fold]) bool { a == b }

func Diff(a Map[string, int, Fold], b Map[string, int, Fold]) bool { a != b }

func Lit() Map[string, int, Fold] { Map[string, int, Fold]{"a": 1} }

func Over(m Map[string, int, Fold]) int {
	let mut t = 0
	for k, v in m {
		t = t + v + len(k)
	}
	t
}

test Flips {
	assert Heads()
	assert Size(Lit()) == 1
	assert Same(Lit(), Put(Lit(), "a", 1))
}
`
