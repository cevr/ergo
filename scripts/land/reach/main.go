// Command reach prints the checks a landing's trial diff reaches: the
// cross-tree guard rows of scripts/land/reach.tsv and a bin/ergo check of
// every touched Ergo package and its importers (over compiler/, std/,
// modules/ and examples/), one batched check per module root. Every line is
// wrapped in a systemd-run memory scope. With -recheck it prints CLEAN when a
// landed diff is disjoint from a head's read closure, and otherwise only the
// checks in the intersection.
//
//	reach -diff MAIN..TRIAL [-root DIR] [-tsv FILE] [-ergo BIN]
//	reach -recheck -head-diff BASE..HEAD -landed-diff MAIN..TRIAL ...
//
// land.sh sets the same facts in REACH_ROOT, REACH_DIFF, REACH_TSV and
// REACH_ERGO, so it runs reach with no arguments.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("reach", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("root", envOr("REACH_ROOT", "."), "the checkout")
	tsv := fl.String("tsv", os.Getenv("REACH_TSV"), "the guard table (default <root>/scripts/land/reach.tsv)")
	diff := fl.String("diff", os.Getenv("REACH_DIFF"), "the trial diff BASE..HEAD")
	ergo := fl.String("ergo", envOr("REACH_ERGO", "bin/ergo"), "the ergo binary the importer checks run")
	recheck := fl.Bool("recheck", false, "judge a landed diff against a head's read closure")
	headDiff := fl.String("head-diff", "", "with -recheck: the head's diff BASE..HEAD")
	landedDiff := fl.String("landed-diff", "", "with -recheck: the landed diff MAIN..TRIAL")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintf(stderr, "reach: unexpected argument %q\n", fl.Arg(0))
		return 2
	}
	if *tsv == "" {
		*tsv = filepath.Join(*root, "scripts/land/reach.tsv")
	}
	guards, err := loadGuards(*tsv)
	if err != nil {
		fmt.Fprintf(stderr, "reach: %v\n", err)
		return 1
	}
	g, err := scanGraph(*root)
	if err != nil {
		fmt.Fprintf(stderr, "reach: %v\n", err)
		return 1
	}
	if *recheck {
		if *headDiff == "" || *landedDiff == "" {
			fmt.Fprintln(stderr, "reach: -recheck needs -head-diff BASE..HEAD and -landed-diff MAIN..TRIAL")
			return 2
		}
		lines, err := recheckChecks(*root, g, guards, *headDiff, *landedDiff, *ergo)
		if err != nil {
			fmt.Fprintf(stderr, "reach: %v\n", err)
			return 1
		}
		if len(lines) == 0 {
			fmt.Fprintln(stdout, "CLEAN")
			return 0
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, line)
		}
		return 0
	}
	if *diff == "" {
		fmt.Fprintln(stderr, "reach: needs -diff BASE..HEAD (or -recheck)")
		return 2
	}
	paths, err := changed(*root, *diff)
	if err != nil {
		fmt.Fprintf(stderr, "reach: %v\n", err)
		return 1
	}
	for _, line := range trialChecks(g, guards, paths, *ergo) {
		fmt.Fprintln(stdout, line)
	}
	return 0
}

// guard is one reach.tsv row: a path GLOB and the cross-tree check a changed
// path matching it reaches.
type guard struct {
	glob string
	cmd  string
	re   *regexp.Regexp
}

// loadGuards reads the checked table. A row is GLOB<TAB>COMMAND; '#' starts
// a comment and blank lines are skipped. Every row is checked: a command
// that names {1} must have a '*' capture in its glob.
func loadGuards(file string) ([]guard, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []guard
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 2 || strings.TrimSpace(fields[0]) == "" || strings.TrimSpace(fields[1]) == "" {
			return nil, fmt.Errorf("%s:%d: want GLOB<TAB>COMMAND", file, n)
		}
		re, captures, err := compileGlob(fields[0])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %v", file, n, err)
		}
		if strings.Contains(fields[1], "{1}") && !captures {
			return nil, fmt.Errorf("%s:%d: command names {1} but %q captures nothing", file, n, fields[0])
		}
		out = append(out, guard{glob: fields[0], cmd: fields[1], re: re})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// compileGlob turns a path glob into an anchored regexp: '**' matches zero or
// more folders, '*' matches within one folder and captures, '?' matches one
// character. It reports whether the glob captures.
func compileGlob(glob string) (*regexp.Regexp, bool, error) {
	segs := strings.Split(glob, "/")
	var b strings.Builder
	b.WriteString("^")
	captures := false
	for i, seg := range segs {
		if seg == "**" {
			if i == len(segs)-1 {
				if i == 0 {
					b.WriteString(".*")
				} else {
					b.WriteString("(?:/.*)?")
				}
			} else {
				b.WriteString("(?:[^/]+/)*")
			}
			continue
		}
		if i > 0 && segs[i-1] != "**" {
			b.WriteString("/")
		}
		for _, r := range seg {
			switch r {
			case '*':
				b.WriteString("([^/]*)")
				captures = true
			case '?':
				b.WriteString("[^/]")
			default:
				b.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return re, captures, err
}

// match reports whether p matches g and returns the first '*' capture.
func match(g guard, p string) (ok bool, capture string) {
	m := g.re.FindStringSubmatch(p)
	if m == nil {
		return false, ""
	}
	if len(m) > 1 {
		capture = m[1]
	}
	return true, capture
}

// command is the row's command with its capture substituted.
func (g guard) command(capture string) string { return strings.ReplaceAll(g.cmd, "{1}", capture) }

// graph is the Ergo package-import graph of the checkout's four source roots.
type graph struct {
	dirs      map[string]bool            // package folders, slash paths
	files     map[string][]string        // folder -> its .ergo files
	importers map[string]map[string]bool // package -> folders that import it
	names     map[string]string          // import path -> folder
	modRoot   map[string]string          // folder -> its module root, "" outside a module
	modName   map[string]string          // module root -> module name
}

var sourceRoots = []string{"compiler", "std", "modules", "examples"}

func scanGraph(root string) (*graph, error) {
	g := &graph{
		dirs:      map[string]bool{},
		files:     map[string][]string{},
		importers: map[string]map[string]bool{},
		names:     map[string]string{},
		modRoot:   map[string]string{},
		modName:   map[string]string{},
	}
	for _, top := range sourceRoots {
		base := filepath.Join(root, top)
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if p != base && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".ergo") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			dir := path.Dir(rel)
			g.dirs[dir] = true
			g.files[dir] = append(g.files[dir], rel)
			return nil
		})
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
	}
	for dir := range g.dirs {
		mr, mn := g.moduleOf(root, dir)
		g.modRoot[dir], g.modName[dir] = mr, mn
		ip := dir
		if mr != "" {
			ip = mn
			if rel := strings.TrimPrefix(dir, mr); rel != "" && rel != dir {
				ip = mn + rel
			}
		}
		if _, dup := g.names[ip]; !dup {
			g.names[ip] = dir
		}
	}
	for dir, files := range g.files {
		for _, file := range files {
			for _, target := range importsIn(filepath.Join(root, file)) {
				if to := g.resolve(dir, target); to != "" && to != dir {
					if g.importers[to] == nil {
						g.importers[to] = map[string]bool{}
					}
					g.importers[to][dir] = true
				}
			}
		}
	}
	return g, nil
}

// moduleOf finds the nearest ergo.mod above dir (inside the checkout) and
// reads its module line.
func (g *graph) moduleOf(root, dir string) (rootDir, name string) {
	if mr, ok := g.modRoot[dir]; ok {
		return mr, g.modName[dir]
	}
	cur := dir
	for {
		if cur == "." || cur == "" || strings.HasPrefix(cur, "..") {
			return "", ""
		}
		mod := filepath.Join(root, cur, "ergo.mod")
		if data, err := os.ReadFile(mod); err == nil {
			sc := bufio.NewScanner(strings.NewReader(string(data)))
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if rest, ok := strings.CutPrefix(line, "module "); ok {
					return cur, strings.TrimSpace(rest)
				}
			}
		}
		cur = path.Dir(cur)
	}
}

// importsIn reads the import paths one .ergo file declares. An import is
// 'import PATH', 'import ALIAS PATH' or 'import go PATH'; the path is the
// last field. Unreadable files contribute nothing.
func importsIn(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		rest, ok := strings.CutPrefix(line, "import ")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		target := strings.Trim(fields[len(fields)-1], "\"'")
		if fields[0] == "go" && len(fields) > 1 {
			target = strings.Trim(fields[1], "\"'")
		}
		if target != "" {
			out = append(out, target)
		}
	}
	return out
}

// resolve maps an import path, as written in importer, to a package folder:
// the path itself, a std name, a package of the importer's module, a module
// name, or a package beside the importer's top-level root.
func (g *graph) resolve(importer, target string) string {
	if g.dirs[target] || underSourceRoot(target) {
		return target
	}
	if g.dirs["std/"+target] {
		return "std/" + target
	}
	if mr := g.modRoot[importer]; mr != "" {
		mn := g.modName[importer]
		if target == mn {
			return mr
		}
		if rest, ok := strings.CutPrefix(target, mn+"/"); ok {
			if d := mr + "/" + rest; g.dirs[d] || underSourceRoot(d) {
				return d
			}
		}
		if d := path.Join(mr, target); g.dirs[d] || underSourceRoot(d) {
			return d
		}
	}
	if d, ok := g.names[target]; ok && g.dirs[d] {
		return d
	}
	if top, _, _ := strings.Cut(importer, "/"); top != "" {
		if d := top + "/" + target; g.dirs[d] || underSourceRoot(d) {
			return d
		}
	}
	return ""
}

// touchedDirs is every folder the changed paths land in under a scanned
// root, whether or not it holds .ergo files at this tree: a folder a diff
// deletes or empties is still a start for its importers' closure.
func touchedDirs(paths []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range paths {
		d := path.Dir(p)
		if d == "." || inTestdata(d) || !underSourceRoot(d) {
			continue
		}
		out[d] = true
	}
	return out
}

// touchedPkgs is the touched folders that are packages at this tree: a
// deleted folder, or one a diff leaves without .ergo files, is no package
// and is never checked as one.
func (g *graph) touchedPkgs(paths []string) map[string]bool {
	out := map[string]bool{}
	for d := range touchedDirs(paths) {
		if g.dirs[d] {
			out[d] = true
		}
	}
	return out
}

// underSourceRoot reports whether dir lies under one of the four scanned
// source roots: a target there names a package path, which a trial diff may
// have deleted, so the import graph keeps the edge and its importers.
func underSourceRoot(dir string) bool {
	top, _, _ := strings.Cut(dir, "/")
	for _, r := range sourceRoots {
		if top == r {
			return true
		}
	}
	return false
}

// inTestdata reports whether the folder, or an ancestor of it, is a testdata
// folder. Go's tools never build one as a package: its .ergo files are
// deliberately broken fixtures, and ergo check refuses them, so a landing
// that edits one is not refused by checking the folder.
func inTestdata(dir string) bool {
	for _, seg := range strings.Split(dir, "/") {
		if seg == "testdata" {
			return true
		}
	}
	return false
}

// closure is the touched packages and every package that imports one,
// directly or transitively.
func (g *graph) closure(touched map[string]bool) map[string]bool {
	seen := map[string]bool{}
	var queue []string
	for p := range touched {
		seen[p] = true
		queue = append(queue, p)
	}
	sort.Strings(queue)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for importer := range g.importers[p] {
			// A fixture folder that imports a package is not one of its
			// importers: testdata is never a package (inTestdata).
			if !seen[importer] && !inTestdata(importer) {
				seen[importer] = true
				queue = append(queue, importer)
			}
		}
	}
	return seen
}

// changed lists the paths a git diff range changes, both sides of a rename.
func changed(root, rng string) ([]string, error) {
	cmd := exec.Command("git", "--no-optional-locks", "-C", root, "diff", "--name-only", "--no-renames", rng)
	out, err := cmd.Output()
	if err != nil {
		var stderr strings.Builder
		if ee, ok := err.(*exec.ExitError); ok {
			stderr.Write(ee.Stderr)
		}
		return nil, fmt.Errorf("git diff %s: %v%s", rng, err, strings.TrimSpace(stderr.String()))
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// The memory a reach line runs in: a check fits in 8G; the selfhostcheck and
// nb2agree lines build the compiler end to end and get 24G, and so does a
// package check of more than bigCheck packages. One ergo check process holds
// every package it checks: the check of the compiler's 123 packages peaked at
// 13.06 GB cold (Landing 504, 6 threads, cgroup memory.peak), about 106 MB a
// package, and 8G killed it (exit 137) at Landing 503. At that rate 8G holds
// about 75 packages; bigCheck keeps a margin below it.
const (
	checkMemory = "8G"
	heavyMemory = "24G"
	bigCheck    = 64
)

// scope wraps an emitted line in the kernel memory scope it runs in, so no
// reach line runs a check, a guard row or an example without a cap. A line
// that names its own MemoryMax keeps it: the row's scope is the narrower
// truth, and a scope wrapped in another collides with its parent's unit.
func scope(line string) string {
	mem := checkMemory
	if strings.Contains(line, "selfhostcheck") || strings.Contains(line, "nb2agree") {
		mem = heavyMemory
	}
	return scopeIn(line, mem)
}

// scopeIn wraps line in a scope of mem, unless it names its own MemoryMax.
func scopeIn(line, mem string) string {
	if strings.Contains(line, "MemoryMax=") {
		return line
	}
	return "systemd-run --user --scope -q -p MemoryMax=" + mem +
		" -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 " + line
}

// packageChecks is one batched 'env CI=1 ergo check <pkg>...' per module
// root: a module's affected folders are checked in one process instead of
// one cold compiler per folder, and a folder outside any module is its own
// check. Each line is scoped.
func packageChecks(g *graph, dirs []string, ergoBin string) []string {
	byModule := map[string][]string{}
	var keys []string
	for _, d := range dirs {
		key := g.modRoot[d]
		if key == "" {
			key = d
		}
		if _, ok := byModule[key]; !ok {
			keys = append(keys, key)
		}
		byModule[key] = append(byModule[key], d)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		pkgs := byModule[key]
		sort.Strings(pkgs)
		mem := checkMemory
		if len(pkgs) > bigCheck {
			mem = heavyMemory
		}
		out = append(out, scopeIn("env CI=1 "+shellQuote(ergoBin)+" check "+strings.Join(pkgs, " "), mem))
	}
	return out
}

// trialChecks is the trial diff's guard rows, then a check of every touched
// package and its importers, deduplicated in emission order.
func trialChecks(g *graph, guards []guard, paths []string, ergoBin string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, gd := range guards {
		for _, p := range paths {
			if ok, capture := match(gd, p); ok {
				add(scope(gd.command(capture)))
				break
			}
		}
	}
	if ergoBin == "" {
		return out
	}
	closure := g.closure(touchedDirs(paths))
	var dirs []string
	for d := range closure {
		if g.dirs[d] {
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	for _, line := range packageChecks(g, dirs, ergoBin) {
		add(line)
	}
	return out
}

// recheckChecks emits only the checks whose head read closure the landed
// diff intersects; empty means CLEAN.
func recheckChecks(root string, g *graph, guards []guard, headRange, landedRange, ergoBin string) ([]string, error) {
	headPaths, err := changed(root, headRange)
	if err != nil {
		return nil, err
	}
	landedPaths, err := changed(root, landedRange)
	if err != nil {
		return nil, err
	}
	headClosure := g.closure(touchedDirs(headPaths))
	landedPkgs := g.touchedPkgs(landedPaths)
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, gd := range guards {
		headHit := false
		for _, p := range headPaths {
			if ok, _ := match(gd, p); ok {
				headHit = true
				break
			}
		}
		if !headHit {
			continue
		}
		for _, p := range landedPaths {
			if ok, capture := match(gd, p); ok {
				add(scope(gd.command(capture)))
				break
			}
		}
	}
	if ergoBin == "" {
		return out, nil
	}
	var dirs []string
	for d := range headClosure {
		if landedPkgs[d] {
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	for _, line := range packageChecks(g, dirs, ergoBin) {
		add(line)
	}
	return out, nil
}

// shellQuote quotes s for sh only when it needs it.
func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if !strings.ContainsAny(s, " \t\"'\\$%;|&<>#~*?[](){}!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
