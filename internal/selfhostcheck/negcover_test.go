package selfhostcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// negReachedFloor is the number of the Go checker's errorf templates
// (negTemplates) (internal/stage0/check) that a negative case of
// TestCompilerCheckAgrees reaches. It only rises: a change that leaves a
// template unasked of the Ergo-written checker fails
// TestNegativeTemplatesReached.
const negReachedFloor = 521

// negTemplate is one errorf call of the Go checker whose format is a
// string known without running it (a literal, a constant, a package-level
// string or a sum of them: strConsts): its code, its file and line, and
// the regexp of the messages it writes.
type negTemplate struct {
	code, file, format string
	line               int
	re                 *regexp.Regexp
	hit                int
}

// negTemplates is every errorf call of internal/stage0/check (tests left
// out) whose format is known statically (constFormat) with text besides
// its verbs (a bare "%s" tells no message apart), in file and line order.
func negTemplates(t *testing.T) []*negTemplate {
	t.Helper()
	ts, _ := negTemplatesAndUnresolved(t)
	return ts
}

// negTemplatesAndUnresolved is negTemplates and the errorf calls whose
// format no static reading resolves ("file:line expr": a variable, a
// fmt.Sprintf, a parameter), sorted: TestNegativeTemplatesReached lists
// them, so no refusal is left out unnamed.
func negTemplatesAndUnresolved(t *testing.T) ([]*negTemplate, []string) {
	t.Helper()
	codes := map[string]string{}
	fset := token.NewFileSet()
	dir := filepath.Join(repoRoot(), "internal", "stage0", "check")
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []*negTemplate
	var unresolved []string
	for _, p := range pkgs {
		consts := strConsts(p)
		for _, f := range p.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				if vs, ok := n.(*ast.ValueSpec); ok {
					for i, name := range vs.Names {
						if i < len(vs.Values) {
							if bl, ok := vs.Values[i].(*ast.BasicLit); ok && strings.HasPrefix(name.Name, "Code") {
								codes[name.Name], _ = strconv.Unquote(bl.Value)
							}
						}
					}
				}
				ce, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				se, ok := ce.Fun.(*ast.SelectorExpr)
				if !ok || se.Sel.Name != "errorf" || len(ce.Args) < 3 {
					return true
				}
				format, ok := constFormat(ce.Args[2], consts)
				if !ok {
					pos := fset.Position(ce.Pos())
					var b strings.Builder
					_ = printer.Fprint(&b, token.NewFileSet(), ce.Args[2])
					unresolved = append(unresolved, fmt.Sprintf("%s:%d %s", filepath.Base(pos.Filename), pos.Line, b.String()))
					return true
				}
				code := "code"
				if id, ok := ce.Args[1].(*ast.Ident); ok {
					code = id.Name
				}
				if formatRegexp(format).String() == "^(?s:.*?)$" {
					return true // "%s": any message matches, so none tells it was reached
				}
				pos := fset.Position(ce.Pos())
				out = append(out, &negTemplate{code: code, file: filepath.Base(pos.Filename), line: pos.Line, format: format, re: formatRegexp(format)})
				return true
			})
		}
	}
	for _, tp := range out {
		if c, ok := codes[tp.code]; ok {
			tp.code = c
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].file != out[j].file {
			return out[i].file < out[j].file
		}
		return out[i].line < out[j].line
	})
	sort.Strings(unresolved)
	return out, unresolved
}

// strConsts is the string value of every constant of pkg (top level or
// local) and every top-level string variable whose value is known
// statically (constFormat), by name. A name given two values (two local
// constants of one name) is left out: the reading cannot tell them apart.
func strConsts(pkg *ast.Package) map[string]string {
	exprs := map[string]ast.Expr{}
	clash := map[string]bool{}
	add := func(name string, e ast.Expr) {
		if prev, ok := exprs[name]; ok && prev != e {
			clash[name] = true
		}
		exprs[name] = e
	}
	for _, f := range pkg.Files {
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, sp := range gd.Specs {
					vs := sp.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if i < len(vs.Values) {
							add(n.Name, vs.Values[i])
						}
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			gd, ok := n.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				return true
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if i < len(vs.Values) {
						add(n.Name, vs.Values[i])
					}
				}
			}
			return true
		})
	}
	out := map[string]string{}
	var resolve func(name string, seen map[string]bool) (string, bool)
	resolve = func(name string, seen map[string]bool) (string, bool) {
		if v, ok := out[name]; ok {
			return v, true
		}
		e, ok := exprs[name]
		if !ok || clash[name] || seen[name] {
			return "", false
		}
		seen[name] = true
		v, ok := foldString(e, func(id string) (string, bool) { return resolve(id, seen) })
		if ok {
			out[name] = v
		}
		return v, ok
	}
	for name := range exprs {
		resolve(name, map[string]bool{})
	}
	return out
}

// constFormat is the text of an errorf format known statically: a string
// literal, a constant or top-level string of consts, or a sum of them.
func constFormat(e ast.Expr, consts map[string]string) (string, bool) {
	return foldString(e, func(id string) (string, bool) {
		v, ok := consts[id]
		return v, ok
	})
}

// foldString folds a string literal, a name ident resolves, a
// parenthesized one or a sum of them.
func foldString(e ast.Expr, ident func(string) (string, bool)) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.Ident:
		return ident(x.Name)
	case *ast.ParenExpr:
		return foldString(x.X, ident)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		a, ok := foldString(x.X, ident)
		if !ok {
			return "", false
		}
		b, ok := foldString(x.Y, ident)
		return a + b, ok
	}
	return "", false
}

// TestNegativeTemplatesReached counts the Go checker's errorf templates
// (negTemplates: a literal, constant or package-level format) that the agreement's negative cases reach: the Go messages
// of its single-file draws (singleDraws) and of its .neg folders
// (testdata/agree), each matched against every template of its code. It
// fails when fewer than negReachedFloor are reached, or when a template
// negDead calls unreachable is reached, and logs the unreached ones by
// code. A template no case reaches is a rule the Ergo-written checker is
// never asked about: a silent acceptance there passes the agreement.
func TestNegativeTemplatesReached(t *testing.T) {
	ts, unresolved := negTemplatesAndUnresolved(t)
	if len(unresolved) > 0 {
		t.Logf("%d errorf calls whose format no static reading resolves (their refusals are counted by no template):\n%s", len(unresolved), strings.Join(unresolved, "\n"))
	}
	var msgs [][2]string
	for _, d := range singleDraws(t, 1) {
		_, ds := d.check(d.src)
		for _, x := range ds {
			msgs = append(msgs, [2]string{x.Code, x.Message})
		}
	}
	err := filepath.WalkDir(filepath.Join(repoRoot(), "internal", "selfhostcheck", "testdata", "agree"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".neg.ergo") {
			return err
		}
		a, err := stage0front.CheckDir(filepath.Dir(p))
		if err != nil {
			return err
		}
		for _, x := range a.Diagnostics {
			msgs = append(msgs, [2]string{x.Code, x.Message})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string][]*negTemplate{}
	for _, tp := range ts {
		byCode[tp.code] = append(byCode[tp.code], tp)
	}
	for _, m := range msgs {
		// A template whose code is a variable ("code") may write any.
		for _, tp := range append(byCode[m[0]], byCode["code"]...) {
			if tp.re.MatchString(m[1]) {
				tp.hit++
			}
		}
	}
	type count struct{ total, hit, dead int }
	per := map[string]*count{}
	reached, dead, stage0 := 0, 0, 0
	var unreached, deadHit []string
	for _, tp := range ts {
		n := per[tp.code]
		if n == nil {
			n = &count{}
			per[tp.code] = n
		}
		n.total++
		why, isDead := negDead[tp.file+"\t"+tp.format]
		switch {
		case tp.hit > 0 && isDead:
			deadHit = append(deadHit, fmt.Sprintf("%s:%d %q (listed dead: %s)", tp.file, tp.line, tp.format, why))
			n.hit++
			reached++
		case tp.hit > 0:
			n.hit++
			reached++
		case isDead:
			n.dead++
			dead++
		default:
			unreached = append(unreached, fmt.Sprintf("%s\t%s:%d\t%q", tp.code, tp.file, tp.line, tp.format))
			if stage0Files[tp.file] {
				stage0++
			}
		}
	}
	var codes []string
	for c := range per {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var table []string
	for _, c := range codes {
		table = append(table, fmt.Sprintf("%s templates %d reached %d dead %d", c, per[c].total, per[c].hit, per[c].dead))
	}
	sort.Strings(unreached)
	t.Logf("reached %d of %d templates (%d dead, %d unreached, %d of them Stage-0 Go interop; %d Go messages):\n%s\nunreached:\n%s", reached, len(ts), dead, len(unreached), stage0, len(msgs), strings.Join(table, "\n"), strings.Join(unreached, "\n"))
	if len(deadHit) > 0 {
		t.Errorf("%d templates listed in negDead are reached; take them off the list:\n%s", len(deadHit), strings.Join(deadHit, "\n"))
	}
	if reached < negReachedFloor {
		t.Errorf("the negatives reach %d templates, fewer than negReachedFloor %d: a case that asked a rule is gone", reached, negReachedFloor)
	} else if reached > negReachedFloor {
		t.Logf("the negatives reach %d templates: raise negReachedFloor to %d", reached, reached)
	}
}

// stage0Files are the Go checker's files of Go interop: import go, extern
// go, go.New, go.Zero, go.As and the Go and C binding files, Stage-0 only
// and deleted at NB-7 (docs/specs/native-backend/architecture.md, lines
// 235 and 259: Stage-0 Go Interop Disposition). The counter counts their
// templates as any other; it prints how many of the unreached are theirs.
// The binding files' templates fire only while a binding loads through a
// GoBindings importer, which no single-file draw has.
var stage0Files = map[string]bool{
	"gofacts.go": true, "gobinding.go": true, "gowrites.go": true, "hostclauses.go": true,
	"cbind.go": true, "cbind_cb.go": true, "gonew.go": true, "goerror.go": true, "goany.go": true,
}

// negDead lists the templates no program reaches, keyed by file and
// format ("decl.go\t%s is …"), each with its proof: the pass that
// rejects every program first, or the condition no caller sets. Each is a
// finding for the Go checker's lane (dead code), not deleted here.
var negDead = map[string]string{
	"stmt.go\t%d names and %d values":                                                                          "syntax/decode.go (kVarSpec) gives a let spec at most one value, so varDecl's cases no value, one value per name and one value cover every spec",
	"stmt.go\t%d values returned, %d expected":                                                                 "syntax/decode.go (kReturnStmt) builds a return of at most one result",
	"patterns.go\t%s is not produced by the decided parser":                                                    "undecided names the nodes the decided parser never builds (syntax TestDecidedOnly); only a hand-built tree reaches it",
	"literals.go\tmalformed integer literal %s":                                                                "the scanner rejects a malformed integer literal first (S001: digits, separators, prefixes)",
	"literals.go\tmalformed rune literal %s":                                                                   "the scanner rejects a rune literal of no or several runes, or a bad escape, first (S001 invalid rune literal)",
	"literals.go\tmalformed float literal %s":                                                                  "the scanner rejects a malformed float literal first (S001: suffix, hexadecimal float)",
	"literals.go\tunexpected literal":                                                                          "the scanner makes only INT, FLOAT, DURATION, STRING and RUNE literals; an imaginary literal is S001",
	"match.go\ta record pattern names its type: T{F: p} (rows.md, Totality 1)":                                 "compiler/syntax parse_expr.ergo parsePatternCore builds a record pattern only after a type name (parseRecordPattern(p, typ) with some(typ)); `case {A: 1}` is S001 \"expected a pattern\"",
	"match.go\ta record pattern names its fields, %s{F: p} (rows.md, Totality 1)":                              "parseRecordPattern takes a key only as an identifier and refuses keyed and positional fields together (S001 \"a record pattern mixes keyed and positional fields\"), so a pattern whose first field is keyed has only identifier keys",
	"match.go\ta pattern is a literal, a type, a record, a tuple or a name, not a value (rows.md, Totality 1)": "constant is called only on a basic literal, a minus before a numeric literal (parsePatternCore) or a name of a *Const (match.go patternNameTests), each a constant: an invalid one returns before",
	"entry.go\tmachine %s declares both initial and step (runtime.md, Machines and actors 1)":                  "compiler/syntax parse_decl.ergo refuses a machine without initial or step first (S001 \"a machine sets initial and step\")",
	"expr.go\tx.(type) is not an expression; write match x { case T: … }":                                      "the parser builds no TypeGuard node: `.(` after an expression is the S001 habit habitTypeSwitch / habitTypeAssert (compiler/syntax parse_expr.ergo)",
}

// formatRegexp is a regexp matching the messages the fmt format writes.
func formatRegexp(format string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(format); i++ {
		if format[i] == '%' && i+1 < len(format) {
			j := i + 1
			for j < len(format) && strings.IndexByte("+-# 0123456789.", format[j]) >= 0 {
				j++
			}
			if j < len(format) && format[j] == '%' {
				b.WriteString("%")
			} else {
				b.WriteString("(?s:.*?)")
			}
			i = j
			continue
		}
		b.WriteString(regexp.QuoteMeta(format[i : i+1]))
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}
