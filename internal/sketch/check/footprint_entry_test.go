package check_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestEntryPollAgreesWithModel is POLL-ENTRY's property: a frame polls at
// entry exactly when it is impure and either recursive or runs unknown
// code that is not inert (Footprint.Inert: a memory-only Go call that
// takes no function, go.New). For each seed it writes functions f0..fN
// whose bodies mix inert Go code (go.New of a sync/atomic Int64 and its
// memory-only Add), a call of a function value (unknown code that may call back),
// a capability call (Console.Println) and calls of other fi, some of
// them cycles, then checks each function's Inert, Opaque and EntryPoll
// against a reference model of the same graph: the effects of a function
// are its own and those of every function it reaches; it is recursive
// when it reaches itself. A failing seed prints the source, the function,
// both answers and the replay command.
//
// Mutants: poll-entry-inert-polls (an inert frame polls at entry),
// poll-entry-inert-hides-opaque (a frame is inert though it also calls a
// function value), poll-entry-gonew-opaque (go.New is not inert),
// poll-entry-memory-only-opaque (a memory-only call is not inert),
// poll-entry-recursive-inert (a recursive inert frame skips its poll).
func TestEntryPollAgreesWithModel(t *testing.T) {
	for seed := uint64(1); seed <= 40; seed++ {
		src, model := entryProgram(seed)
		file, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, src)
		}
		pkg, diags := check.Check("example.test/entry", []*syntax.File{file}, nil)
		if len(diags) > 0 {
			t.Fatalf("seed %d: diagnostics %v\n%s", seed, diags, src)
		}
		for _, f := range pkg.Funcs {
			want, ok := model[f.Name]
			if !ok || f.Decl == nil || f.Decl.Body == nil {
				continue
			}
			fp, ok := pkg.Info.Footprints[f.Decl]
			if !ok {
				t.Fatalf("seed %d: %s has no footprint", seed, f.Name)
			}
			got := entryFacts{inert: fp.Inert, opaque: fp.Opaque, poll: fp.EntryPoll}
			if got != want {
				t.Fatalf("seed %d: %s: checker %+v, model %+v\nreplay: go test -run TestEntryPollAgreesWithModel ./internal/sketch/check\n%s", seed, f.Name, got, want, src)
			}
		}
	}
}

type entryFacts struct{ inert, opaque, poll bool }

// entryProgram is a program of seed and each fi's facts by the model.
func entryProgram(seed uint64) (string, map[string]entryFacts) {
	r := rand.New(rand.NewPCG(seed, seed^0x6a09e667f3bcc909))
	n := 3 + r.IntN(5)
	type own struct{ inert, opaque, cap bool }
	owns := make([]own, n)
	calls := make([][]int, n)
	var b strings.Builder
	b.WriteString("import go sync/atomic\n\nfunc inc(x int) int { x + 1 }\n\nfunc dec(x int) int { x - 1 }\n\nfunc touch() int64 { go.New[atomic.Int64]().Load() }\n\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "func f%d(k int) int needs Console {\n\tlet mut acc = k\n\tacc = acc + 1\n", i)
		for s, m := 0, 1+r.IntN(3); s < m; s++ {
			switch r.IntN(6) {
			case 0:
				owns[i].inert = true
				fmt.Fprintf(&b, "\tlet p%d = go.New[atomic.Int64]()\n\tacc = acc + int(p%d.Add(int64(acc)) %% 7)\n", s, s)
			case 1:
				owns[i].opaque = true
				fmt.Fprintf(&b, "\tlet h%d = if acc > 0 { inc } else { dec }\n\tacc = h%d(acc)\n", s, s)
			case 2:
				owns[i].cap = true
				b.WriteString("\tConsole.Println(\"\\(acc)\")\n")
			default:
				// a call of another fi; a later one mostly, an earlier
				// one (or itself) sometimes: a cycle
				j := i + 1 + r.IntN(n)
				if r.IntN(4) == 0 || j >= n {
					j = r.IntN(i + 1)
				}
				calls[i] = append(calls[i], j)
				fmt.Fprintf(&b, "\tif acc > %d {\n\t\tacc = f%d(acc - 1)\n\t}\n", 3+r.IntN(20), j)
			}
		}
		b.WriteString("\tacc\n}\n\n")
	}
	model := map[string]entryFacts{}
	for i := 0; i < n; i++ {
		seen := map[int]bool{}
		var reach func(int)
		reach = func(j int) {
			for _, k := range calls[j] {
				if !seen[k] {
					seen[k] = true
					reach(k)
				}
			}
		}
		reach(i)
		recursive := seen[i]
		all := map[int]bool{i: true}
		for k := range seen {
			all[k] = true
		}
		var inert, opaque, caps bool
		for k := range all {
			inert = inert || owns[k].inert
			opaque = opaque || owns[k].opaque
			caps = caps || owns[k].cap
		}
		f := entryFacts{inert: inert && !opaque, opaque: inert || opaque}
		empty := !caps && !inert && !opaque
		f.poll = !empty && (recursive || opaque)
		model[fmt.Sprintf("f%d", i)] = f
	}
	return b.String(), model
}
