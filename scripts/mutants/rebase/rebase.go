// Package rebase carries a mutant row's edit over the commits made since
// the row last applied (MAIN-REDS; the rule LEDGER ROWS TRAVEL WITH THE
// CODE). A row replaces its from with its to; a later commit that rewrites
// the code around it (a sweep, a format pass, a rename) leaves the from
// occurring zero or two times. Carry is a three-way merge of the old text
// (base), the old text with the edit (the mutant) and today's text, at the
// grain of tokens instead of lines, over the lines around the edit:
//
//   - a run of tokens only one side changed takes that side;
//   - a run the mutant replaced whole (it keeps none of its old tokens)
//     takes the mutant's tokens, also where the commits changed it: the
//     edit is "replace this", whatever this became;
//   - any other run both sides changed is a conflict (ErrConflict).
//
// The tokens the mutant writes new are given the commits' rewrites of the
// same tokens (a sweep's `Some` to `option.Some`), so the carried edit is in
// today's terms. Blanks are no tokens: a format pass anchors nothing. The
// runner's -reanchor calls Carry and widens the row's new from until it
// occurs once (scripts/mutants/reanchor.go).
package rebase

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrConflict is Carry's answer when a later commit changed what the edit
// changes and the edit keeps part of it: the edit has no meaning in the new
// text that a tool can choose.
var ErrConflict = errors.New("a later commit changed the text the edit changes")

// maxEdits bounds each diff's work; past it Carry refuses.
const maxEdits = 20000

// Edit is a row's edit carried onto the new text: replace From, at At, by
// To. From is the new text of the row's old from (from its first to its
// last token the commits kept) and the text the edit changes there.
type Edit struct {
	At       int
	From, To string
}

// Carry maps the edit "replace from, at at in old, by to" onto cur, a
// later text of the same file.
func Carry(old, cur string, at int, from, to string) (Edit, error) {
	if at < 0 || at+len(from) > len(old) || old[at:at+len(from)] != from {
		return Edit{}, fmt.Errorf("the edit's from is not at %d of the old text", at)
	}
	p := commonPrefix(from, to)
	s := commonSuffix(from[p:], to[p:])
	ra, rb := at+p, at+len(from)-s
	repl := to[p : len(to)-s]
	mut := old[:ra] + repl + old[rb:]
	delta := len(repl) - (rb - ra)

	// The window: the old lines that hold the from, out to the nearest line
	// the line diff of old and cur kept, and the cur lines between the same
	// kept lines.
	oldLines, curLines := lineStarts(old), lineStarts(cur)
	keepOld, keepCur, ok := myersKeep(lineTexts(old, oldLines), lineTexts(cur, curLines), maxEdits)
	if !ok {
		return Edit{}, fmt.Errorf("the files differ by more than %d lines", maxEdits)
	}
	lineMap := keptMap(keepOld, keepCur)
	wa, wb := lineOf(oldLines, at), lineOf(oldLines, max(at, at+len(from)-1))
	for wa > 0 && lineMap[wa-1] < 0 {
		wa--
	}
	for wb+1 < len(lineMap) && lineMap[wb+1] < 0 {
		wb++
	}
	oLo, oHi := oldLines[wa], lineEnd(old, oldLines, wb)
	cLo, cHi := 0, len(cur)
	if wa > 0 {
		cLo = lineEnd(cur, curLines, lineMap[wa-1])
	}
	if wb+1 < len(lineMap) {
		cHi = curLines[lineMap[wb+1]]
	}
	ot, at2, ct := old[oLo:oHi], mut[oLo:oHi+delta], cur[cLo:cHi]
	merged, err := merge(ot, at2, ct)
	if err != nil {
		return Edit{}, err
	}
	mutCur := cur[:cLo] + merged + cur[cHi:]
	if mutCur == cur {
		return Edit{}, errors.New("the edit makes no change in the new text")
	}
	cp := commonPrefix(cur, mutCur)
	cs := commonSuffix(cur[cp:], mutCur[cp:])
	ca, cb := cp, len(cur)-cs
	newRepl := mutCur[cp : len(mutCur)-cs]

	// The new from runs from the first to the last token of the old from
	// that the commits kept, and holds the change.
	fs, fe := ca, cb
	oToks, cToks := tokens(ot), tokens(ct)
	keepO, keepC, ok := myersKeep(texts(ot, oToks), texts(ct, cToks), maxEdits)
	if ok {
		oc := keptMap(keepO, keepC)
		first, last := -1, -1
		for i, t := range oToks {
			if t.start >= at-oLo && t.end <= at+len(from)-oLo && oc[i] >= 0 {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first >= 0 {
			fs = min(fs, cLo+cToks[oc[first]].start)
			fe = max(fe, cLo+cToks[oc[last]].end)
		}
	}
	out := Edit{At: fs, From: cur[fs:fe], To: cur[fs:ca] + newRepl + cur[cb:fe]}
	// If the mutant kept part of its replaced span (multiple token edits, or
	// an insertion), or deletes the whole span to nothing, a carry whose
	// bracket-balance delta changed inherited an unbalanced chunk of a later
	// commit's rewrite.
	partial := false
	replToks := tokens(ot[at-oLo : at+len(from)-oLo])
	mutReplToks := tokens(at2[at-oLo : at+len(from)-oLo+delta])
	if kr, km, ok := myersKeep(texts(ot[at-oLo:at+len(from)-oLo], replToks), texts(at2[at-oLo:at+len(from)-oLo+delta], mutReplToks), maxEdits); ok {
		for i, k := range kr {
			if k && i >= 0 && len(km) > 0 {
				partial = true
				break
			}
		}
	}
	if (partial || strings.TrimSpace(out.To) == "") && bracketDelta(from, to) != bracketDelta(out.From, out.To) {
		return Edit{}, ErrConflict
	}
	return out, nil
}

func bracketDelta(from, to string) [3]int {
	var d [3]int
	add := func(s string, sign int) {
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '(':
				d[0] += sign
			case ')':
				d[0] -= sign
			case '[':
				d[1] += sign
			case ']':
				d[1] -= sign
			case '{':
				d[2] += sign
			case '}':
				d[2] -= sign
			}
		}
	}
	add(from, -1)
	add(to, +1)
	return d
}

// merge is the three-way merge of the window texts: o the base, a the
// mutant, c today's.
func merge(o, a, c string) (string, error) {
	oT, aT, cT := tokens(o), tokens(a), tokens(c)
	oS, aS, cS := texts(o, oT), texts(a, aT), texts(c, cT)
	ka, kaa, ok1 := myersKeep(oS, aS, maxEdits)
	kc, kcc, ok2 := myersKeep(oS, cS, maxEdits)
	if !ok1 || !ok2 {
		return "", fmt.Errorf("the lines around the edit differ by more than %d tokens", maxEdits)
	}
	oa, oc := keptMap(ka, kaa), keptMap(kc, kcc)
	subs := rewrites(oS, cS, c, cT, oc)
	aEdits := editsOf(len(oT), len(aT), oa)
	cEdits := editsOf(len(oT), len(cT), oc)

	var out strings.Builder
	curPos := 0
	ic := 0
	for _, ae := range aEdits {
		for ic < len(cEdits) && cEditsBefore(ae, cEdits[ic]) {
			ic++
		}
		if ae.o0 == ae.o1 {
			if ic < len(cEdits) && cEdits[ic].o0 <= ae.o0 && ae.o0 <= cEdits[ic].o1 {
				return "", ErrConflict
			}
			cpo, cno := -1, len(cT)
			if ae.po >= 0 {
				if oc[ae.po] < 0 {
					return "", ErrConflict
				}
				cpo = oc[ae.po]
			}
			if ae.no < len(oT) {
				if oc[ae.no] < 0 {
					return "", ErrConflict
				}
				cno = oc[ae.no]
			}
			if cno != cpo+1 {
				return "", ErrConflict
			}
			gapLo, gapHi := betweenSpan(o, oT, ae.po, ae.no)
			cgapLo, cgapHi := betweenSpan(c, cT, cpo, cno)
			if o[gapLo:gapHi] != c[cgapLo:cgapHi] {
				return "", ErrConflict
			}
			out.WriteString(c[curPos:cgapLo])
			out.WriteString(subs.apply(a, aT, ae.px, ae.nx))
			curPos = cgapHi
			continue
		}

		var firstCE, lastCE *tokenEdit
		for ic < len(cEdits) && cEdits[ic].o0 < ae.o1 {
			ce := cEdits[ic]
			if ce.o0 < ae.o0 || ce.o1 > ae.o1 {
				return "", ErrConflict
			}
			if firstCE == nil {
				cCopy := ce
				firstCE = &cCopy
			}
			cCopy := ce
			lastCE = &cCopy
			ic++
		}

		cSpanLo, delStart, prevGapEnd := spanStartInC(c, cT, oc, ae.o0, firstCE)
		cSpanHi, delEnd, nextGapStart := spanEndInC(c, cT, oc, ae.o1, lastCE)

		if oc[ae.o0] >= 0 {
			cSpanLo = extendQualifierBack(c, cT, oc, ae.o0, cSpanLo, curPos)
		}

		if ae.x0 == ae.x1 {
			if delStart && delEnd {
				continue
			}
			if firstCE != nil && firstCE.o0 == firstCE.o1 && firstCE.o0 == ae.o0 && ae.po >= 0 && oc[ae.po] >= 0 {
				return "", ErrConflict
			}
			cpo := -1
			if ae.po >= 0 {
				cpo = oc[ae.po]
			}
			keptEnd := 0
			if cpo >= 0 {
				keptEnd = cT[cpo].end
			}
			noInsBefore := curPos <= keptEnd && (ae.po < 0 && keptEnd == 0 || cpo >= 0) && isBlank(c[keptEnd:cSpanLo])
			if delStart {
				noInsBefore = curPos <= prevGapEnd && (ae.po < 0 && prevGapEnd == 0 || cpo >= 0 && prevGapEnd == cT[cpo].end)
			}
			noInsAfter := ae.o1 == len(oT) || (oc[ae.o1] >= 0 && nextGapStart == cT[oc[ae.o1]].start)
			if !delStart && !delEnd && noInsBefore && noInsAfter {
				out.WriteString(c[curPos:keptEnd])
				out.WriteString(between(a, aT, ae.px, ae.nx))
				curPos = nextGapStart
			} else if delStart {
				out.WriteString(c[curPos:prevGapEnd])
				curPos = cSpanHi
			} else {
				out.WriteString(c[curPos:cSpanLo])
				if prevGapEnd == cSpanLo {
					curPos = cSpanHi
				} else {
					curPos = nextGapStart
				}
			}
			continue
		}

		if delStart {
			out.WriteString(c[curPos:prevGapEnd])
			out.WriteString(a[tokenGapStart(aT, ae.px):aT[ae.x0].start])
		} else {
			gapStart := trimRightBlanksPos(c, curPos, cSpanLo)
			out.WriteString(c[curPos:gapStart])
			cGap := c[gapStart:cSpanLo]
			if ae.px >= 0 {
				if aGap := a[aT[ae.px].end:aT[ae.x0].start]; preferAGap(aGap, cGap) {
					out.WriteString(aGap)
				} else {
					out.WriteString(cGap)
				}
			} else {
				out.WriteString(cGap)
			}
		}
		out.WriteString(subs.applyRange(a, aT, ae.x0, ae.x1))
		if delEnd {
			out.WriteString(a[aT[ae.x1-1].end:tokenGapEnd(a, aT, ae.nx)])
			curPos = nextGapStart
		} else if cEndGap := c[cSpanHi:nextGapStart]; ae.nx < len(aT) && isBlank(cEndGap) && preferAGap(a[aT[ae.x1-1].end:aT[ae.nx].start], cEndGap) {
			out.WriteString(a[aT[ae.x1-1].end:aT[ae.nx].start])
			curPos = nextGapStart
		} else {
			curPos = cSpanHi
		}
	}
	out.WriteString(c[curPos:])
	return out.String(), nil
}

type tokenEdit struct {
	o0, o1 int
	x0, x1 int
	po, px int
	no, nx int
}

func editsOf(nO, nX int, ox []int) []tokenEdit {
	var out []tokenEdit
	po, px := -1, -1
	for i := 0; i <= nO; i++ {
		if i < nO && ox[i] < 0 {
			continue
		}
		no, nx := nO, nX
		if i < nO {
			no, nx = i, ox[i]
		}
		if no > po+1 || nx > px+1 {
			out = append(out, tokenEdit{o0: po + 1, o1: no, x0: px + 1, x1: nx, po: po, px: px, no: no, nx: nx})
		}
		po, px = no, nx
	}
	return out
}

func cEditsBefore(ae, ce tokenEdit) bool {
	if ae.o0 == ae.o1 {
		return ce.o1 < ae.o0
	}
	return ce.o1 <= ae.o0
}

func spanStartInC(c string, cT []span, oc []int, ao0 int, firstCE *tokenEdit) (spanLo int, delStart bool, prevGapEnd int) {
	if oc[ao0] >= 0 {
		p := cT[oc[ao0]].start
		return p, false, p
	}
	if firstCE.x0 < firstCE.x1 {
		p := cT[firstCE.x0].start
		return p, false, p
	}
	gapLo := 0
	if firstCE.px >= 0 {
		gapLo = cT[firstCE.px].end
	}
	gapHi := len(c)
	if firstCE.nx < len(cT) {
		gapHi = cT[firstCE.nx].start
	}
	return gapHi, true, gapLo
}

func spanEndInC(c string, cT []span, oc []int, ao1 int, lastCE *tokenEdit) (spanHi int, delEnd bool, nextGapStart int) {
	if oc[ao1-1] >= 0 {
		p := cT[oc[ao1-1]].end
		next := len(c)
		if oc[ao1-1]+1 < len(cT) {
			next = cT[oc[ao1-1]+1].start
		}
		return p, false, next
	}
	if lastCE.x0 < lastCE.x1 {
		p := cT[lastCE.x1-1].end
		next := len(c)
		if lastCE.x1 < len(cT) {
			next = cT[lastCE.x1].start
		}
		return p, false, next
	}
	gapLo := 0
	if lastCE.px >= 0 {
		gapLo = cT[lastCE.px].end
	}
	gapHi := len(c)
	if lastCE.nx < len(cT) {
		gapHi = cT[lastCE.nx].start
	}
	return gapLo, true, gapHi
}

func extendQualifierBack(c string, cT []span, oc []int, ao0, cSpanLo, curPos int) int {
	ci := oc[ao0]
	prevBound := -1
	if ao0 > 0 {
		if oc[ao0-1] < 0 {
			return cSpanLo
		}
		prevBound = oc[ao0-1]
	}
	if ci-2 > prevBound &&
		cT[ci-1].end == cT[ci].start && c[cT[ci-1].start:cT[ci-1].end] == "." &&
		cT[ci-2].end == cT[ci-1].start && isWord(c[cT[ci-2].start]) &&
		cT[ci-2].start >= curPos {
		return cT[ci-2].start
	}
	return cSpanLo
}

func tokenGapStart(toks []span, i int) int {
	if i >= 0 {
		return toks[i].end
	}
	return 0
}

func tokenGapEnd(t string, toks []span, j int) int {
	if j < len(toks) {
		return toks[j].start
	}
	return len(t)
}

func betweenSpan(t string, toks []span, i, j int) (int, int) {
	return tokenGapStart(toks, i), tokenGapEnd(t, toks, j)
}

// between is the text of t after token i and before token j (i may be
// -1, j len(toks)).
func between(t string, toks []span, i, j int) string {
	lo, hi := betweenSpan(t, toks, i, j)
	return t[lo:hi]
}

// rewrites is the window's token renames and qualifier prefixes from o to c:
// the rewrites given to the tokens a mutant writes new. Pure insertions before
// punctuation or surrounding delimiters, and partial/unbalanced call edits, are
// excluded so they never corrupt unrelated code.
func rewrites(oS, cS []string, c string, cT []span, oc []int) rewriteSet {
	var out rewriteSet
	pc := -1
	start := 0
	for i := 0; i < len(oS); i++ {
		if oc[i] < 0 {
			continue
		}
		switch {
		case i == start && oc[i] > pc+1:
			if isDottedPrefix(oS[i], cS[pc+1:oc[i]]) {
				newText := c[cT[pc+1].start:cT[oc[i]].end]
				if !strings.ContainsAny(newText, " \t\r\n;") {
					out = append(out, rewrite{Old: []string{oS[i]}, New: newText})
				}
			}
		case i > start && oc[i] > pc+1:
			oldToks := oS[start:i]
			newToks := cS[pc+1 : oc[i]]
			if hasWordToken(oldToks) && balancedBrackets(oldToks) && balancedBrackets(newToks) && !(oS[i] == "(" && i+1 < len(oS) && oc[i+1] < 0) {
				newText := c[cT[pc+1].start:cT[oc[i]-1].end]
				if !strings.ContainsAny(newText, "\n;") {
					out = append(out, rewrite{Old: slicesClone(oldToks), New: newText})
				}
			}
		}
		pc = oc[i]
		start = i + 1
	}
	return out
}

func isBlank(s string) bool {
	return strings.Trim(s, " \t\r\n") == ""
}

func trimRightBlanksPos(s string, lo, hi int) int {
	for hi > lo {
		switch s[hi-1] {
		case ' ', '\t', '\r', '\n':
			hi--
		default:
			return hi
		}
	}
	return lo
}

func preferAGap(aGap, cGap string) bool {
	return cGap == "" && aGap != "" || strings.Contains(aGap, "\n") && !strings.Contains(cGap, "\n")
}

func isDottedPrefix(ident string, ins []string) bool {
	if ident == "" || !isWord(ident[0]) || len(ins) < 2 || len(ins)%2 != 0 {
		return false
	}
	for k := 0; k < len(ins); k += 2 {
		if ins[k] == "" || !isWord(ins[k][0]) || ins[k+1] != "." {
			return false
		}
	}
	return true
}

func hasWordToken(toks []string) bool {
	for _, t := range toks {
		if t != "" && isWord(t[0]) {
			return true
		}
	}
	return false
}

func balancedBrackets(toks []string) bool {
	var stack []byte
	for _, t := range toks {
		if len(t) != 1 {
			continue
		}
		switch t[0] {
		case '(', '[', '{':
			stack = append(stack, t[0])
		case ')', ']', '}':
			if len(stack) == 0 {
				return false
			}
			want := byte('(')
			switch t[0] {
			case ']':
				want = '['
			case '}':
				want = '{'
			}
			if stack[len(stack)-1] != want {
				return false
			}
			stack = stack[:len(stack)-1]
		}
	}
	return len(stack) == 0
}

func slicesClone(xs []string) []string {
	out := make([]string, len(xs))
	copy(out, xs)
	return out
}

type rewrite struct {
	Old []string
	New string
}

type rewriteSet []rewrite

// apply is the text of a after token i and before token j, with each run
// of its tokens that a rewrite names written as the rewrite says.
func (rs rewriteSet) apply(a string, aT []span, i, j int) string {
	lo, hi := betweenSpan(a, aT, i, j)
	if i+1 >= j {
		return a[lo:hi]
	}
	return a[lo:aT[i+1].start] + rs.applyRange(a, aT, i+1, j) + a[aT[j-1].end:hi]
}

// applyRange is the text of a from token k0 to token k1-1 inclusive, with
// each run of its tokens that a rewrite names written as the rewrite says.
func (rs rewriteSet) applyRange(a string, aT []span, k0, k1 int) string {
	if k0 >= k1 {
		return ""
	}
	lo, hi := aT[k0].start, aT[k1-1].end
	var out strings.Builder
	pos := lo
	for k := k0; k < k1; k++ {
		for _, r := range rs {
			if k+len(r.Old) > k1 || !matches(a, aT[k:k+len(r.Old)], r.Old) {
				continue
			}
			if strings.HasSuffix(a[lo:aT[k+len(r.Old)-1].end], r.New) {
				continue
			}
			out.WriteString(a[pos:aT[k].start])
			out.WriteString(r.New)
			pos = aT[k+len(r.Old)-1].end
			k += len(r.Old) - 1
			break
		}
	}
	out.WriteString(a[pos:hi])
	return out.String()
}

func matches(a string, toks []span, want []string) bool {
	for i, t := range toks {
		if a[t.start:t.end] != want[i] {
			return false
		}
	}
	return true
}

// keptMap is, for each kept element of the first sequence, the index of
// the element of the second it is kept as; -1 for the others.
func keptMap(keepA, keepB []bool) []int {
	m := make([]int, len(keepA))
	for i, j := 0, 0; i < len(keepA); i++ {
		m[i] = -1
		if !keepA[i] {
			continue
		}
		for !keepB[j] {
			j++
		}
		m[i] = j
		j++
	}
	return m
}

// span is one token: the bytes [start, end) of a text.
type span struct{ start, end int }

// tokens cuts text into identifiers and numbers (runs of letters, digits
// and _), operators and single other runes. Blanks and newlines are no
// tokens: they are what a format pass changes, so they anchor nothing.
func tokens(text string) []span {
	var out []span
	for i := 0; i < len(text); {
		j := i + 1
		switch c := text[i]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i = j
			continue
		case isWord(c):
			for j < len(text) && isWord(text[j]) {
				j++
			}
		case isOperator(c):
			for j < len(text) && isOperator(text[j]) {
				j++
			}
		case c >= utf8.RuneSelf:
			_, n := utf8.DecodeRuneInString(text[i:])
			j = i + n
		}
		out = append(out, span{i, j})
		i = j
	}
	return out
}

// isOperator is whether c is a character of an operator: a run of them
// (==, :=, &&, <-) is one token.
func isOperator(c byte) bool { return strings.IndexByte("=!<>&|+-*/%^:~", c) >= 0 }

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func lineOf(starts []int, off int) int {
	lo, hi := 0, len(starts)
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if starts[mid] <= off {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

func lineStarts(text string) []int {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' && i+1 < len(text) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func lineEnd(text string, starts []int, l int) int {
	if l+1 < len(starts) {
		return starts[l+1]
	}
	return len(text)
}

func lineTexts(text string, starts []int) []string {
	out := make([]string, len(starts))
	for l := range starts {
		out[l] = text[starts[l]:lineEnd(text, starts, l)]
	}
	return out
}

func texts(text string, toks []span) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = text[t.start:t.end]
	}
	return out
}

func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func commonSuffix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

// myersKeep is the longest common subsequence of a and b by Myers' greedy
// algorithm: keepA[i] (keepB[j]) is whether a[i] (b[j]) is in it. It is
// false past maxD edits. Each step keeps only its diagonals -d..d, so the
// trace is O(D²), not O(D·(N+M)).
func myersKeep(a, b []string, maxD int) (keepA, keepB []bool, ok bool) {
	keepA, keepB = make([]bool, len(a)), make([]bool, len(b))
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		keepA[pre], keepB[pre] = true, true
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		keepA[len(a)-1-suf], keepB[len(b)-1-suf] = true, true
		suf++
	}
	x0, y0 := a[pre:len(a)-suf], b[pre:len(b)-suf]
	n, m := len(x0), len(y0)
	if n == 0 || m == 0 {
		return keepA, keepB, true
	}
	maxD = min(maxD, n+m)
	// trace[d][k+d] is the furthest x on diagonal k after d edits.
	var trace [][]int
	prev := []int{0} // d = -1 seeds diagonal 1 at x 0 below
	end := -1
	for d := 0; d <= maxD && end < 0; d++ {
		row := make([]int, 2*d+1)
		at := func(k int) int { // furthest x on k after d-1 edits
			if k < -(d-1) || k > d-1 {
				return -1
			}
			return prev[k+d-1]
		}
		for k := -d; k <= d; k += 2 {
			var x int
			switch {
			case d == 0:
				x = 0
			case k == -d || k != d && at(k-1) < at(k+1):
				x = at(k + 1)
			default:
				x = at(k-1) + 1
			}
			y := x - k
			for x < n && y < m && x0[x] == y0[y] {
				x++
				y++
			}
			row[k+d] = x
			if x >= n && y >= m {
				end = d
			}
		}
		trace = append(trace, row)
		prev = row
	}
	if end < 0 {
		return nil, nil, false
	}
	x, y := n, m
	for d := end; d > 0; d-- {
		up := trace[d-1]
		at := func(k int) int {
			if k < -(d-1) || k > d-1 {
				return -1
			}
			return up[k+d-1]
		}
		k := x - y
		var pk int
		if k == -d || k != d && at(k-1) < at(k+1) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			keepA[pre+x], keepB[pre+y] = true, true
		}
		x, y = px, py
	}
	for x > 0 && y > 0 {
		x--
		y--
		keepA[pre+x], keepB[pre+y] = true, true
	}
	return keepA, keepB, true
}
