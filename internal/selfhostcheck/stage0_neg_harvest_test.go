package selfhostcheck

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/testwait"
)

// negHarvestPath is the harvest's ratchet: every program of Stage 0's own
// negatives (stage0NegPrograms) that the Ergo-written checker lets through
// (silent), cannot be shown (cannot-run), or refuses with none of Stage
// 0's codes (other-code), one line each (negHarvestLine), sorted by
// class and name. Shrink-only: a line goes with the fix that ends it.
var negHarvestPath = filepath.Join("testdata", "stage0_neg_harvest.txt")

// negHarvestWriteVariable makes TestStage0NegHarvest write negHarvestPath
// from its run instead of holding the run against it:
//
//	ERGO_WRITE_NEG_HARVEST=1 go test -count=1 -timeout 80m -run '^TestStage0NegHarvest$' ./internal/selfhostcheck
const negHarvestWriteVariable = "ERGO_WRITE_NEG_HARVEST"

// negClass is where a refused program of Stage 0 lands when the
// Ergo-written checker is asked about it: exactly one class each.
type negClass int

const (
	// negSame: both refuse and share a code.
	negSame negClass = iota
	// negOther: both refuse, with no code in common.
	negOther
	// negSilent: Stage 0 refuses; the Ergo-written checker reports
	// nothing. The day it is the only checker, the program is accepted.
	negSilent
	// negCannotRun: the harness could not show the program to the
	// Ergo-written checker (the cause is on its line).
	negCannotRun
)

var negClassNames = [...]string{negSame: "same-code", negOther: "other-code", negSilent: "silent", negCannotRun: "cannot-run"}

func (c negClass) String() string { return negClassNames[c] }

// classifyNeg is the class of a program Stage 0 refuses with stage0's
// codes: cannot-run when the Ergo-written checker did not run on it,
// silent when it reported nothing, same-code when it reported a code of
// Stage 0's, other-code else.
func classifyNeg(stage0 []string, ran bool, self []string) negClass {
	if !ran {
		return negCannotRun
	}
	if len(self) == 0 {
		return negSilent
	}
	for _, c := range stage0 {
		for _, s := range self {
			if c == s {
				return negSame
			}
		}
	}
	return negOther
}

// negHarvestLine is a program's line in negHarvestPath, or "" for a
// same-code program (agreement is not listed): "CLASS NAME [CODES]",
// with "-> [SELF CODES]" for other-code and "(CAUSE)" for cannot-run.
func negHarvestLine(c negClass, name string, stage0, self []string, cause string) string {
	head := fmt.Sprintf("%s %s [%s]", c, name, strings.Join(stage0, " "))
	switch c {
	case negOther:
		return head + " -> [" + strings.Join(self, " ") + "]"
	case negCannotRun:
		return head + " (" + cause + ")"
	case negSilent:
		return head
	}
	return ""
}

// negRatchetDiff is the lines of now that listed lacks (a new hole, a
// new cannot-run, a new other-code) and the lines of listed that now
// lacks (the program left its class: delete the line), each sorted.
func negRatchetDiff(listed, now []string) (added, stale []string) {
	have := map[string]bool{}
	for _, l := range listed {
		have[l] = true
	}
	got := map[string]bool{}
	for _, l := range now {
		got[l] = true
		if !have[l] {
			added = append(added, l)
		}
	}
	for _, l := range listed {
		if !got[l] {
			stale = append(stale, l)
		}
	}
	sort.Strings(added)
	sort.Strings(stale)
	return added, stale
}

// negProgram is one program Stage 0's own tests hold refused: its stable
// name, the source it came from, its text and Stage 0's verdict on it now.
type negProgram struct {
	name, from, src string
	pkg             *check.Package
	ds              []check.Diagnostic
	codes           []string
}

// stage0NegSources names the sources stage0NegPrograms reads, in order.
var stage0NegSources = []string{"check _test.go literals", "check testdata .ergo", "stage0 testdata/reject .ergo"}

// stage0NegPrograms harvests the programs Stage 0's own tests prove
// refused, without editing Stage 0: every string literal (or sum of
// literals) of internal/stage0/check's _test.go files, named by file,
// enclosing declaration and a hash of the text, and every .ergo file under
// conformance/check/accept/check and conformance/check/reject (each
// checked alone, as ergo check --want checks a fixture), named by path. A
// text is kept only when Stage 0 (check.CheckSource), run on it now,
// reports at least one diagnostic and its first is not the parser's (a
// syntax refusal is not the checker's): so the harvest checks itself, and
// a literal that is no program (a message, a name) drops out. The same
// text twice is kept once, under its first name. It returns the kept
// programs, sorted by name, and per source the texts read and kept.
func stage0NegPrograms(t *testing.T) ([]negProgram, map[string][2]int) {
	t.Helper()
	root := repoRoot()
	seen := map[string]bool{}
	counts := map[string][2]int{}
	var out []negProgram
	try := func(from, name, src string) {
		n := counts[from]
		n[0]++
		counts[from] = n
		if seen[src] {
			return
		}
		seen[src] = true
		pkg, ds := check.CheckSource(src)
		if len(ds) == 0 || ds[0].Code == check.CodeSyntax {
			return
		}
		n[1]++
		counts[from] = n
		codes := map[string]bool{}
		for _, d := range ds {
			codes[d.Code] = true
		}
		var cs []string
		for c := range codes {
			cs = append(cs, c)
		}
		sort.Strings(cs)
		out = append(out, negProgram{name: name, from: from, src: src, pkg: pkg, ds: ds, codes: cs})
	}
	dir := filepath.Join(root, "internal", "stage0", "check")
	tests, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(tests)
	fset := token.NewFileSet()
	for _, p := range tests {
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			decl := declName(d)
			ast.Inspect(d, func(n ast.Node) bool {
				e, ok := n.(ast.Expr)
				if !ok {
					return true
				}
				if _, lit := e.(*ast.BasicLit); !lit {
					if _, sum := e.(*ast.BinaryExpr); !sum {
						return true
					}
				}
				src, ok := foldString(e, func(string) (string, bool) { return "", false })
				if !ok {
					return true
				}
				sum := sha256.Sum256([]byte(src))
				try(stage0NegSources[0], fmt.Sprintf("internal/stage0/check/%s %s %s", filepath.Base(p), decl, hex.EncodeToString(sum[:4])), src)
				return false
			})
		}
	}
	for i, d := range []string{filepath.Join(root, "conformance", "check", "accept", "check"), filepath.Join(root, "conformance", "check", "reject")} {
		err := filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".ergo") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			try(stage0NegSources[1+i], rel(p), string(b))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, counts
}

// declName names a top-level declaration: a function by its name (a
// method as Type.Name), a var, const or type block by its first name.
func declName(d ast.Decl) string {
	switch x := d.(type) {
	case *ast.FuncDecl:
		if x.Recv != nil && len(x.Recv.List) > 0 {
			var b strings.Builder
			switch r := x.Recv.List[0].Type.(type) {
			case *ast.StarExpr:
				if id, ok := r.X.(*ast.Ident); ok {
					b.WriteString(id.Name)
				}
			case *ast.Ident:
				b.WriteString(r.Name)
			}
			return b.String() + "." + x.Name.Name
		}
		return x.Name.Name
	case *ast.GenDecl:
		for _, sp := range x.Specs {
			switch s := sp.(type) {
			case *ast.ValueSpec:
				return s.Names[0].Name
			case *ast.TypeSpec:
				return s.Name.Name
			}
		}
	}
	return "decl"
}

// dumpEach runs checkdump -corpus over the manifest entries and returns
// each entry's codes. A run that fails (a panic of the Ergo-written
// checker, its memory limit) is split in halves until each failing entry
// runs alone; such an entry gets no codes and, in failed, the first line
// of the run's error that says why. The test's own deadline is fatal.
func dumpEach(t *testing.T, ctx context.Context, bin, tmp string, entries []string) ([]map[string]bool, []string) {
	t.Helper()
	got := make([]map[string]bool, len(entries))
	failed := make([]string, len(entries))
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	runs := 0
	var run func(lo, hi int)
	run = func(lo, hi int) {
		if lo >= hi {
			return
		}
		runs++
		m := filepath.Join(tmp, fmt.Sprintf("manifest%d", runs))
		writeLines(t, m, entries[lo:hi])
		cmd := exec.CommandContext(ctx, bin, "-std", stdDir(), "-threads", strconv.Itoa(checkdumpParallelThreads), "-corpus", m)
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var out, errOut strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := proclimit.Run(cmd, limit); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("checkdump: %v", atDeadline(ctx, err))
			}
			if hi-lo == 1 {
				why := err.Error()
				for _, l := range strings.Split(errOut.String(), "\n") {
					if l = strings.TrimSpace(l); l != "" {
						why = l
						break
					}
				}
				failed[lo] = why
				return
			}
			mid := (lo + hi) / 2
			run(lo, mid)
			run(mid, hi)
			return
		}
		k := lo - 1
		for _, l := range lines(out.String()) {
			if strings.HasPrefix(l, "@pkg ") {
				k++
				if k < hi {
					got[k] = map[string]bool{}
				}
				continue
			}
			var c checkLine
			if err := json.Unmarshal([]byte(l), &c); err != nil {
				t.Fatalf("checkdump wrote a line that is no diagnostic object: %v\n%s", err, l)
			}
			if k >= lo && k < hi {
				got[k][c.Code] = true
			}
		}
		if k != hi-1 {
			t.Fatalf("checkdump -corpus wrote %d packages, want %d", k-lo+1, hi-lo)
		}
	}
	run(0, len(entries))
	t.Logf("checkdump ran %d times over %d programs", runs, len(entries))
	return got, failed
}

// codeSplit is "CODE n, …" of a count per code, largest first.
func codeSplit(n map[string]int) string {
	var cs []string
	for c := range n {
		cs = append(cs, c)
	}
	sort.Slice(cs, func(i, j int) bool {
		if n[cs[i]] != n[cs[j]] {
			return n[cs[i]] > n[cs[j]]
		}
		return cs[i] < cs[j]
	})
	var parts []string
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%s %d", c, n[c]))
	}
	return strings.Join(parts, ", ")
}

// silentMissAccepts is the count per Go code of the ACCEPTS section of
// silentMissPath (the sites where the Ergo-written checker says nothing),
// and their total.
func silentMissAccepts(t *testing.T) (map[string]int, int) {
	t.Helper()
	b, err := os.ReadFile(silentMissPath)
	if err != nil {
		t.Fatal(err)
	}
	n, total, in := map[string]int{}, 0, false
	for _, l := range strings.Split(string(b), "\n") {
		if title, ok := strings.CutPrefix(l, "# ==== "); ok {
			in = strings.HasPrefix(title, "ACCEPTS")
			continue
		}
		if _, x, ok := strings.Cut(l, " silent miss: "); ok && in && !strings.HasPrefix(l, "#") {
			if f := strings.Fields(x); len(f) > 0 {
				n[f[0]]++
				total++
			}
		}
	}
	return n, total
}

// TestNegHarvestLaws holds the harvest's classifier and ratchet to their
// laws on a small table, in process: every program lands in exactly one
// class, a program the Ergo-written checker never saw is cannot-run
// whatever else holds, and the classes sum to the table; the ratchet
// names a listed line the run lacks and a run line the list lacks
// (mutants harvest-cannot-run-as-same, harvest-ratchet-accepts-new,
// harvest-ratchet-keeps-stale).
func TestNegHarvestLaws(t *testing.T) {
	rows := []struct {
		stage0 []string
		ran    bool
		self   []string
		want   negClass
	}{
		{[]string{"S108"}, false, nil, negCannotRun},
		{[]string{"S108"}, false, []string{"S108"}, negCannotRun},
		{[]string{"S108"}, true, nil, negSilent},
		{[]string{"S104", "S108"}, true, []string{"S108"}, negSame},
		{[]string{"S108"}, true, []string{"S104"}, negOther},
	}
	sizes := map[negClass]int{}
	for _, r := range rows {
		got := classifyNeg(r.stage0, r.ran, r.self)
		if got != r.want {
			t.Errorf("classifyNeg(%v, ran %v, %v) = %s, want %s", r.stage0, r.ran, r.self, got, r.want)
		}
		sizes[got]++
	}
	sum := 0
	for _, n := range sizes {
		sum += n
	}
	if sum != len(rows) {
		t.Errorf("the classes hold %d programs of %d", sum, len(rows))
	}
	listed := []string{"silent a [S108]", "silent b [S104]"}
	added, stale := negRatchetDiff(listed, []string{"silent a [S108]", "silent c [S108]"})
	if strings.Join(added, "|") != "silent c [S108]" {
		t.Errorf("a silent program the list lacks: added = %q, want [silent c [S108]]", added)
	}
	if strings.Join(stale, "|") != "silent b [S104]" {
		t.Errorf("a listed program no longer silent: stale = %q, want [silent b [S104]]", stale)
	}
	if a, s := negRatchetDiff(listed, listed); len(a)+len(s) != 0 {
		t.Errorf("the same lines: added %q, stale %q", a, s)
	}
}

// TestStage0NegHarvest shows Stage 0's own negative programs
// (stage0NegPrograms) to the Ergo-written checker and holds each one's
// class (classifyNeg) against negHarvestPath: a silent, cannot-run or
// other-code program the file does not list fails (a new hole), and so
// does a listed line the run no longer gives (delete it: the file only
// shrinks). It prints one line, "stage0 negatives …", with the size of
// each class, the silent ones by Stage 0's first code, and the same split
// of silentMissPath's accepts, so the two lists read side by side.
//
// The sources, with the texts read and the programs kept at afb6de64b
// (the test logs both for each run): the string literals of
// internal/stage0/check's _test.go files (20114 read, 1805 kept); the
// .ergo files under conformance/check/accept/check, the v1 .neg.ergo
// fixtures, the fixture families, classf, totality, contextorder and
// filesplit (409 read, 275 kept); conformance/check/reject (7
// read, 7 kept).
// A program a test builds by code (fmt.Sprintf, strings.Builder, a
// generator) or wraps in a helper is not harvested: only its literal
// parts are, and they are kept only when Stage 0 refuses them as written.
//
// It builds Go because checkdump is the Ergo program under test: only its
// lowered, built form checks a program as the Ergo-written checker does.
func TestStage0NegHarvest(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	progs, counts := stage0NegPrograms(t)
	var from []string
	for _, s := range stage0NegSources {
		from = append(from, fmt.Sprintf("%s: %d read, %d kept", s, counts[s][0], counts[s][1]))
	}
	t.Logf("harvest: %s", strings.Join(from, "; "))
	tmp := t.TempDir()
	var manifest []string
	at := make([]int, len(progs))
	for i, p := range progs {
		at[i] = -1
		if p.pkg == nil {
			continue
		}
		dir := filepath.Join(tmp, "case", strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, "p.ergo")
		writeLines(t, f, []string{strings.TrimSuffix(p.src, "\n")})
		_, ext := goKinds(p.pkg)
		_, foreign := goTypes(p.pkg)
		e, fo := filepath.Join(tmp, fmt.Sprintf("ext%d", i)), filepath.Join(tmp, fmt.Sprintf("foreign%d", i))
		writeLines(t, e, ext)
		writeLines(t, fo, foreign)
		at[i] = len(manifest)
		manifest = append(manifest, strings.Join([]string{"main", e, fo, f}, " "))
	}
	bin := filepath.Join(t.TempDir(), "checkdump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/checkdump"); err != nil {
		t.Fatalf("ergo build ./cmd/checkdump: %v\n%s", err, o)
	}
	got, failed := dumpEach(t, ctx, bin, tmp, manifest)
	sizes := map[negClass]int{}
	silent := map[string]int{}
	var lines []string
	for i, p := range progs {
		ran, cause := at[i] >= 0, ""
		if ran && failed[at[i]] != "" {
			ran, cause = false, "checkdump fails on it alone: "+failed[at[i]]
		}
		var self []string
		if ran {
			for c := range got[at[i]] {
				self = append(self, c)
			}
			sort.Strings(self)
		} else {
			cause = "Stage 0 built no package to write the Ergo side's tables from"
		}
		c := classifyNeg(p.codes, ran, self)
		sizes[c]++
		if c == negSilent {
			silent[p.ds[0].Code]++
		}
		if l := negHarvestLine(c, p.name, p.codes, self, cause); l != "" {
			lines = append(lines, l)
		}
	}
	sort.Strings(lines)
	accepts, total := silentMissAccepts(t)
	fmt.Printf("stage0 negatives %d programs: same-code %d, other-code %d, silent %d (%s), cannot-run %d; %s accepts %d (%s)\n",
		len(progs), sizes[negSame], sizes[negOther], sizes[negSilent], codeSplit(silent), sizes[negCannotRun], filepath.Base(silentMissPath), total, codeSplit(accepts))
	if os.Getenv(negHarvestWriteVariable) != "" {
		head := []string{
			"# Stage 0's own negative programs (TestStage0NegHarvest) that the Ergo-written",
			"# checker lets through (silent), cannot be shown (cannot-run) or refuses with",
			"# none of Stage 0's codes (other-code): \"CLASS NAME [STAGE 0 CODES]\". Shrink-only.",
			"# Written by: " + negHarvestWriteVariable + "=1 go test -count=1 -timeout 80m -run '^TestStage0NegHarvest$' ./internal/selfhostcheck",
		}
		if err := os.WriteFile(negHarvestPath, []byte(strings.Join(append(head, lines...), "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", negHarvestPath)
		return
	}
	b, err := os.ReadFile(negHarvestPath)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			listed = append(listed, l)
		}
	}
	added, stale := negRatchetDiff(listed, lines)
	if len(added) > 0 {
		t.Errorf("%d programs of Stage 0's negatives are silent, cannot run or disagree and %s does not list them (a new hole: fix the Ergo-written checker, or list it with %s=1):\n%s", len(added), negHarvestPath, negHarvestWriteVariable, strings.Join(added, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("%d lines of %s no longer hold (the program left its class): delete them:\n%s", len(stale), negHarvestPath, strings.Join(stale, "\n"))
	}
}
