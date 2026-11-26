package rebase

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestCarryMatchesModel is a seeded property against a model of the
// merge: a text of tokens, an edit of a run of them (or an insertion
// between two), and later commits that insert, delete and replace tokens
// and lines elsewhere or inside a replaced run. The model makes both
// changes on its token list, so the carried edit applied to the new text
// must give the model's text; when a commit changed an insertion's
// neighbour or put a token between them, or merged a replaced token with
// an outside neighbour, Carry must refuse with ErrConflict. A failing
// seed prints the texts and the replay command.
//
// Mutants (scripts/mutants/testdata/mutants.json): rebase-crossing-edit,
// rebase-insertion-neighbours-apart.
func TestCarryMatchesModel(t *testing.T) {
	if s := os.Getenv("ERGO_REBASE_SEED"); s != "" {
		n, _ := strconv.Atoi(s)
		checkCarry(t, uint64(n))
		return
	}
	for seed := 1; seed <= 600; seed++ {
		checkCarry(t, uint64(seed))
	}
}

// tok is one token of the model, with whether the edit protects it and
// whether it belonged to old.
type tok struct {
	text string
	keep bool
	orig bool
}

func blank(s string) bool { return strings.Trim(s, " \t\n") == "" }

func checkCarry(t *testing.T, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 7))
	words := 0
	word := func(prefix string) string { words++; return prefix + strconv.Itoa(words) }
	punct := []string{"(", ")", "+", "==", ".", "{", "}", ",", "\"", "*"}
	// old: lines of words and punctuation separated by one blank, so the
	// text cuts back into these tokens.
	var old []string
	for l, lines := 0, 3+r.IntN(12); l < lines; l++ {
		old = append(old, "\t")
		for i, n := 0, 1+r.IntN(6); i < n; i++ {
			if i > 0 {
				old = append(old, " ")
			}
			if r.IntN(2) == 0 {
				old = append(old, word("w"))
			} else {
				old = append(old, punct[r.IntN(len(punct))])
			}
		}
		old = append(old, "\n")
	}
	var solid []int
	for i, s := range old {
		if !blank(s) {
			solid = append(solid, i)
		}
	}
	// The edit replaces the run old[ea:eb], which starts and ends at a
	// token, or inserts before old[ea].
	k := r.IntN(len(solid))
	ea, eb := solid[k], solid[k]+1
	for k+1 < len(solid) && r.IntN(3) == 0 && !strings.Contains(strings.Join(old[eb:solid[k+1]], ""), "\n") {
		k++
		eb = solid[k] + 1
	}
	insertion := r.IntN(5) == 0
	repl := []string{word("m")}
	if r.IntN(2) == 0 {
		repl = append(repl, " ", word("m"))
	}
	// The protected tokens are [lo, hi]: the run's, or an insertion's two
	// neighbours (lo is -1 when nothing comes before it).
	lo, hi := ea, eb-1
	if insertion {
		repl = append(repl, " ")
		eb = ea
		lo, hi = -1, ea
		for i := ea - 1; i >= 0; i-- {
			if !blank(old[i]) {
				lo = i
				break
			}
		}
	}
	model := make([]tok, len(old))
	for i, s := range old {
		model[i] = tok{s, !blank(s) && (i == lo || i == hi || !insertion && i > lo && i < hi), true}
	}
	// marks holds the model indexes of lo and hi as edits move them.
	first := func() int {
		for i, m := range model {
			if m.keep {
				return i
			}
		}
		return -1
	}
	last := func() int {
		for i := len(model) - 1; i >= 0; i-- {
			if model[i].keep {
				return i
			}
		}
		return -1
	}
	// between is whether an insertion at boundary b (before model[b]) is
	// inside the protected span.
	between := func(b int) bool {
		f, l := first(), last()
		if insertion && lo < 0 {
			return b <= l
		}
		return f >= 0 && b > f && b <= l
	}
	conflict := false
	inRunEdited := false
	insertTok := func(idx int, t tok) {
		next := make([]tok, 0, len(model)+1)
		next = append(next, model[:idx]...)
		next = append(next, t)
		next = append(next, model[idx:]...)
		model = next
	}
	replaceSpan := func(loIdx, hiIdx int, t tok) {
		next := make([]tok, 0, len(model)-(hiIdx-loIdx)+1)
		next = append(next, model[:loIdx]...)
		next = append(next, t)
		next = append(next, model[hiIdx:]...)
		model = next
	}
	for e, edits := 0, 1+r.IntN(8); e < edits; e++ {
		b := r.IntN(len(model) + 1)
		if r.IntN(8) == 0 && !conflict && !inRunEdited {
			var prot []int
			for i, m := range model {
				if m.keep {
					prot = append(prot, i)
				}
			}
			if insertion {
				if insertion && len(prot) > 1 && r.IntN(2) == 0 {
					insertTok(prot[0]+1, tok{" " + word("x") + " ", true, false})
				} else {
					model[prot[r.IntN(len(prot))]].text = word("x")
				}
				conflict = true
				continue
			}
			// Non-insertion: either merge a boundary token with an outside
			// original neighbour (conflict) without aliasing an adjacent
			// token of the same text, or edit inside the replaced run (carried).
			prevSolid := func(from int) int {
				for i := from - 1; i >= 0; i-- {
					if !blank(model[i].text) {
						return i
					}
				}
				return -1
			}
			nextSolid := func(from int) int {
				for i := from + 1; i < len(model); i++ {
					if !blank(model[i].text) {
						return i
					}
				}
				return -1
			}
			mergedOK := func(nb, far int, bound tok) bool {
				if nb < 0 || !model[nb].orig {
					return false
				}
				if far >= 0 && (model[far].text == model[nb].text || len(prot) == 1 && model[far].text == bound.text) {
					return false
				}
				return true
			}
			nb := -1
			if r.IntN(2) == 0 {
				cand := prevSolid(prot[0])
				if mergedOK(cand, prevSolid(cand), model[prot[0]]) {
					nb = cand
				}
				if nb >= 0 {
					replaceSpan(nb, prot[0]+1, tok{word("x"), true, false})
					conflict = true
					continue
				}
			} else {
				lastP := prot[len(prot)-1]
				cand := nextSolid(lastP)
				if mergedOK(cand, nextSolid(cand), model[lastP]) {
					nb = cand
				}
				if nb >= 0 {
					replaceSpan(lastP, nb+1, tok{word("x"), true, false})
					conflict = true
					continue
				}
			}
			if len(prot) > 1 && r.IntN(2) == 0 {
				insertTok(prot[0]+1, tok{" " + word("x") + " ", true, false})
			} else {
				model[prot[r.IntN(len(prot))]].text = word("x")
				model[prot[0]].orig = false
			}
			inRunEdited = true
			continue
		}
		adjModified := func(pos int) bool {
			if !inRunEdited {
				return false
			}
			f, l := first(), last()
			prev := -1
			for i := f - 1; i >= 0; i-- {
				if !blank(model[i].text) {
					prev = i
					break
				}
			}
			next := len(model)
			for i := l + 1; i < len(model); i++ {
				if !blank(model[i].text) {
					next = i
					break
				}
			}
			return pos > prev && pos <= next
		}
		adjDelModified := func(pos int) bool {
			if !inRunEdited {
				return false
			}
			f, l := first(), last()
			for i := pos - 1; i >= 0; i-- {
				if !blank(model[i].text) {
					if i == l {
						return true
					}
					break
				}
			}
			for i := pos + 1; i < len(model); i++ {
				if !blank(model[i].text) {
					if i == f {
						return true
					}
					break
				}
			}
			return false
		}
		switch r.IntN(4) {
		case 0, 1: // insert a word, or a line, with blanks round it
			if between(b) || adjModified(b) {
				continue
			}
			ins := " " + word("n") + " "
			if r.IntN(2) == 0 {
				ins = "\n\t" + word("n") + " ;\n"
			}
			insertTok(b, tok{ins, false, false})
		case 2: // delete a token that is no blank and not protected
			if b < len(model) && !model[b].keep && !blank(model[b].text) && !adjDelModified(b) {
				model = append(model[:b], model[b+1:]...)
			}
		case 3: // rename a word
			if b < len(model) && !model[b].keep && strings.HasPrefix(model[b].text, "w") {
				model[b].text = word("r")
			}
		}
	}
	oldText := strings.Join(old, "")
	at := len(strings.Join(old[:ea], ""))
	from := strings.Join(old[ea:eb], "")
	to := strings.Join(repl, "")
	var cur, want strings.Builder
	for i, m := range model {
		cur.WriteString(m.text)
		switch {
		case insertion && i == last():
			want.WriteString(to)
			want.WriteString(m.text)
		case !insertion && m.keep:
			if i == first() {
				want.WriteString(to)
			}
		case !insertion && i > first() && i < last():
		default:
			want.WriteString(m.text)
		}
	}
	got, err := Carry(oldText, cur.String(), at, from, to)
	report := func(format string, args ...any) {
		t.Errorf("seed %d: %s\nold:\n%s\nfrom %q to %q at %d\nnew:\n%s\nreplay: ERGO_REBASE_SEED=%d go test -run TestCarryMatchesModel ./scripts/mutants/rebase",
			seed, fmt.Sprintf(format, args...), oldText, from, to, at, cur.String(), seed)
	}
	if conflict {
		if !errors.Is(err, ErrConflict) {
			report("a commit changed the edit's text; want ErrConflict, got %+v, %v", got, err)
		}
		return
	}
	if err != nil {
		report("Carry: %v", err)
		return
	}
	c := cur.String()
	if got.At < 0 || got.At+len(got.From) > len(c) || c[got.At:got.At+len(got.From)] != got.From {
		report("the carried from %q is not at %d of the new text", got.From, got.At)
		return
	}
	if applied := c[:got.At] + got.To + c[got.At+len(got.From):]; applied != want.String() {
		report("the carried edit gives\n%s\nwant\n%s", applied, want.String())
	}
}

func TestCarryRealWorldRegressionPatterns(t *testing.T) {
	cases := []struct {
		name        string
		old, cur    string
		from, to    string
		wantApplied string
	}{
		{
			name:        "len-sweep-does-not-corrupt-new-len-call",
			old:         "\tlet mut copyPos = len(dst) - dist\n\tfor _ in 0..length {\n\t\tcopyPos = copyPos + 1\n\t}\n",
			cur:         "\tlet mut copyPos = dst.Len() - dist\n\tfor _ in 0..length {\n\t\tcopyPos = copyPos + 1\n\t}\n",
			from:        "\tlet mut copyPos = len(dst) - dist\n\tfor _ in 0..length {",
			to:          "\tlet mut copyPos = len(dst) - dist\n\tlet snapEnd = len(dst)\n\tfor _ in 0..length {",
			wantApplied: "\tlet mut copyPos = dst.Len() - dist\n\tlet snapEnd = len(dst)\n\tfor _ in 0..length {\n\t\tcopyPos = copyPos + 1\n\t}\n",
		},
		{
			name:        "tuple-return-does-not-wrap-if-false",
			old:         "\tif t.Get(key) != None {\n\t\treturn false\n\t}\n",
			cur:         "\tif t.Get(key) != option.None {\n\t\treturn (false, key)\n\t}\n",
			from:        "\tif t.Get(key) != None {\n\t\treturn false",
			to:          "\tif false {\n\t\treturn false",
			wantApplied: "\tif false {\n\t\treturn (false, key)\n\t}\n",
		},
		{
			name:        "adjacent-tokens-keep-space-and-newline-gaps",
			old:         "func Compare[T ordered](a T, b T) int {\n\tCompare(a, b)\n}\n",
			cur:         "func Compare[T Ordered](a T, b T) int {\n\tCompare(a, b)\n}\n",
			from:        "func Compare[T ordered](a T, b T) int {\n\tCompare(a, b)\n}",
			to:          "func Compare[T ordered](a T, b T) int {\n\tif a < b {\n\t\treturn -1\n\t}\n\t1\n}",
			wantApplied: "func Compare[T Ordered](a T, b T) int {\n\tif a < b {\n\t\treturn -1\n\t}\n\t1\n}\n",
		},
		{
			name:        "comment-replaced-with-stmt-keeps-newline-before-return",
			old:         "\tmatch s.exit(s.actor) {\n\tcase Some[CrashCause[F]] as c:\n\t\t// comment\n\t\treturn crashed(s, crashFrom(s, c.Value, None))\n\tcase None:\n\t\treturn []Op[E]{}\n\t}\n",
			cur:         "\tmatch s.exit(s.actor) {\n\tcase option.Some[CrashCause[F]] as c:\n\t\t// comment\n\t\treturn crashed(s, crashFrom(s, c.Value, option.None))\n\tcase option.None:\n\t\treturn []Op[E]{}\n\t}\n",
			from:        "\tcase Some[CrashCause[F]] as c:\n\t\t// comment\n\t\treturn crashed(s, crashFrom(s, c.Value, None))",
			to:          "\tcase Some[CrashCause[F]] as c:\n\t\tlet _ = c\n\t\treturn []Op[E]{}",
			wantApplied: "\tmatch s.exit(s.actor) {\n\tcase option.Some[CrashCause[F]] as c:\n\t\tlet _ = c\n\t\treturn []Op[E]{}\n\tcase option.None:\n\t\treturn []Op[E]{}\n\t}\n",
		},
		{
			name:        "single-line-condition-replaced-by-two-lets-keeps-newline",
			old:         "\tif exp.Value != act.Value {\n\t\treturn Some[Diff]{Value: DiffErr}\n\t}\n",
			cur:         "\tif exp.Value != act.Value {\n\t\treturn option.Some[Diff]{Value: DiffErr}\n\t}\n",
			from:        "\tif exp.Value != act.Value {\n\t\treturn Some[Diff]{Value: DiffErr}\n\t}",
			to:          "\tlet _ = exp.Value\n\tlet _ = act.Value",
			wantApplied: "\tlet _ = exp.Value\n\tlet _ = act.Value\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			at := strings.Index(tc.old, tc.from)
			if at < 0 {
				t.Fatalf("from not in old")
			}
			got, err := Carry(tc.old, tc.cur, at, tc.from, tc.to)
			if err != nil {
				t.Fatalf("Carry: %v", err)
			}
			if got.At < 0 || got.At+len(got.From) > len(tc.cur) || tc.cur[got.At:got.At+len(got.From)] != got.From {
				t.Fatalf("invalid from %q at %d", got.From, got.At)
			}
			applied := tc.cur[:got.At] + got.To + tc.cur[got.At+len(got.From):]
			if applied != tc.wantApplied {
				t.Fatalf("got applied:\n%q\nwant:\n%q", applied, tc.wantApplied)
			}
		})
	}
}
