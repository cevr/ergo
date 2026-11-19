package lower

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

var stackSeed = flag.Uint64("stack.seed", 0, "run TestProviderStacksAgree on this seed alone")

// stackPrelude is every TestProviderStacksAgree program's operation type
// and providers: two leaves (Quiet, whose function is pure, and Loud,
// which prints), GWrap generic over the provider it wraps, Either generic
// over two (a fallback over two models), and Dyn, which holds its inner
// provider as an operation-type value (the dynamic form).
const stackPrelude = `type Req { Choice int, Max int }

type Res { Text string, Usage int }

type Asker {
	Ask(r Req) Res needs Console,
}

type Quiet { k int } implements Asker

func Ask(q Quiet, r Req) Res needs Console { Res{Text: "q", Usage: r.Max + q.k} }

type Loud { k int } implements Asker

func Ask(l Loud, r Req) Res needs Console {
	Console.Println("loud \(l.k)")
	Res{Text: "l", Usage: r.Max * 2 + l.k}
}

type GWrap[M Asker] { Inner M, Add int } implements Asker

func Ask[M Asker](w GWrap[M], r Req) Res needs Console {
	let x = w.Inner.Ask(r)
	Res{Text: x.Text + "w", Usage: x.Usage + w.Add}
}

type Either[A Asker, B Asker] { First A, Second B } implements Asker

func Ask[A Asker, B Asker](e Either[A, B], r Req) Res needs Console {
	if r.Choice % 2 == 1 {
		return e.First.Ask(r)
	}
	e.Second.Ask(r)
}

type Dyn { Inner Asker } implements Asker

func Ask(d Dyn, r Req) Res needs Console {
	let x = d.Inner.Ask(r)
	Res{Text: x.Text + "d", Usage: x.Usage * 3}
}

`

// stackNode is one generated provider: its Ergo type and value, and the
// model of its Ask: the result and the lines it prints, in order.
type stackNode struct {
	typ, val string
	ask      func(choice, max int, out *[]string) (string, int)
}

// stackGen draws provider stacks; reached names the forms the draws took.
type stackGen struct {
	r       *rand.Rand
	reached map[string]bool
}

// node draws a provider of at most depth levels.
func (g *stackGen) node(depth int) stackNode {
	k := g.r.IntN(5)
	if depth == 0 || g.r.IntN(5) == 0 {
		if g.r.IntN(2) == 0 {
			g.reached["leaf Quiet"] = true
			return stackNode{"Quiet", fmt.Sprintf("Quiet{k: %d}", k), func(_, max int, _ *[]string) (string, int) { return "q", max + k }}
		}
		g.reached["leaf Loud"] = true
		return stackNode{"Loud", fmt.Sprintf("Loud{k: %d}", k), func(_, max int, out *[]string) (string, int) {
			*out = append(*out, fmt.Sprintf("loud %d", k))
			return "l", max*2 + k
		}}
	}
	switch g.r.IntN(3) {
	case 0:
		in := g.node(depth - 1)
		g.reached["GWrap"] = true
		return stackNode{"GWrap[" + in.typ + "]", fmt.Sprintf("GWrap[%s]{Inner: %s, Add: %d}", in.typ, in.val, k), func(c, max int, out *[]string) (string, int) {
			t, u := in.ask(c, max, out)
			return t + "w", u + k
		}}
	case 1:
		a, b := g.node(depth-1), g.node(depth-1)
		g.reached["Either"] = true
		return stackNode{"Either[" + a.typ + ", " + b.typ + "]", fmt.Sprintf("Either[%s, %s]{First: %s, Second: %s}", a.typ, b.typ, a.val, b.val), func(c, max int, out *[]string) (string, int) {
			if c%2 == 1 {
				return a.ask(c, max, out)
			}
			return b.ask(c, max, out)
		}}
	default:
		in := g.node(depth - 1)
		g.reached["Dyn"] = true
		return stackNode{"Dyn", "Dyn{Inner: " + in.val + "}", func(c, max int, out *[]string) (string, int) {
			t, u := in.ask(c, max, out)
			return t + "d", u * 3
		}}
	}
}

// stackProgram is seed's program and the output the model gives it.
func stackProgram(seed uint64, reached map[string]bool) (src, want string) {
	g := &stackGen{r: rand.New(rand.NewPCG(seed, 0x7374636b)), reached: reached}
	n := g.node(1 + g.r.IntN(4))
	var b strings.Builder
	b.WriteString(stackPrelude)
	b.WriteString("func main() needs Console {\n\tlet m = " + n.val + "\n")
	var out []string
	for i := range 4 {
		fmt.Fprintf(&b, "\tlet x%d = m.Ask(Req{Choice: %d, Max: %d})\n\tConsole.Println(\"\\(x%d.Text) \\(x%d.Usage)\")\n", i, i, 10*i, i, i)
		t, u := n.ask(i, 10*i, &out)
		out = append(out, fmt.Sprintf("%s %d", t, u))
	}
	b.WriteString("}\n")
	return b.String(), strings.Join(out, "\n") + "\n"
}

// TestProviderStacksAgree runs generated stacks of providers, generic over
// the providers they wrap (GWrap, Either) or holding one as an
// operation-type value (Dyn), over a pure and a printing leaf, under the
// static calls of OPS-ADAPTER (a witness that is a copy whose own
// witnesses are known is a static call, at any depth) and under the
// reference, witnessLowering "dynamic", which passes every witness. Both
// print what the model computes. A failure prints the seed, the Ergo
// source and both outputs.
// Replay: go test -run '^TestProviderStacksAgree$' ./internal/sketch/lower -args -stack.seed=N
//
// It builds Go because the question is what the built copies return and
// print at run time; the in-process form is TestProviderStackCallsAreStatic,
// and Ergo has no reference interpreter for this yet.
func TestProviderStacksAgree(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4, 5, 6, 7, 8}
	if *stackSeed != 0 {
		seeds = []uint64{*stackSeed}
	}
	reached := map[string]bool{}
	var programs []*lowered
	sources, wants := map[uint64]string{}, map[uint64]string{}
	for _, seed := range seeds {
		src, want := stackProgram(seed, reached)
		sources[seed], wants[seed] = src, want
		for _, mode := range []string{"", "dynamic"} {
			saved := witnessLowering
			witnessLowering = mode
			programs = append(programs, mustLower(t, fmt.Sprintf("stack%d%s", seed, mode), src))
			witnessLowering = saved
		}
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the stack programs do not build (seeds %v)", seeds)
	}
	for _, seed := range seeds {
		on, onErr, onCode := runExe(t, exes[fmt.Sprintf("stack%d", seed)])
		off, offErr, offCode := runExe(t, exes[fmt.Sprintf("stack%ddynamic", seed)])
		if on != wants[seed] || off != wants[seed] || onCode != 0 || offCode != 0 {
			t.Errorf("seed %d: the static calls, the reference and the model differ\nReplay: go test -run '^TestProviderStacksAgree$' ./internal/sketch/lower -args -stack.seed=%d\n%s\n--- model\n%s--- static (exit %d)\n%s%s\n--- reference (exit %d)\n%s%s", seed, seed, sources[seed], wants[seed], onCode, on, onErr, offCode, off, offErr)
		}
	}
	if *stackSeed == 0 {
		var missing []string
		for _, k := range []string{"leaf Quiet", "leaf Loud", "GWrap", "Either", "Dyn"} {
			if !reached[k] {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			t.Errorf("the fixed seeds do not reach %v", missing)
		}
	}
}
