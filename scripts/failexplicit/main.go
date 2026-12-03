// Command failexplicit writes each implicit failing exit of a function
// as fail (q106: failing is explicit; returning or yielding an error value
// returns it). A return or a body's tail whose value is an error type the
// function's row names, and which the checker classifies as a failure
// (check.Info.ReturnedValues false), becomes "fail <expr>": "return e"
// turns into "fail e" and a tail e into "fail e". The classification is
// the stage 0 checker's own; no text pattern decides a site.
//
//	go run ./scripts/failexplicit [-n] [-kept FILE] [-testdata] [TREE...]
//
// The trees default to std, compiler, modules and examples. Each module
// below a tree (a folder with an ergo.mod; dot folders and, unless
// -testdata is given, folders named testdata are skipped) is checked
// package by package. -n counts and writes nothing. It prints one line
// per tree: the sites, the files and the packages it kept because they
// do not check. Running it again changes nothing: a fail is no return
// and no tail.
//
// A kept package is allowed only if its directory (slash path relative
// to the repository root) is a row of the kept list (default
// scripts/failexplicit/kept.txt, flag -kept FILE; row format
// "DIR -- REASON", '#' comments and blank lines ignored). After all
// trees are processed, every unlisted kept package and, on a
// default-tree run, every stale row are reported and the command exits
// 1. When exiting 1 nothing is written (a partial rewrite is worse than
// none).
//
// Exit 0: done; 1: unlisted or stale; 2: usage or unreadable tree.
package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0front"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	return runTrees(args, []string{"std", "compiler", "modules", "examples"}, stdout, stderr)
}

func runTrees(args, defaultTrees []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("failexplicit", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dry := fl.Bool("n", false, "count the sites and write nothing")
	keptPath := fl.String("kept", "scripts/failexplicit/kept.txt", "kept list file (rows \"DIR -- REASON\")")
	testdata := fl.Bool("testdata", false, "walk folders named testdata too")
	if fl.Parse(args) != nil {
		return 2
	}
	keptOrder, keptSet, err := loadKept(*keptPath)
	if err != nil {
		fmt.Fprintln(stderr, "failexplicit:", err)
		return 2
	}
	trees := fl.Args()
	usingDefaults := len(trees) == 0
	if usingDefaults {
		trees = defaultTrees
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "failexplicit:", err)
		return 2
	}
	if eval, err := filepath.EvalSymlinks(root); err == nil {
		root = eval
	}
	// Every tree is classified before any file is written: a package
	// checked later reads its imports as the trees hold them, and an
	// unlisted kept package or stale row aborts before any write.
	cache := stage0front.NewCheckCache()
	writes := map[string]string{}
	keptSeen := map[string]bool{}
	var keptList []keptPkg
	for _, tree := range trees {
		c, err := rewriteTree(cache, root, tree, *testdata, writes, keptSeen, &keptList, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "failexplicit:", err)
			return 2
		}
		fmt.Fprintf(stdout, "%s: %d sites (%d return, %d tail) in %d files; %d packages kept (do not check)\n", tree, c.returns+c.tails, c.returns, c.tails, c.files, c.kept)
	}
	failed := false
	for _, k := range keptList {
		if _, ok := keptSet[k.dir]; !ok {
			fmt.Fprintf(stderr, "failexplicit: not rewritten and not listed: %s: %s\n", k.dir, k.why)
			failed = true
		}
	}
	if usingDefaults {
		for _, dir := range keptOrder {
			if !keptSeen[dir] {
				fmt.Fprintf(stderr, "failexplicit: stale row: %s\n", dir)
				failed = true
			}
		}
	}
	if failed {
		return 1
	}
	if *dry {
		return 0
	}
	for path, text := range writes {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			fmt.Fprintln(stderr, "failexplicit:", err)
			return 2
		}
	}
	return 0
}

// keptPkg records one package that did not check during the run.
type keptPkg struct {
	dir string
	why string
}

// loadKept parses a kept list file of "DIR -- REASON" rows, ignoring
// blank lines and '#' comments.
func loadKept(path string) ([]string, map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var order []string
	rows := map[string]string{}
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		dir, reason, ok := strings.Cut(line, " -- ")
		dir = strings.TrimSpace(dir)
		reason = strings.TrimSpace(reason)
		if !ok || dir == "" || reason == "" {
			return nil, nil, fmt.Errorf("%s:%d: invalid kept row (want \"DIR -- REASON\")", path, i+1)
		}
		dir = filepath.ToSlash(filepath.Clean(dir))
		if _, dup := rows[dir]; dup {
			return nil, nil, fmt.Errorf("%s:%d: duplicate kept row for %s", path, i+1, dir)
		}
		order = append(order, dir)
		rows[dir] = reason
	}
	return order, rows, nil
}

// relDir formats dir as a slash path relative to root when it lies
// under root, and as a slash path otherwise.
func relDir(root, dir string) string {
	if root != "" {
		if rel, err := filepath.Rel(root, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(dir)
}

// count is what one tree's run found.
type count struct{ returns, tails, files, kept int }

// edit is one site: a return keyword at pos to spell fail, or a tail
// expression at pos to start with fail.
type edit struct {
	pos  int
	tail bool
}

// rewriteTree classifies the packages of tree and adds the text of each
// file with a site to writes, by path.
func rewriteTree(cache *stage0front.CheckCache, root, tree string, includeTestdata bool, writes map[string]string, keptSeen map[string]bool, keptList *[]keptPkg, stderr io.Writer) (count, error) {
	var c count
	mods, err := modules(tree, includeTestdata)
	if err != nil {
		return c, err
	}
	seen := map[string]bool{}
	for _, mod := range mods {
		targets, err := stage0front.DiscoverPackages(mod)
		if err != nil {
			return c, err
		}
		for _, t := range targets {
			if seen[t.Dir] {
				continue
			}
			seen[t.Dir] = true
			a, err := cache.CheckDir(t.Dir)
			dir, pkg, files, ok := a.RootPackage()
			if err != nil || !ok || pkg == nil || pkg.Info == nil || len(a.Diagnostics) > 0 {
				c.kept++
				why := fmt.Sprint(err)
				if len(a.Diagnostics) > 0 {
					d := a.Diagnostics[0]
					why = d.File + ": " + d.Code + " " + d.Message
				} else if err == nil {
					why = "no checked package"
				}
				why = strings.Join(strings.Fields(why), " ")
				rel := relDir(root, t.Dir)
				fmt.Fprintf(stderr, "%s: kept: the package does not check: %s\n", rel, why)
				if !keptSeen[rel] {
					keptSeen[rel] = true
					*keptList = append(*keptList, keptPkg{dir: rel, why: why})
				}
				continue
			}
			for _, f := range files {
				edits := sites(pkg.Info, f)
				if len(edits) == 0 {
					continue
				}
				c.files++
				for _, e := range edits {
					if e.tail {
						c.tails++
					} else {
						c.returns++
					}
				}
				writes[filepath.Join(dir, filepath.FromSlash(f.Name))] = apply(f.Src, edits)
			}
		}
	}
	return c, nil
}

// modules are the module roots below tree, in path order.
func modules(tree string, includeTestdata bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != tree && (strings.HasPrefix(d.Name(), ".") || (!includeTestdata && d.Name() == "testdata")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "ergo.mod" {
			out = append(out, filepath.Dir(p))
		}
		return nil
	})
	return out, err
}

// sites are the implicit failing exits of f, as the checker classified
// them, in source order.
func sites(info *check.Info, f *syntax.File) []edit {
	returns := map[syntax.Expr]*syntax.ReturnStmt{}
	tails := map[syntax.Expr]bool{}
	var out []edit
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncDecl:
			// A function the parser or the checker derived (a refined
			// type's ParseX) is not in the text: its name is not
			// written at its position.
			if n.Derived != nil || n.Name == nil || !strings.HasPrefix(f.Src[max(int(n.Name.Pos()), 0):], n.Name.Name) {
				return false
			}
		case *syntax.ReturnStmt:
			if len(n.Results) == 1 {
				returns[n.Results[0]] = n
			}
		case *syntax.BlockStmt:
			lastExpr(tails, n.List)
		case *syntax.CaseClause:
			lastExpr(tails, n.Body)
		case *syntax.CatchArm:
			lastExpr(tails, n.Body)
		}
		x, ok := n.(syntax.Expr)
		if !ok {
			return true
		}
		value, decided := info.ReturnedValues[x]
		if !decided || value {
			return true
		}
		if r := returns[x]; r != nil {
			if p := int(r.Return); strings.HasPrefix(f.Src[p:], "return") {
				out = append(out, edit{pos: p})
			}
			return true
		}
		// A tail is the last expression statement of a list of the
		// file; a node the checker made (a refined type's parse body)
		// has a position and no statement.
		if p := int(x.Pos()); tails[x] && p >= 0 && p < len(f.Src) {
			out = append(out, edit{pos: p, tail: true})
		}
		return true
	})
	slices.SortFunc(out, func(a, b edit) int { return a.pos - b.pos })
	return slices.CompactFunc(out, func(a, b edit) bool { return a.pos == b.pos })
}

// lastExpr marks the expression of list's last statement when it is an
// expression statement.
func lastExpr(tails map[syntax.Expr]bool, list []syntax.Stmt) {
	if len(list) == 0 {
		return
	}
	if es, ok := list[len(list)-1].(*syntax.ExprStmt); ok {
		tails[es.X] = true
	}
}

// apply writes each edit into src.
func apply(src string, edits []edit) string {
	var b strings.Builder
	at := 0
	for _, e := range edits {
		b.WriteString(src[at:e.pos])
		if e.tail {
			b.WriteString("fail ")
			at = e.pos
			continue
		}
		b.WriteString("fail")
		at = e.pos + len("return")
	}
	b.WriteString(src[at:])
	return b.String()
}
