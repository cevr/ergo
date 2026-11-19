package lower

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// providerStackSource is a stack of depth providers of the operation type
// Asker, each generic over the provider it wraps (GWrap[M Asker]{Inner M}),
// over a pure leaf, plus a two-provider wrapper (Either[A, B], a fallback
// over two models) at the top when two is set. It is OPS-ADAPTER's form
// (a): the provider chain the program builds is closed, so every
// operation call through it can be a static call.
func providerStackSource(depth int, two bool) string {
	return providerStackOver("Leaf", depth, two)
}

// providerStackOver is providerStackSource over the innermost provider
// type leaf: Leaf, or Asker, an operation-type value, which a leaf of the
// stack chooses to keep its provider dynamic.
func providerStackOver(leaf string, depth int, two bool) string {
	stack := leaf
	value := "Leaf"
	for range depth {
		value = "GWrap[" + stack + "]{Inner: " + value + "}"
		stack = "GWrap[" + stack + "]"
	}
	if two {
		value = "Either[" + stack + ", Leaf]{First: " + value + ", Second: Leaf}"
		stack = "Either[" + stack + ", Leaf]"
	}
	return `type Req { System string, Tools []string, Choice int, MaxTokens int }

type Res { Text string, Calls []string, Stop int, Usage int }

type Asker {
	Ask(r Req) Res,
}

type Leaf {} implements Asker

func Ask(l Leaf, r Req) Res { Res{Text: r.System, Calls: r.Tools, Stop: r.Choice, Usage: r.MaxTokens} }

type GWrap[M Asker] { Inner M } implements Asker

func Ask[M Asker](w GWrap[M], r Req) Res {
	let x = w.Inner.Ask(r)
	Res{Text: x.Text, Calls: x.Calls, Stop: x.Stop, Usage: x.Usage + 1}
}

type Either[A Asker, B Asker] { First A, Second B } implements Asker

func Ask[A Asker, B Asker](e Either[A, B], r Req) Res {
	if r.Choice > 0 {
		return e.First.Ask(r)
	}
	e.Second.Ask(r)
}

func main() needs Console {
	let m = ` + value + `
	let r = Req{System: "s", Tools: []string{}, Choice: 1, MaxTokens: 0}
	let mut t = 0
	for _ in 0..3 {
		t = t + m.Ask(r).Usage
	}
	Console.Println("\(t)")
}
`
}

// stackCopyHead starts the Go head of a copy of a generated provider's
// Ask: for an instance (AskMono_i1, Either's AskMono_1_i1) or, at depth
// 1, for the known witness Leaf (witspec.go, AskLeaf). The head ends at
// its last parameter, r Req.
var stackCopyHead = regexp.MustCompile(`(?m)^func Ask(Leaf|Mono(_\d+)?_i\d+)\(`)

// stackCopyHeads are the parameter lists of main's copies of Ask.
func stackCopyHeads(main string) []string {
	var heads []string
	for _, at := range stackCopyHead.FindAllStringIndex(main, -1) {
		rest := main[at[1]:]
		end := strings.Index(rest, "r Req)")
		if end < 0 {
			end = len(rest)
		}
		heads = append(heads, rest[:end])
	}
	return heads
}

// TestProviderStackCallsAreStatic checks the promised form of a closed
// stack of generic providers (OPS-ADAPTER): each provider's copy for its
// instance takes no witness parameter, because the witness of a provider
// that is itself a copy whose witnesses are known is known too, at any
// depth; no copy polls, as every provider of the stack is pure (rows.md,
// Footprints 3, through each level's witnesses: copyIsPure); and every
// copy has an IR body. It also counts the copies at
// depths 1 to 4, the growth guard: one copy per distinct instance
// (depth copies, plus Either's when two is set), as the instances bound
// them (mono.go), never more for the static calls.
//
// Each is a count, logged; witness parameters and fallbacks are 0.
func TestProviderStackCallsAreStatic(t *testing.T) {
	for _, two := range []bool{false, true} {
		for depth := 1; depth <= 4; depth++ {
			src := providerStackSource(depth, two)
			files, rep, err := LowerIR(factsUnit(t, src))
			if err != nil {
				t.Fatal(err)
			}
			var main string
			var ir irFile
			for _, f := range files {
				switch f.Path {
				case "main.go":
					main = string(f.Data)
				case IRFileName:
					if err := json.Unmarshal(f.Data, &ir); err != nil {
						t.Fatal(err)
					}
				}
			}
			heads := stackCopyHeads(main)
			witnesses := 0
			for _, h := range heads {
				if strings.Contains(h, " struct {") {
					witnesses++
				}
			}
			polls := 0
			for _, f := range ir.Funcs {
				if !strings.Contains(f.Name, "Mono_") {
					continue
				}
				data, err := json.Marshal(f.Body)
				if err != nil {
					t.Fatal(err)
				}
				polls += strings.Count(string(data), `"name":"Check"`)
			}
			// A copy for a known witness (AskLeaf) keeps the emitter's
			// body by its own gate (G4, ir_known.go irInstanceCopy):
			// not this form's.
			fallbacks := 0
			for why, n := range rep.Fallback {
				if why != "copy for an instance" {
					fallbacks += n
				}
			}
			want := depth
			if two {
				want++
			}
			name := fmt.Sprintf("depth %d, two %v", depth, two)
			t.Logf("%s: copies %d, witness parameters %d, polls %d, fallbacks %v", name, len(heads), witnesses, polls, rep.Fallback)
			if polls != 0 {
				t.Errorf("%s: the copies poll %d times; every provider of the stack is pure", name, polls)
			}
			if len(heads) != want {
				t.Errorf("%s: %d copies of Ask, want %d (one per instance)\n%s", name, len(heads), want, main)
			}
			if witnesses != 0 || fallbacks != 0 {
				t.Errorf("%s: %d copies take a witness parameter; fallbacks %v", name, witnesses, rep.Fallback)
			}
			if short := shortLiterals(t, main, ir); len(short) > 0 {
				t.Errorf("%s: IR record literals that omit fields: %v", name, short)
			}
		}
	}
	// The emitter's text of the same copies (the IR's fallback) compiles,
	// and so does a stack whose innermost provider is an operation-type
	// value (GWrap[Asker]): the copy over Asker takes its witness, and the
	// copies over it, whose witnesses are not all known, take theirs.
	typecheckGo(t, []*lowered{
		mustLower(t, "providerstack", providerStackSource(3, true)),
		mustLower(t, "providerstackdyn", providerStackOver("Asker", 3, true)),
	})
}
