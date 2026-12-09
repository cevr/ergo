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

// TestEvalHotPathsCopyNoTreeAndNoVM is the counting guard of the
// self-hosted evaluator's two hot paths (wf10
// COMPILER-EVAL-HOT-PATHS-COPY-NO-TREE-AND-NO-VM): in the Go that
// compiler/cmd/evaldump lowers to, no compiler/eval function the compile
// walk reaches (from CompileExprNode and CompileStmtNode) or the VM loop
// reaches (from runVMLoop and execOneInsn) deep-copies a parsed file, a
// syntax tree, the VM, a Program or the CompileUnitCtx. A let of
// ctx.K.Parsed[i] copied the file's whole tree at every node compiled, and
// derefForRead(prog, *vm, popVMVal(vm)) the whole VM at every index and
// field read (the VM is copied because the next argument pops it): on
// examples/regex/pattern binddump took 56.7 s, and 4.5 s without them, its
// output byte-identical. The compile walk now reads its package's files
// through a Map entry (sharedOf), which a read shares (types.md, Bindings
// 1: a Map value has no write path). A function may copy only if
// evalCopiesOnce names it with the reason. It counts the copy calls in each
// function's body, through the clone functions they call; it never times.
//
// It builds Go because the copies are the lowering's (ergo build -go-text
// writes the Go it compiles); no in-process check of compiler/eval shows
// them.
func TestEvalHotPathsCopyNoTreeAndNoVM(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "go")
	bin := filepath.Join(t.TempDir(), "evaldump")
	if o, err := runCompilerUnder(t, ctx, 4<<30, ergoCLI(t, ctx), "build", "-go-text", dir, "-o", bin, "./cmd/evaldump"); err != nil {
		t.Fatalf("ergo build -go-text ./cmd/evaldump: %v\n%s", err, o)
	}
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	graph := cloneGraph(string(src))
	funcs := linedFuncs(string(src), "eval/")
	for path, roots := range map[string][]string{"compile walk": {"CompileExprNode", "CompileStmtNode"}, "VM loop": {"runVMLoop", "execOneInsn"}} {
		for _, r := range roots {
			if _, ok := funcs[r]; !ok {
				t.Fatalf("no function %s of compiler/eval in the lowered Go", r)
			}
		}
		for _, f := range hotCopyFindings(graph, funcs, roots, evalCopiesOnce) {
			t.Errorf("the %s: %s", path, f)
		}
	}
}

// evalCopiesOnce are the hot-path functions of compiler/eval allowed a
// copy of a heavy value, each with its reason: once per compiled unit or
// once per run is a reason, once per node or instruction is not. An entry
// whose function stops copying, or leaves the hot path, fails, so the fix
// deletes it.
var evalCopiesOnce = map[string]string{}

// hotCopyFindings is each function of funcs reachable from roots by the
// calls its body names (the roots included) that reaches an evalHeavy
// clone at any depth of graph, sorted, with the shortest chain; a function
// of once is held to copying, and is a finding if it no longer does or is
// off the path.
func hotCopyFindings(graph map[string][]string, funcs map[string]string, roots []string, once map[string]string) []string {
	hot := callReach(funcs, roots)
	var out []string
	for name := range hot {
		var got []string
		for _, chain := range cloneReach(graph, cloneRefs(funcs[name]), evalHeavy) {
			got = append(got, strings.Join(chain, " -> "))
		}
		_, held := once[name]
		switch {
		case held && len(got) == 0:
			out = append(out, fmt.Sprintf("eval.%s copies nothing heavy now (fixed: delete its entry of evalCopiesOnce)", name))
		case !held && len(got) != 0:
			out = append(out, fmt.Sprintf("eval.%s copies at each call: %s", name, strings.Join(got, "; ")))
		}
	}
	for name := range once {
		if _, ok := hot[name]; !ok {
			out = append(out, fmt.Sprintf("eval.%s is not on the path (delete its entry of evalCopiesOnce)", name))
		}
	}
	sort.Strings(out)
	return out
}

// callReach is roots and every function of funcs their bodies name, at any
// depth: a name in a body is a call or a function value, which may run.
func callReach(funcs map[string]string, roots []string) map[string]bool {
	seen := map[string]bool{}
	var frontier []string
	for _, r := range roots {
		if _, ok := funcs[r]; ok && !seen[r] {
			seen[r] = true
			frontier = append(frontier, r)
		}
	}
	for len(frontier) != 0 {
		var next []string
		for _, f := range frontier {
			for _, id := range goIdent.FindAllString(funcs[f], -1) {
				if _, ok := funcs[id]; ok && !seen[id] {
					seen[id] = true
					next = append(next, id)
				}
			}
		}
		frontier = next
	}
	return seen
}

// evalHeavy reports whether a clone function copies a parsed file, a
// syntax tree, the VM, a Program or the CompileUnitCtx.
func evalHeavy(name string) bool {
	return evalHeavyName.MatchString(name)
}

var (
	evalHeavyName = regexp.MustCompile(`^ergo__Clone(Parsed|Tree|VM|Program(_[0-9]+)?|CompileUnitCtx)$`)
	goIdent       = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*\b`)
)

// linedFuncs is each top-level function or method of the lowered Go that
// holds a line of the compiler directory dir (as "eval/"), by its Go name.
func linedFuncs(src, dir string) map[string]string {
	locs := goFuncHead.FindAllStringSubmatchIndex(src, -1)
	out := map[string]string{}
	for i, l := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := src[l[0]:end]
		name := src[l[2]:l[3]]
		if strings.HasPrefix(name, "ergo__Clone") || !strings.Contains(body, "/*line "+dir) {
			continue
		}
		out[name] += body
	}
	return out
}
