package lower

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/gobind"
	"github.com/cevr/ergo/internal/stage0/check"
	v1 "github.com/cevr/ergo/runtime/v1"
	"github.com/cevr/ergo/std/gostd"
)

// Go values that are resources (IG9; the v1 language item 15l, resource ownership Q9, Q10; the
// checker's hostres.go). A synthetic Go package, hostres, stands for an
// os.Open-like library: Open returns a handle whose Close returns an
// error, a package variable holds a shared handle, and a Go interface
// parameter (Peeker) receives a handle. Its binding is the file ergo bind
// go writes, read through the module's GoImporter, and its Go source sits
// in the program's module.

// hresPath has no dot in its first element: the lowering admits a Go import
// outside the standard library only after IG7 (go modules), so the test
// module requires it through a replace of its own (hresFiles).
const hresPath = "hostres"

// The fixture's Go bodies are available above the boundary, unlike an
// arbitrary module's. Keep their review in this test binary only: these
// names grant no trust to a real module in an Ergo compiler.
func init() {
	for target, reason := range map[string]string{
		"hostres.Handle.Use":  "hresGo: checks closed and prints, stores no receiver",
		"hostres.Handle.Peek": "hresGo: returns a formatted string, stores no receiver",
		"hostres.Show":        "hresGo: calls Peek synchronously and stores no parameter",
	} {
		v1.GoArgClauses()[target] = map[int]v1.GoArgClause{0: {Lent: true, Reason: reason}}
	}
	v1.GoArgClauses()["hostres.Unreasoned"] = map[int]v1.GoArgClause{0: {Lent: true}}
}

const hresGo = `package hostres

import (
	"errors"
	"fmt"
)

type Handle struct {
	id          int
	bad, closed bool
}

type Peeker interface{ Peek() string }

func Open(id int, bad bool) (*Handle, error) {
	fmt.Println("open", id)
	return &Handle{id: id, bad: bad}, nil
}

func (h *Handle) Use() {
	if h.closed {
		fmt.Println("use after close", h.id)
		return
	}
	fmt.Println("use", h.id)
}

func (h *Handle) Peek() string {
	if h.closed { return fmt.Sprint("use after close ", h.id) }
	return fmt.Sprint("peek ", h.id)
}

var keptHandle *Handle
func (h *Handle) Hold() { keptHandle = h }

func (h *Handle) Close() error {
	if h.closed {
		fmt.Println("double close", h.id)
	}
	h.closed = true
	fmt.Println("close", h.id)
	if h.bad {
		return errors.New("flush failed")
	}
	return nil
}

func Show(p Peeker) { fmt.Println(p.Peek()) }

var kept Peeker
func Unknown(p Peeker) { kept = p }

func UseKept() {
	fmt.Println(kept.Peek())
	_ = kept.(*Handle).Close()
	kept = nil
}

func Say(s string) { fmt.Println(s) }

func Find(id int) *Handle { return &Handle{id: id} }

// Go's empty interface (GB2): a value in, a borrow written, a value out.
func Put(key string, v any) { fmt.Println(key, v) }

func Exec(q string, args ...any) error { fmt.Println(q, args); return nil }

func Scan(dest ...any) error {
	for _, d := range dest {
		switch p := d.(type) {
		case *int:
			*p = 7
		case *string:
			*p = "scanned"
		}
	}
	return nil
}

func Get() any { return "got" }

type Args struct {
	Stream string
	Values any
}

func Send(a Args) { fmt.Println(a.Stream, a.Values) }

type Names []string

type Tags map[string]int

// Go values used through their address (GBX1): methods with pointer
// receivers, on a struct and on a named basic type.
type Counter struct{ n int }

func (c *Counter) Add(d int) int { c.n += d; return c.n }

type Level int

func (l *Level) Raise() { *l++ }

type Retainer interface {
	Close() error
	Hold()
}

type Recursive interface {
	Chain(other Recursive)
	Close() error
}

func Unreasoned(p Peeker) { _ = p }

func Pointer(p *Handle) { _ = p }

func Callback(f func()) { f() }

var Shared = &Handle{}
var Missing *Handle
`

// hresFiles are the Go module files of hostres beside a program: its
// source, its own module, and the program module's replace of it.
func hresFiles() []File {
	return []File{
		{Path: "go.mod", Data: []byte(goMod + "\nrequire " + hresPath + " v0.0.0\n\nreplace " + hresPath + " => ./" + hresPath + "\n")},
		{Path: hresPath + "/go.mod", Data: []byte("module " + hresPath + "\n\ngo " + goVersion + "\n")},
		{Path: hresPath + "/hostres.go", Data: []byte(hresGo)},
	}
}

// hresBindingFile is the binding ergo bind writes for hresGo from its
// source, checked in as gostd's bindings are, so the tests that read it
// start no go command; TestHostresBindingIsCurrent keeps it current.
const hresBindingFile = "../../../conformance/check/accept/lower/hostres.binding"

// hresUpdate is the one command that writes hresBindingFile, and
// hresHeader the line it starts with.
const (
	hresUpdate = "go test ./internal/stage0/lower -run '^TestHostresBindingIsCurrent$' -update-hostres"
	hresHeader = "// Written by ergo bind (gobind.Bind) from hresGo; do not edit. Rewrite it with: " + hresUpdate + "\n"
)

var updateHostres = flag.Bool("update-hostres", false, "rewrite "+hresBindingFile+" from hresGo with ergo bind")

// TestHostresBindingIsCurrent holds testdata/hostres.binding to what ergo
// bind writes for hresGo now: Open's fresh pointer is go.Ref by the
// binder's non-nil proof (GOBIND-NIL), Missing stays Option. It builds Go
// because gobind.Bind reads go list and the compiler's -m output.
// -update-hostres rewrites the file.
func TestHostresBindingIsCurrent(t *testing.T) {
	needsBuild(t)
	dir := t.TempDir()
	for _, f := range hresFiles()[1:] { // the module's own go.mod and source
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f.Path)), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := gobind.Bind(dir, os.Environ(), "go1.27", ".")
	if err != nil {
		t.Fatal(err)
	}
	got, ok := files[hresPath]
	if !ok {
		t.Fatalf("ergo bind wrote no binding for %s", hresPath)
	}
	got = hresHeader + got
	if *updateHostres {
		if err := os.WriteFile(hresBindingFile, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(hresBindingFile)
	if err != nil || string(want) != got {
		t.Errorf("%s is not what ergo bind writes for hresGo; rewrite it with %s", hresBindingFile, hresUpdate)
	}
}

// hresImporter gives the hostres binding beside Go's standard library.
type hresImporter struct{ set *check.GoBindings }

func newHresImporter(t *testing.T) hresImporter {
	t.Helper()
	return newHresImporterOf(t, false)
}

// staleClauses matches the mode word ergo bind writes (own on a kept
// resource argument, receiver, operation or callback; ESC1, q168). Without it the binding is
// the one an older ergo bind wrote, or an edited one: the checker must
// hold it to the reviewed Go clauses itself (check/hostclauses.go).
var staleClauses = regexp.MustCompile(`\bown `)

// newHresImporterOf is newHresImporter; stale strips staleClauses.
func newHresImporterOf(t *testing.T, stale bool) hresImporter {
	t.Helper()
	// The binding ergo bind writes from hresGo's source (hresBindingFile),
	// not a hand-written one, which could admit Shared while ergo bind
	// refuses it (BV1), nor gobind.File's, which reads no source and so
	// derives no non-nil result (GOBIND-NIL).
	data, err := os.ReadFile(hresBindingFile)
	if err != nil {
		t.Fatalf("%v: the checked-in binding is missing; write it with %s", err, hresUpdate)
	}
	binding, ok := strings.CutPrefix(string(data), hresHeader)
	if !ok {
		t.Fatalf("%s does not start with ergo bind's header; rewrite it with %s", hresBindingFile, hresUpdate)
	}
	if stale {
		binding = staleClauses.ReplaceAllString(binding, "")
	}
	return hresImporter{check.NewGoBindings(func(path string) (string, bool) {
		if path == hresPath {
			return binding, true
		}
		return gostd.Binding(path)
	})}
}

// Import gives std's packages: a binding imports std core and option
// since 8b05050a88 (its qualified names); no other Ergo package exists.
func (hresImporter) Import(path string) (*check.Package, error) {
	return check.Std.Import(path)
}

func (h hresImporter) GoBindings() *check.GoBindings { return h.set }

// hrStmt is a generated statement of run's body.
type hrStmt struct {
	kind  int // hrOpen, hrUse, hrShared, hrShow, hrClose, hrKeep, hrBlock
	id    int
	bad   bool
	body  []hrStmt
	line  int // the statement's line in the source, set when written
	after int // an injected violation after this statement (verdict test)
}

const (
	hrOpen = iota
	hrUse
	hrShared
	hrShow
	hrClose
	hrKeep
	hrBlock
)

type hrGen struct {
	r      *rand.Rand
	nextID int
}

// block generates a statement list; live are the handles owned by the
// enclosing scopes, which a statement may lend.
func (g *hrGen) block(depth int, live []int) []hrStmt {
	var out []hrStmt
	var own []int // this scope's handles, still owned
	n := 1 + g.r.IntN(5)
	for range n {
		all := append(append([]int(nil), live...), own...)
		k := g.r.IntN(7)
		switch {
		case k == hrOpen || len(all) == 0 && k != hrShared && k != hrBlock:
			g.nextID++
			out = append(out, hrStmt{kind: hrOpen, id: g.nextID, bad: g.r.IntN(5) == 0})
			own = append(own, g.nextID)
		case k == hrUse || k == hrShow:
			out = append(out, hrStmt{kind: k, id: all[g.r.IntN(len(all))]})
		case k == hrShared:
			out = append(out, hrStmt{kind: hrShared, id: g.r.IntN(2)})
		case (k == hrClose || k == hrKeep) && len(own) > 0:
			i := g.r.IntN(len(own))
			out = append(out, hrStmt{kind: k, id: own[i]})
			own = append(own[:i], own[i+1:]...)
		case k == hrBlock && depth < 2:
			out = append(out, hrStmt{kind: hrBlock, body: g.block(depth+1, all)})
		default:
			out = append(out, hrStmt{kind: hrShared})
		}
	}
	return out
}

// hrSource writes the program; it numbers each statement's line.
func hrSource(body []hrStmt, inject func(s *hrStmt) string) string {
	var b strings.Builder
	line := 1
	w := func(s string) {
		b.WriteString(s + "\n")
		line++
	}
	w("import go " + hresPath)
	w("")
	w("func keep(h own go.Ref[hostres.Handle]) needs go.Foreign {")
	w("\th.Use()")
	w("}")
	w("")
	w("func run(flag bool) fails go.Error needs go.Foreign {")
	var list func([]hrStmt, string)
	list = func(ss []hrStmt, ind string) {
		for i := range ss {
			s := &ss[i]
			s.line = line
			switch s.kind {
			case hrOpen:
				w(fmt.Sprintf("%slet h%d = try hostres.Open(%d, %t)", ind, s.id, s.id, s.bad))
			case hrUse:
				w(fmt.Sprintf("%sh%d.Use()", ind, s.id))
			case hrShared:
				variable := "Shared"
				if s.id == 1 {
					variable = "Missing"
				}
				w(ind + "match hostres." + variable + " {")
				w(ind + "case Some[go.Ref[hostres.Handle]] as shared:")
				w(ind + "\tshared.Value.Use()")
				w(ind + "\thostres.Show(shared.Value)")
				w(ind + "case None:")
				w(ind + "\thostres.Say(\"missing\")")
				w(ind + "}")
			case hrShow:
				w(fmt.Sprintf("%shostres.Show(h%d)", ind, s.id))
			case hrClose:
				w(fmt.Sprintf("%stry h%d.Close()", ind, s.id))
			case hrKeep:
				w(fmt.Sprintf("%skeep(h%d)", ind, s.id))
			case hrBlock:
				w(ind + "if flag {")
				list(s.body, ind+"\t")
				w(ind + "}")
			}
			if inject != nil {
				if extra := inject(s); extra != "" {
					s.after = line
					w(ind + extra)
				}
			}
		}
	}
	list(body, "\t")
	w("}")
	w("")
	w("func main() needs go.Foreign {")
	w("\trun(true) catch { case go.Error: hostres.Say(\"failed\") }")
	w("\thostres.Say(\"end\")")
	w("}")
	return b.String()
}

// hrModel is the reference: one list of owned handles per scope, released
// last first at the scope's end; a failure or a defect releases every
// list left, innermost first, each release after an earlier defect (R5,
// R7, R9). A Go Close's error at an automatic release is a defect naming
// the acquisition's line (q61); the package variable is never released
// (q62); a handle lent to Go stays owned.
type hrModel struct {
	out     []string
	scopes  [][]hrEntry
	defects []int // the acquisition lines of the failing releases
	keepAt  int
}

type hrEntry struct {
	id, line int
	bad      bool
}

func (m *hrModel) say(s string) { m.out = append(m.out, s) }

func (m *hrModel) release(e hrEntry) {
	m.say("close " + strconv.Itoa(e.id))
	if e.bad {
		m.defects = append(m.defects, e.line)
	}
}

// endScope releases the innermost scope's handles.
func (m *hrModel) endScope() {
	top := m.scopes[len(m.scopes)-1]
	m.scopes = m.scopes[:len(m.scopes)-1]
	for i := len(top) - 1; i >= 0; i-- {
		m.release(top[i])
	}
}

func (m *hrModel) take(id int) hrEntry {
	top := m.scopes[len(m.scopes)-1]
	for i, e := range top {
		if e.id == id {
			m.scopes[len(m.scopes)-1] = append(top[:i], top[i+1:]...)
			return e
		}
	}
	panic("hrModel: taking a handle the scope does not own")
}

// exit codes of a statement list.
const (
	hrDone = iota
	hrFailed
	hrDefect
)

func (m *hrModel) list(ss []hrStmt) int {
	for _, s := range ss {
		switch s.kind {
		case hrOpen:
			m.say("open " + strconv.Itoa(s.id))
			top := len(m.scopes) - 1
			m.scopes[top] = append(m.scopes[top], hrEntry{s.id, s.line, s.bad})
		case hrUse:
			m.say("use " + strconv.Itoa(s.id))
		case hrShared:
			if s.id == 1 {
				m.say("missing")
			} else {
				m.say("use 0")
				m.say("peek 0")
			}
		case hrShow:
			m.say("peek " + strconv.Itoa(s.id))
		case hrClose:
			e := m.take(s.id)
			m.say("close " + strconv.Itoa(s.id))
			if e.bad {
				return hrFailed // an explicit Close fails go.Error
			}
		case hrKeep:
			e := m.take(s.id)
			m.say("use " + strconv.Itoa(s.id))
			e.line = m.keepAt
			m.release(e) // keep's frame releases its taken parameter
			if e.bad {
				return hrDefect
			}
		case hrBlock:
			m.scopes = append(m.scopes, nil)
			if exit := m.list(s.body); exit != hrDone {
				return exit
			}
			n := len(m.defects)
			m.endScope()
			if len(m.defects) > n {
				return hrDefect
			}
		}
	}
	return hrDone
}

// run predicts the program's output and its defect lines.
func (m *hrModel) run(body []hrStmt) (string, []int) {
	m.scopes = [][]hrEntry{nil}
	exit := m.list(body)
	n := len(m.defects)
	for len(m.scopes) > 0 {
		m.endScope()
	}
	if len(m.defects) > n {
		exit = hrDefect
	}
	switch exit {
	case hrFailed:
		m.say("failed")
		m.say("end")
	case hrDone:
		m.say("end")
	default:
		m.say("defect")
	}
	return strings.Join(m.out, "\n") + "\n", m.defects
}

func hrSeeds(t *testing.T, n int) (int, int) {
	if s := os.Getenv("ERGO_SEED"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("ERGO_SEED %q: %v", s, err)
		}
		return v, 1
	}
	return 1, n
}

// TestHostResourceRun is IG9's runtime property: generated bodies over a
// Go handle (open, lend to Ergo and to a Go interface parameter, an
// explicit `try h.Close()`, a hand-off to a taking function, the package
// variable's lend, nested blocks) run against hrModel: each handle is
// closed once, last acquired first at its scope's end and on the failure
// and defect edges; the package variable is never closed; a Close error at
// an automatic release is a defect whose report names the acquisition's
// Ergo line. A failing seed prints the Ergo source, both outputs and the
// replay command (ERGO_SEED=n). The first two bodies that match on a
// nullable package variable run again with every union an interface
// (BV1's mapping of the borrowed pointer; OPT9 r2).
//
// It builds Go because its subject is the release of a Go value by Go's
// own Close on the emitted exit edges, with Go's error turned into a
// defect: go/types cannot run them, and Ergo has no reference interpreter
// for Go calls.
//
// Mutants it catches that nothing else does (internal/stage0/lower
// mutants.json, IG9): a Close error dropped at an automatic release; a
// Go type's Close() error not counted as a release (the handle leaks).
func TestHostResourceRun(t *testing.T) {
	needsBuild(t)
	first, n := hrSeeds(t, 24)
	type runCase struct {
		name, src, want string
		defects         []int
	}
	var cases []runCase
	var programs []*lowered
	// ESC1 r2: the foreign callee, not the caller's frame, owns this
	// hand-off. It reads and closes the retained value after give returns.
	// The binary is needed to observe the absence of a premature release.
	foreign := `import go hostres
func give() fails go.Error needs go.Foreign {
	let h = try hostres.Open(41, false)
	hostres.Unknown(h)
}
func main() needs go.Foreign {
	give() catch { case go.Error: hostres.Say("failed") }
	hostres.UseKept()
}`
	foreignProgram := lowerSourceWith("foreign_retains", foreign, true, newHresImporter(t))
	if foreignProgram.err != nil || len(foreignProgram.diags) > 0 || foreignProgram.panicked != nil || len(foreignProgram.refused) > 0 {
		t.Fatalf("foreign hand-off does not lower: %+v\n%s", foreignProgram, foreign)
	}
	foreignProgram.extra = hresFiles()
	programs = append(programs, foreignProgram)
	cases = append(cases, runCase{"foreign_retains", foreign, "open 41\npeek 41\nclose 41\n", nil})
	for seed := first; seed < first+n; seed++ {
		g := &hrGen{r: rand.New(rand.NewPCG(uint64(seed), 197))}
		body := g.block(0, nil)
		src := hrSource(body, nil)
		want, defects := (&hrModel{keepAt: 3}).run(body)
		name := fmt.Sprintf("hostres_%d", seed)
		o := lowerSourceWith(name, src, true, newHresImporter(t))
		if o.err != nil || len(o.diags) > 0 || o.panicked != nil || len(o.refused) > 0 {
			t.Fatalf("seed %d (ERGO_SEED=%d replays): does not lower: %v %v %v %+v\n%s", seed, seed, o.err, o.diags, o.panicked, o.refused, numbered(src))
		}
		o.extra = hresFiles()
		cases = append(cases, runCase{name, src, want, defects})
		programs = append(programs, o)
	}
	// The first two bodies that match on a nullable package variable run
	// again with every union an interface (unionLowering "interface"), where
	// Option is no Go pointer: the borrowed variable must be mapped to Some
	// or None, not cast (BV1; under the pointer niche the cast is the same
	// Go value).
	for i, n := 0, len(cases); i < n && len(cases) < n+2; i++ {
		if !strings.Contains(cases[i].src, "match hostres.") {
			continue
		}
		saved := unionLowering
		unionLowering = "interface"
		o := lowerSourceWith(cases[i].name+"_iface", cases[i].src, true, newHresImporter(t))
		unionLowering = saved
		if o.err != nil || len(o.diags) > 0 || o.panicked != nil || len(o.refused) > 0 {
			t.Fatalf("%s with interface unions does not lower: %v %v %v %+v\n%s", cases[i].name, o.err, o.diags, o.panicked, o.refused, numbered(cases[i].src))
		}
		o.extra = hresFiles()
		cases = append(cases, runCase{cases[i].name + "_iface", cases[i].src, cases[i].want, cases[i].defects})
		programs = append(programs, o)
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		return
	}
	for _, c := range cases {
		cmd := exec.Command(exes[c.name])
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := runProgram(t, cmd)
		got := stdout.String()
		if err != nil {
			got += "defect\n"
		}
		bad := got != c.want
		for _, line := range c.defects {
			if !strings.Contains(stderr.String(), fmt.Sprintf("release of the value acquired at %s:%d:", testSourcePath, line)) {
				bad = true
			}
		}
		if bad {
			t.Errorf("%s (hostres_N: ERGO_SEED=N replays)\n%s\ngot:\n%s\nwant:\n%s\nwant defects at lines %v\nstderr:\n%s", c.name, numbered(c.src), got, c.want, c.defects, stderr.String())
		}
	}
}

// TestOptionRefPatternLowers is the smallest repro of a fixed bug (GB1,
// probe P5): a record pattern that takes the handle out of a fresh
// Option[go.Ref[T]], `case Some{Value: h}`, checked clean and then stopped
// the lowering with an internal compiler error, because the match tree
// asked whether go.Ref[T] lowers to a Go interface and go.Ref has no
// declaration (funcCtx.isInterface). It type-checks the emitted Go in
// process. Mutant it alone catches (lower mutants.json):
// gb1-ref-pattern-ice.
func TestOptionRefPatternLowers(t *testing.T) {
	src := `import go hostres
func main() needs go.Foreign {
	match hostres.Find(7) {
	case Some{Value: h}:
		h.Use()
	case None:
		hostres.Say("none")
	}
}`
	o := lowerSourceWith("option_ref_pattern", src, true, newHresImporter(t))
	if o.err != nil || len(o.diags) > 0 || o.panicked != nil || len(o.refused) > 0 {
		t.Fatalf("does not lower: %v %v %v %+v\n%s", o.err, o.diags, o.panicked, o.refused, numbered(src))
	}
	o.extra = hresFiles()
	typecheckGo(t, []*lowered{o})
}

// TestHostResourceVerdicts is IG9's checker property, in process: each
// generated body of TestHostResourceRun checks clean, and the same body
// with one violation injected after a random statement is S108 at the
// injected line: a use of a handle after its Close or its hand-off (a
// double close is one), a take of the package variable (q62: it is
// borrowed), or a discarded handle (a leak, D4).
//
// Mutants it catches that nothing else does (internal/stage0/check
// mutants.json, IG9): a Go type with Close() error crosses; the package
// variable may be taken; R22 refuses a handle lent to a Go interface
// parameter.
// BV1 uses the binding generator itself, and matches nullable borrowed
// package variables before lending them. It also refuses a Close of the
// borrowed match binding. TestHostResourceRun kills a plain cast of that
// Go pointer to the Ergo Option, including its nil-to-None branch.
func TestHostResourceVerdicts(t *testing.T) {
	first, n := hrSeeds(t, 64)
	for seed := first; seed < first+n; seed++ {
		g := &hrGen{r: rand.New(rand.NewPCG(uint64(seed), 197))}
		body := g.block(0, nil)
		clean := hrSource(body, nil)
		if o := lowerSourceWith("clean", clean, true, newHresImporter(t)); len(o.diags) > 0 || o.err != nil || len(o.refused) > 0 {
			t.Fatalf("seed %d (ERGO_SEED=%d replays): the clean body: %v %v\n%s", seed, seed, o.diags, o.err, numbered(clean))
		}
		variable := []string{"Shared", "Missing"}[g.r.IntN(2)]
		authority := "import go hostres\nfunc Present() bool {\nmatch hostres." + variable + " {\ncase Some[go.Ref[hostres.Handle]]: true\ncase None: false\n}\n}\nfunc main() {}\n"
		if o := lowerSourceWith("authority", authority, true, newHresImporter(t)); len(o.diags) == 0 || o.diags[0].Code != "S102" || o.diags[0].Line != 3 {
			t.Fatalf("seed %d (ERGO_SEED=%d replays): reading host state without go.Foreign: want S102 at 3, got %v\n%s", seed, seed, o.diags, numbered(authority))
		}
		r := rand.New(rand.NewPCG(uint64(seed), 61))
		var at *hrStmt
		count := 0
		var why string
		src := hrSource(body, func(s *hrStmt) string {
			count++
			if at != nil || r.IntN(count+2) != 0 && count < 6 {
				return ""
			}
			at = s
			switch {
			case s.kind == hrClose || s.kind == hrKeep:
				why = "a use after the hand-off"
				return fmt.Sprintf("h%d.Use()", s.id)
			case r.IntN(2) == 0:
				why = "a take of the package variable"
				return "let stolen = hostres.Shared"
			default:
				why = "a discarded handle"
				return "try hostres.Open(99, false)"
			}
		})
		if at == nil {
			continue
		}
		o := lowerSourceWith("bad", src, true, newHresImporter(t))
		ok := len(o.diags) > 0 && o.diags[0].Code == "S108" && o.diags[0].Line == at.after
		if !ok {
			t.Errorf("seed %d (ERGO_SEED=%d replays): %s at line %d: want S108 there, got %v\n%s", seed, seed, why, at.after, o.diags, numbered(src))
		}
		// A match lends the contained resource. Calling Close must not
		// turn that borrow into ownership, even in a generated binding.
		if strings.Contains(clean, "shared.Value.Use()") {
			bad := strings.Replace(clean, "shared.Value.Use()", "try shared.Value.Close()", 1)
			line := strings.Count(bad[:strings.Index(bad, "try shared.Value.Close()")], "\n") + 1
			o := lowerSourceWith("close_shared", bad, true, newHresImporter(t))
			if len(o.diags) == 0 || o.diags[0].Code != "S108" || o.diags[0].Line != line {
				t.Errorf("seed %d (ERGO_SEED=%d replays): Close of borrowed variable: want S108 at %d, got %v\n%s", seed, seed, line, o.diags, numbered(bad))
			}
		}
	}
}
