package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// A Pkg is one package of a closure.
type Pkg struct {
	Path      string            // its import path
	Kind      string            // "compiler", "std" or "module"
	Dir       string            // its folder, relative to the repository root
	Funcs     int               // its functions a build compiles (reached)
	AllFuncs  int               // every top-level func it declares
	FuncNames []string          // reached func names in declaration order (len == Funcs)
	GoImp     []string          // "file: import go path" sites a reached declaration uses
	Deps      map[string]string // import path -> "file:declaration", the first reached user
	Chain     []string          // the shortest import chain from the root to it, root first
}

// A Closure is every package a command's build reaches.
type Closure struct {
	Roots []string
	Cuts  []string // "from=to" import edges left out (a projection)
	Pkgs  []Pkg    // in breadth-first order from the roots
}

// The build closure is counted per declaration: a build compiles a
// package's exported declarations, its main, and what they name, never a
// law or a test nor a helper only laws and tests name; a function whose
// first parameter is an unexported type of its package is that type's
// method and is compiled when the type is. An import counts when a
// compiled declaration names it (alias.). The count reads text, not the
// checker's result: a name that a compiled body mentions (even as a field
// or a local) reaches every declaration of that name, so it over-counts,
// never under-counts.

type decl struct {
	kind, name, body string
	file             int
}

type file struct {
	name    string
	imports []imp
}

type imp struct {
	goImport    bool
	alias, path string
}

var (
	nameAfterKind = regexp.MustCompile(`^\w+\s+(?:mut\s+)?([A-Za-z_]\w*)`)
	funcName      = regexp.MustCompile(`^func\s+([A-Za-z_]\w*)`)
	externFunc    = regexp.MustCompile(`\bfunc\s+([A-Za-z_]\w*)`)
	externType    = regexp.MustCompile(`^extern\s+\S+\s+\S+\s+(?:type\s+)?([A-Za-z_]\w*)`)
	recvOf        = regexp.MustCompile(`^func\s+[A-Za-z_]\w*(?:\[[^\]]*\])?\(\s*(?:mut\s+)?[A-Za-z_]\w*\s+(?:mut\s+)?\*?([A-Za-z_]\w*)`)
	memberLaw     = regexp.MustCompile(`^(\s+)(?:law|test)\s`)
	ident         = regexp.MustCompile(`(\.?)([A-Za-z_]\w*)`)
)

// strip blanks comments and the text of string and rune literals, keeping
// newlines, so only code is read.
func strip(src string) string {
	b := []byte(src)
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			if i < len(b) {
				out = append(out, '\n')
			}
		case c == '"' || c == '\'' || c == '`':
			out = append(out, c, c)
			i++
			for i < len(b) && b[i] != c {
				if b[i] == '\\' && c != '`' {
					i++
				} else if b[i] == '\n' {
					if c != '`' {
						break
					}
					out = append(out, '\n')
				}
				i++
			}
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

func parseFile(src string, fi int, f *file) []decl {
	var decls []decl
	cur, sub := -1, -1
	subEnd := ""
	for _, line := range strings.Split(strip(src), "\n") {
		if sub >= 0 {
			decls[sub].body += line + "\n"
			if line == subEnd {
				sub = -1
			}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "import "); ok {
			fs := strings.Fields(rest)
			if len(fs) == 0 {
				continue
			}
			im := imp{}
			if fs[0] == "go" {
				im.goImport = true
				fs = fs[1:]
			}
			if len(fs) == 0 {
				continue
			}
			im.path = fs[len(fs)-1]
			im.alias = im.path[strings.LastIndex(im.path, "/")+1:]
			if len(fs) > 1 {
				im.alias = fs[0]
			}
			f.imports = append(f.imports, im)
			continue
		}
		if line != "" && line[0] >= 'a' && line[0] <= 'z' {
			kind := strings.FieldsFunc(line, func(r rune) bool { return unicode.IsSpace(r) || r == '(' || r == '[' || r == '{' })[0]
			var m []string
			switch kind {
			case "func":
				m = funcName.FindStringSubmatch(line)
			case "extern":
				if m = externFunc.FindStringSubmatch(line); m == nil {
					m = externType.FindStringSubmatch(line)
				}
			default:
				m = nameAfterKind.FindStringSubmatch(line)
			}
			name := ""
			if m != nil {
				name = m[1]
			}
			decls = append(decls, decl{kind: kind, name: name, body: line + "\n", file: fi})
			cur = len(decls) - 1
			continue
		}
		if cur < 0 {
			continue
		}
		if m := memberLaw.FindStringSubmatch(line); m != nil {
			decls = append(decls, decl{kind: "law", body: line + "\n", file: fi})
			if !strings.HasSuffix(strings.TrimSpace(line), "}") {
				sub, subEnd = len(decls)-1, m[1]+"}"
			}
			continue
		}
		decls[cur].body += line + "\n"
	}
	return decls
}

func exported(name string) bool { return name != "" && name[0] >= 'A' && name[0] <= 'Z' }

func isTest(d decl) bool { return d.kind == "law" || d.kind == "test" }

// readPkg reads the package in dir and counts what a build of it compiles.
func readPkg(repo, dir string) (Pkg, error) {
	p := Pkg{Dir: dir, Deps: map[string]string{}}
	ents, err := os.ReadDir(filepath.Join(repo, dir))
	if err != nil {
		return p, err
	}
	var files []file
	var decls []decl
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".ergo") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo, dir, e.Name()))
		if err != nil {
			return p, err
		}
		files = append(files, file{name: e.Name()})
		decls = append(decls, parseFile(string(src), len(files)-1, &files[len(files)-1])...)
	}
	byName := map[string][]int{}
	types := map[string]bool{}
	for i, d := range decls {
		if d.name != "" {
			byName[d.name] = append(byName[d.name], i)
		}
		if d.kind == "type" {
			types[d.name] = true
		}
	}
	methods := map[string][]int{}
	isMethod := map[int]bool{}
	reached := make([]bool, len(decls))
	var queue []int
	reach := func(i int) {
		if !reached[i] {
			reached[i] = true
			queue = append(queue, i)
		}
	}
	for i, d := range decls {
		if isTest(d) {
			continue
		}
		if d.kind == "func" {
			if m := recvOf.FindStringSubmatch(d.body); m != nil && types[m[1]] && !exported(m[1]) {
				methods[m[1]] = append(methods[m[1]], i)
				isMethod[i] = true
				continue
			}
		}
		if exported(d.name) || d.name == "main" || d.name == "" {
			reach(i)
		}
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		d := decls[i]
		if d.kind == "type" {
			for _, j := range methods[d.name] {
				reach(j)
			}
		}
		for _, m := range ident.FindAllStringSubmatch(d.body, -1) {
			for _, j := range byName[m[2]] {
				if !isTest(decls[j]) && !(m[1] == "." && isMethod[j]) {
					reach(j)
				}
			}
		}
	}
	for i, d := range decls {
		if d.kind == "func" {
			p.AllFuncs++
			if reached[i] {
				p.Funcs++
				p.FuncNames = append(p.FuncNames, d.name)
			}
		}
	}
	for fi, f := range files {
		for _, im := range f.imports {
			use := regexp.MustCompile(`\b` + regexp.QuoteMeta(im.alias) + `\.`)
			for i, d := range decls {
				if d.file != fi || !reached[i] || !use.MatchString(d.body) {
					continue
				}
				if im.goImport {
					p.GoImp = append(p.GoImp, f.name+": import go "+im.path)
				} else if _, ok := p.Deps[im.path]; !ok {
					p.Deps[im.path] = f.name + ":" + d.name
				}
				break
			}
		}
	}
	return p, nil
}

// resolve is the folder (relative to the repository) and kind of an Ergo
// import path: compiler/... in the compiler module, else std, else modules.
func resolve(repo, path string) (string, string) {
	if path == "compiler" || strings.HasPrefix(path, "compiler/") {
		return path, "compiler"
	}
	for _, k := range [][2]string{{"std", "std"}, {"modules", "module"}} {
		if st, err := os.Stat(filepath.Join(repo, k[0], path)); err == nil && st.IsDir() {
			return k[0] + "/" + path, k[1]
		}
	}
	return "", ""
}

// Of is the build closure of the packages at import paths roots (a command
// package is its folder under the repository, such as compiler/cmd/ergo).
func Of(repo string, roots ...string) (Closure, error) { return OfCut(repo, nil, roots...) }

// OfCut is Of without the import edges cuts ("from=to"): the closure as it
// will be once those edges are cut.
func OfCut(repo string, cuts []string, roots ...string) (Closure, error) {
	c := Closure{Roots: roots, Cuts: cuts}
	index := map[string]bool{}
	type item struct {
		path, dir, kind string
		chain           []string
	}
	var queue []item
	for _, r := range roots {
		dir, kind := resolve(repo, r)
		if dir == "" {
			return c, fmt.Errorf("%s: no package folder", r)
		}
		queue = append(queue, item{r, dir, kind, []string{r}})
	}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if index[it.path] {
			continue
		}
		index[it.path] = true
		p, err := readPkg(repo, it.dir)
		if err != nil {
			return c, fmt.Errorf("%s: %w", it.path, err)
		}
		p.Path, p.Kind, p.Chain = it.path, it.kind, it.chain
		c.Pkgs = append(c.Pkgs, p)
		deps := make([]string, 0, len(p.Deps))
		for d := range p.Deps {
			deps = append(deps, d)
		}
		sort.Strings(deps)
		for _, d := range deps {
			if index[d] || slices.Contains(cuts, it.path+"="+d) {
				continue
			}
			dir, kind := resolve(repo, d)
			if dir == "" {
				return c, fmt.Errorf("%s: import %q: no package folder", it.path, d)
			}
			queue = append(queue, item{d, dir, kind, append(slices.Clone(it.chain), d)})
		}
	}
	return c, nil
}

// Count is the closure's packages and compiled functions of kind ("" for all).
func (c Closure) Count(kind string) (pkgs, funcs int) {
	for _, p := range c.Pkgs {
		if kind == "" || p.Kind == kind {
			pkgs++
			funcs += p.Funcs
		}
	}
	return
}

// Of kind is the closure's package paths of that kind, sorted.
func (c Closure) OfKind(kind string) []string {
	var out []string
	for _, p := range c.Pkgs {
		if p.Kind == kind {
			out = append(out, p.Path)
		}
	}
	sort.Strings(out)
	return out
}

// GoImports is every "import go" site of the closure's packages of kind
// ("" for all), as "pkg/file: import go path".
func (c Closure) GoImports(kind string) []string {
	var out []string
	for _, p := range c.Pkgs {
		if kind != "" && p.Kind != kind {
			continue
		}
		for _, g := range p.GoImp {
			out = append(out, p.Path+"/"+g)
		}
	}
	return out
}

// Pkg is the closure's package at path.
func (c Closure) Pkg(path string) (Pkg, bool) {
	for _, p := range c.Pkgs {
		if p.Path == path {
			return p, true
		}
	}
	return Pkg{}, false
}
