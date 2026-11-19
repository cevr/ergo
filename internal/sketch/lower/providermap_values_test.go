package lower

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
)

var providerValueSeed = flag.Uint64("providervalue.seed", 0, "run TestProviderMapValuesAgree on this seed alone")

// providerValueProgram is a seeded program over three Maps whose provider
// has no normal form (the prelude's slot table, types.md Maps 5), and its
// output by a model of Go maps that copy on every bind. Its statements
// write a Map in place (m[k] = v, m = m.Delete(k): the copy of Put's or
// Delete's owned body, OWN-GENERIC), put into a Map that stays live
// (m1 = m0.Put(k, v): the caller copies m0), bind one Map to another, put
// through a function generic over the provider and through its instance
// as a function value (the copy of its wrapper, which copies the Map it
// is handed), and fill a Map past its growths in a loop; then it prints a
// digest of each Map that no order of its entries changes (the order of
// `for` over a provider Map is not fixed yet, q104).
func providerValueProgram(seed uint64) (src, want string) {
	r := rand.New(rand.NewPCG(seed, 0x6f67))
	var b, w strings.Builder
	model := []map[int]int{{}, {}, {}}
	clone := func(m map[int]int) map[int]int {
		c := map[int]int{}
		for k, v := range m {
			c[k] = v
		}
		return c
	}
	digest := func(m map[int]int) int {
		keys := make([]int, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		s := len(m)
		for _, k := range keys {
			s = (s + k*7919 + m[k]*31 + k*m[k]%97) % 1000003
		}
		return s
	}
	line := func(format string, args ...any) { fmt.Fprintf(&b, "\t"+format+"\n", args...) }
	for i := range model {
		line("let mut m%d = Map[int, int, P]{}", i)
		line("m%d[%d] = %d", i, 100+i, i)
		model[i][100+i] = i
	}
	// put3 is used only as a value: its wrapper copy is the first use of
	// its instance and decides the witnesses of the owned body's copy for
	// both (mono.go monoWitnesses). m1 stays live, so the wrapper copies it.
	line("m0 = apply(put3[P], m1, 200, 7)")
	model[0] = clone(model[1])
	model[0][200] = 7
	for range 40 {
		i, j := r.IntN(3), r.IntN(3)
		k, v := r.IntN(30), r.IntN(1000)
		op := r.IntN(8)
		if op == 3 && i == j {
			op = 2
		}
		switch op {
		case 0, 1:
			line("m%d[%d] = %d", i, k, v)
			model[i][k] = v
		case 2:
			line("m%d = m%d.Put(%d, %d)", i, j, k, v)
			m := clone(model[j])
			m[k] = v
			model[i] = m
		case 3:
			line("m%d = m%d", i, j)
			model[i] = clone(model[j])
		case 4:
			line("m%d = m%d.Delete(%d)", i, i, k)
			delete(model[i], k)
		case 5:
			line("m%d = put2(m%d, %d, %d)", i, j, k, v)
			m := clone(model[j])
			m[k] = v
			model[i] = m
		case 7:
			line("m%d = apply(put2[P], m%d, %d, %d)", i, j, k, v)
			m := clone(model[j])
			m[k] = v
			model[i] = m
		case 6:
			n := 5 + r.IntN(40)
			line("for x in 0..%d {\n\t\tm%d[x * 3 + %d] = x + %d\n\t}", n, i, k, v)
			for x := range n {
				model[i][x*3+k] = x + v
			}
		}
		if r.IntN(4) == 0 {
			line("Console.Println(\"\\(dg(m%d))\")", j)
			fmt.Fprintf(&w, "%d\n", digest(model[j]))
		}
	}
	for i := range model {
		line("Console.Println(\"\\(dg(m%d))\")", i)
		fmt.Fprintf(&w, "%d\n", digest(model[i]))
	}
	head := `type P {} implements Hashing[int]

func Hash(_ P, k int) uint64 { uint64(k % 7) }

func Equal(_ P, a int, b int) bool { a == b }

func dg(m Map[int, int, P]) int {
	let mut s = len(m)
	for k, v in m {
		s = (s + k * 7919 + v * 31 + k * v % 97) % 1000003
	}
	s
}

func put2[H Hashing[int]](m Map[int, int, H], k int, v int) Map[int, int, H] { m.Put(k, v) }

func put3[H Hashing[int]](m Map[int, int, H], k int, v int) Map[int, int, H] {
	let mut t = m
	t[k] = v
	t
}

func apply(f func(Map[int, int, P], int, int) Map[int, int, P], m Map[int, int, P], k int, v int) Map[int, int, P] { f(m, k, v) }

func main() needs Console {
`
	return head + b.String() + "}\n", w.String()
}

// TestProviderMapValuesAgree is the value property of a Map with a
// provider (OWN-GENERIC): seeded programs (providerValueProgram) print
// what the model of Go maps that copy on every bind prints, under the
// value rule, whose m[k] = v writes the table in place in the provider's
// copy of Put's owned body, and under the copying reference
// (valueLowering "copy"). A failing seed prints the Ergo source, both
// outputs and the replay flag. Mutants only it kills (testdata/mutants.json):
// og-wrapper-copy-skipped, og-wrapper-decides-alone.
//
// It builds Go because the question is what the built program prints: a
// write in place that reaches a Map still bound elsewhere shows only at
// run time, and Ergo has no reference interpreter of the lowering.
func TestProviderMapValuesAgree(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4}
	if *providerValueSeed != 0 {
		seeds = []uint64{*providerValueSeed}
	}
	type run struct {
		seed      uint64
		src, want string
		name      string
	}
	var runs []run
	var programs []*lowered
	for _, seed := range seeds {
		src, want := providerValueProgram(seed)
		for _, mode := range []string{"", "copy"} {
			name := fmt.Sprintf("pv%d%s", seed, mode)
			if mode == "" {
				programs = append(programs, lowerValueMode(t, name, src, true))
			} else {
				programs = append(programs, lowerValueMode(t, name, src, true, mode))
			}
			runs = append(runs, run{seed, src, want, name})
		}
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the provider value programs do not build (seeds %v)", seeds)
	}
	for _, r := range runs {
		out, stderr, code := runExe(t, exes[r.name])
		if out != r.want || code != 0 {
			t.Errorf("seed %d, %s: the program and the model differ\nReplay: go test -run '^TestProviderMapValuesAgree$' ./internal/sketch/lower -args -providervalue.seed=%d\n%s\n--- program (exit %d)\n%s%s\n--- model\n%s", r.seed, r.name, r.seed, r.src, code, out, stderr, r.want)
		}
	}
}
