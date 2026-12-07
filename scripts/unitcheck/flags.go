package main

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// This file holds the static flag check: a done line or accept command that
// runs a repository tool with a flag the tool does not declare is refused at
// plan time, before a worker spends a run on it. The tool declarations are
// the authority for go run ./scripts/<tool> (parsed from its Go source) and
// the command own --help-all text for bin/ergo <subcommand>.

// flagTakesValue says whether the flag constructor flag takes a value. A
// false one is a switch.
var flagTakesValue = map[string]bool{
	"Bool":     false,
	"Func":     false,
	"String":   true,
	"Int":      true,
	"Int64":    true,
	"Uint":     true,
	"Uint64":   true,
	"Float64":  true,
	"Duration": true,
}

// flagConstructor names the argument that holds the flag name: field 0 for
// flag.String and friends, field 1 for the Var forms, whose first argument is
// the Value.
func flagConstructor(method string) (takes bool, nameArg int, ok bool) {
	if method == "Var" {
		return true, 1, true
	}
	if base, isVar := strings.CutSuffix(method, "Var"); isVar {
		takes, ok := flagTakesValue[base]
		return takes, 1, ok
	}
	takes, ok = flagTakesValue[method]
	return takes, 0, ok
}

// scriptFlags parses the flag declarations in scripts/<tool>/*.go. A tool
// whose own top-level files declare none (a custom parser) has an empty
// spec, and its invocations are not judged.
func (c *checker) scriptFlags(tool string) map[string]bool {
	if c.flagSpecs == nil {
		c.flagSpecs = map[string]map[string]bool{}
	}
	if spec, ok := c.flagSpecs[tool]; ok {
		return spec
	}
	spec := map[string]bool{}
	entries, err := os.ReadDir(c.abs(tool))
	if err == nil {
		fset := token.NewFileSet()
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(c.abs(tool), name), nil, 0)
			if err != nil {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				takes, nameArg, ok := flagConstructor(sel.Sel.Name)
				if !ok || len(call.Args) <= nameArg {
					return true
				}
				lit, ok := call.Args[nameArg].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				spec[s] = takes
				return true
			})
		}
	}
	c.flagSpecs[tool] = spec
	return spec
}

var (
	scriptToolRE = regexp.MustCompile(`^(?:\./)?(scripts/[A-Za-z0-9_.-]+)$`)
	ergoBinRE    = regexp.MustCompile(`(?:^|/)bin/ergo$`)
	helpFlagRE   = regexp.MustCompile(`(?:^|[\s(\[,])(--?[A-Za-z][A-Za-z0-9-]*)`)
)

// checkFlags refuses an invocation whose flag its tool does not declare. It
// reads both the done line and the accept commands: a bad flag is a check
// that can never pass, wherever it sits.
func (c *checker) checkFlags(u unit) {
	cmds := append([]string{u.DoneCmd}, splitTop(u.AcceptCmds, ";")...)
	bad, checked := 0, 0
	for _, cmd := range cmds {
		for _, clause := range splitTop(cmd, "&&") {
			words := shellWords(clause)
			for i := 0; i+2 < len(words); i++ {
				if words[i] != "go" || words[i+1] != "run" {
					continue
				}
				m := scriptToolRE.FindStringSubmatch(words[i+2])
				if m == nil {
					continue
				}
				spec := c.scriptFlags(m[1])
				if len(spec) == 0 {
					continue
				}
				checked++
				bad += c.checkFlagWords(m[1], spec, words[i+3:])
			}
			for i := 0; i+1 < len(words); i++ {
				if !ergoBinRE.MatchString(words[i]) || strings.HasPrefix(words[i+1], "-") {
					continue
				}
				// A command group ("verify mutants") takes its flags on the
				// second word; its help is not this word's.
				if i+2 < len(words) && !strings.HasPrefix(words[i+2], "-") {
					continue
				}
				sub := words[i+1]
				spec, ok := c.ergoFlagsOf(sub)
				if !ok {
					continue
				}
				checked++
				bad += c.checkFlagWords("ergo "+sub, spec, words[i+2:])
			}
		}
	}
	if bad > 0 {
		return
	}
	c.ok("flags", "%d tool invocation(s) name only declared flags", checked)
}

// checkFlagWords counts the words that start with - and are not in spec,
// skipping the value of a flag that takes one.
func (c *checker) checkFlagWords(where string, spec map[string]bool, args []string) int {
	bad := 0
	for j := 0; j < len(args); j++ {
		w := args[j]
		if w == "--" {
			break
		}
		if len(w) < 2 || w[0] != '-' {
			continue
		}
		name := strings.TrimLeft(w, "-")
		if k := strings.IndexByte(name, '='); k >= 0 {
			name = name[:k]
		}
		switch name {
		case "", "h", "help", "help-all":
			continue
		}
		takes, ok := spec[name]
		if !ok {
			c.fail("flags", "%s does not declare -%s: %s", where, name, oneLine(strings.Join(args, " "), 100))
			bad++
			continue
		}
		if takes && !strings.Contains(args[j], "=") {
			j++
		}
	}
	return bad
}

// ergoFlagsOf is the flag names in bin/ergo <sub> own help, the authority
// for a hand-parsed CLI. A missing binary or an unknown subcommand has no
// spec, and its invocations are not judged.
func (c *checker) ergoFlagsOf(sub string) (map[string]bool, bool) {
	if c.ergoFlags == nil {
		c.ergoFlags = map[string]map[string]bool{}
	}
	if m, done := c.ergoFlags[sub]; done {
		return m, len(m) > 0
	}
	bin := c.abs("bin/ergo")
	fi, err := os.Stat(bin)
	if err != nil || fi.Mode()&0o111 == 0 {
		c.ergoFlags[sub] = nil
		return nil, false
	}
	for _, arg := range []string{"--help-all", "--help"} {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		out, err := exec.CommandContext(ctx, bin, sub, arg).Output()
		cancel()
		if err != nil && len(bytes.TrimSpace(out)) == 0 {
			continue
		}
		m := map[string]bool{}
		for _, f := range helpFlagRE.FindAllStringSubmatch(string(out), -1) {
			m[strings.TrimLeft(f[1], "-")] = false
		}
		if len(m) > 0 {
			c.ergoFlags[sub] = m
			return m, true
		}
	}
	c.ergoFlags[sub] = nil
	return nil, false
}

// shellWords splits a simple command into words: quotes and backslash
// escapes are honoured, and scanning stops at the first unquoted control
// operator, which starts another command. Parentheses separate words but do
// not end the command, so a (cd DIR && ...) group is read.
func shellWords(s string) []string {
	var out []string
	var b strings.Builder
	quote := byte(0)
	esc, inWord := false, false
	flush := func() {
		if inWord {
			out = append(out, b.String())
			b.Reset()
			inWord = false
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if esc {
			b.WriteByte(ch)
			esc, inWord = false, true
			continue
		}
		if quote != 0 {
			if ch == '\\' && quote == '"' {
				esc = true
				continue
			}
			if ch == quote {
				quote = 0
				continue
			}
			b.WriteByte(ch)
			inWord = true
			continue
		}
		switch ch {
		case '\'', '"', 0x60:
			quote = ch
			inWord = true
		case '\\':
			esc = true
		case ' ', '\t', '\n':
			flush()
		case '(', ')':
			flush()
		case ';', '&', '|', '<', '>':
			flush()
			return out
		default:
			b.WriteByte(ch)
			inWord = true
		}
	}
	flush()
	return out
}

// goTestValueFlags are the go test flags that take a value, so the word
// after one is a value and not the package argument.
var goTestValueFlags = map[string]bool{
	"bench": true, "benchtime": true, "blockprofile": true, "blockprofilerate": true,
	"count": true, "cpu": true, "cpuprofile": true, "covermode": true,
	"coverpkg": true, "coverprofile": true, "exec": true, "fuzz": true,
	"fuzzminimizetime": true, "fuzztime": true, "gcflags": true, "ldflags": true,
	"list": true, "memprofile": true, "memprofilerate": true, "mutexprofile": true,
	"mutexprofilefraction": true, "o": true, "outputdir": true, "p": true,
	"parallel": true, "run": true, "shuffle": true, "skip": true, "tags": true,
	"timeout": true, "trace": true, "vet": true,
}

type goTestFilter struct{ re, pkg string }

// goTestFilters reads the -run filter and package of each go test command in
// a clause.
func goTestFilters(clause string) []goTestFilter {
	words := shellWords(clause)
	var out []goTestFilter
	for i := 0; i+1 < len(words); i++ {
		if words[i] != "go" || words[i+1] != "test" {
			continue
		}
		var f goTestFilter
		for j := i + 2; j < len(words); j++ {
			w := words[j]
			if strings.HasPrefix(w, "-") {
				name := strings.TrimLeft(w, "-")
				val := ""
				if k := strings.IndexByte(name, '='); k >= 0 {
					name, val = name[:k], name[k+1:]
				}
				if name == "run" {
					if val != "" {
						f.re = val
					} else if j+1 < len(words) {
						j++
						f.re = words[j]
					}
					continue
				}
				if val == "" && goTestValueFlags[name] {
					j++
				}
				continue
			}
			if f.pkg == "" {
				f.pkg = w
			}
		}
		if f.re != "" && f.pkg != "" {
			out = append(out, f)
		}
	}
	return out
}

// checkTestFilters runs go test -list on every go test -run filter in the
// done line and the accept commands: a filter that matches no test can never
// pass unless a writable path can add the test file it should match, and a
// line that can never pass must be refused at plan time.
func (c *checker) checkTestFilters(u unit) {
	writable := u.writable()
	seen := map[string]bool{}
	checked, bad := 0, 0
	cmds := append([]string{u.DoneCmd}, splitTop(u.AcceptCmds, ";")...)
	for _, cmd := range cmds {
		for _, clause := range splitTop(cmd, "&&") {
			for _, f := range goTestFilters(clause) {
				pkg := strings.TrimPrefix(f.pkg, "./")
				if pkg == "..." || strings.HasSuffix(pkg, "/...") || strings.HasPrefix(pkg, "..") || strings.HasPrefix(pkg, "/") {
					continue
				}
				key := f.re + "\x00" + pkg
				if seen[key] {
					continue
				}
				seen[key] = true
				checked++
				matches, err := c.listTests(f.re, f.pkg)
				if err != nil {
					if strings.Contains(err.Error(), "go.mod file not found") || strings.Contains(err.Error(), "cannot find main module") {
						c.warn("test-filter", "%v", err)
					} else {
						c.fail("test-filter", "%v", err)
						bad++
					}
					continue
				}
				if matches > 0 {
					continue
				}
				if canAddTest(writable, pkg) {
					c.ok("test-filter", "go test -run %s %s matches no test yet; writable_paths can add one", f.re, f.pkg)
					continue
				}
				c.fail("test-filter", "go test -run %s %s matches no test and writable_paths cannot write %s/*_test.go: the line can never go green", f.re, f.pkg, pkg)
				bad++
			}
		}
	}
	if bad == 0 {
		c.ok("test-filter", "%d go test -run filter(s) match a test or can be given one", checked)
	}
}

var testListRE = regexp.MustCompile(`^(?:Test|Example|Benchmark|Fuzz)[A-Za-z0-9_]*$`)

// listTests counts the tests go test -list names for filter re in pkg.
func (c *checker) listTests(re, pkg string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-list", re, pkg)
	cmd.Dir = c.repo
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return 0, fmt.Errorf("go test -list %s %s timed out; filter not judged", re, pkg)
	}
	if err != nil {
		return 0, fmt.Errorf("go test -list %s %s: %v: %s", re, pkg, err, oneLine(out.String(), 140))
	}
	n := 0
	for _, line := range strings.Split(out.String(), "\n") {
		if testListRE.MatchString(strings.TrimSpace(line)) {
			n++
		}
	}
	return n, nil
}

// canAddTest says whether a writable pattern can write a _test.go file
// directly under pkg, the file a go test -run filter would then match.
func canAddTest(writable []string, pkg string) bool {
	for _, p := range writable {
		p = strings.TrimPrefix(p, "./")
		if p == "**" || p == "*" {
			return true
		}
		dir, base := path.Split(p)
		dir = strings.TrimSuffix(dir, "/")
		if dir != pkg && !matchGlob(dir, pkg) {
			continue
		}
		if strings.HasSuffix(base, "_test.go") {
			return true
		}
		if ok, _ := filepath.Match(base, "x_test.go"); ok {
			return true
		}
	}
	return false
}
