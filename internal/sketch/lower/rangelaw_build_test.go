package lower

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// rangeLawRunProgram is LAW-UNSAFE's example as a user writes it: a
// 64-slot table read at slot(k), which the law SlotFits proves in range
// over every Key, beside functions that pass the table where a []int
// is wanted (its IR passes it through SliceBase; LU-CONV): directly, to a
// generic []T at int, and from a function literal and a trailing block
// that capture it (LU-CONV-2).
const rangeLawRunProgram = `type Table []int where len(it) == 64

type Key int where 0 <= it && it <= 255

func slot(k Key) int {
	(int(k) * 37 + 11) % 64
}

law SlotFits(k Key) {
	0 <= slot(k) && slot(k) < 64
}

func score(t Table, data []Key) int {
	let mut s = 0
	for k in data {
		let j = slot(k)
		s = s + t[j]
	}
	s
}

func size(xs []int) int {
	len(xs)
}

func total(t Table) int {
	size(t)
}

func count[T](xs []T) int {
	len(xs)
}

func twice(f func() int) int {
	f() + f()
}

func captured(t Table) int {
	let h = func() int {
		size(t)
	}
	count[int](t) + h() + twice() {
		size(t)
	}
}

func main() needs Console {
	let mut xs = []int{}
	for i in 0..64 {
		xs = xs.Append(i * 3)
	}
	let t = ParseTable(xs) catch {
	case Unsatisfied:
		return
	}
	let mut data = []Key{}
	for i in 0..256 {
		let k = ParseKey(i) catch {
		case Unsatisfied:
			return
		}
		data = data.Append(k)
	}
	Console.Println("\(score(t, data)) \(total(t)) \(captured(t))")
}
`

// TestRangeLawProgramRuns is LAW-UNSAFE's end to end: ergo test proves
// SlotFits and writes its ledger line, ergo inspect forms says the run
// build reads t[j] unchecked, and the program ergo build makes prints what
// a model of it computes.
//
// It builds Go because the unchecked read is a call the patched
// toolchain's IR decoder type-checks (AddrAt's instance takes the table's
// own type, which the decoder requires identical): the in-process
// property (TestLawIndexAgreesWithModel) reads the IR's text and cannot
// see a call the decoder refuses, which slice 1's first build did
// ("ergoir: argument: main.Table is not []int"). Each program runs under
// the test kit's memory limit (runProgram).
//
// Mutants it alone catches (internal/sketch/lower/testdata/mutants.json):
// lawindex-addrat-base-instance (AddrAt is instantiated at the base
// []int, which the decoder refuses for a Table argument) and
// lu-conv-base-instance (SliceBase is, in total's IR, for the same reason).
// LU-CONV-2's rows: lu-conv2-generic-gated, lu-conv2-literal-gated (its
// in-process twins in TestLawIndexAgreesWithModel), and this test's
// decoder check that captured's IR (a generic call, a closure and a
// trailing block) builds.
func TestRangeLawProgramRuns(t *testing.T) {
	needsBuild(t)
	dir := t.TempDir()
	for name, text := range map[string]string{"main.ergo": rangeLawRunProgram, "ergo.mod": "module lu\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cli := ergoCLI(t)
	ergo := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(cli, args...)
		cmd.Dir = dir
		var out strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := runProgram(t, cmd); err != nil {
			t.Fatalf("ergo %s: %v\n%s", strings.Join(args, " "), err, out.String())
		}
		return out.String()
	}
	if out := ergo("test", "main.ergo"); !strings.Contains(out, "ok law SlotFits (proved: all 256 cases)") {
		t.Fatalf("ergo test does not prove SlotFits:\n%s", out)
	}
	ledger, err := os.ReadFile(filepath.Join(dir, LedgerFile))
	if err != nil || !strings.Contains(string(ledger), "law main.SlotFits proved by native h1:") {
		t.Fatalf("the ledger (%v):\n%s\nwant law main.SlotFits proved by native", err, ledger)
	}
	if out := ergo("inspect", "forms", "main.ergo"); !strings.Contains(out, "index  bounds  fired  score") {
		t.Fatalf("ergo inspect forms does not read t[j] unchecked:\n%s", out)
	}
	exe := filepath.Join(dir, "lu")
	ergo("build", "-o", exe, "main.ergo")
	score := 0
	for k := range 256 {
		score += 3 * ((k*37 + 11) % 64)
	}
	want := fmt.Sprintf("%d 64 256\n", score)
	if out, stderr, code := runExe(t, exe); out != want || code != 0 {
		t.Fatalf("the program prints %q (exit %d)\n%s\nwant %q", out, code, firstLines(stderr, 5), want)
	}
}
