// Command nativesurvey measures how far the native route reaches (NB-4's
// progress measure): for every main of examples/*/cmd/* and compiler/cmd/*
// it builds the one-package IR file (ERGO_LOWER=single ergo build -work),
// then runs nativeagree forms (each function's refusal) and nativeagree
// externs (the externs it calls) on it, and prints:
//
//   - the functions the native route lowers today out of those the mains
//     reach, by tree (compiler, examples, modules, std), and the packages
//     whose every reached function lowers;
//   - the examples' unlowered forms: each function's first refusal, the
//     root cause where a type is left out, counted;
//   - std's distinct Go-bound func externs, grouped by what they need
//     natively, and how many the examples and the compiler reach.
//
// Usage: go run ./scripts/nativesurvey -ergo bin/ergo -nativeagree BIN -dir CACHE
// A main whose forms file is already in CACHE is not built again.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() {
	ergo := flag.String("ergo", "bin/ergo", "the ergo CLI")
	tool := flag.String("nativeagree", "", "the nativeagree binary (cd compiler && ergo build -o BIN ./cmd/nativeagree)")
	dir := flag.String("dir", "", "the cache directory of the mains' forms and externs")
	flag.Parse()
	if *tool == "" || *dir == "" {
		fmt.Fprintln(os.Stderr, "usage: nativesurvey -ergo ERGO -nativeagree BIN -dir CACHE")
		os.Exit(2)
	}
	root, err := os.Getwd()
	must(err)
	ergoBin, err := filepath.Abs(*ergo)
	must(err)
	must(os.MkdirAll(*dir, 0o755))
	var mains []string
	for _, pat := range []string{"examples/*/cmd/*", "compiler/cmd/*"} {
		ms, err := filepath.Glob(filepath.Join(root, pat))
		must(err)
		mains = append(mains, ms...)
	}
	for _, m := range mains {
		survey(root, ergoBin, *tool, *dir, m)
	}
	report(root, *dir)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "nativesurvey:", err)
		os.Exit(1)
	}
}

// key is the cache name of the main m.
func key(root, m string) string {
	rel, _ := filepath.Rel(root, m)
	return strings.ReplaceAll(rel, "/", "_")
}

func survey(root, ergo, tool, dir, m string) {
	k := key(root, m)
	forms := filepath.Join(dir, k+".forms")
	if st, err := os.Stat(forms); err == nil && st.Size() > 0 {
		return
	}
	cwd := root
	if strings.HasPrefix(k, "compiler_") {
		cwd = filepath.Join(root, "compiler")
	}
	bin := filepath.Join(dir, k+".bin")
	cmd := exec.Command(ergo, "build", "-work", "-o", bin, m)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "ERGO_LOWER=single")
	out, _ := cmd.CombinedOutput()
	os.Remove(bin)
	work := ""
	for _, line := range strings.Split(string(out), "\n") {
		if w, ok := strings.CutPrefix(line, "WORK="); ok {
			work = w
		}
	}
	if work == "" {
		fmt.Fprintf(os.Stderr, "nativesurvey: %s does not build; left out\n", k)
		return
	}
	ir := filepath.Join(work, "ergoir.json")
	for _, sub := range []string{"externs", "forms"} {
		var stdout bytes.Buffer
		c := exec.Command(tool, sub, ir)
		c.Stdout, c.Stderr = &stdout, os.Stderr
		if err := c.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "nativesurvey: nativeagree %s %s: %v\n", sub, k, err)
			return
		}
		must(os.WriteFile(filepath.Join(dir, k+"."+sub), stdout.Bytes(), 0o644))
	}
}

type fn struct {
	tree, pkg string
	why       string
}

func report(root, dir string) {
	lane := root + "/"
	names, err := os.ReadDir(dir)
	must(err)
	fns := map[string]fn{}
	reachedEx, reachedC := map[string]bool{}, map[string]bool{}
	mains := 0
	for _, n := range names {
		k, ok := strings.CutSuffix(n.Name(), ".forms")
		if !ok {
			continue
		}
		mains++
		isC := strings.HasPrefix(k, "compiler_cmd_")
		home := "compiler"
		if !isC {
			ex, _, _ := strings.Cut(strings.TrimPrefix(k, "examples_"), "_cmd_")
			home = "examples/" + ex
		}
		text, err := os.ReadFile(filepath.Join(dir, n.Name()))
		must(err)
		for _, line := range strings.Split(string(text), "\n") {
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) != 3 {
				continue
			}
			file, name, why := parts[0], parts[1], parts[2]
			path := home + "/" + file
			switch {
			case strings.HasPrefix(file, lane):
				path = strings.TrimPrefix(file, lane)
			case strings.HasPrefix(file, "std/"):
				path = file
			}
			tree, _, _ := strings.Cut(path, "/")
			k := path + "\t" + name
			// One function judged in several programs lowers when it lowers in any.
			if prev, ok := fns[k]; !ok || prev.why != "" && why == "" {
				fns[k] = fn{tree: tree, pkg: filepath.Dir(path), why: why}
			}
		}
		if text, err := os.ReadFile(filepath.Join(dir, k+".externs")); err == nil {
			for _, x := range strings.Fields(string(text)) {
				if isC {
					reachedC[x] = true
				} else {
					reachedEx[x] = true
				}
			}
		}
	}
	fmt.Printf("mains surveyed: %d\n(a) functions the native route lowers today / reached:\n", mains)
	type count struct{ n, ok int }
	add := func(m map[string]*count, k string, ok bool) {
		if m[k] == nil {
			m[k] = &count{}
		}
		m[k].n++
		if ok {
			m[k].ok++
		}
	}
	trees, pkgs := map[string]*count{}, map[string]*count{}
	pkgTree := map[string]string{}
	for _, f := range fns {
		add(trees, f.tree, f.why == "")
		add(pkgs, f.pkg, f.why == "")
		pkgTree[f.pkg] = f.tree
	}
	all := count{}
	for _, t := range sorted(trees) {
		fmt.Printf("  %s: %d / %d\n", t, trees[t].ok, trees[t].n)
		all.n += trees[t].n
		all.ok += trees[t].ok
	}
	fmt.Printf("  all: %d / %d\n  packages whose every reached function lowers / packages:\n", all.ok, all.n)
	wholeBy := map[string]*count{}
	var whole []string
	for _, p := range sorted(pkgs) {
		t := pkgTree[p]
		if wholeBy[t] == nil {
			wholeBy[t] = &count{}
		}
		wholeBy[t].n++
		if pkgs[p].ok == pkgs[p].n {
			wholeBy[t].ok++
			whole = append(whole, fmt.Sprintf("%s(%d)", p, pkgs[p].n))
		}
	}
	for _, t := range sorted(wholeBy) {
		fmt.Printf("    %s: %d / %d\n", t, wholeBy[t].ok, wholeBy[t].n)
	}
	fmt.Printf("    whole: %s\n", strings.Join(whole, " "))
	forms := map[string]int{}
	exN, exOK := 0, 0
	for _, f := range fns {
		if f.tree != "examples" {
			continue
		}
		exN++
		if f.why == "" {
			exOK++
			continue
		}
		forms[form(f.why)]++
	}
	fmt.Printf("(c) the examples' unlowered forms (first refusal per function, the root cause of a type left out), %d functions, %d lowered:\n", exN, exOK)
	type kv struct {
		k string
		v int
	}
	var fl []kv
	for k, v := range forms {
		fl = append(fl, kv{k, v})
	}
	sort.Slice(fl, func(i, j int) bool { return fl[i].v > fl[j].v || fl[i].v == fl[j].v && fl[i].k < fl[j].k })
	for i, x := range fl {
		if i == 30 {
			break
		}
		fmt.Printf("  %d\t%s\n", x.v, x.k)
	}
	stdExterns(root, reachedEx, reachedC)
}

func sorted[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

var (
	rootCause = regexp.MustCompile(`\((.*)\)$`)
	digits    = regexp.MustCompile(`\d+`)
	quoted    = regexp.MustCompile(`"[^"]*"`)
)

// form is the unlowered form a refusal names.
func form(why string) string {
	w := why
	if _, rest, ok := strings.Cut(why, ": "); ok {
		w = rest
	}
	if m := rootCause.FindStringSubmatch(w); m != nil {
		w = m[1]
	}
	switch {
	case strings.HasPrefix(w, "extern "):
		return "an extern not in the runtime's table"
	case strings.HasPrefix(w, "call of ") && strings.Contains(w, "no function of this package"):
		return "a call of a function that does not lower"
	case strings.HasPrefix(w, "method ") && strings.HasSuffix(w, " not found"):
		return "a call of a method that does not lower"
	}
	if t, ok := strings.CutPrefix(w, "type "); ok {
		switch {
		case strings.HasPrefix(t, "map["):
			return "type: map"
		case strings.HasPrefix(t, "float"):
			return "type: float"
		case strings.Contains(t, "Scope"):
			return "type: ergo.Scope (scopes)"
		case strings.Contains(t, "["):
			base, _, _ := strings.Cut(t, "[")
			return "type: generic instance (" + base + "[...])"
		}
		if i := strings.LastIndex(t, "__"); i >= 0 {
			t = t[i+2:]
		}
		return "type: " + t
	}
	w = digits.ReplaceAllString(quoted.ReplaceAllString(w, "S"), "K")
	if len(w) > 90 {
		w = w[:90]
	}
	return w
}

var externLine = regexp.MustCompile(`^extern go (\S+) func `)

// stdExterns prints std's distinct Go-bound func externs by what each
// needs natively (a heuristic on the Go package path and name), declared
// and reached.
func stdExterns(root string, ex, comp map[string]bool) {
	declared := map[string]string{}
	std := filepath.Join(root, "internal", "sketch", "std")
	must(filepath.WalkDir(std, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".ergo") || strings.HasSuffix(p, "_test.ergo") {
			return err
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(std, filepath.Dir(p))
		for _, line := range strings.Split(string(text), "\n") {
			if m := externLine.FindStringSubmatch(line); m != nil {
				if _, ok := declared[m[1]]; !ok {
					declared[m[1]] = rel
				}
			}
		}
		return nil
	}))
	type g struct{ declared, ex, comp, either int }
	groups := map[string]*g{}
	gostd := 0
	for x, rel := range declared {
		if strings.HasPrefix(rel, "gostd") {
			gostd++
		}
		c := need(x)
		if groups[c] == nil {
			groups[c] = &g{}
		}
		groups[c].declared++
		if ex[x] {
			groups[c].ex++
		}
		if comp[x] {
			groups[c].comp++
		}
		if ex[x] || comp[x] {
			groups[c].either++
		}
	}
	undeclared := 0
	for x := range ex {
		if _, ok := declared[x]; !ok {
			undeclared++
		}
	}
	for x := range comp {
		if _, ok := declared[x]; !ok && !ex[x] {
			undeclared++
		}
	}
	fmt.Printf("(b) std's distinct Go-bound func externs: %d (%d in std/gostd, the Go standard library's bindings)\n  need: declared, reached by examples, by the compiler's commands, by either\n", len(declared), gostd)
	for _, c := range sorted(groups) {
		x := groups[c]
		fmt.Printf("  %s: %d, %d, %d, %d\n", c, x.declared, x.ex, x.comp, x.either)
	}
	fmt.Printf("  reached and not declared by std (runtime calls the builder writes): %d; distinct reached: examples %d, compiler %d\n", undeclared, len(ex), len(comp))
}

var (
	needSQL     = regexp.MustCompile(`^(database/sql|plugin)|sqlite`)
	needCrypto  = regexp.MustCompile(`^crypto|tls|x509|digest|hmac|totp`)
	nameCrypto  = regexp.MustCompile(`Tls|TLS|Sha\d|Hmac|Crypto|Cipher|Digest`)
	needNet     = regexp.MustCompile(`^net(/|$)`)
	nameNet     = regexp.MustCompile(`Http|HTTP|Net|Dial|Listen|Socket|Conn|Dns|DNS|Websocket|Smtp`)
	needProc    = regexp.MustCompile(`^(os/exec|os/signal|syscall|runtime(/(pprof|trace|debug|metrics|coverage))?$|testing|expvar|os/user)`)
	nameProc    = regexp.MustCompile(`Exec|Process|Signal|Env|Args|Exit|Pid|Getwd|Hostname`)
	needFiles   = regexp.MustCompile(`^(os|io|io/fs|io/ioutil|path/filepath|time|bufio|embed|log|log/slog|log/syslog)$|hostfs`)
	nameFiles   = regexp.MustCompile(`File|Fs|FS|Dir|Read|Write|Stat|Open|Path|Time|Clock|Sleep|Now|Timer|Tick|Stdout|Stderr|Stdin|IO|Print|Terminal|Tz|Zone`)
	needTasks   = regexp.MustCompile(`^(sync|sync/atomic|context|runtime)$`)
	nameTasks   = regexp.MustCompile(`Actor|Task|Scope|Machine|Queue|Chan|Mailbox|PubSub|Owner|Static|Ref|Tx|Stm|STM|Spawn|Join|Fiber|Supervis|Restart|Lock|Mutex|Atomic|Once|Wait|Interrupt|Cancel|Go[A-Z]|Unreachable|Defect|Panic`)
	runtimePath = regexp.MustCompile(`^runtime/(v1|rt)$`)
)

// need is what the extern x (PATH.NAME) needs natively.
func need(x string) string {
	dot := strings.LastIndex(x, ".")
	if dot < 0 {
		return "pure"
	}
	p, name := strings.TrimPrefix(x[:dot], "ergo.local/prototype/"), x[dot+1:]
	switch {
	case needSQL.MatchString(p) || strings.Contains(name, "Sql"):
		return "sqlite-or-c"
	case needCrypto.MatchString(p) || nameCrypto.MatchString(name):
		return "tls-crypto"
	case needNet.MatchString(p) || nameNet.MatchString(name):
		return "network"
	case needProc.MatchString(p) || nameProc.MatchString(name):
		return "process"
	case needFiles.MatchString(p) || nameFiles.MatchString(name):
		return "files-time"
	case runtimePath.MatchString(p) && nameTasks.MatchString(name) || needTasks.MatchString(p):
		return "runtime-tasks"
	}
	return "pure"
}
