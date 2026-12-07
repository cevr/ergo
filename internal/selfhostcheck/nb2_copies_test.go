package selfhostcheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestNb2FbSharesItsPackage is the counting guard of nb2 fromcheck's Fb
// (wf10 NB2-FRONT-CORE r6, the CloneFb cost): in the Go that
// compiler/nb2/cmd/nb2 lowers to, a copy of an Fb (newFb's result bound
// to a let mut, a closure's Fb{..*fb}) copies none of its package's
// typing, and no lowering function copies the package's store to read
// it. An Fb held its package's load.Typed, AST and sides by value, so the
// value rule deep-copied them at every function, global and closure, and
// at each "let s = fb.d.S" (28% of nb2 laws ./compiler/syntax:
// 778.1G to 558.4G instructions:u, the output byte-identical). The typing
// now sits in a Map entry, which a copy shares (types.md, Bindings 2, the
// entry rule). Only the functions that intern types in the package's
// store copy it, once per write. It counts the copy calls in each
// function's body; it never times.
//
// It builds Go because the copies are the lowering's (ergo build -go-text
// writes the Go it compiles); no in-process check of compiler/nb2/fromcheck
// shows them.
func TestNb2FbSharesItsPackage(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "go")
	bin := filepath.Join(t.TempDir(), "nb2")
	if o, err := runCompilerUnder(t, ctx, 8<<30, ergoCLI(t, ctx), "build", "-go-text", dir, "-o", bin, "./nb2/cmd/nb2"); err != nil {
		t.Fatalf("ergo build -go-text ./nb2/cmd/nb2: %v\n%s", err, o)
	}
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	graph := cloneGraph(string(src))
	if _, ok := graph["ergo__CloneFb"]; !ok {
		t.Fatal("no function ergo__CloneFb in the lowered Go")
	}
	for _, chain := range cloneReach(graph, []string{"ergo__CloneFb"}, heavyClone) {
		t.Errorf("a copy of an Fb copies its package's typing: %s", strings.Join(chain, " -> "))
	}
	for _, f := range copyFindings(graph, fromcheckFuncs(string(src)), nb2StoreWriters, nb2CopiesOnce) {
		t.Error(f)
	}
}

// nb2StoreWriters are the fromcheck functions whose Ergo body writes the
// package's store (interning a type): they copy it there, once per write;
// typedAt keeps the package's typing once.
var nb2StoreWriters = map[string]bool{"typedAt": true, "variantsIn": true, "newtypeIn": true, "ownVariants": true, "declaredUnder": true, "optionOfElem": true, "inferInst": true, "parseCall": true}

// nb2CopiesOnce are the fromcheck functions known to copy the typing of
// every package of the program, by the chains of clone calls that do it.
// Each is a bug (a copy per program of every dependency), held here only
// until its fix unit lands: an entry whose function stops reaching the
// typing, or reaches it by other chains, fails, so the fix deletes its
// entry. ProgramFlat (nb2/fromcheck/fromcheck.ergo:221) binds NewPb's
// result to a let mut, and the value rule deep-copies the Program it holds
// (wf10 V-NB2-COPIES-TEST-DEEP; fix: NB2-PROGRAMFLAT-DEEP-COPY).
var nb2CopiesOnce = map[string][]string{
	"compiler_snb2_sfromcheck__ProgramFlat": {
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__ClonePkg",
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__ClonePkg -> ergo__CloneParents",
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__ClonePkg -> ergo__CloneSlice_143 -> ergo__CloneParsed",
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__ClonePkg -> ergo__CloneSlice_143 -> ergo__CloneParsed -> ergo__CloneTree",
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__ClonePkg -> ergo__CloneUses",
		"ergo__ClonePb -> ergo__CloneProgram -> ergo__CloneSlice_45 -> ergo__CloneDep -> ergo__CloneStore",
	},
}

// copyFindings is each fromcheck function (by its Go name, to its body)
// that reaches a heavy clone at any depth of graph, sorted: a store writer
// may; a function of once must reach by exactly its chains, and is a
// finding if it no longer does or is gone.
func copyFindings(graph map[string][]string, funcs map[string]string, writers map[string]bool, once map[string][]string) []string {
	var out []string
	for name, body := range funcs {
		if writers[name] {
			continue
		}
		var got []string
		for _, chain := range cloneReach(graph, cloneRefs(body), heavyClone) {
			got = append(got, strings.Join(chain, " -> "))
		}
		if want, ok := once[name]; ok {
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				out = append(out, fmt.Sprintf("fromcheck.%s: its known copy of the package's typing changed (fixed: delete its entry of nb2CopiesOnce): reaches %q, recorded %q", name, got, want))
			}
			continue
		}
		for _, c := range got {
			out = append(out, fmt.Sprintf("fromcheck.%s: copies its package's typing to read it: %s", name, c))
		}
	}
	for name := range once {
		if _, ok := funcs[name]; !ok {
			out = append(out, fmt.Sprintf("fromcheck.%s: no such function (delete its entry of nb2CopiesOnce)", name))
		}
	}
	sort.Strings(out)
	return out
}

// TestNb2FbTransitiveCloneReach is the law of the walk the counting guard
// above relies on: a heavy copy is found at any depth of the ergo__Clone
// call graph, through a wrapper struct or slice whose own clone calls the
// heavy one (a direct call is only hop 1), and through a clone passed as a
// value; a cycle ends the walk; a graph that reaches no heavy copy reports
// none. It reads Go text in process; it builds nothing.
func TestNb2FbTransitiveCloneReach(t *testing.T) {
	src := `func ergo__CloneFb(v Fb) Fb {
	c := v
	c.mid = ergo__CloneMid(v.mid)
	c.loop = ergo__CloneLoop(v.loop)
	return c
}

func ergo__CloneMid(v Mid) Mid {
	c := v
	c.rows = ergo__CloneSlice_1(v.rows)
	return c
}

func ergo__CloneSlice_1(v []Row) []Row {
	return cloneEach(v, ergo__CloneStore)
}

func ergo__CloneLoop(v Loop) Loop {
	c := v
	c.next = ergo__CloneLoop(v.next)
	return c
}

func ergo__CloneStore(v Store) Store {
	return v
}

func ergo__CloneLight(v Light) Light {
	return ergo__CloneLoop(v.loop)
}
`
	graph := cloneGraph(src)
	cases := []struct {
		roots []string
		want  []string
	}{
		{[]string{"ergo__CloneFb"}, []string{"ergo__CloneFb -> ergo__CloneMid -> ergo__CloneSlice_1 -> ergo__CloneStore"}},
		{cloneRefs("x := ergo__CloneMid(m)"), []string{"ergo__CloneMid -> ergo__CloneSlice_1 -> ergo__CloneStore"}},
		{[]string{"ergo__CloneStore"}, []string{"ergo__CloneStore"}},
		{[]string{"ergo__CloneLight"}, nil},
	}
	for _, c := range cases {
		var got []string
		for _, chain := range cloneReach(graph, c.roots, heavyClone) {
			got = append(got, strings.Join(chain, " -> "))
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("from %v: reached %q, want %q", c.roots, got, c.want)
		}
	}
	// The guard's verdict over fromcheck functions: a reader that reaches the
	// store two hops down is found; a store writer may; a known copy is held
	// only while it reaches by exactly its recorded chains, and an entry whose
	// function is fixed or gone is a finding.
	funcs := map[string]string{
		"reader": "m := ergo__CloneMid(fb.mid)",
		"writer": "s := ergo__CloneStore(fb.s)",
		"kept":   "m := ergo__CloneMid(fb.mid)",
		"fixed":  "l := ergo__CloneLight(fb.l)",
	}
	once := map[string][]string{
		"kept":  {"ergo__CloneMid -> ergo__CloneSlice_1 -> ergo__CloneStore"},
		"fixed": {"ergo__CloneMid -> ergo__CloneSlice_1 -> ergo__CloneStore"},
		"gone":  {"ergo__CloneMid -> ergo__CloneSlice_1 -> ergo__CloneStore"},
	}
	var named []string
	for _, f := range copyFindings(graph, funcs, map[string]bool{"writer": true}, once) {
		named = append(named, f[:strings.Index(f, ":")])
	}
	if want := "fromcheck.fixed fromcheck.gone fromcheck.reader"; strings.Join(named, " ") != want {
		t.Errorf("findings name %q, want %q", named, want)
	}
}

// heavyClone reports whether a clone function copies a package's typing,
// store or AST.
func heavyClone(name string) bool {
	return heavyCloneName.MatchString(name)
}

var (
	heavyCloneName = regexp.MustCompile(`^ergo__Clone(Typed|Pkg|Store|Parsed|Parents|Uses|Tree)$`)
	cloneRef       = regexp.MustCompile(`\bergo__Clone[A-Za-z0-9_]*`)
	goFuncHead     = regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?([A-Za-z0-9_]+)\(`)
)

// cloneRefs is each ergo__Clone function a Go body names, called or passed
// as a value, once, in order.
func cloneRefs(body string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range cloneRef.FindAllString(body, -1) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

// cloneGraph is the call graph of the lowered Go's clone functions: each
// ergo__Clone function by its name, to the clone functions its body names.
func cloneGraph(src string) map[string][]string {
	locs := goFuncHead.FindAllStringSubmatchIndex(src, -1)
	graph := map[string][]string{}
	for i, l := range locs {
		name := src[l[2]:l[3]]
		if !strings.HasPrefix(name, "ergo__Clone") {
			continue
		}
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		graph[name] = cloneRefs(src[l[3]:end])
	}
	return graph
}

// cloneReach walks graph breadth first from roots and returns, for each
// heavy clone function it reaches, the shortest chain from a root to it,
// sorted.
func cloneReach(graph map[string][]string, roots []string, heavy func(string) bool) [][]string {
	from := map[string]string{}
	var frontier []string
	for _, r := range roots {
		if _, ok := from[r]; !ok {
			from[r] = ""
			frontier = append(frontier, r)
		}
	}
	for len(frontier) != 0 {
		var next []string
		for _, f := range frontier {
			for _, g := range graph[f] {
				if _, ok := from[g]; !ok {
					from[g] = f
					next = append(next, g)
				}
			}
		}
		frontier = next
	}
	var out [][]string
	for name := range from {
		if !heavy(name) {
			continue
		}
		var chain []string
		for at := name; at != ""; at = from[at] {
			chain = append([]string{at}, chain...)
		}
		out = append(out, chain)
	}
	sort.Slice(out, func(i, j int) bool { return strings.Join(out[i], " ") < strings.Join(out[j], " ") })
	return out
}

// fromcheckFuncs is each top-level function or method of the lowered Go
// that holds a line of compiler/nb2/fromcheck, by its Go name.
func fromcheckFuncs(src string) map[string]string {
	locs := goFuncHead.FindAllStringSubmatchIndex(src, -1)
	out := map[string]string{}
	for i, l := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := src[l[0]:end]
		name := src[l[2]:l[3]]
		if strings.HasPrefix(name, "ergo__Clone") || !strings.Contains(body, "/*line nb2/fromcheck/") {
			continue
		}
		out[name] += body
	}
	return out
}
