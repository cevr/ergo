package selfhostcheck

import (
	"context"
	"encoding/json"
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

// goProgramLines is the Go checker's diagnostics of target as `ergo check
// --json --fresh TARGET` run at the repository root reports them (its
// own process, as a user runs it), each file relative to the repository
// root. A run that writes no report is one diagnostic E_LOAD.
//
// The job count is fixed at 4. The Go checker's --json fan-out rechecks
// each package's import closure in each job, so its peak grows with the
// job count, and the default count follows the host's cores
// (min(GOMAXPROCS, 8)). Fixing it keeps the 2 GiB budget independent of
// the host. At b5ff1c511 over compiler/..., 8 jobs peak at 1,947,116 KiB
// and 4 jobs at 1,198,112 KiB, with byte-equal output.
func goProgramLines(t *testing.T, ctx context.Context, ergo, target string) []checkLine {
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, ergo, "check", "--json", "--fresh", "-j", "4", target)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = repoRoot()
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	runErr := proclimit.Run(cmd, limit)
	root := filepath.Join(repoRoot(), strings.TrimSuffix(target, "/..."))
	seen := map[string]bool{}
	var out []checkLine
	dec := json.NewDecoder(strings.NewReader(stdout.String()))
	for {
		var doc struct {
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
		if err := dec.Decode(&doc); err != nil {
			if err != io.EOF || len(out) == 0 && runErr != nil && stdout.Len() == 0 {
				out = append(out, checkLine{File: strings.TrimSuffix(target, "/..."), Line: 1, Col: 1, Code: "E_LOAD", Message: firstLine(stderr.String())})
			}
			return out
		}
		dir := strings.TrimPrefix(doc.Source.URI, "file://")
		for _, d := range doc.Diagnostics {
			l := checkLine{File: rel(goFile(dir, root, d.File)), Line: d.Span.Line, Col: d.Span.Column, Len: d.Span.Length, Code: d.Code, Message: d.Message}
			if !seen[l.String()] {
				seen[l.String()] = true
				out = append(out, l)
			}
		}
	}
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
