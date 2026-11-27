package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/facts"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
	"ergo.local/prototype/internal/testwait"
)

type ergoSymbolJSON struct {
	Handle   string `json:"handle"`
	Name     string `json:"name"`
	Kind     uint8  `json:"kind"`
	KindName string `json:"kindName"`
	Declared bool   `json:"declared"`
	File     uint32 `json:"file"`
	Off      uint32 `json:"off"`
	Exported bool   `json:"exported"`
}

type ergoSiteJSON struct {
	Sym        uint32 `json:"sym"`
	SymHandle  string `json:"symHandle"`
	Off        uint32 `json:"off"`
	Encl       int64  `json:"encl"`
	EnclHandle string `json:"enclHandle"`
	File       uint32 `json:"file"`
	Kind       uint8  `json:"kind"`
	KindName   string `json:"kindName"`
	Flags      uint8  `json:"flags"`
}

type ergoEdgeJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
	Site int64  `json:"site"`
}

type ergoMachineJSON struct {
	Handle      string   `json:"handle"`
	Initial     uint32   `json:"initial"`
	Unsure      bool     `json:"unsure"`
	Computed    bool     `json:"computed"`
	States      []string `json:"states"`
	Signals     []string `json:"signals"`
	Arms        uint32   `json:"arms"`
	Transitions uint32   `json:"transitions"`
}

type ergoCountsJSON struct {
	Nodes uint32 `json:"nodes"`
	Names uint32 `json:"names"`
	Rows  uint32 `json:"rows"`
}

type ergoTableJSON struct {
	Path        string            `json:"path"`
	Files       []string          `json:"files"`
	Symbols     []ergoSymbolJSON  `json:"symbols"`
	Sites       []ergoSiteJSON    `json:"sites"`
	Handles     []uint32          `json:"handles"`
	ByPos       []uint32          `json:"byPos"`
	Variants    []ergoEdgeJSON    `json:"variants"`
	Calls       []ergoEdgeJSON    `json:"calls"`
	Ops         []ergoEdgeJSON    `json:"ops"`
	Needs       []ergoEdgeJSON    `json:"needs"`
	Brings      []ergoEdgeJSON    `json:"brings"`
	Discharges  []ergoEdgeJSON    `json:"discharges"`
	Provided    []ergoEdgeJSON    `json:"provided"`
	Fails       []ergoEdgeJSON    `json:"fails"`
	Raises      []ergoEdgeJSON    `json:"raises"`
	Caught      []ergoEdgeJSON    `json:"caught"`
	WithCount   int               `json:"withCount"`
	CatchCount  int               `json:"catchCount"`
	ChargeCount int               `json:"chargeCount"`
	Machines    []ergoMachineJSON `json:"machines"`
	Counts      ergoCountsJSON    `json:"counts"`
}

func factsFilesOfPkg(pkg *check.Package, unnamed string) []facts.File {
	var out []facts.File
	files := fieldOf(reflect.ValueOf(pkg), "files")
	for i := 0; i < files.Len(); i++ {
		fi := files.Index(i)
		if fi.IsNil() {
			continue
		}
		sf, _ := fieldOf(fi, "syntax").Interface().(*syntax.File)
		if sf == nil {
			continue
		}
		name := unnamed
		if sf.Name != "" {
			name = filepath.Base(sf.Name)
		}
		out = append(out, facts.File{Name: name, Syntax: sf})
	}
	return out
}

func goSymbolSignature(t *facts.Table, sym uint32) string {
	s := t.Symbols[sym]
	return fmt.Sprintf("%s|%s|decl=%t|f=%d|off=%d|exp=%t", s.Handle, s.Kind.String(), s.Declared, s.File, s.Off, s.Exported)
}

func ergoSymbolSignature(s ergoSymbolJSON) string {
	return fmt.Sprintf("%s|%s|decl=%t|f=%d|off=%d|exp=%t", s.Handle, s.KindName, s.Declared, s.File, s.Off, s.Exported)
}

func goEdgeSignatures(t *facts.Table, es []facts.Edge) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		fromH := t.Symbols[e.From].Handle
		toH := t.Symbols[e.To].Handle
		siteKey := "-"
		if e.Site != facts.NoSym && int(e.Site) < len(t.Sites) {
			st := t.Sites[e.Site]
			siteKey = fmt.Sprintf("%d:%d:%s", st.File, st.Off, st.Kind.String())
		}
		out = append(out, fmt.Sprintf("%s -> %s @ %s", fromH, toH, siteKey))
	}
	sort.Strings(out)
	return out
}

func ergoEdgeSignatures(t ergoTableJSON, es []ergoEdgeJSON) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		siteKey := "-"
		if e.Site >= 0 && int(e.Site) < len(t.Sites) {
			st := t.Sites[e.Site]
			siteKey = fmt.Sprintf("%d:%d:%s", st.File, st.Off, st.KindName)
		}
		out = append(out, fmt.Sprintf("%s -> %s @ %s", e.From, e.To, siteKey))
	}
	sort.Strings(out)
	return out
}

func goSiteSignatures(t *facts.Table) []string {
	out := make([]string, 0, len(t.Sites))
	for _, st := range t.Sites {
		symH := t.Symbols[st.Sym].Handle
		enclH := ""
		if st.Encl != facts.NoSym && int(st.Encl) < len(t.Symbols) {
			enclH = t.Symbols[st.Encl].Handle
		}
		out = append(out, fmt.Sprintf("%d:%d:%s:%s:encl=%s:flag=%d", st.File, st.Off, st.Kind.String(), symH, enclH, st.Flag))
	}
	sort.Strings(out)
	return out
}

func ergoSiteSignatures(t ergoTableJSON) []string {
	out := make([]string, 0, len(t.Sites))
	for _, st := range t.Sites {
		out = append(out, fmt.Sprintf("%d:%d:%s:%s:encl=%s:flag=%d", st.File, st.Off, st.KindName, st.SymHandle, st.EnclHandle, st.Flags))
	}
	sort.Strings(out)
	return out
}

func checkFactsParity(t *testing.T, name string, goTbl *facts.Table, goCnt facts.Counts, ergoTbl ergoTableJSON) {
	t.Helper()
	if goTbl.Path != ergoTbl.Path {
		t.Errorf("%s: Path mismatch: go=%q ergo=%q", name, goTbl.Path, ergoTbl.Path)
	}
	if strings.Join(goTbl.Files, ",") != strings.Join(ergoTbl.Files, ",") {
		t.Errorf("%s: Files mismatch: go=%v ergo=%v", name, goTbl.Files, ergoTbl.Files)
	}

	// Verify Handles sorted order and Lookup consistency in Ergo Table.
	for i := 1; i < len(ergoTbl.Handles); i++ {
		prev := ergoTbl.Symbols[ergoTbl.Handles[i-1]].Handle
		cur := ergoTbl.Symbols[ergoTbl.Handles[i]].Handle
		if prev > cur {
			t.Errorf("%s: Ergo Handles not sorted at %d: %q > %q", name, i, prev, cur)
			break
		}
	}
	for i := 1; i < len(ergoTbl.ByPos); i++ {
		pa := ergoTbl.Sites[ergoTbl.ByPos[i-1]]
		pb := ergoTbl.Sites[ergoTbl.ByPos[i]]
		if pa.File > pb.File || (pa.File == pb.File && pa.Off > pb.Off) {
			t.Errorf("%s: Ergo ByPos not sorted at %d: (%d,%d) > (%d,%d)", name, i, pa.File, pa.Off, pb.File, pb.Off)
			break
		}
	}

	var goSyms, ergoSyms []string
	for i := range goTbl.Symbols {
		goSyms = append(goSyms, goSymbolSignature(goTbl, uint32(i)))
	}
	for _, s := range ergoTbl.Symbols {
		ergoSyms = append(ergoSyms, ergoSymbolSignature(s))
	}
	sort.Strings(goSyms)
	sort.Strings(ergoSyms)
	if d := setDiff(goSyms, ergoSyms); d != "" {
		t.Errorf("%s: Symbols differ (go -, ergo +):\n%s", name, d)
	}

	if d := setDiff(goSiteSignatures(goTbl), ergoSiteSignatures(ergoTbl)); d != "" {
		t.Errorf("%s: Sites differ (go -, ergo +):\n%s", name, d)
	}

	checkEdges := func(rel string, goE []facts.Edge, ergoE []ergoEdgeJSON) {
		if d := setDiff(goEdgeSignatures(goTbl, goE), ergoEdgeSignatures(ergoTbl, ergoE)); d != "" {
			t.Errorf("%s: %s edges differ (go -, ergo +):\n%s", name, rel, d)
		}
	}
	checkEdges("Variants", goTbl.Variants, ergoTbl.Variants)
	checkEdges("Calls", goTbl.Calls, ergoTbl.Calls)
	checkEdges("Ops", goTbl.Ops, ergoTbl.Ops)
	checkEdges("Needs", goTbl.Needs, ergoTbl.Needs)
	checkEdges("Brings", goTbl.Brings, ergoTbl.Brings)
	checkEdges("Discharges", goTbl.Discharges, ergoTbl.Discharges)
	checkEdges("Provided", goTbl.Provided, ergoTbl.Provided)
	checkEdges("Fails", goTbl.Fails, ergoTbl.Fails)
	checkEdges("Raises", goTbl.Raises, ergoTbl.Raises)
	checkEdges("Caught", goTbl.Caught, ergoTbl.Caught)

	if len(goTbl.Machines) != len(ergoTbl.Machines) {
		t.Errorf("%s: Machines count mismatch: go=%d ergo=%d", name, len(goTbl.Machines), len(ergoTbl.Machines))
	} else {
		for mi := range goTbl.Machines {
			gm := goTbl.Machines[mi]
			em := ergoTbl.Machines[mi]
			gh := goTbl.Symbols[gm.Sym].Handle
			if gh != em.Handle {
				t.Errorf("%s: Machine[%d] handle mismatch: go=%q ergo=%q", name, mi, gh, em.Handle)
			}
			if strings.Join(gm.States, ",") != strings.Join(em.States, ",") {
				t.Errorf("%s: Machine[%d] states mismatch: go=%v ergo=%v", name, mi, gm.States, em.States)
			}
			if strings.Join(gm.Signals, ",") != strings.Join(em.Signals, ",") {
				t.Errorf("%s: Machine[%d] signals mismatch: go=%v ergo=%v", name, mi, gm.Signals, em.Signals)
			}
			if len(gm.Arms) != int(em.Arms) {
				t.Errorf("%s: Machine[%d] arms mismatch: go=%d ergo=%d", name, mi, len(gm.Arms), em.Arms)
			}
		}
	}
	_ = goCnt
}

// TestCompilerFactsLawsRun runs the co-located unit tests and property laws in
// compiler/facts and compiler/cmd/factsdump using the built ergo CLI.
func TestCompilerFactsLawsRun(t *testing.T) {
	needsBuild(t)
	runCompilerLaws(t, "./facts")
	runCompilerLaws(t, "./cmd/factsdump")
}

// TestCompilerFactsAgrees compares pure-Ergo compiler/facts (run through the
// built factsdump binary) against Go internal/sketch/facts.Build over a
// comprehensive suite of synthetic packages (including cross-package imports,
// overloaded functions, contexts/with/replace, partial and irrefutable catch,
// op conversions, member laws, and machines) and repository corpus packages.
//
// It builds Go because factsdump is the Ergo program under test: only its
// lowered, built form runs.
func TestCompilerFactsAgrees(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()

	type synCase struct {
		name  string
		files map[string]string
	}
	synthetics := []synCase{
		{
			name: "overloads-methods-fields-variants-laws-tests",
			files: map[string]string{
				"p.ergo": `let Limit = 10
let Counter = Limit + 1
let (PairA, PairB) = (1, 2)

type Box {
	V int,
	Label string,
}

type Tag {}

type Shape = Circle{R int} | Tag

type Logger {
	mut Log(msg string),
	law NonEmpty(s string) {
		s == s
	},
}

type BufLog { lines []string } implements Logger

func Log(b mut BufLog, msg string) {
	b.lines = b.lines.Append(msg)
}

func Render(b Box) string { b.Label }
func Render(t Tag) string { "tag" }

func Id[T](x T) T { x }

func Use(s Shape, b mut Box) int {
	b.V = b.V + 1
	let x = (*b).Render()
	let y = Id[int](len(x))
	match s {
	case Circle{R: r}:
		r + y
	case Tag as tg:
		let _ = tg
		y
	}
}

law BoxPos(v int) {
	let b = Box{..Box{V: 1, Label: "a"}, V: v}
	b.Label == "a"
}

test CheckUse {
	let mut b = Box{V: 2, Label: "ok"}
	assert Use(Circle{R: 3}, &b) >= 0
}
`,
			},
		},
		{
			name: "contexts-with-replace-and-catch-partial",
			files: map[string]string{
				"p.ergo": `type Clock { Now() int }
type Audit { Record(x int) }
type Bad { Code int }
type Worse {}
type ErrUnion = Bad | Worse

type SysClock {} implements Clock
func Now(_ SysClock) int { 42 }

type MemAudit {} implements Audit
func Record(_ MemAudit, x int) { let _ = x }

let BaseCtx = context { Clock: SysClock, Audit: MemAudit }

type AltClock {} implements Clock
func Now(_ AltClock) int { 99 }

let TopCtx = context {
	BaseCtx,
	replace Clock: AltClock,
}

func work(x int) int fails ErrUnion needs Clock | Audit {
	Audit.Record(Clock.Now() + x)
	x
}

func partialCatch(x int) int fails ErrUnion needs Clock | Audit {
	try work(x) catch {
	case Bad{Code: 1}:
		0
	}
}

func fullCatchAndWith(x int) int {
	with TopCtx {
		work(x) catch {
		case Bad{Code: _}:
			1
		case Worse:
			2
		}
	}
}

func outerAndInnerWith(x int) int fails ErrUnion {
	with BaseCtx {
		with context { Clock: AltClock } {
			work(x)
		}
	}
}
`,
			},
		},
		{
			name: "machine-graph",
			files: map[string]string{
				"p.ergo": `type State = Idle{} | Running{}
type Signal = Start{} | Stop{}

type Worker machine[State, Signal] {
	initial: Idle,
	step: func(st State, sig Signal) Decision[State, Signal] {
		match (st, sig) {
		case (Idle, Start):
			Enter{Next: Running}
		case (Running, Stop):
			Done{Output: Stop}
		case (_, _):
			Ignore
		}
	},
}
`,
			},
		},
	}

	tmp := t.TempDir()
	var manifest []string
	type expectedCase struct {
		name  string
		goTbl *facts.Table
		goCnt facts.Counts
	}
	var expected []expectedCase

	preGroup := preludeGroup(t, tmp)
	manifest = append(manifest, strings.Join(append([]string{"prelude", preGroup[1], preGroup[2]}, preGroup[3:]...), " "))
	expected = append(expected, expectedCase{name: "prelude"})

	for i, sc := range synthetics {
		dir := filepath.Join(tmp, fmt.Sprintf("syn%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		src := sc.files["p.ergo"]
		p := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		pkg, ds := check.CheckSource(src)
		if pkg == nil {
			t.Fatalf("%s: CheckSource nil: %v", sc.name, ds)
		}
		if len(ds) > 0 {
			t.Fatalf("%s: Go checker diagnostic: %s", sc.name, ds[0].String())
		}
		goTbl, goCnt := facts.Build(pkg, factsFilesOfPkg(pkg, "p.ergo"))
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		ePath := filepath.Join(tmp, fmt.Sprintf("syn-ext-%d", i))
		fPath := filepath.Join(tmp, fmt.Sprintf("syn-foreign-%d", i))
		writeLines(t, ePath, ext)
		writeLines(t, fPath, foreign)
		manifest = append(manifest, strings.Join([]string{pkg.Path, ePath, fPath, p}, " "))
		expected = append(expected, expectedCase{name: sc.name, goTbl: goTbl, goCnt: goCnt})
	}

	// Cross-package module case: pkg/dep imported by main.
	modDir := filepath.Join(tmp, "mod")
	depDir := filepath.Join(modDir, "dep")
	appDir := filepath.Join(modDir, "app")
	for _, d := range []string{depDir, appDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeLines(t, filepath.Join(modDir, "ergo.mod"), []string{"module example/mod"})
	depSrc := `type Meter { Mark(v int) }
type Fail { Msg string }
type MemMeter {} implements Meter
func Mark(_ MemMeter, v int) { let _ = v }
let DepCtx = context { Meter: MemMeter }
func Record(x int) int fails Fail needs Meter {
	Meter.Mark(x)
	x
}
`
	appSrc := `import example/mod/dep

func Run(x int) int {
	with dep.DepCtx {
		dep.Record(x) catch {
		case dep.Fail{Msg: _}:
			0
		}
	}
}
`
	depFile := filepath.Join(depDir, "dep.ergo")
	appFile := filepath.Join(appDir, "app.ergo")
	if err := os.WriteFile(depFile, []byte(depSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, []byte(appSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	modRes, err := sketchfront.CheckDir(appDir)
	if err != nil {
		t.Fatalf("cross-pkg CheckDir: %v", err)
	}
	var depPkg *check.Package
	appPkg := modRes.Root().Package
	for _, cp := range modRes.Packages() {
		if cp.Package != nil && cp.Package.Path == "example/mod/dep" {
			depPkg = cp.Package
		}
	}
	if depPkg == nil || appPkg == nil {
		t.Fatalf("missing packages: dep=%v app=%v", depPkg != nil, appPkg != nil)
	}
	for idx, cp := range []struct {
		name string
		pkg  *check.Package
		file string
	}{
		{"cross-pkg-dep", depPkg, depFile},
		{"cross-pkg-app", appPkg, appFile},
	} {
		goTbl, goCnt := facts.Build(cp.pkg, factsFilesOfPkg(cp.pkg, filepath.Base(cp.file)))
		_, ext := goKinds(cp.pkg)
		_, foreign := goTypes(cp.pkg)
		ePath := filepath.Join(tmp, fmt.Sprintf("cross-ext-%d", idx))
		fPath := filepath.Join(tmp, fmt.Sprintf("cross-foreign-%d", idx))
		writeLines(t, ePath, ext)
		writeLines(t, fPath, foreign)
		manifest = append(manifest, strings.Join([]string{cp.pkg.Path, ePath, fPath, cp.file}, " "))
		expected = append(expected, expectedCase{name: cp.name, goTbl: goTbl, goCnt: goCnt})
	}

	bin := filepath.Join(t.TempDir(), "factsdump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/factsdump"); err != nil {
		t.Fatalf("ergo build ./cmd/factsdump: %v\n%s", err, o)
	}

	synManifest := filepath.Join(tmp, "syn-manifest")
	writeLines(t, synManifest, manifest)
	outLines := runDump(t, ctx, bin, "-std", stdDir(), "-corpus", synManifest)
	gotTables := parseFactsDumpCorpus(t, outLines, len(expected))
	for i, exp := range expected {
		if exp.goTbl == nil {
			continue
		}
		checkFactsParity(t, exp.name, exp.goTbl, exp.goCnt, gotTables[i])
	}

	// Corpus pass over repository packages that check cleanly under Go's checker.
	dirs := corpusDirs(t)
	type corpusGo struct {
		ok   bool
		dir  string
		path string
		tbl  *facts.Table
		cnt  facts.Counts
		ext  []string
		frgn []string
	}
	sides := make([]corpusGo, len(dirs))
	eachGoPackage(dirs, func(i int, pkg *check.Package) {
		p := importPath(dirs[i], pkg)
		if p == "prelude" {
			return
		}
		goTbl, goCnt := facts.Build(pkg, factsFilesOfPkg(pkg, "p.ergo"))
		_, ext := goKinds(pkg)
		_, frgn := goTypes(pkg)
		sides[i] = corpusGo{ok: true, dir: dirs[i], path: p, tbl: goTbl, cnt: goCnt, ext: ext, frgn: frgn}
	})
	var cManifest []string
	var cExpected []expectedCase
	for _, g := range sides {
		if !g.ok {
			continue
		}
		n := len(cExpected)
		ePath := filepath.Join(tmp, fmt.Sprintf("c-ext-%d", n))
		fPath := filepath.Join(tmp, fmt.Sprintf("c-foreign-%d", n))
		writeLines(t, ePath, g.ext)
		writeLines(t, fPath, g.frgn)
		cManifest = append(cManifest, strings.Join(append([]string{g.path, ePath, fPath}, ergoFiles(t, g.dir)...), " "))
		cExpected = append(cExpected, expectedCase{name: rel(g.dir), goTbl: g.tbl, goCnt: g.cnt})
	}
	if len(cExpected) == 0 {
		t.Fatal("corpus produced 0 packages")
	}
	cManifestPath := filepath.Join(tmp, "corpus-manifest")
	writeLines(t, cManifestPath, cManifest)
	cOut := runDump(t, ctx, bin, "-std", stdDir(), "-corpus", cManifestPath)
	cGot := parseFactsDumpCorpus(t, cOut, len(cExpected))
	for i, exp := range cExpected {
		checkFactsParity(t, "corpus/"+exp.name, exp.goTbl, exp.goCnt, cGot[i])
	}
}

func parseFactsDumpCorpus(t *testing.T, lines []string, want int) []ergoTableJSON {
	t.Helper()
	out := make([]ergoTableJSON, want)
	seen := make([]bool, want)
	idx := -1
	for _, l := range lines {
		if strings.HasPrefix(l, "@pkg ") {
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(l, "@pkg ")))
			if err != nil || n < 0 || n >= want {
				t.Fatalf("bad @pkg header %q", l)
			}
			idx = n
			continue
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		if idx < 0 {
			t.Fatalf("factsdump output before @pkg header: %q", l)
		}
		var tbl ergoTableJSON
		if err := json.Unmarshal([]byte(l), &tbl); err != nil {
			t.Fatalf("pkg %d: invalid JSON from factsdump: %v\n%s", idx, err, l)
		}
		out[idx] = tbl
		seen[idx] = true
	}
	for i, ok := range seen {
		if !ok {
			t.Fatalf("factsdump missing package %d of %d", i, want)
		}
	}
	return out
}
