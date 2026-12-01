package selfhostcheck

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/testwait"
)

// factsRatchetPath is the facts agreement's ratchet, written by its tool
// only (factsRatchetCommand).
var factsRatchetPath = filepath.Join("testdata", "check_facts.sites")

const factsRatchetCommand = "ERGO_WRITE_RATCHET=1 go test -run '^TestCompilerFactsAgree$' ./internal/selfhostcheck"

// factSeeds is how many seeded fact programs a run draws.
const factSeeds = 120

// goFactLines is the facts of pkg the lowering reads, as the Go checker
// records them in its Info, in compiler/check/lowerfacts' text (Lines):
// main's rows and exit cause, each operations conversion (Implicit of
// kind ConvOperations) and each with operand's discharged capabilities
// with the entries that bind them (Withs).
func goFactLines(pkg *check.Package) []string {
	info := pkg.Info
	if info == nil {
		return nil
	}
	where := map[syntax.Node]*syntax.File{}
	for _, f := range pkg.Files() {
		syntax.Inspect(f, func(n syntax.Node) bool {
			switch x := n.(type) {
			case nil:
				return false
			case *syntax.CallExpr:
				where[x] = f
			case *syntax.FuncDecl:
				where[x] = f
			}
			if e, ok := n.(syntax.Expr); ok {
				if _, conv := info.Implicit[e]; conv {
					where[n] = f
				}
			}
			return true
		})
	}
	at := func(n syntax.Node, pos syntax.Pos) string {
		f := where[n]
		if f == nil {
			return "? 0:0"
		}
		l, c := f.Position(pos)
		return fmt.Sprintf("%s %d:%d", filepath.Base(f.Name), l, c)
	}
	// The Go checker qualifies the package's own names (main.T); the Ergo
	// side prints them bare, as a diagnostic does.
	own := regexp.MustCompile(`(^|[^\w.])` + regexp.QuoteMeta(pkg.Name) + `\.`)
	str := func(t check.Type) string { return own.ReplaceAllString(t.String(), "$1") }
	set := func(r *check.Row) string {
		var xs []string
		if r != nil {
			for _, e := range r.Elems() {
				xs = append(xs, str(e))
			}
		}
		sort.Strings(xs)
		return "{" + strings.Join(xs, ", ") + "}"
	}
	var out []string
	for _, f := range pkg.Funcs {
		if f.Name != "main" || f.Decl == nil || f.Decl.Body == nil || len(f.Sig.Params) > 0 || len(f.Sig.TParams) > 0 {
			continue
		}
		exit := false
		if f.Sig.Errors != nil {
			for _, e := range f.Sig.Errors.Elems() {
				if n, ok := e.(*check.Named); ok && n.Obj.Pkg != nil && n.Obj.Pkg.Path == "os" && n.Obj.Name == "Exit" {
					exit = true
				}
			}
		}
		out = append(out, fmt.Sprintf("entry %s errs=%s uses=%s exit=%t", at(f.Decl, f.Decl.Name.Pos()), set(f.Sig.Errors), set(f.Sig.Uses), exit))
		break
	}
	for e, c := range info.Implicit {
		if c.Kind != check.ConvOperations {
			continue
		}
		out = append(out, fmt.Sprintf("conv %s %s -> %s cell=%t", at(e, e.Pos()), str(c.From), str(c.To), c.Cell))
	}
	for x, w := range info.Withs {
		for i := 0; w != nil; w, i = w.Next, i+1 {
			if len(w.Contexts) == 0 || len(w.Entries) != len(w.Discharged) {
				continue
			}
			for j, cap := range w.Discharged {
				out = append(out, fmt.Sprintf("with %s op %d: %s <- %s", at(x, x.Pos()), i, str(cap), entryRef(w.Contexts[0], w.Entries[j], 0)))
			}
		}
	}
	sort.Strings(out)
	return compactStrings(out)
}

// entryRef is the entry e of the context c or of a context c embeds, as
// lowerfacts writes it: its context's name ("" for an inline one), "#"
// and its index among that context's own entries.
func entryRef(c *check.Context, e *check.ContextEntry, depth int) string {
	if c == nil || depth > 16 {
		return "?"
	}
	for i, ce := range c.Entries {
		if ce == e {
			name := c.Name
			if c.Lit != nil && !c.Local {
				name = ""
			}
			return name + "#" + strconv.Itoa(i)
		}
	}
	for _, ce := range c.Entries {
		if ce.Embedded != nil {
			if r := entryRef(ce.Embedded, e, depth+1); r != "?" {
				return r
			}
		}
	}
	return "?"
}

// factChunks splits targets, in order, into chunks of at most max that
// end where an example (its first two path elements) ends; an example
// with more folders than max is a chunk of its own.
func factChunks(targets []string, max int) [][]string {
	example := func(d string) string {
		parts := strings.SplitN(d, "/", 3)
		if len(parts) < 2 {
			return d
		}
		return parts[0] + "/" + parts[1]
	}
	var out [][]string
	var cur []string
	for i := 0; i < len(targets); {
		j := i
		for j < len(targets) && example(targets[j]) == example(targets[i]) {
			j++
		}
		if len(cur) > 0 && len(cur)+j-i > max {
			out = append(out, cur)
			cur = nil
		}
		cur = append(cur, targets[i:j]...)
		i = j
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func compactStrings(xs []string) []string {
	var out []string
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// factProgram is the seeded program of the facts agreement: operation
// types and their providers, conversions into them (a let, an argument,
// a result), contexts named, local and inline, with replace entries and
// embeddings, and withs, nested and chained, whose blocks charge some of
// the capabilities; main sometimes fails with os.Exit. factProgram(N)
// replays seed N.
func factProgram(seed uint32) string {
	r := rand.New(rand.NewPCG(uint64(seed), 0x6661637473))
	var b strings.Builder
	fails := r.IntN(2) == 0
	if fails {
		b.WriteString("import os\n\n")
	}
	ops := 2 + r.IntN(3)
	for i := range ops {
		fmt.Fprintf(&b, "type Op%d {\n\tDo%d() int,\n}\n\n", i, i)
		fmt.Fprintf(&b, "type p%d { n int } implements Op%d\n\nfunc Do%d(p p%d) int { p.n }\n\n", i, i, i, i)
		fmt.Fprintf(&b, "type q%d {} implements Op%d\n\nfunc Do%d(q q%d) int { %d }\n\n", i, i, i, i, i)
		fmt.Fprintf(&b, "func use%d() int needs Op%d { Op%d.Do%d() }\n\n", i, i, i, i)
		fmt.Fprintf(&b, "func take%d(o Op%d) int { o.Do%d() }\n\n", i, i, i)
		fmt.Fprintf(&b, "func make%d() Op%d { p%d{n: %d} }\n\n", i, i, i, r.IntN(9))
	}
	prov := func(i int) string {
		if r.IntN(2) == 0 {
			return fmt.Sprintf("p%d{n: %d}", i, r.IntN(9))
		}
		return fmt.Sprintf("q%d", i)
	}
	// entries is a context's entries, at most max of them, and the
	// operation types they bind.
	entries := func(max int) ([]string, map[int]bool) {
		var es []string
		bound := map[int]bool{}
		for i := range ops {
			if r.IntN(3) > 0 && len(es) < max {
				es = append(es, fmt.Sprintf("Op%d: %s", i, prov(i)))
				bound[i] = true
			}
		}
		if len(es) == 0 {
			es = append(es, fmt.Sprintf("Op0: %s", prov(0)))
			bound[0] = true
		}
		return es, bound
	}
	all := func() ([]string, map[int]bool) {
		var es []string
		bound := map[int]bool{}
		for i := range ops {
			es = append(es, fmt.Sprintf("Op%d: %s", i, prov(i)))
			bound[i] = true
		}
		return es, bound
	}
	baseEs, baseB := all()
	fmt.Fprintf(&b, "let Base = context {\n\t%s,\n}\n\n", strings.Join(baseEs, ",\n\t"))
	fmt.Fprintf(&b, "let Wide = context {\n\tBase,\n\treplace Op0: %s,\n}\n\n", prov(0))
	otherEs, otherB := entries(2)
	fmt.Fprintf(&b, "let Other = context {\n\t%s,\n}\n\n", strings.Join(otherEs, ",\n\t"))
	localEs, localB := entries(ops)
	union := func(a, c map[int]bool) map[int]bool {
		out := map[int]bool{}
		for i := range a {
			out[i] = true
		}
		for i := range c {
			out[i] = true
		}
		return out
	}
	calls := func(depth int, bound map[int]bool) string {
		var can []int
		for i := range ops {
			if bound[i] {
				can = append(can, i)
			}
		}
		var cs []string
		for range 1 + r.IntN(3) {
			cs = append(cs, fmt.Sprintf("total = total + use%d()", can[r.IntN(len(can))]))
		}
		return strings.Join(cs, "\n"+strings.Repeat("\t", depth))
	}
	first := true
	var block func(depth int, outer map[int]bool) string
	block = func(depth int, outer map[int]bool) string {
		ind := strings.Repeat("\t", depth)
		var operand string
		var bound map[int]bool
		pick := r.IntN(5)
		if first {
			pick, first = 3, false // the local context is used
		}
		switch pick {
		case 0:
			operand, bound = "Base", baseB
		case 1:
			operand, bound = "Wide", baseB
		case 2:
			operand, bound = "Base, Other", baseB
		case 3:
			operand, bound = "local", localB
		default:
			var es []string
			es, bound = entries(2)
			operand = "context { " + strings.Join(es, ", ") + " }"
		}
		_ = otherB
		in := union(outer, bound)
		inner := calls(depth+1, in)
		if depth < 3 && r.IntN(3) == 0 {
			inner += "\n" + ind + "\t" + block(depth+1, in)
		}
		return fmt.Sprintf("with %s {\n%s\t%s\n%s}", operand, ind, inner, ind)
	}
	if fails {
		b.WriteString("func main() fails os.Exit needs Console {\n")
	} else {
		b.WriteString("func main() needs Console {\n")
	}
	fmt.Fprintf(&b, "\tlet local = context { %s }\n", strings.Join(localEs, ", "))
	b.WriteString("\tlet mut total = 0\n")
	for i := range ops {
		switch r.IntN(3) {
		case 0:
			fmt.Fprintf(&b, "\tlet v%d Op%d = %s\n\ttotal = total + v%d.Do%d()\n", i, i, prov(i), i, i)
		case 1:
			fmt.Fprintf(&b, "\ttotal = total + take%d(%s)\n", i, prov(i))
		default:
			fmt.Fprintf(&b, "\ttotal = total + make%d().Do%d()\n", i, i)
		}
	}
	for range 1 + r.IntN(3) {
		b.WriteString("\t" + block(1, map[int]bool{}) + "\n")
	}
	if fails {
		b.WriteString("\tif total < 0 {\n\t\treturn os.Exit{Code: 3, Message: \"negative\"}\n\t}\n")
	}
	b.WriteString("\tConsole.Println(\"\\(total)\")\n}\n")
	return b.String()
}

// TestCompilerFactsAgree is the facts agreement: the facts of a checked
// package the lowering reads (compiler/check/lowerfacts, through
// checkdump -facts -program: the route `ergo check` takes) against what
// the Go checker records in its Info (goFactLines), over every example
// folder the Go checker accepts and the seeded fact programs
// (factProgram) it accepts. One law per fact kind: each of entry, conv
// and with is counted apart, a Go fact the Ergo side lacks (missing) and
// an Ergo fact the Go side lacks (extra), and held against the ratchet
// file (factsRatchetPath), which only shrinks, by regeneration
// (factsRatchetCommand).
//
// It builds Go because checkdump is the Ergo program under test: only its
// lowered, built form runs over the corpus.
func TestCompilerFactsAgree(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	base := uint32(1)
	if v := os.Getenv(seedVariable); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			t.Fatalf("%s=%q: %v", seedVariable, v, err)
		}
		base = uint32(n)
	}
	type factCase struct {
		name, target string
		want         []string
	}
	var cases []factCase
	// The example folders, checked by the Go checker with their imports.
	var dirs []string
	for _, d := range corpusDirs(t) {
		if r := rel(d); strings.HasPrefix(r, "examples/") {
			dirs = append(dirs, d)
		}
	}
	folder := make([]*factCase, len(dirs))
	eachGoPackage(dirs, func(i int, pkg *check.Package) {
		folder[i] = &factCase{name: rel(dirs[i]), target: rel(dirs[i]), want: goFactLines(pkg)}
	})
	for _, c := range folder {
		if c != nil {
			cases = append(cases, *c)
		}
	}
	folders := len(cases)
	// The seeded programs, each a package of one file in its folder.
	tmp := t.TempDir()
	seeds := 0
	for i := range uint32(factSeeds) {
		seed := base + i
		src := factProgram(seed)
		if _, ds := check.CheckSource(src); len(ds) > 0 {
			continue // a program the Go checker refuses has no facts to agree on
		}
		dir := filepath.Join("fact", strconv.Itoa(int(seed)))
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		writeLines(t, filepath.Join(tmp, dir, "main.ergo"), strings.Split(strings.TrimSuffix(src, "\n"), "\n"))
		pkg := typesPackage(filepath.Join(tmp, dir))
		if pkg == nil {
			continue
		}
		cases = append(cases, factCase{name: fmt.Sprintf("fact seed %d", seed), target: dir, want: goFactLines(pkg)})
		seeds++
	}
	bin := filepath.Join(t.TempDir(), "checkdump")
	ergo := ergoCLI(t, ctx)
	if o, err := runCompiler(t, ctx, ergo, "build", "-o", bin, "./cmd/checkdump"); err != nil {
		t.Fatalf("ergo build ./cmd/checkdump: %v\n%s", err, o)
	}
	args := func(root string, targets []string) []string {
		return append([]string{"-std", stdDir(), "-threads", strconv.Itoa(checkdumpParallelThreads), "-facts", "-program", root}, targets...)
	}
	got := map[string][]string{}
	read := func(lines []string) {
		for _, l := range lines {
			if f, ok := strings.CutPrefix(l, "@fact "); ok {
				dir, fact, _ := strings.Cut(f, " ")
				got[dir] = append(got[dir], fact)
			}
		}
	}
	var repoTargets, seedTargets []string
	for _, c := range cases[:folders] {
		repoTargets = append(repoTargets, c.target)
	}
	for _, c := range cases[folders:] {
		seedTargets = append(seedTargets, c.target)
	}
	// The folders go in chunks of whole examples, so one checkdump holds
	// one chunk's program, not the corpus's (its peak stays under the
	// scope's memory as the corpus grows).
	for _, chunk := range factChunks(repoTargets, 48) {
		read(runDump(t, ctx, bin, args(repoRoot(), chunk)...))
	}
	if len(seedTargets) > 0 {
		read(runDump(t, ctx, bin, args(tmp, seedTargets)...))
	}
	var names, sites []string
	wantN := 0
	for _, c := range cases {
		names = append(names, c.name)
		wantN += len(c.want)
		g := got[c.target]
		sort.Strings(g)
		g = compactStrings(g)
		have := map[string]bool{}
		for _, l := range g {
			have[l] = true
		}
		want := map[string]bool{}
		for _, l := range c.want {
			want[l] = true
			if !have[l] {
				sites = append(sites, fmt.Sprintf("%s missing in %s: %s", strings.Fields(l)[0], c.name, l))
			}
		}
		for _, l := range g {
			if !want[l] {
				sites = append(sites, fmt.Sprintf("%s extra in %s: %s", strings.Fields(l)[0], c.name, l))
			}
		}
	}
	var lines []string
	lines = append(lines, "# generated by "+factsRatchetCommand+"; do not edit")
	sort.Strings(names)
	for _, n := range names {
		lines = append(lines, "case "+n)
	}
	sort.Strings(sites)
	for _, x := range sites {
		lines = append(lines, "site "+x)
	}
	text := strings.Join(lines, "\n") + "\n"
	nowCases, nowSites := readSites(text)
	counts := countSites(nowSites)
	var table []string
	for _, kind := range []string{"entry", "conv", "with"} {
		table = append(table, fmt.Sprintf("%s missing %d extra %d", kind, counts[kind].Missing, counts[kind].Extra))
	}
	t.Logf("%d example folders, %d seeds; %d Go facts:\n%s", folders, seeds, wantN, strings.Join(table, "\n"))
	write := os.Getenv("ERGO_WRITE_RATCHET") != ""
	b, err := os.ReadFile(factsRatchetPath)
	if write && os.IsNotExist(err) {
		b, err = nil, nil
	}
	if err != nil {
		t.Fatalf("no ratchet: %v (write it: %s)", err, factsRatchetCommand)
	}
	wasCases, wasSites := readSites(string(b))
	var gone, added []string
	for n := range wasCases {
		if !nowCases[n] {
			gone = append(gone, n)
		}
	}
	for x, k := range nowSites {
		if k > wasSites[x] {
			added = append(added, x)
		}
	}
	sort.Strings(gone)
	sort.Strings(added)
	if len(gone) > 0 && !write {
		t.Fatalf("%d cases of the ratchet are no longer drawn (regenerate: %s):\n%s", len(gone), factsRatchetCommand, strings.Join(gone, "\n"))
	}
	if write {
		if err := os.WriteFile(factsRatchetPath, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", factsRatchetPath)
		return
	}
	if len(added) > 0 {
		t.Errorf("%d facts sites the ratchet does not hold (regenerate only once they are fixed: %s):\n%s", len(added), factsRatchetCommand, strings.Join(added, "\n"))
	}
}
