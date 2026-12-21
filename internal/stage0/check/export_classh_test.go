package check

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// RefWalkProblems checks src as one package with the class H reference walk
// traced (round 16). It reports every body node the walk did not visit, and
// every identifier the walk resolved differently from typing: typing
// resolves a walked identifier to a package function or var exactly when
// the walk does, and to the same object, except a composite-literal key the
// walk took as a value because it could not decide the literal's kind
// (reflits.go: conservative, an extra edge). An identifier typing resolves
// to a package function or var that the walk skipped is reported too,
// unless the walk saw it in a type or context position and the checker
// reports an error there (a function used as a type).
func RefWalkProblems(src string) []string {
	file, err := syntax.Parse(src)
	if err != nil {
		return nil
	}
	c := newChecker("main", Std, prelude().scope)
	type walk struct {
		root syntax.Node
		w    *refWalker
	}
	var walks []walk
	refTrace = func(root syntax.Node, w *refWalker) {
		if w.c == c {
			walks = append(walks, walk{root, w})
		}
	}
	defer func() { refTrace = nil }()
	// Typed self-call edges (round 6 review M1): every call x.f(…) the
	// reporting pass resolves to a 196m function with inferred rows was
	// resolved to that function before the bodies were ordered (by the
	// walk from declarations, or by resolveSelfCalls), and a source with
	// no diagnostic leaves no call unresolved.
	var waited []*syntax.SelectorExpr
	var pre map[*syntax.SelectorExpr]*Func
	c.selfFinal = map[*syntax.SelectorExpr]*Func{}
	c.guardTrace = map[syntax.Node]frameVerdict{}
	c.useGens = map[*syntax.Ident][]int{}
	selfTrace = func(cc *checker, pending []*syntax.SelectorExpr, resolved map[*syntax.SelectorExpr]*Func) {
		if cc == c {
			waited, pre = pending, resolved
		}
	}
	defer func() { selfTrace = nil }()
	c.run([]*syntax.File{file})
	var out []string
	for x, fn := range c.selfFinal {
		if !fn.inferErrors && !fn.inferUses {
			continue
		}
		if slices.Contains(waited, x) && pre[x] != fn {
			out = append(out, fmt.Sprintf("%s at %d: typing resolves %s after the bodies were ordered, resolveSelfCalls gave %v", exprText(x), x.Pos(), depName(fn), pre[x]))
		}
	}
	if len(c.diags) == 0 {
		for _, x := range waited {
			if _, ok := pre[x]; !ok {
				out = append(out, fmt.Sprintf("%s at %d: a call of a source with no diagnostic that typing never resolved", exprText(x), x.Pos()))
			}
		}
	}
	pkgObject := func(o Object) any { return pkgObjectOf(c, o) }
	for _, wk := range walks {
		out = append(out, frameProblems(c, wk.w, wk.root)...)
		for _, x := range wk.w.retired {
			if fn, ok := c.selfFinal[x]; ok {
				out = append(out, fmt.Sprintf("%s at %d: the walk retired the call (its receiver names nothing), typing resolves %s", exprText(x), x.Pos(), depName(fn)))
			}
		}
		syntax.Inspect(wk.root, func(n syntax.Node) bool {
			if !wk.w.visited[n] {
				out = append(out, fmt.Sprintf("%T at %d: not visited by the reference walk", n, n.Pos()))
			}
			return true
		})
		for id, o := range wk.w.idents {
			u, ok := c.pkg.Info.Uses[id]
			if !ok {
				continue
			}
			if want := pkgObject(u); want != o && !(wk.w.undecided[id] && want == nil) {
				out = append(out, fmt.Sprintf("%s at %d: the walk resolves %v, typing %v", id.Name, id.Pos(), o, want))
			}
		}
		for id, u := range c.pkg.Info.Uses {
			if !wk.w.visited[id] {
				continue
			}
			if v, ok := u.(*Var); ok && !v.pkg && wk.w.nameIdents[id] && !diagnosedAt(c.diags, int(id.Pos())) {
				out = append(out, fmt.Sprintf("%s at %d: typing resolves a local value, the walk treats it as a type or context name", id.Name, id.Pos()))
			}
			if _, walked := wk.w.idents[id]; walked {
				continue
			}
			o := pkgObject(u)
			if o == nil {
				continue
			}
			if wk.w.nameIdents[id] && diagnosedAt(c.diags, int(id.Pos())) {
				// A function in a type or context position (`A{}`, `with(A)`) is
				// an error there: not a value reference, no edge.
				continue
			}
			out = append(out, fmt.Sprintf("%s at %d: typing resolves the package object %s, the walk skipped it", id.Name, id.Pos(), id.Name))
		}
		// A with operand's bare name, in both directions (stage 4a r2 m1):
		// typing binds the package context exactly when the walk took the name
		// as a context name, and a disagreement is a problem unless typing
		// refused the operand.
		for x, with := range c.pkg.Info.Withs {
			if !wk.w.visited[x] || len(x.Args) != 1 {
				continue
			}
			id, ok := unparen(x.Args[0]).(*syntax.Ident)
			if !ok || diagnosedAt(c.diags, int(id.Pos())) {
				continue
			}
			typed := len(with.Contexts) > 0 && c.pkg.Contexts[id.Name] != nil && with.Contexts[0] == c.pkg.Contexts[id.Name]
			if walked := wk.w.nameIdents[id]; typed != walked {
				out = append(out, fmt.Sprintf("%s at %d: typing binds the package context %v, the walk takes a context name %v", id.Name, id.Pos(), typed, walked))
			}
		}
	}
	sort.Strings(out)
	return out
}

// frameProblems checks the walk's callback frames against typing in both
// directions (round 8 review M2). The walk's verdict on a frame is the one
// class G read when it pinned the group, with the body check it read
// (c.guardTrace), or, for a frame no pin read, typing's record of the
// body's latest check. The witness is independent of that record: typing
// checked the frame in that body check when an identifier directly in the
// frame (not in a nested frame) that the walk resolves to a package object
// was resolved by typing in that check (c.useGens), and left it unchecked
// when none was (an identifier typing resolved in some check also decides).
// A frame recorded invalid that typing checked, a frame recorded checked
// that typing left unchecked, and a frame recorded provisional that typing
// checked are reported. A frame with no such identifier is undecided and
// skipped.
//
// The pin's verdict is also compared with the reporting pass, which types
// the bodies on the converged rows (round 9 review M1): a frame the pin
// dropped that the reporting pass checked is reported, and so is a frame
// the pin kept that the reporting pass left unchecked, except a frame the
// reporting pass recorded refused-by-class-G (by design a call class G
// refuses checks nothing of its own, and the S108 is at the refused
// member; round 11 review T2), and except a
// frame the pin kept as provisional that the reporting pass recorded
// invalid-diagnosed: reportGroup drops its use (round 10 ruling). The
// reason is checked too: a frame of a call that names a refused member is
// never recorded invalid-diagnosed by the reporting pass.
func frameProblems(c *checker, w *refWalker, root syntax.Node) []string {
	var out []string
	nested := make(map[syntax.Node]bool, len(w.cbFrames))
	for _, f := range w.cbFrames {
		nested[f] = true
	}
	refusedCall := refusedCallFrames(c, w, root)
	final := c.bodyGen[w.owner]
	// The reporting pass's state of each frame: a frame inside one typing
	// did not enter takes that frame's state (as chainState).
	parent := map[syntax.Node]syntax.Node{}
	for _, f := range w.cbFrames {
		for _, g := range w.cbFrames {
			if g == f || g.Pos() > f.Pos() || f.End() > g.End() {
				continue
			}
			if p, ok := parent[f]; !ok || g.Pos() >= p.Pos() && g.End() <= p.End() {
				parent[f] = g
			}
		}
	}
	finalStates := map[syntax.Node]frameState{}
	var finalState func(f syntax.Node) frameState
	finalState = func(f syntax.Node) frameState {
		if st, ok := finalStates[f]; ok {
			return st
		}
		st := frameChecked
		if p, ok := parent[f]; ok {
			st = finalState(p)
		}
		if st == frameChecked {
			st = c.frameStateAt(f, final)
		}
		finalStates[f] = st
		return st
	}
	for _, f := range w.cbFrames {
		v, pinned := c.guardTrace[f]
		if !pinned {
			v = frameVerdict{state: finalState(f), gen: final}
		}
		if refusedCall[f] && finalState(f) == frameInvalid {
			out = append(out, fmt.Sprintf("%T at %d: the reporting pass recorded the callback frame invalid-diagnosed, and its call names a member class G refuses", f, f.Pos()))
		}
		// The witness: the body checks in which typing resolved an
		// identifier directly in the frame. known: the frame holds an
		// identifier typing resolves whenever it checks the frame (one the
		// walk resolves to a package object), or one it resolved in some
		// check.
		known := false
		gens := map[int]bool{}
		syntax.Inspect(f, func(n syntax.Node) bool {
			if n != f && nested[n] {
				return false
			}
			id, ok := n.(*syntax.Ident)
			if !ok {
				return true
			}
			if w.idents[id] != nil || len(c.useGens[id]) > 0 {
				known = true
			}
			for _, g := range c.useGens[id] {
				gens[g] = true
			}
			return true
		})
		if !known {
			continue
		}
		typed := gens[v.gen]
		switch {
		case v.state == frameInvalid && typed:
			out = append(out, fmt.Sprintf("%T at %d: the walk drops the callback frame, and typing checked it", f, f.Pos()))
		case v.state == frameChecked && !typed:
			out = append(out, fmt.Sprintf("%T at %d: typing left the callback frame unchecked, and the walk kept its uses", f, f.Pos()))
		case v.state != frameChecked && typed:
			out = append(out, fmt.Sprintf("%T at %d: typing recorded the callback frame %s, and checked it", f, f.Pos(), v.state))
		}
		if !pinned || v.gen == final {
			continue
		}
		reported := gens[final]
		switch {
		case !v.kept() && reported:
			out = append(out, fmt.Sprintf("%T at %d: the pin dropped the callback frame (%s), and the reporting pass checked it", f, f.Pos(), v.state))
		case !v.kept() || reported:
		case finalState(f) == frameRefused:
			// A call class G refuses checks nothing of its own, by design;
			// the S108 is at the refused member (round 11 review T2: from
			// the reporting record, which follows the member through a
			// catch binding or a local, not from its name in the call).
		case v.state == frameProvisional && finalState(f) == frameInvalid:
			// The one newly consistent pair (round 10 ruling): the use is
			// dropped from the S108 (reportGroup).
		default:
			out = append(out, fmt.Sprintf("%T at %d: the pin kept the callback frame (%s), and the reporting pass left it unchecked (%s)", f, f.Pos(), v.state, finalState(f)))
		}
	}
	return out
}

// refusedCallFrames is the callback frames of a call that class G refuses,
// and the frames inside them: the call names, outside the frame (in its
// callee or another argument), a function with the class G S108 at its
// declaration, which the walk resolves. In the reporting pass every
// reference to a refused member is invalid, so such a call checks none of
// its frames (D3).
func refusedCallFrames(c *checker, w *refWalker, root syntax.Node) map[syntax.Node]bool {
	out := map[syntax.Node]bool{}
	frames := map[syntax.Node]bool{}
	for _, f := range w.cbFrames {
		frames[f] = true
	}
	syntax.Inspect(root, func(n syntax.Node) bool {
		x, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		var refs []syntax.Pos
		syntax.Inspect(x, func(m syntax.Node) bool {
			id, ok := m.(*syntax.Ident)
			if !ok {
				return true
			}
			if fn, ok := w.idents[id].(*Func); ok && fn.Decl != nil && groupRefusedAt(c.diags, int(fn.Decl.Name.Pos())) {
				refs = append(refs, id.Pos())
			}
			return true
		})
		var own []syntax.Node
		for _, a := range x.Args {
			if frames[a] {
				own = append(own, a)
			}
		}
		if x.Trailing != nil && frames[x.Trailing] {
			own = append(own, x.Trailing)
		}
		for _, f := range own {
			for _, p := range refs {
				if p < f.Pos() || p >= f.End() {
					out[f] = true
				}
			}
		}
		return true
	})
	for _, f := range w.cbFrames {
		for g := range out {
			if f.Pos() >= g.Pos() && f.End() <= g.End() {
				out[f] = true
			}
		}
	}
	return out
}

func groupRefusedAt(diags []Diagnostic, off int) bool {
	for _, d := range diags {
		if d.Offset == off && strings.Contains(d.Message, "inside its own recursive group") {
			return true
		}
	}
	return false
}

func diagnosedAt(diags []Diagnostic, off int) bool {
	for _, d := range diags {
		if d.Offset == off {
			return true
		}
	}
	return false
}

// PermuteDecls returns src with its top-level declarations after the
// imports in a random order (seed), each on its own line, and a function
// that maps an offset of either source to its declaration's index and the
// offset inside it (-1 and the offset itself outside every declaration).
// ok is false when src does not parse or has fewer than two declarations
// to permute.
func PermuteDecls(src string, seed uint64) (out string, origKey, permKey func(int) (int, int), ok bool) {
	return permuteDecls(src, seed, nil)
}

// PermuteContexts is PermuteDecls for the context declarations alone: they trade
// places among themselves, and every other declaration keeps its place.
func PermuteContexts(src string, seed uint64) (out string, origKey, permKey func(int) (int, int), ok bool) {
	return permuteDecls(src, seed, func(d syntax.Decl) bool {
		_, ok := d.(*syntax.ContextDecl)
		return ok
	})
}

// permuteDecls permutes the declarations that moves selects (every one
// when moves is nil) among their own places.
func permuteDecls(src string, seed uint64, moves func(syntax.Decl) bool) (out string, origKey, permKey func(int) (int, int), ok bool) {
	file, err := syntax.Parse(src)
	if err != nil {
		return "", nil, nil, false
	}
	var decls []syntax.Decl
	for _, d := range file.Decls {
		if _, imp := d.(*syntax.ImportDecl); imp {
			continue
		}
		if syntax.IsDerived(d) {
			// A refinement's derived declarations have no source of their
			// own: they move with the type's text.
			continue
		}
		decls = append(decls, d)
	}
	if len(decls) < 2 {
		return "", nil, nil, false
	}
	type span struct{ start, end int }
	orig := make([]span, len(decls))
	for i, d := range decls {
		orig[i] = span{int(d.Pos()), int(d.End())}
		// A function moves with its doc comment, which may hold a line
		// the checker reads (`// ergo:aswritten`; AW-ERGO).
		if fd, ok := d.(*syntax.FuncDecl); ok && fd.Doc != nil && int(fd.Doc.Pos()) < orig[i].start {
			orig[i].start = int(fd.Doc.Pos())
		}
		if orig[i].start < 0 || orig[i].end > len(src) || orig[i].start >= orig[i].end {
			return "", nil, nil, false
		}
	}
	text := func(s span) string { return src[s.start:s.end] }
	header := src[:orig[0].start]
	order := rand.New(rand.NewPCG(seed, seed^0x0de5)).Perm(len(decls))
	if moves != nil {
		var slots []int
		for i, d := range decls {
			if moves(d) {
				slots = append(slots, i)
			}
		}
		if len(slots) < 2 {
			return "", nil, nil, false
		}
		order = make([]int, len(decls))
		for i := range order {
			order[i] = i
		}
		for i, j := range rand.New(rand.NewPCG(seed, seed^0x0de5)).Perm(len(slots)) {
			order[slots[i]] = slots[j]
		}
	}
	var b strings.Builder
	b.WriteString(header)
	perm := make([]span, len(decls))
	for _, i := range order {
		b.WriteString("\n")
		start := b.Len()
		b.WriteString(text(orig[i]))
		perm[i] = span{start, b.Len()}
	}
	b.WriteString("\n")
	key := func(spans []span) func(int) (int, int) {
		return func(off int) (int, int) {
			for i, s := range spans {
				if off >= s.start && off < s.end {
					return i, off - s.start
				}
			}
			return -1, off
		}
	}
	return b.String(), key(orig), key(perm), true
}

// OrderProblems checks src and permutations of its top-level declarations
// (seeds 1…n) and reports every permutation whose diagnostics, mapped back
// to their declarations, differ from the original's (round 16: a verdict
// does not depend on declaration order). An initialization cycle is
// reported at its first var in source order (Go's rule), so it is compared
// by its code and its sorted vars, not its position. An instantiation cycle
// is compared by count, and a source with a duplicate declaration by its
// verdict and duplicates (duplicatesOf).
func OrderProblems(src string, n int) []string {
	return orderProblems(src, n, PermuteDecls, func(s string) []Diagnostic { _, d := CheckSource(s); return d })
}

// orderProblems is OrderProblems for one permutation family and one way
// of checking.
func orderProblems(src string, n int, permute func(string, uint64) (string, func(int) (int, int), func(int) (int, int), bool), check func(string) []Diagnostic) []string {
	base := check(src)
	var out []string
	for seed := uint64(1); seed <= uint64(n); seed++ {
		permuted, origKey, permKey, ok := permute(src, seed)
		if !ok {
			return nil
		}
		diags := check(permuted)
		want, have := orderKeys(base, src, origKey), orderKeys(diags, permuted, permKey)
		if hasDuplicate(base) {
			// The kept declaration depends on the order: compare the verdict
			// and the duplicates only.
			want, have = duplicatesOf(want, len(base) > 0), duplicatesOf(have, len(diags) > 0)
		}
		if strings.Join(want, "\n") != strings.Join(have, "\n") {
			out = append(out, fmt.Sprintf("seed %d: diagnostics differ\noriginal: %v\npermuted: %v\n%s", seed, want, have, permuted))
		}
	}
	return out
}

func hasDuplicate(diags []Diagnostic) bool {
	for _, d := range diags {
		if _, ok := duplicateName(d.Message); ok {
			return true
		}
	}
	return false
}

// duplicatesOf keeps the verdict and the names of the duplicate package
// declarations, once each. A duplicate method is left out: whether its
// receiver names a type depends on which declaration is kept.
func duplicatesOf(keys []string, rejected bool) []string {
	out := []string{fmt.Sprintf("rejected %v", rejected)}
	seen := map[string]bool{}
	for _, k := range keys {
		_, name, ok := strings.Cut(k, " duplicate ")
		if !ok || strings.Contains(name, ".") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// duplicateName returns the name of a package-level duplicate declaration
// diagnostic. Go reports the later declaration, and the earlier one is the
// declaration the package keeps, so its position, and what follows from
// the kept declaration, depend on the order by definition.
func duplicateName(msg string) (string, bool) {
	// A duplicate function names the first-parameter rule after the fact
	// (K4; types.md, Methods 3).
	msg, _, _ = strings.Cut(msg, "; functions share a name only when")
	for _, suffix := range []string{" is already declared in this package", " is already declared as a type in this package"} {
		if name, ok := strings.CutSuffix(msg, suffix); ok {
			return name, true
		}
	}
	for _, prefix := range []string{"context ", "method ", "test ", "law "} {
		if rest, ok := strings.CutPrefix(msg, prefix); ok {
			if name, ok := strings.CutSuffix(rest, " is declared twice"); ok && (prefix != "method " || strings.Contains(name, ".")) {
				return name, true
			}
			// A top-level law and a test share one namespace (law-top):
			// whichever comes second in source order is reported.
			for _, other := range []string{"test ", "law "} {
				if name, kept, ok := strings.Cut(rest, " is named like "+other); ok && prefix != other && name == kept {
					return name, true
				}
			}
		}
	}
	return "", false
}

// duplicateKey is duplicateName for a diagnostic of the file f. A member
// law's name is in its type's own namespace (types.md, Laws 2), and its
// duplicate message is the one a top-level law's duplicate has, so the
// name is keyed by its owner: "T.X". A member law of a type refused as a
// duplicate is not checked (decl.go collect), so which of the two types
// reports it depends on the order, as for a duplicate method of a
// receiver; duplicatesOf leaves both out (fuzz-found-524f2c0c838cd56a).
func duplicateKey(d Diagnostic, f *syntax.File) (string, bool) {
	name, ok := duplicateName(d.Message)
	if !ok || !strings.HasPrefix(d.Message, "law ") {
		return name, ok
	}
	if owner := memberLawOwner(f, d.Offset); owner != "" {
		return owner + "." + name, true
	}
	return name, true
}

// memberLawOwner returns the name of the type whose member law's name
// starts at off in f, or "" (a top-level law, or no parsed file).
func memberLawOwner(f *syntax.File, off int) string {
	if f == nil {
		return ""
	}
	for _, d := range f.Decls {
		td, ok := d.(*syntax.TypeDecl)
		if !ok {
			continue
		}
		it, ok := td.Spec.(*syntax.InterfaceType)
		if !ok {
			continue
		}
		for _, l := range it.Laws {
			if int(l.Name.Pos()) == off {
				return td.Name.Name
			}
		}
	}
	return ""
}

func orderKeys(diags []Diagnostic, src string, key func(int) (int, int)) []string {
	var out []string
	f, _ := syntax.Parse(src)
	for _, d := range diags {
		if d.Code == CodeSyntax {
			continue
		}
		if name, ok := duplicateKey(d, f); ok {
			out = append(out, fmt.Sprintf("%s duplicate %s", d.Code, name))
			continue
		}
		if i := strings.Index(d.Message, "refers to itself through "); i >= 0 {
			names := strings.Split(strings.TrimSuffix(d.Message[i+len("refers to itself through "):], " (Go's initialization order)"), ", ")
			sort.Strings(names)
			out = append(out, fmt.Sprintf("%s initialization cycle %s", d.Code, strings.Join(names, ",")))
			continue
		}
		if strings.HasPrefix(d.Message, "instantiation cycle: ") {
			// One diagnostic per cycle, at the edge where the walk of the
			// instantiation graph closes it, which follows the order (as in
			// go/types): compared by count.
			out = append(out, d.Code+" instantiation cycle")
			continue
		}
		decl, rel := key(d.Offset)
		out = append(out, fmt.Sprintf("%d+%d %s %s", decl, rel, d.Code, mapUsePosition(d.Message, src, key)))
	}
	sort.Strings(out)
	return out
}

// usePosition is the value use a class G S108 names (rows.go reportGroup),
// the declaration R22's repair names (resource.go,
// resourceIntoCrossingText: "add ..Closer to T (L:C)" in a one-file package),
// or the hand-off an S108 use after it names (ownership.go useRoot,
// mappedtext.go: "handed off at L:C (how)"), which moves with its declaration.
var usePosition = regexp.MustCompile(`(?: at (\d+):(\d+) inside its own recursive group; |; add \.\.Closer to \w+ \((\d+):(\d+)\)$| handed off at (\d+):(\d+) \()`)

// mapUsePosition maps the line:column of a class G value use in msg to its
// declaration and offset, as the diagnostic's own position.
func mapUsePosition(msg, src string, key func(int) (int, int)) string {
	m := usePosition.FindStringSubmatchIndex(msg)
	if m == nil {
		return msg
	}
	// The R22 form's groups are the second pair, the hand-off's the third.
	for m[2] < 0 {
		m = append(m[:2:2], m[6:]...)
	}
	line, _ := strconv.Atoi(msg[m[2]:m[3]])
	col, _ := strconv.Atoi(msg[m[4]:m[5]])
	off := 0
	for range line - 1 {
		nl := strings.IndexByte(src[off:], '\n')
		if nl < 0 {
			break
		}
		off += nl + 1
	}
	decl, rel := key(off + col - 1)
	return msg[:m[2]] + fmt.Sprintf("%d+%d", decl, rel) + msg[m[5]:]
}
