package lint_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/lint"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// onceSources are the Ergo law RunEmitsEachFindingOnce's pickSrc corpus
// (compiler/lint/reach.ergo): each holds a comment, a nested branch or a
// plain function, so the file-reach rules report it.
var onceSources = []string{
	"// a note\nfunc F(n int) int {\n\tif n > 0 {\n\t\tif n > 1 {\n\t\t\treturn n\n\t\t}\n\t}\n\t0\n}\n",
	"func G(s string) string {\n\t// increment the value\n\tlet t = s + s\n\tt\n}\n",
	"// func H() int { 1 }\nfunc K(xs []int) int {\n\tlet mut s = 0\n\tfor x in xs {\n\t\tif x > 2 && x < 9 || x == 4 {\n\t\t\ts = s + x\n\t\t}\n\t}\n\ts\n}\n",
	"func L() int { 3 }\n",
}

// onceConf is the Go counterpart of the Ergo law's fileReachDoc: the
// file-reach rules at warning, the complexity caps at 0.
func onceConf(t *testing.T) *lint.Configuration {
	t.Helper()
	settings := map[string]lint.Setting{}
	for _, r := range lint.Builtin().Rules() {
		settings[r.Name] = lint.Setting{Severity: lint.Off, HasSeverity: true}
	}
	for _, name := range []string{"no-comments", "narration-comment", "commented-code"} {
		settings[name] = lint.Setting{Severity: lint.Warning, HasSeverity: true}
	}
	for _, name := range []string{"cognitive-complexity", "cyclomatic-complexity", "halstead-difficulty"} {
		settings[name] = lint.Setting{Severity: lint.Warning, HasSeverity: true, Options: []byte(`{"max": 0}`)}
	}
	conf, err := lint.Builtin().Configure(lint.Config{Version: lint.ConfigVersion, Rules: settings}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

// onceInput is the Ergo law's input shape on the Go side: one package
// holding the same file twice, and another package's file besides. Go
// findings carry no module (Unit.Module is the run's, and a finding's
// diagnostic origin downstream is the constant "lint"), so the identity
// here is file, line, column, code and message.
func onceInput(t *testing.T, srcA, srcB string) lint.Input {
	t.Helper()
	in := lintInput("func main() {\n}\n")
	mustParse := func(src string) *syntax.File {
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("does not parse: %v\n%s", err, numbered(src))
		}
		return f
	}
	in.Units[0].Files = []lint.File{
		{Rel: "p/a.ergo", Syntax: mustParse(srcA)},
		{Rel: "p/a.ergo", Syntax: mustParse(srcA)},
		{Rel: "q/a.ergo", Syntax: mustParse(srcB)},
	}
	return in
}

// TestRunEmitsEachFindingOnce: a run whose input holds one file twice
// (and another package's file besides) emits each finding once: no two
// of a Result's findings stand and say the same, while two findings that
// differ only in message both stay. The Go counterpart of the Ergo law
// RunEmitsEachFindingOnce (compiler/lint/run.ergo). Mutant:
// run-dedupe-findings-once (the dedupe at Run's return removed).
func TestRunEmitsEachFindingOnce(t *testing.T) {
	conf := onceConf(t)
	sawFindings := false
	for _, seed := range propertySeeds(12) {
		r := rand.New(rand.NewPCG(seed, 0x9e37))
		srcA := onceSources[r.IntN(len(onceSources))]
		srcB := onceSources[r.IntN(len(onceSources))]
		replay := fmt.Sprintf("replay: go test ./internal/stage0/lint -run TestRunEmitsEachFindingOnce -lint.seed=%d", seed)
		res := conf.Run(onceInput(t, srcA, srcB))
		if !res.Complete {
			t.Fatalf("seed %d: the run is incomplete: %+v\n%s", seed, res.Rules, replay)
		}
		if len(res.Findings) > 0 {
			sawFindings = true
		}
		type key struct {
			file, code, message string
			line, column        int
		}
		seen := map[key]lint.Finding{}
		for _, f := range res.Findings {
			k := key{f.File, f.Code, f.Message, f.Line, f.Column}
			if prev, dup := seen[k]; dup {
				t.Fatalf("seed %d: finding %q repeated: %+v and %+v\nsrcA:\n%s\nsrcB:\n%s\n%s", seed, k.message, prev, f, srcA, srcB, replay)
			}
			seen[k] = f
		}
	}
	if len(propertySeeds(12)) > 1 && !sawFindings {
		t.Fatal("vacuous: no seed produced a finding")
	}

	// Two findings that differ only in message both stay: the same
	// place, file and code, the functions Alpha and Beta.
	in := lintInput("func main() {\n}\n")
	parse := func(src string) *syntax.File {
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	in.Units[0].Files = []lint.File{
		{Rel: "p/a.ergo", Syntax: parse("func Alpha() int { 1 }\n")},
		{Rel: "p/a.ergo", Syntax: parse("func Beta() int { 1 }\n")},
	}
	res := conf.Run(in)
	byCode := map[string]map[string]bool{}
	for _, f := range res.Findings {
		if f.File != "p/a.ergo" {
			continue
		}
		if byCode[f.Code] == nil {
			byCode[f.Code] = map[string]bool{}
		}
		byCode[f.Code][f.Message] = true
	}
	pair := false
	for code, messages := range byCode {
		var alpha, beta bool
		for m := range messages {
			alpha = alpha || strings.Contains(m, "Alpha")
			beta = beta || strings.Contains(m, "Beta")
		}
		if alpha && beta {
			pair = true
			_ = code
		}
	}
	if !pair {
		t.Fatalf("findings differing only in message did not both stay: %v", res.Findings)
	}
}
