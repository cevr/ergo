package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/report"
)

// TestCheckEvaluatesWithoutBuild drives `ergo check` in process (the
// command adapter, checkCommand) over generated programs, as one file or
// as a package folder of two files, each rewritten in place from run to
// run: pure tests that pass, fail an assert, let a typed failure escape,
// hit a body defect or call a Go function (a skip), laws that hold or not,
// an unused declaration that calls Go, and sometimes a static error; a body
// defect fails only its own obligation and the run goes on. Go is
// not on PATH and the emission cache and temporary roots are empty
// folders. For each run the test wants: the exit status of the model (2
// defect, 1 refuted or static error, 0 else); an evaluation only for a
// source that checks, with the model's records in ergo test's order and
// a replay command for each record that did not pass; the evaluation's
// revision equal to the envelope's, which is the SHA-256 of the file's
// current bytes for one file; and nothing written to either root but the
// warm answer's manifest. No
// process-level run is needed: with Go absent from PATH any fallback to a
// Go build fails in process too, and the empty roots show none started.
// Mutants: check-eval-bypassed (check prints the envelope without
// evaluating), check-host-fallback (check hands a source whose evaluation
// did not pass everything to ergo test), eval-stale-source-identity (the
// evaluation names a text other than the analysed one: a folder's).
// A failing seed prints its sources, the envelope and
// ERGO_CHECK_EVAL_SEED=<seed> to replay it.
func TestCheckEvaluatesWithoutBuild(t *testing.T) {
	empty := t.TempDir()
	xdg, tmp := t.TempDir(), t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("XDG_CACHE_HOME", xdg)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("GOFLAGS", "")
	// Every run evaluates: the law verdict store, which writes under the
	// cache root, is TestLawVerdictsCLI's.
	t.Setenv("ERGO_LAWCACHE", "off")
	work := t.TempDir()
	file := filepath.Join(work, "p.ergo")
	folder := filepath.Join(work, "pkg")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}

	seeds := []uint64{}
	if s := os.Getenv("ERGO_CHECK_EVAL_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = append(seeds, n)
	} else {
		for i := range uint64(40) {
			seeds = append(seeds, i+1)
		}
	}
	for _, seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 0xc4ec))
		p := genCheckProgram(r)
		helpers, tests := p.sources()
		names, want := p.model()
		inFolder := r.IntN(2) == 0
		target := file
		if inFolder {
			target = folder
			writeFile(t, filepath.Join(folder, "a.ergo"), helpers)
			writeFile(t, filepath.Join(folder, "b.ergo"), tests)
		} else {
			writeFile(t, file, helpers+tests)
		}
		stdout, code := checkInProcess(t, target)
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d (folder %v): %s\nsource:\n%s%s\nstdout: %s\nreplay: ERGO_CHECK_EVAL_SEED=%d go test -run TestCheckEvaluatesWithoutBuild ./cmd/ergo", seed, inFolder, fmt.Sprintf(format, args...), helpers, tests, stdout, seed)
		}
		var env report.CheckEnvelope
		if err := json.Unmarshal(stdout, &env); err != nil {
			fail("the output is not one check envelope: %v", err)
		}
		if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
			fail("check wrote into %s: %v", tmp, entries)
		}
		if written := besideWarmManifests(xdg); len(written) != 0 {
			fail("check wrote into %s more than its warm manifest: %v", xdg, written)
		}
		if p.staticBad {
			if code != 1 || env.Checked || env.Evaluation != nil {
				fail("a static error: exit %d, checked %v, evaluation %v; want 1, false, none", code, env.Checked, env.Evaluation)
			}
			continue
		}
		e := env.Evaluation
		if !env.Checked || e == nil {
			fail("a source that checks has no evaluation")
		}
		var gotNames, got []string
		for _, o := range e.Obligations {
			gotNames, got = append(gotNames, o.Name), append(got, o.Status)
			if (o.Status == "passed") != (o.Replay == "") || (o.Replay != "" && !strings.HasPrefix(o.Replay, "ergo test "+target+" --seed 1")) {
				fail("%s (%s) has replay %q", o.Name, o.Status, o.Replay)
			}
		}
		if !slices.Equal(gotNames, names) || !slices.Equal(got, want) {
			fail("model %v %v, check %v %v", names, want, gotNames, got)
		}
		wantCode := 0
		switch {
		case slices.Contains(want, "defect"):
			wantCode = 2
		case slices.Contains(want, "refuted"):
			wantCode = 1
		}
		if code != wantCode {
			fail("exit %d, want %d", code, wantCode)
		}
		if e.Revision != env.Revision || (!inFolder && e.Revision != report.Revision(helpers+tests)) {
			fail("the evaluation names revision %s, the envelope %s", e.Revision, env.Revision)
		}
	}
}

// besideWarmManifests lists the files under root that are not a warm
// manifest (a file in a folder named warm, docs/spec/build.md): the only
// thing `ergo check` writes is the manifest of its own answer.
func besideWarmManifests(root string) []string {
	var written []string
	_ = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() && filepath.Base(filepath.Dir(path)) != "warm" {
			written = append(written, path)
		}
		return nil
	})
	return written
}

// checkInProcess runs checkCommand on target and returns what it printed
// on stdout and the exit status main gives its error.
func checkInProcess(t *testing.T, target string) ([]byte, int) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	done := make(chan []byte)
	go func() {
		var b bytes.Buffer
		_, _ = io.Copy(&b, r)
		done <- b.Bytes()
	}()
	runErr := command([]string{"check", target})
	os.Stdout = saved
	w.Close()
	out := <-done
	r.Close()
	code := 0
	switch e := runErr.(type) {
	case nil:
	case exitStatusError:
		code = e.code
	case usageError:
		code = 2
	default:
		code = 1
	}
	return out, code
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

type checkObligation struct {
	name string
	kind int // 0 pass, 1 assert, 2 typed failure, 3 defect, 4 Go call (skip); laws: 0 holds, 1 false
}

type checkProgram struct {
	tests, laws []checkObligation
	staticBad   bool
}

func genCheckProgram(r *rand.Rand) checkProgram {
	p := checkProgram{staticBad: r.IntN(8) == 0}
	for i := range 1 + r.IntN(5) {
		p.tests = append(p.tests, checkObligation{name: fmt.Sprintf("T%d", i), kind: r.IntN(5)})
	}
	for i := range r.IntN(3) {
		p.laws = append(p.laws, checkObligation{name: fmt.Sprintf("law L%d", i), kind: r.IntN(2)})
	}
	return p
}

// sources are the program's helpers and its obligations, one file each
// in a folder.
func (p checkProgram) sources() (helpers, tests string) {
	var h strings.Builder
	// A Go function check time has no native for (goNatives lists
	// strings.ToUpper, which then runs; MODELCHECK E1 made the table load
	// for a program's extern too): its test is skipped.
	h.WriteString("extern go strings.ToTitle func upper(s string) string\n\n")
	h.WriteString("type Bad { Code int }\n\n")
	h.WriteString("func boom(n int) int fails Bad {\n\tif n > 0 {\n\t\treturn Bad{Code: n}\n\t}\n\tn\n}\n\n")
	h.WriteString("func half(x int) int { x / x }\n\n")
	// Unused and calling Go: it skips nothing.
	h.WriteString("func shout() string { upper(\"q\") }\n\n")
	if p.staticBad {
		h.WriteString("func wrong() int { \"s\" }\n\n")
	}
	var b strings.Builder
	// Twice is the laws' subject, so it stands in their file (S115).
	b.WriteString("func Twice(n int) int { n + n }\n\n")
	for _, o := range p.tests {
		body := []string{
			"assert Twice(2) == 4",
			"assert Twice(2) == 5",
			"let x = try boom(1)\n\tassert x == 0",
			"assert half(0) == 1",
			"assert upper(\"a\") == \"A\"",
		}[o.kind]
		fmt.Fprintf(&b, "test %s {\n\t%s\n}\n\n", o.name, body)
	}
	for _, o := range p.laws {
		op := []string{"==", "!="}[o.kind]
		fmt.Fprintf(&b, "law %s(n int) { Twice(n) - n %s n }\n\n", strings.TrimPrefix(o.name, "law "), op)
	}
	return h.String(), b.String()
}

// model is each record's status: a defect in a test's body fails only
// that obligation and the run goes on (decisions.md, Owner direction
// 2026-12-06).
func (p checkProgram) model() (names, statuses []string) {
	for _, o := range p.tests {
		names, statuses = append(names, o.name), append(statuses, []string{"passed", "refuted", "refuted", "defect", "skipped"}[o.kind])
	}
	for _, o := range p.laws {
		names, statuses = append(names, o.name), append(statuses, []string{"passed", "refuted"}[o.kind])
	}
	return names, statuses
}
