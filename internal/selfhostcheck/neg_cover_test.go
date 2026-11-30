package selfhostcheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketchfront"
)

// TestNegCoverage is the measure of the agreement's silent-miss surface:
// per Go checker code, how many of the errorf templates of
// internal/sketch/check at least one negative case of
// TestCompilerCheckAgrees reaches (the fixtures, the v1 .neg files, the
// .neg folders of testdata/agree and the seeded programs). A template no
// negative reaches is a rejection the Ergo checker is never asked for. It
// writes the counts and the unreached templates to the file
// NEG_COVER_OUT names, and is skipped without it (a report, not a pass or
// fail; CHECK-NEG-COVER turns its unreached rows into .neg cases).
func TestNegCoverage(t *testing.T) {
	report := os.Getenv("NEG_COVER_OUT")
	if report == "" {
		t.Skip("NEG_COVER_OUT names no report file")
	}
	type tmpl struct {
		code, format, at string
		re               *regexp.Regexp
		hit              int
	}
	codes := map[string]string{}
	fset := token.NewFileSet()
	dir := filepath.Join(repoRoot(), "internal", "sketch", "check")
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ts []*tmpl
	dynamic := 0
	for _, p := range pkgs {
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
				code := ""
				if id, ok := ce.Args[1].(*ast.Ident); ok {
					code = id.Name
				}
				bl, ok := ce.Args[2].(*ast.BasicLit)
				if !ok {
					dynamic++
					return true
				}
				format, _ := strconv.Unquote(bl.Value)
				pos := fset.Position(ce.Pos())
				ts = append(ts, &tmpl{code: code, format: format, at: fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line), re: formatRegexp(format)})
				return true
			})
		}
	}
	var msgs []string
	add := func(ds []check.Diagnostic) {
		for _, d := range ds {
			msgs = append(msgs, d.Code+"\x00"+d.Message)
		}
	}
	for _, glob := range []string{"internal/sketch/check/testdata/fixtures/negative/*.ergo", "internal/sketch/check/testdata/v1/*.neg.ergo"} {
		files, _ := filepath.Glob(filepath.Join(repoRoot(), glob))
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			_, ds := check.CheckSource(string(src))
			add(ds)
		}
	}
	negDirs := 0
	filepath.WalkDir(filepath.Join(repoRoot(), "internal", "selfhostcheck", "testdata", "agree"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".neg.ergo") {
			a, err := sketchfront.CheckDir(filepath.Dir(p))
			if err == nil {
				negDirs++
				for _, x := range a.Diagnostics {
					msgs = append(msgs, x.Code+"\x00"+x.Message)
				}
			}
		}
		return nil
	})
	for seed := uint32(1); seed <= 300; seed++ {
		_, ds := check.CheckSource(flowProgram(seed))
		add(ds)
	}
	for seed := uint32(1); seed <= 60; seed++ {
		_, ds := check.CheckSource(borrowProgram(seed))
		add(ds)
		_, ds = check.CheckSource(blockProgram(seed))
		add(ds)
	}
	for seed := uint32(1); seed <= 120; seed++ {
		_, ds := check.CheckSource(literalProgram(seed))
		add(ds)
	}
	for _, d := range unusedDraws(unusedPool(t)) {
		_, ds := check.CheckSource(d.src)
		add(ds)
	}
	unmatched := map[string]int{}
	present := map[string]int{}
	for _, m := range msgs {
		c, _, _ := strings.Cut(m, "\x00")
		present[c]++
	}
	for _, m := range msgs {
		code, msg, _ := strings.Cut(m, "\x00")
		found := false
		for _, tp := range ts {
			if codes[tp.code] == code && tp.re.MatchString(msg) {
				tp.hit++
				found = true
			}
		}
		if !found {
			unmatched[code]++
		}
	}
	type row struct{ total, hit int }
	per := map[string]*row{}
	var miss []string
	for _, tp := range ts {
		c := codes[tp.code]
		if c == "" {
			c = tp.code
		}
		if per[c] == nil {
			per[c] = &row{}
		}
		per[c].total++
		if tp.hit > 0 {
			per[c].hit++
		} else {
			miss = append(miss, fmt.Sprintf("%s\t%s\t%q", c, tp.at, tp.format))
		}
	}
	var keys []string
	for k := range per {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	codesHit := 0
	for _, k := range keys {
		if per[k].hit > 0 {
			codesHit++
		}
		out = append(out, fmt.Sprintf("%s templates %d reached %d", k, per[k].total, per[k].hit))
	}
	sort.Strings(miss)
	head := fmt.Sprintf("negative messages %d (agree .neg folders %d), literal templates %d (dynamic formats %d), codes %d with a reached template %d; unmatched messages by code %v; negative messages by code %v; all codes %v", len(msgs), negDirs, len(ts), dynamic, len(keys), codesHit, unmatched, present, codes)
	os.WriteFile(report, []byte(head+"\n"+strings.Join(out, "\n")+"\n\nunreached:\n"+strings.Join(miss, "\n")+"\n"), 0o644)
	t.Log(head)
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
