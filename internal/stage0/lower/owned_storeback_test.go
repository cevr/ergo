package lower

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/eval"
)

// The store-back of an owned body (STD-JSON-FLOAT-APPENDS-IN-PLACE). A
// call p = f(p, …) hands p's old value to f's owned parameter (V5,
// consumable), and f returns that parameter's storage: when f's every
// result is fresh from unshared arguments (freshAll), the value stored
// back into p is held by p alone and needs no copy. json's floatBody,
// t.out = appendFloat(t.out, f), copied its whole buffer per float, so an
// encode was quadratic in its text: appendFloat trims an exponent's
// leading zero with b = b[0 : n-1], and the value walk (freshPath) read
// that reslice of the root into itself as an escape that shares b.

// storeBackSites is what the copy report (copyreport.go) records on the
// source line of a store-back: whether the call hands its argument over
// to the owned body, and the copies it writes there.
func storeBackSites(t *testing.T, src string, line int) (handed bool, copies []string) {
	t.Helper()
	_, _, sites, _ := copiesOf(t, src)
	for _, s := range sites {
		switch {
		case s.Line != line:
		case s.Form == "owned call":
			handed = handed || strings.HasSuffix(s.Why, "handed over")
		case s.Kind != "":
			copies = append(copies, s.Why)
		}
	}
	return handed, copies
}

// TestOwnedStoreBackTakesNoCopy is the promised fact: a function whose
// owned parameter is appended to and cut back into itself (appendFloat's
// shape) returns it fresh, so the store-back t.out = trimmed(t.out, k) on
// a mut receiver's field calls the owned body with no copy of its result.
// Mutant (mutants.json): lower-owned-storeback-reslice-blind.
func TestOwnedStoreBackTakesNoCopy(t *testing.T) {
	const src = `type Text { out []byte }

func trimmed(out []byte, k int) []byte {
	let mut b = out
	b = b.AppendString("ab")
	if k > 0 {
		b = b[0 : b.Len()-1]
	}
	b
}

func put(t mut Text, k int) { t.out = trimmed(t.out, k) }

func main() needs Console {
	let mut t = Text{out: []byte{}}
	t.put(1)
	t.put(0)
	Console.Println(t.out.Text())
}
`
	handed, copies := storeBackSites(t, src, 12)
	if !handed || len(copies) > 0 {
		t.Errorf("t.out = trimmed(t.out, k): handed over %v, copies %q; want handed over and no copy", handed, copies)
	}
}

// TestOwnedStoreBackCopiesASharedResult is the other direction: an owned
// body that may return a value it did not own (a package let, which every
// operand being handed over does not make fresh) is not fresh, so its
// store-back keeps the copy, and the values are the evaluator's (with no
// copy, b.Items[0] = 9 wrote base too: "9 9"). Mutant
// (mutants.json): lower-owned-storeback-never-copy.
//
// Its native subtest builds Go because only the run program shows that
// the lowered values are the evaluator's; the copy itself is checked in
// process on the copy report.
func TestOwnedStoreBackCopiesASharedResult(t *testing.T) {
	const src = `type Bag { Items []int }

let base = []int{5, 6}

func pick(xs []int) []int {
	let mut s = xs
	s = s.Append(1)
	if len(s) > 100 {
		return s
	}
	base
}

func main() needs Console {
	let mut b = Bag{Items: []int{1, 2}}
	b.Items = pick(b.Items)
	b.Items[0] = 9
	Console.Println("\(b.Items[0]) \(base[0])")
}
`
	const want = "9 5\n"
	prog := mustLower(t, "owned_storeback_shared", src)
	if handed, copies := storeBackSites(t, src, 16); !handed || len(copies) == 0 {
		t.Errorf("b.Items = pick(b.Items): handed over %v, copies %q; want handed over and a copy of the result", handed, copies)
	}
	got, err := eval.RunMain(prog.pkg, eval.DefaultBudget(), eval.Process{})
	if err != nil || got.Status != 0 || got.Stdout != want {
		t.Fatalf("evaluator: %+v, error %v; want stdout %q\n%s", got, err, want, src)
	}
	t.Run("native", func(t *testing.T) {
		needsBuild(t)
		exes := buildAll(t, []*lowered{prog}, true)
		if exes == nil {
			return // the harness reported a build failure
		}
		if stdout, stderr, code := runExe(t, exes[prog.name]); code != 0 || stderr != "" || stdout != want {
			t.Errorf("exit %d, stderr %q, stdout %q; want %q\n%s", code, stderr, stdout, want, src)
		}
	})
}

// encodeGuardProgram encodes ROWS records of two floats with std json.
const encodeGuardProgram = `import io
import json
import os
import strconv

type Row { Price float64, Cost float64 }
type Shelf { Rows []Row }

func rows() int needs os.Process {
	match os.Process.Getenv("ROWS") {
	case Some[string] as v:
		strconv.Atoi(v.Value) catch { case strconv.Malformed, strconv.OutOfRange: return 0 }
	case None:
		0
	}
}

func main() needs os.Ambient {
	with context { os.Process: os.NewHost(), io.Stdout: io.NewHost() } {
		let mut xs = []Row{}
		for i in 0..rows() {
			xs = xs.Append(Row{Price: float64(i) + 0.25, Cost: 1.5e-7})
		}
		io.Stdout.Println(strconv.Itoa(json.Encode(json.Codec[Shelf]{MaxBytes: 1 << 30, MaxDepth: 8}, Shelf{Rows: xs}).Len()))
	}
}
`

// encodeGuardTest runs the program's body in a Go test and reports the
// bytes it allocates (runtime.MemStats.TotalAlloc) for 200 and 400 rows:
// the least of three runs of each, each after two collections, so a
// buffer a pool kept from an earlier run does not count.
const encodeGuardTest = `package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/cevr/ergo/runtime/rt"
)

func encodeBytes(rows string) uint64 {
	os.Setenv("ROWS", rows)
	var a, b runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&a)
	env := &Env{task: rt.Root("guard"), Ambient: hostConsole{}}
	ergoInit(env)
	main_1(env)
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

func TestEncodeBytes(t *testing.T) {
	least := map[string]uint64{}
	for range 3 {
		for _, n := range []string{"200", "400"} {
			if b := encodeBytes(n); least[n] == 0 || b < least[n] {
				least[n] = b
			}
		}
	}
	fmt.Fprintf(os.Stderr, "BYTES %d %d\n", least["200"], least["400"])
}
`

// TestEncodeAllocatesLinearly is the work-count guard of json's float
// writer: the bytes an encode of n rows of floats allocates grow linearly,
// so 2n rows allocate under 2.5 times what n rows do (a copy of the buffer
// per float made it about 4: 1.40 MB and 5.41 MB at 200 and 400 rows).
// It counts bytes, never time. Mutant (mutants.json):
// lower-owned-storeback-reslice-blind.
//
// It builds Go because Go's allocation count is the program's: only a
// built program run in a Go test reads runtime.MemStats around its body.
func TestEncodeAllocatesLinearly(t *testing.T) {
	needsBuild(t)
	dir := t.TempDir()
	write := func(rel, text string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ergo.mod", "module guard\n")
	write("cmd/guard/main.ergo", encodeGuardProgram)
	gt := filepath.Join(dir, "gt")
	var out bytes.Buffer
	build := exec.Command(ergoCLI(t), "build", "-go-text", gt, ".")
	build.Dir = filepath.Join(dir, "cmd", "guard")
	build.Stdout, build.Stderr = &out, &out
	if err := runProgram(t, build); err != nil {
		t.Fatalf("ergo build -go-text: %v\n%s", err, out.String())
	}
	write("gt/guard_test.go", encodeGuardTest)
	out.Reset()
	run := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestEncodeBytes$", ".")
	run.Dir = gt
	run.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	run.Stdout, run.Stderr = &out, &out
	if err := runProgram(t, run); err != nil {
		t.Fatalf("go test: %v\n%s", err, out.String())
	}
	m := regexp.MustCompile(`BYTES (\d+) (\d+)`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no byte counts in:\n%s", out.String())
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	n2, _ := strconv.ParseFloat(m[2], 64)
	if n <= 0 || n2 >= 2.5*n {
		t.Errorf("an encode of 200 rows allocates %s bytes and of 400 rows %s: not linear (want under 2.5 times)", m[1], m[2])
	}
}
