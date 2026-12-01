package check

import "strings"

// updatesHolds checks an updates function `func F(p mut X, a A) updates
// G` (grammar.md, Declarations 19) against G before its body, the
// decoder's `*p = (*p).G(a)` (syntax/updates.go), is checked: G is a
// function on X that X's dot call reaches and that takes X by value; its
// parameters after the first are F's, its one result is X, and it fails
// and needs nothing. It reports the first rule G breaks at G and returns
// false, and the body is then not checked, so the refusal is the one
// diagnostic.
func (c *checker) updatesHolds(f *Func) bool {
	d := f.Decl
	g := d.Updates
	if f.Sig == nil || len(f.Sig.Params) == 0 {
		return false
	}
	p, ok := f.Sig.Params[0].Type.(*Pointer)
	if !ok {
		return false // the parser refused it (updatesShape)
	}
	x := p.Elem
	if isInvalid(x) {
		return false
	}
	fn := c.builtinFunc(x, g.Name)
	if fn == nil {
		fn = c.coreClaimFunc(x, g.Name)
	}
	if fn == nil {
		if _, m := c.methodOf(x, g.Name); m != nil && m.owner != nil {
			fn = m
		}
	}
	if fn == nil {
		c.errorf(g, CodeUnknown, "%s updates with %s, and %s has no function %s (grammar.md, Declarations 19)", f.Name, g.Name, c.localTypeText(x), g.Name)
		return false
	}
	if fn.Ptr {
		c.errorf(g, CodeType, "%s takes mut %s and writes it itself: an updates function names a function that returns the new value (grammar.md, Declarations 19)", g.Name, c.localTypeText(x))
		return false
	}
	sig := c.selfSig(x, fn)
	if sig.Fallible || !sig.Errors.Empty() || !sig.Uses.Empty() {
		c.errorf(g, CodeType, "%s updates with %s, which fails or needs a capability: an updates function writes its place only with a value that comes for sure; write its body (grammar.md, Declarations 19)", f.Name, g.Name)
		return false
	}
	if len(sig.TParams) == 0 {
		rest := f.Sig.Params[1:]
		same := len(rest) == len(sig.Params)
		for i := 0; same && i < len(rest); i++ {
			same = c.identical(rest[i].Type, sig.Params[i].Type)
		}
		if !same {
			c.errorf(g, CodeType, "%s updates with %s, whose parameters after the first are (%s), and %s's are (%s) (grammar.md, Declarations 19)", f.Name, g.Name, c.paramTypes(sig.Params), f.Name, c.paramTypes(rest))
			return false
		}
	}
	if len(sig.Results) != 1 || !c.identical(sig.Results[0], x) {
		c.errorf(g, CodeType, "%s updates with %s, whose result is %s, not the %s it updates (grammar.md, Declarations 19)", f.Name, g.Name, c.resultsText(sig.Results), c.localTypeText(x))
		return false
	}
	return true
}

// paramTypes is the types of ps, as a parameter list writes them.
func (c *checker) paramTypes(ps []*Var) string {
	var out []string
	for _, v := range ps {
		out = append(out, c.localTypeText(v.Type))
	}
	return strings.Join(out, ", ")
}

// resultsText is rs as a signature writes its results: nothing, one
// type, or a parenthesised list.
func (c *checker) resultsText(rs []Type) string {
	switch len(rs) {
	case 0:
		return "nothing"
	case 1:
		return c.localTypeText(rs[0])
	}
	var out []string
	for _, t := range rs {
		out = append(out, c.localTypeText(t))
	}
	return "(" + strings.Join(out, ", ") + ")"
}
