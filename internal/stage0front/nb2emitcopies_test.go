package stage0front

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// emitCopyHeld are the types no copy site in compiler/nb2/emit may copy
// deep or hold: the emitter's context and the program it carries, by
// package path and name.
var emitCopyHeld = map[[2]string]bool{
	{"compiler/nb2/emit", "Ctx"}:    true,
	{"compiler/nb2/mir", "Program"}: true,
	{"compiler/nb2/mir", "Func"}:    true,
}

// emitCopyKept are the copies of emitCopyHeld's types that stay, by the
// function the report names and the copied type, with why: each is made
// once per emitted program or once per function, never per instruction.
var emitCopyKept = map[[2]string]string{
	{"LinkedRC", "mir.Program"}:   "mir.ProgramLayoutErrs owns its argument while LinkedRC still emits p: one copy per linked program",
	{"initEmitCtx", "emit.Ctx"}:   "the Ctx owns a writable Program (TupleOf adds capture tuples to its table) while the caller keeps p: one copy per emitted object",
	{"initProbeCtx", "emit.Ctx"}:  "as initEmitCtx: one copy per probe run",
	{"entryMainWith", "mir.Func"}: "the entry function, read once per program while main's frame is written",
	{"emitFunc", "mir.Func"}:      "each function, read once as its body is walked while the walk writes the Ctx: linear in program size",
}

// TestNb2EmitCopiesNoContext: the copy report (ergo inspect copies) of
// compiler/nb2/emit names no deep copy whose value is or holds an emit.Ctx,
// a mir.Program or a mir.Func. Such a copy is one deep copy of the whole
// program per emitted instruction (30.75% of a laws run's instructions
// before EMIT-CTX-BORROW): a helper that reads the Ctx through a mut
// parameter by value (*c) where the lowering cannot prove the borrow. It
// counts copy sites, never time; zero sites is zero copies on every input.
// The copies emitCopyKept names stay, each once per program or function.
// It is Go because no Ergo law or test can read the checker's copy report
// of another package. The root is nb2's main read with an overlay that
// calls emit's entries alone, so the lowering covers what they reach.
//
// Mutant (compiler/nb2/emit mutants.json): ectx-emitbin-by-value.
func TestNb2EmitCopiesNoContext(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "compiler", "nb2", "cmd", "nb2"))
	if err != nil {
		t.Fatal(err)
	}
	main := `import compiler/nb2/emit
import compiler/nb2/mir
import compiler/objfmt

func main() {
	let p = mir.Program{Types: mir.NewTable(), Funcs: []mir.Func{}, Strs: []string{}, Entry: 0, Globals: []int{}, Inits: []int{}}
	let _ = emit.Linked(p, [][]byte{}) catch {
	case emit.NotEmitted:
		[]byte{}
	}
	let _ = emit.LinkedRC(p, [][]byte{}, false) catch {
	case emit.NotEmitted:
		[]byte{}
	}
	let _ = emit.Object(p, false) catch {
	case emit.NotEmitted:
		[]byte{}
	}
	let _ = emit.ProbeFuncs(p, []int{})
	let mut fe = emit.NewFuncEmitter(p, true) catch {
	case emit.NotEmitted:
		return
	}
	for fi in 0..p.Funcs.Len() {
		let mut a = objfmt.NewAmd64Asm()
		emit.EmitFuncIn(&fe, &a, fi) catch {
		case emit.NotEmitted:
		}
	}
	let mut a = objfmt.NewAmd64Asm()
	emit.EmitFunc(p, &a, 0, true) catch {
	case emit.NotEmitted:
	}
}
`
	a, err := checkDir(singleFileFS{root: root, name: "main.ergo", text: main}, root)
	if err != nil {
		t.Fatal(err)
	}
	report, err := CopyReport(a, "")
	if err != nil {
		t.Fatal(err)
	}
	var emit *loadedPackage
	for _, p := range a.program.imports {
		if p.path == "compiler/nb2/emit" {
			emit = p
		}
	}
	if emit == nil {
		t.Fatal("the program imports no compiler/nb2/emit")
	}
	at := map[string]syntax.Expr{} // file:line:column -> the outermost expression there
	for _, f := range emit.files {
		syntax.Inspect(f.syntax, func(n syntax.Node) bool {
			if x, ok := n.(syntax.Expr); ok && x != nil {
				line, col := f.syntax.Position(x.Pos())
				key := fmt.Sprintf("%s:%d:%d", f.rel, line, col)
				if _, seen := at[key]; !seen {
					at[key] = x
				}
			}
			return true
		})
	}
	info := emit.pkg.Info
	sites, bad := 0, 0
	kept := map[[2]string]bool{}
	for _, s := range report.Sites {
		x, ok := at[fmt.Sprintf("%s:%d:%d", s.File, s.Line, s.Column)]
		if !ok {
			continue
		}
		sites++
		if s.Form != "copy" || s.Kind != "deep" {
			continue
		}
		if holdsEmitContext(info.Types[x], map[check.Type]bool{}) {
			if _, ok := emitCopyKept[[2]string{s.Func, fmt.Sprint(info.Types[x])}]; ok {
				kept[[2]string{s.Func, fmt.Sprint(info.Types[x])}] = true
				continue
			}
			bad++
			t.Errorf("%s:%d:%d %s copies %v deep (%s)", s.File, s.Line, s.Column, s.Func, info.Types[x], s.Why)
		}
	}
	if sites == 0 {
		t.Fatalf("the report names no site of compiler/nb2/emit (%d sites), so the test holds nothing", len(report.Sites))
	}
	for row := range emitCopyKept {
		if !kept[row] {
			t.Errorf("%s's copy of a %s is kept, but the report names none: drop the row", row[0], row[1])
		}
	}
	if bad > 0 {
		t.Logf("%d deep copies of an emit.Ctx, mir.Program or mir.Func", bad)
	}
}

// holdsEmitContext reports whether t is, or holds, a type of emitCopyHeld.
func holdsEmitContext(t check.Type, seen map[check.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch t := t.(type) {
	case *check.Named:
		if t.Obj != nil && t.Obj.Pkg != nil && emitCopyHeld[[2]string{t.Obj.Pkg.Path, t.Obj.Name}] {
			return true
		}
		for _, a := range t.TArgs {
			if holdsEmitContext(a, seen) {
				return true
			}
		}
		return holdsEmitContext(t.Underlying(), seen)
	case *check.Struct:
		for _, f := range t.Fields {
			if holdsEmitContext(f.Type, seen) {
				return true
			}
		}
	case *check.Union:
		for _, v := range t.Variants {
			if holdsEmitContext(v, seen) {
				return true
			}
		}
	case *check.Tuple:
		for _, e := range t.Types {
			if holdsEmitContext(e, seen) {
				return true
			}
		}
	case *check.Slice:
		return holdsEmitContext(t.Elem, seen)
	case *check.Array:
		return holdsEmitContext(t.Elem, seen)
	case *check.Map:
		return holdsEmitContext(t.Key, seen) || holdsEmitContext(t.Elem, seen)
	case *check.Pointer:
		return holdsEmitContext(t.Elem, seen)
	}
	return false
}

// singleFileFS exposes only name (with text) when listing or reading root,
// hiding sibling files in root on disk while reading all other paths from hostFS.
type singleFileFS struct {
	hostFS
	root string
	name string
	text string
}

func (f singleFileFS) filePath() string { return filepath.Join(filepath.Clean(f.root), f.name) }

func (f singleFileFS) ReadDir(dir string) ([]fs.DirEntry, error) {
	if filepath.Clean(dir) == filepath.Clean(f.root) {
		return []fs.DirEntry{fs.FileInfoToDirEntry(singleFileInfo{name: f.name, size: int64(len(f.text))})}, nil
	}
	return f.hostFS.ReadDir(dir)
}

func (f singleFileFS) ReadFile(name string) ([]byte, error) {
	if filepath.Clean(name) == f.filePath() {
		return []byte(f.text), nil
	}
	return f.hostFS.ReadFile(name)
}

func (f singleFileFS) Stat(name string) (fs.FileInfo, error) {
	if filepath.Clean(name) == f.filePath() {
		return singleFileInfo{name: f.name, size: int64(len(f.text))}, nil
	}
	return f.hostFS.Stat(name)
}

func (f singleFileFS) Lstat(name string) (fs.FileInfo, error) {
	if filepath.Clean(name) == f.filePath() {
		return singleFileInfo{name: f.name, size: int64(len(f.text))}, nil
	}
	return f.hostFS.Lstat(name)
}

type singleFileInfo struct {
	name string
	size int64
}

func (i singleFileInfo) Name() string       { return i.name }
func (i singleFileInfo) Size() int64        { return i.size }
func (i singleFileInfo) Mode() fs.FileMode  { return 0o644 }
func (i singleFileInfo) ModTime() time.Time { return time.Time{} }
func (i singleFileInfo) IsDir() bool        { return false }
func (i singleFileInfo) Sys() any           { return nil }
