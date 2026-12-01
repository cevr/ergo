package fix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// TestFixWritesBareMachine: ergo fix rewrites a machine value written
// with braces, local or qualified, to the bare name (runtime.md, Machines
// and actors 8), and the fixed program checks clean.
//
// Mutants it kills (ledger: rsi-bare-machine-fix-*): the replace fix not
// attached to the S108, and the fix projected without its Replace length
// (the name inserted before the braces instead of replacing them).
func TestFixWritesBareMachine(t *testing.T) {
	const machine = "type Count { N int }\n\ntype Op = Inc {}\n\nfunc step(c Count, o Op) Decision[Count, int] { Enter{Count{N: c.N + 1}} }\n\n"
	dir := t.TempDir()
	files := map[string]string{
		"ergo.mod":         "module m\n",
		"other/other.ergo": machine + "// Counter counts.\ntype Counter machine[Count, Op] {\n\tinitial: Count{N: 0},\n\tstep:    step,\n}\n",
		"main.ergo":        "import m/other\nimport machines\n\n" + strings.ReplaceAll(machine, "Count", "Tally") + "type Local machine[Tally, Op] {\n\tinitial: Tally{N: 0},\n\tstep:    step,\n}\n\nfunc a() int { machines.Initial(other.Counter{}).N }\n\nfunc b() int { machines.Initial(Local{}).N }\n\nfunc main() {\n\tlet _ = a() + b()\n}\n",
	}
	texts := map[string]string{}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if name != "ergo.mod" {
			texts[path] = text
		}
	}
	out, err := Dir(dir)(texts, check.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Diagnostics) != 2 {
		t.Fatalf("want the two S108 of the braced machines, got %v", out.Diagnostics)
	}
	res, err := Rows(texts, Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "main.ergo")
	for _, want := range []string{"machines.Initial(other.Counter).N", "machines.Initial(Local).N"} {
		if !strings.Contains(res.Texts[key], want) {
			t.Errorf("fixed main.ergo lacks %q:\n%s", want, res.Texts[key])
		}
	}
	if len(res.Remaining) != 0 {
		t.Errorf("the fixed program still has %v", res.Remaining)
	}
}
