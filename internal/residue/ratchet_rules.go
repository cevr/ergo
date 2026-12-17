package residue

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// legacyCeremonyRatchets are the 4 retiring ceremony ratchets permitted to
// keep a legacy "ceiling N" line until RSI-RETROACTIVE-ADOPT deletes them.
var legacyCeremonyRatchets = map[string]bool{
	"case-commas.ratchet":         true,
	"compact-catch.ratchet":       true,
	"one-field-key.ratchet":       true,
	"redundant-type-args.ratchet": true,
}

// structuralRatchetFiles are the structural ratchets held as sorted,
// shrink-only "site <canonical-key>" lists (no bare-number ceilings, no line numbers).
var structuralRatchetFiles = map[string]bool{
	"concept-file-names.ratchet":            true,
	"domain-imports-implementation.ratchet": true,
	"foreign-outside-adapter.ratchet":       true,
	"orphan-package.ratchet":                true,
	"with-at-entry.ratchet":                 true,
}

var countNamedTestPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i:(?:Has|All|Are|With|Contains))[0-9]+[A-Z]`),
	regexp.MustCompile(`[a-z][0-9]+(?:Builtins|Rules|Presets|Tests|Laws|Cases|Items|Checks|Files|Packages|Entries|Findings|Errors|Sites|Rows|Methods|Funcs|Decls|Fields|Variants|Arms|Modules|Units)\b`),
}

// NoNewBareNumberRatchetOrCountNamedTest holds two rules across the
// tracked tree:
//  1. Structural ratchets are sorted, unique, line-number-free "site <key>"
//     lists, and no new bare-number "ceiling N" ratchet is admitted outside
//     the 4 retiring ceremony ratchets (one-field-key, case-commas,
//     compact-catch, redundant-type-args); internal/stage0/stdlib/testdata/goshare.ratchet
//     holds sorted "<class>\t<count>" rows.
//  2. No test or law declaration embeds a count in its name (such as
//     RegistryHasAll72BuiltinsAnd7Presets).
func NoNewBareNumberRatchetOrCountNamedTest(t TB) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputsOf([]string{"*.ratchet", "*.ergo", "*_test.go"}) {
		if missing(filepath.Join(repo, rel)) {
			continue
		}
		var probs []string
		if strings.HasSuffix(rel, ".ratchet") {
			probs = memoFile("ratchet-rule", rel, func() []string {
				src, err := readFile(filepath.Join(repo, rel))
				if err != nil {
					return []string{fmt.Sprintf("%s: %v", rel, err)}
				}
				return ratchetFileProblems(rel, string(src))
			})
		} else if !strings.Contains("/"+filepath.ToSlash(rel), "/testdata/") {
			probs = memoFile("count-test-rule", rel, func() []string {
				src, err := readFile(filepath.Join(repo, rel))
				if err != nil {
					return []string{fmt.Sprintf("%s: %v", rel, err)}
				}
				return countNamedTestProblems(rel, string(src))
			})
		}
		for _, p := range probs {
			t.Error(p)
		}
	}
}

func ratchetFileProblems(rel, src string) []string {
	rel = filepath.ToSlash(rel)
	if legacyCeremonyRatchets[rel] {
		trimmed := strings.TrimSpace(src)
		rest, ok := strings.CutPrefix(trimmed, "ceiling ")
		if !ok {
			return []string{fmt.Sprintf("%s: legacy ceremony ratchet must be \"ceiling N\"", rel)}
		}
		if n, err := strconv.Atoi(strings.TrimSpace(rest)); err != nil || n < 0 {
			return []string{fmt.Sprintf("%s: invalid ceiling count %q", rel, rest)}
		}
		return nil
	}
	if rel == "internal/stage0/stdlib/testdata/goshare.ratchet" {
		return goShareRatchetProblems(rel, src)
	}

	var out []string
	isSiteRatchet := structuralRatchetFiles[rel]
	prevKey := ""
	for i, raw := range strings.Split(src, "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "ceiling ") || isDigits(line) {
			out = append(out, fmt.Sprintf("%s:%d: bare-number ratchet %q is refused; use sorted \"site <key>\" lines (legacy \"ceiling N\" is permitted only on the 4 retiring ceremony ratchets)", rel, lineNo, line))
			continue
		}
		if key, ok := strings.CutPrefix(line, "site "); ok {
			isSiteRatchet = true
			key = strings.TrimSpace(key)
			if key == "" {
				out = append(out, fmt.Sprintf("%s:%d: empty site key", rel, lineNo))
				continue
			}
			if hasTrailingLineNumber(key) {
				out = append(out, fmt.Sprintf("%s:%d: site key %q must not carry a line number", rel, lineNo, key))
			}
			if prevKey != "" && key <= prevKey {
				out = append(out, fmt.Sprintf("%s:%d: site key %q is out of sorted order or duplicated after %q", rel, lineNo, key, prevKey))
			}
			prevKey = key
			continue
		}
		if isSiteRatchet {
			out = append(out, fmt.Sprintf("%s:%d: structural ratchet line must start with \"site \", got %q", rel, lineNo, line))
		}
	}
	return out
}

func goShareRatchetProblems(rel, src string) []string {
	var out []string
	prev := ""
	seen := map[string]bool{}
	for i, raw := range strings.Split(src, "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "ceiling ") || isDigits(line) {
			out = append(out, fmt.Sprintf("%s:%d: bare-number ratchet %q is refused; use \"<class>\\t<count>\" lines", rel, lineNo, line))
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 2 {
			out = append(out, fmt.Sprintf("%s:%d: want \"<class>\\t<count>\", got %q", rel, lineNo, line))
			continue
		}
		class := fields[0]
		if seen[class] {
			out = append(out, fmt.Sprintf("%s:%d: duplicate class %q", rel, lineNo, class))
		}
		seen[class] = true
		if prev != "" && class < prev {
			out = append(out, fmt.Sprintf("%s:%d: class %q is out of sorted order after %q", rel, lineNo, class, prev))
		}
		prev = class
		if n, err := strconv.Atoi(fields[1]); err != nil || n < 0 {
			out = append(out, fmt.Sprintf("%s:%d: invalid count %q", rel, lineNo, fields[1]))
		}
	}
	return out
}

func hasTrailingLineNumber(key string) bool {
	idx := strings.LastIndex(key, ":")
	if idx < 0 || idx+1 >= len(key) {
		return false
	}
	return isDigits(key[idx+1:])
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isCountNamedTest(name string) bool {
	if strings.Contains(name, "MoreThan") || strings.Contains(name, "LessThan") || strings.Contains(name, "AtLeast") {
		return false
	}
	for _, re := range countNamedTestPatterns {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

func countNamedTestProblems(rel, src string) []string {
	rel = filepath.ToSlash(rel)
	var out []string
	if strings.HasSuffix(rel, "_test.go") {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, rel, src, 0)
		if err != nil {
			return nil
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil {
				continue
			}
			name := fn.Name.Name
			if strings.HasPrefix(name, "Test") && isCountNamedTest(name) {
				line := fset.Position(fn.Name.Pos()).Line
				out = append(out, fmt.Sprintf("%s:%d: test %s embeds a count in its name; name the invariant instead", rel, line, name))
			}
		}
		return out
	}
	if strings.HasSuffix(rel, ".ergo") {
		f, err := syntax.Parse(src)
		if err != nil || f == nil {
			return nil
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *syntax.TestDecl:
				if d.Name != nil && isCountNamedTest(d.Name.Name) {
					line, _ := f.Position(d.Name.Pos())
					out = append(out, fmt.Sprintf("%s:%d: test %s embeds a count in its name; name the invariant instead", rel, line, d.Name.Name))
				}
			case *syntax.LawDecl:
				if d.Name != nil && isCountNamedTest(d.Name.Name) {
					line, _ := f.Position(d.Name.Pos())
					out = append(out, fmt.Sprintf("%s:%d: law %s embeds a count in its name; name the invariant instead", rel, line, d.Name.Name))
				}
			}
		}
	}
	return out
}
