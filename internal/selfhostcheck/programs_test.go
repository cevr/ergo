package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// programRoots are the folders whose programs the agreement checks as
// `ergo check` would: the repository's real programs.
var programRoots = []string{"examples", "modules", "models", "benchmarks", "compiler", "std"}

// programExcluded are the targets the agreement does not check, each with
// why: neither checker's answer for it is the spec yet.
var programExcluded = map[string]string{
	"std/...": "std as a workspace tree: docs/specs/workspace.md makes std an ordinary member whose check its unit defines; the Go CLI checks it as user code (7607 S109 on std's own externs) and the Ergo route skips it by ergo.work; std stays covered as corpus folders with its tables and as every program's import",
}

// programTargets is every program below programRoots, as `ergo check`
// names it from the repository root: a folder holding ergo.mod is a
// module, DIR/... (its packages; nothing below it is a target of its
// own), and a folder of .ergo files in no module is a package, DIR.
// testdata and dot folders hold no program.
func programTargets(t *testing.T) []string {
	var out []string
	for _, root := range programRoots {
		err := filepath.WalkDir(filepath.Join(repoRoot(), root), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			if d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "ergo.mod")); err == nil {
				if _, skip := programExcluded[rel(p)+"/..."]; !skip {
					out = append(out, rel(p)+"/...")
				}
				return filepath.SkipDir
			}
			if len(ergoFiles(t, p)) > 0 {
				out = append(out, rel(p))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(out)
	return out
}

// programBatchSize is how many targets one Go-checker run checks. A batch
// is one process (one memory bound) for its targets, so the run count
// falls from one per target to one per batch, while the fixed -j 4 still
// fans its packages out over four jobs. It stays small enough that a
// batch's command line and a chunk's per-target re-run stay cheap.
const programBatchSize = 32

// checkDoc is one "ergo check --json" document: the package it reports and
// its diagnostics.
type checkDoc struct {
	Source struct {
		URI string `json:"uri"`
	} `json:"source"`
	Diagnostics []struct {
		Code    string `json:"code"`
		File    string `json:"file"`
		Message string `json:"message"`
		Span    struct {
			Line   int `json:"line"`
			Column int `json:"column"`
			Length int `json:"length"`
		} `json:"span"`
	} `json:"diagnostics"`
}

// dir is the folder the document reports, without its file:// prefix.
func (d checkDoc) dir() string {
	return strings.TrimPrefix(d.Source.URI, "file://")
}

// lines is the document's diagnostics as checkLine lines, under the root
// of the target that owns the package, each line once (an importer's
// report repeats an imported package's diagnostic).
func (d checkDoc) lines(root string, seen map[string]bool) []checkLine {
	dir := d.dir()
	var out []checkLine
	for _, x := range d.Diagnostics {
		l := checkLine{File: rel(goFile(dir, root, x.File)), Line: x.Span.Line, Col: x.Span.Column, Len: x.Span.Length, Code: x.Code, Message: x.Message}
		if !seen[l.String()] {
			seen[l.String()] = true
			out = append(out, l)
		}
	}
	return out
}

// runCheckJSON runs "ergo check --json --fresh -j 4 TARGETS..." at the
// repository root, its own process, under the package's memory bound, and
// returns its stdout, its stderr and its error. The job count is fixed at
// 4: the Go checker's --json fan-out rechecks each package's import
// closure in each job, so its peak grows with the job count, and the
// default count follows the host's cores (min(GOMAXPROCS, 8)). Fixing it
// keeps the 2 GiB budget independent of the host. At b5ff1c511 over
// compiler/..., 8 jobs peak at 1,947,116 KiB and 4 jobs at 1,198,112 KiB,
// with byte-equal output. At 6ac503e4de over compiler/..., 4 jobs peak at
// 2,183,152 KiB and 2 jobs at 1,680,900 KiB (over 1.5 GiB, so 2 jobs under
// the 2 GiB budget leaves less than a quarter spare); a run that includes
// compiler/... therefore gets 2,183,152 KiB plus a quarter (2,728,940 KiB,
// rounded up to 2665 MiB) as its kernel-enforced bound.
func runCheckJSON(t *testing.T, ctx context.Context, ergo string, targets []string) (string, string, error) {
	t.Helper()
	def := proclimit.DefaultLimit
	for _, tg := range targets {
		if tg == "compiler" || strings.HasPrefix(tg, "compiler/") {
			const compilerCheckLimit uint64 = 2665 << 20
			def = compilerCheckLimit
			break
		}
	}
	limit, err := proclimit.Limit(os.Environ(), def)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, ergo, append([]string{"check", "--json", "--fresh", "-j", "4"}, targets...)...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = repoRoot()
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	runErr := proclimit.Run(cmd, limit)
	return stdout.String(), stderr.String(), runErr
}

// stoppedByDeadline names a run ctx ended: when ctx is done the run was
// cut by the test's deadline (go test's -timeout, through testwait's
// context), and its name is that cut -- never an E_LOAD diagnostic a run
// that wrote no report would otherwise earn, multiplied over every
// program the cut run never reached.
func stoppedByDeadline(ctx context.Context, target string) error {
	if ctx.Err() != nil {
		return fmt.Errorf("the Go check of %s was stopped by the test's deadline: %w", target, ctx.Err())
	}
	return nil
}

// goProgramLines is the Go checker's diagnostics of target as `ergo check
// --json --fresh TARGET` run at the repository root reports them (its
// own process, as a user runs it), each file relative to the repository
// root. A run that writes no report is one diagnostic E_LOAD. A run ctx
// ended fails the test once, by stoppedByDeadline's name, never as that
// E_LOAD line.
//
// runCheckJSON fixes the job count at 4 and bounds the run's memory.
func goProgramLines(t *testing.T, ctx context.Context, ergo, target string) []checkLine {
	t.Helper()
	out, err := goProgramLinesResult(t, ctx, ergo, target)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// goProgramLinesResult is goProgramLines returning the cut as its error
// instead of failing t, so a test can assert the cut is named and no
// E_LOAD line is reported: a run that writes no report is one E_LOAD
// diagnostic, unless ctx is done, in which case the error is
// stoppedByDeadline's and the lines are nil.
func goProgramLinesResult(t *testing.T, ctx context.Context, ergo, target string) ([]checkLine, error) {
	t.Helper()
	stdout, stderr, runErr := runCheckJSON(t, ctx, ergo, []string{target})
	if err := stoppedByDeadline(ctx, target); err != nil {
		return nil, err
	}
	root := filepath.Join(repoRoot(), strings.TrimSuffix(target, "/..."))
	seen := map[string]bool{}
	var out []checkLine
	dec := json.NewDecoder(strings.NewReader(stdout))
	for {
		var doc checkDoc
		if err := dec.Decode(&doc); err != nil {
			if err != io.EOF || len(out) == 0 && runErr != nil && stdout == "" {
				out = append(out, checkLine{File: strings.TrimSuffix(target, "/..."), Line: 1, Col: 1, Code: "E_LOAD", Message: firstLine(stderr)})
			}
			return out, nil
		}
		out = append(out, doc.lines(root, seen)...)
	}
}

// goProgramLinesBatch is goProgramLines for every target, in runs of at
// most batchSize targets: the map from target to its diagnostics is the
// one per-target runs make, each target present (a clean target's nil
// lines included). A run ctx ended fails the test once, by
// stoppedByDeadline's name, never as an E_LOAD line per target.
func goProgramLinesBatch(t *testing.T, ctx context.Context, ergo string, targets []string, batchSize int) map[string][]checkLine {
	t.Helper()
	if batchSize < 1 {
		batchSize = 1
	}
	out := map[string][]checkLine{}
	for start := 0; start < len(targets); start += batchSize {
		chunk := targets[start:min(start+batchSize, len(targets))]
		got, ok, err := goProgramLinesChunk(t, ctx, ergo, chunk)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			got = map[string][]checkLine{}
			for _, tg := range chunk {
				got[tg] = goProgramLines(t, ctx, ergo, tg)
			}
		}
		for _, tg := range chunk {
			out[tg] = got[tg]
		}
	}
	return out
}

// goProgramLinesChunk is one run of goProgramLinesBatch: the chunk's
// targets in one check, each document attributed to the target whose
// folder holds its package. Its false return says the output is not
// attributable as a whole -- a document that is not JSON, one that belongs
// to no target, or a run that wrote nothing at all -- and the caller re-runs
// the chunk per target. A target of the chunk that printed no document (a
// load failure prints none) is re-run here, so its E_LOAD diagnostic is
// the per-target one. Its error return is stoppedByDeadline's cut when
// ctx is done: the caller fails by that name once, instead of re-running
// the chunk per target into an E_LOAD line each.
func goProgramLinesChunk(t *testing.T, ctx context.Context, ergo string, targets []string) (map[string][]checkLine, bool, error) {
	t.Helper()
	stdout, _, runErr := runCheckJSON(t, ctx, ergo, targets)
	if err := stoppedByDeadline(ctx, strings.Join(targets, " ")); err != nil {
		return nil, false, err
	}
	roots := make(map[string]string, len(targets))
	for _, tg := range targets {
		roots[filepath.Join(repoRoot(), strings.TrimSuffix(tg, "/..."))] = tg
	}
	got := map[string][]checkLine{}
	seen := map[string]map[string]bool{}
	dec := json.NewDecoder(strings.NewReader(stdout))
	for {
		var doc checkDoc
		if err := dec.Decode(&doc); err != nil {
			if err != io.EOF {
				return nil, false, nil
			}
			break
		}
		root, tg, ok := owner(doc.dir(), roots)
		if !ok {
			return nil, false, nil
		}
		if seen[tg] == nil {
			seen[tg] = map[string]bool{}
		}
		got[tg] = append(got[tg], doc.lines(root, seen[tg])...)
	}
	if len(got) == 0 && runErr != nil && stdout == "" {
		return nil, false, nil
	}
	for _, tg := range targets {
		if _, ok := got[tg]; !ok {
			got[tg] = goProgramLines(t, ctx, ergo, tg)
		}
	}
	return got, true, nil
}

// owner is the root and target that own a package's folder dir: the
// longest root dir is inside, so a target nested in another target's
// folder owns its own documents.
func owner(dir string, roots map[string]string) (root, target string, ok bool) {
	for r, tg := range roots {
		if dir != r && !strings.HasPrefix(dir, r+string(filepath.Separator)) {
			continue
		}
		if !ok || len(r) > len(root) {
			root, target, ok = r, tg, true
		}
	}
	return root, target, ok
}

// goFile is the file a report names: relative to its package's folder dir,
// or, for a diagnostic of an imported package of the module, to the
// module's folder root. A diagnostic the importer's report repeats is the
// imported package's once (goProgramLines keeps each line once).
func goFile(dir, root, f string) string {
	if filepath.IsAbs(f) {
		return f
	}
	if p := filepath.Join(dir, f); fileExists(p) {
		return p
	}
	if p := filepath.Join(root, f); fileExists(p) {
		return p
	}
	return filepath.Join(dir, f)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// firstLine is s's first line.
func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// programLines reads checkdump -program's output: each target's lines
// after its "@prog TARGET" line, an "@error" line as a diagnostic E_LOAD.
func programLines(t *testing.T, lines []string) map[string][]checkLine {
	out := map[string][]checkLine{}
	at := ""
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "@prog "):
			at = strings.TrimPrefix(l, "@prog ")
			out[at] = nil
		case strings.HasPrefix(l, "@error "):
			out[at] = append(out[at], checkLine{File: strings.TrimSuffix(at, "/..."), Line: 1, Col: 1, Code: "E_LOAD", Message: strings.TrimPrefix(l, "@error ")})
		default:
			var c checkLine
			if err := json.Unmarshal([]byte(l), &c); err != nil {
				t.Fatalf("checkdump -program wrote a line that is no diagnostic object: %v\n%s", err, l)
			}
			out[at] = append(out[at], c)
		}
	}
	return out
}
