package compiler

// Laws prototype (spike #125, branch wf10/spike-laws-proto; never merged).
//
// A contract groups named entries with laws. A satisfaction binds the
// entries for one subject. Each (satisfaction, law) pair elaborates into an
// ordinary checked function, so the ordinary checker checks the law body and
// the ordinary emitters lower it. Nothing roots a law function in a build or
// a library, so laws are erased from ef build output by reachability; only
// ef test roots them.
//
// Evidence types (`evidence SortedBy<S> by Order.compare`) are written in
// parameter and result positions as `SortedBy<Carrier, index>`. The parser
// gives the checker the carrier type, so emission is byte-identical to the
// program written with carriers, and records the evidence annotation for the
// evidence pass (checkEvidence) that runs after checking.

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
)

// Contract is a `contract Name<T, ...> { entry: type; law ... }` declaration.
type Contract struct {
	Name    string
	Span    Span
	Params  []string
	Entries []ContractEntry
	Laws    []*LawDecl
}

// ContractEntry is a named entry a satisfaction must bind.
type ContractEntry struct {
	Name string
	Type string
	Span Span
}

// LawDecl is one law of a contract: its token range is reparsed once per
// satisfaction with the contract parameters and entries substituted.
type LawDecl struct {
	Name   string
	Span   Span
	Effect bool
	start  int
	end    int
	header int // token index of the law name
	close  int // token index of the closing parenthesis of the parameters
}

// Satisfaction is `Subject satisfies Contract<Args> cases N { entry = value; trusted law: "why"; unresolved law: "why" }`.
type Satisfaction struct {
	Subject      string
	SubjectSpan  Span
	Contract     string
	ContractSpan Span
	Args         []string
	args         [][]token
	Bindings     map[string]string
	bindings     map[string][]token
	bindingSpans map[string]Span
	order        []string
	Cases        int
	HasCases     bool
	Trusted      map[string]string
	Unresolved   map[string]string
	Span         Span
	Instances    []*LawInstance
}

// LawInstance is one law of one satisfaction and its elaborated function.
type LawInstance struct {
	Contract     *Contract
	Satisfaction *Satisfaction
	Law          *LawDecl
	Function     *Function
	// Status is the static discharge category: "run" (to be tested),
	// "trusted" or "unresolved". Running a law turns "run" into "tested" or
	// "refuted" in its receipt.
	Status    string
	Justifier string
}

// ID is the stable law identity used in receipts and seeds.
func (l *LawInstance) ID() string {
	return l.Contract.Name + "." + l.Law.Name + "@" + l.Satisfaction.Subject
}

// EvidenceDecl is `evidence Name<S> by Contract.entry`.
type EvidenceDecl struct {
	Name     string
	Span     Span
	Contract string
	Entry    string
}

// EvidenceRef is an evidence type occurrence `Name<Carrier, index>`.
type EvidenceRef struct {
	Name      string
	Carrier   string
	Index     string
	Span      Span
	IndexSpan Span
}

func (e *EvidenceRef) String() string {
	return e.Name + "<" + e.Carrier + ", " + e.Index + ">"
}

func (e *EvidenceRef) same(o *EvidenceRef) bool {
	return e != nil && o != nil && e.Name == o.Name && strings.ReplaceAll(e.Carrier, " ", "") == strings.ReplaceAll(o.Carrier, " ", "") && e.Index == o.Index
}

func prescanEvidence(tokens []token) map[string]bool {
	out := map[string]bool{}
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i].text == "evidence" && tokens[i+1].kind == "name" && (i == 0 || tokens[i-1].text != ".") {
			out[tokens[i+1].text] = true
		}
	}
	return out
}

// evidenceAhead reports an evidence type occurrence at the cursor.
func (p *parser) evidenceAhead() bool {
	return p.evidence[p.peek().text] && p.at+1 < len(p.tokens) && p.tokens[p.at+1].text == "<"
}

// evidenceType parses `Name<Carrier, index>` and returns the carrier type.
func (p *parser) evidenceType() (string, Span, *EvidenceRef) {
	name := p.take()
	p.expectGenericOpen()
	carrier, carrierSpan := p.typeAnnotation()
	p.expect(",")
	index := p.take()
	if index.kind != "name" {
		p.fail(index, "evidence index must name a declaration; a closure or callable value has no declaration identity and mints no evidence")
	}
	p.expectGenericClose()
	return carrier, carrierSpan, &EvidenceRef{Name: name.text, Carrier: carrier, Index: index.text, Span: name.span, IndexSpan: index.span}
}

// skipBalanced consumes a balanced (), {} or <> group starting at the cursor.
func (p *parser) skipBalanced(open, close string) {
	p.expect(open)
	depth := 1
	for depth > 0 {
		t := p.take()
		if t.kind == "eof" {
			p.fail(t, "unterminated "+open)
		}
		switch t.text {
		case open:
			depth++
		case close:
			depth--
		}
	}
}

func (p *parser) contractDeclaration() *Contract {
	p.expect("contract")
	name := p.name()
	c := &Contract{Name: name.text, Span: name.span}
	if p.acceptGenericOpen() {
		for {
			c.Params = append(c.Params, p.name().text)
			if p.acceptGenericClose() {
				break
			}
			p.expect(",")
		}
	}
	p.expect("{")
	for !p.accept("}") {
		start := p.at
		if p.peek().text == "law" || (p.peek().text == "effect" && p.at+1 < len(p.tokens) && p.tokens[p.at+1].text == "law") {
			law := &LawDecl{start: start}
			law.Effect = p.accept("effect")
			p.expect("law")
			law.header = p.at
			lawName := p.name()
			law.Name, law.Span = lawName.text, lawName.span
			p.skipBalanced("(", ")")
			law.close = p.at - 1
			if p.accept("raises") {
				p.at--
				p.take()
				p.skipBalanced("{", "}")
			}
			if p.accept("uses") {
				p.at--
				p.take()
				p.skipBalanced("{", "}")
			}
			p.skipBalanced("{", "}")
			law.end = p.at
			for _, existing := range c.Laws {
				if existing.Name == law.Name {
					p.fail(lawName, "duplicate law "+law.Name)
				}
			}
			c.Laws = append(c.Laws, law)
		} else {
			entry := p.name()
			p.expect(":")
			typ := p.skipType()
			c.Entries = append(c.Entries, ContractEntry{Name: entry.text, Type: typ, Span: entry.span})
		}
		p.accept(";")
		p.accept(",")
	}
	return c
}

func (p *parser) satisfactionDeclaration() *Satisfaction {
	subject := p.name()
	p.expect("satisfies")
	contract := p.name()
	s := &Satisfaction{Subject: subject.text, SubjectSpan: subject.span, Contract: contract.text, ContractSpan: contract.span, Bindings: map[string]string{}, bindings: map[string][]token{}, bindingSpans: map[string]Span{}, Trusted: map[string]string{}, Unresolved: map[string]string{}, Span: subject.span}
	if p.acceptGenericOpen() {
		for {
			start := p.at
			typ, _ := p.typeAnnotation()
			s.Args = append(s.Args, typ)
			s.args = append(s.args, append([]token(nil), p.tokens[start:p.at]...))
			if p.acceptGenericClose() {
				break
			}
			p.expect(",")
		}
	}
	if p.accept("cases") {
		count := p.take()
		n, err := strconv.Atoi(count.text)
		if count.kind != "integer" || err != nil || n < 1 || n > 100000 {
			p.fail(count, "cases takes an integer budget from 1 to 100000")
		}
		s.Cases, s.HasCases = n, true
	}
	p.expect("{")
	for !p.accept("}") {
		head := p.peek()
		if head.text == "trusted" || head.text == "unresolved" {
			p.take()
			law := p.name()
			p.expect(":")
			reason := p.take()
			var text string
			if reason.kind != "string" || json.Unmarshal([]byte(reason.text), &text) != nil || strings.TrimSpace(text) == "" {
				p.fail(reason, head.text+" "+law.text+" needs a justifier string naming why")
			}
			if head.text == "trusted" {
				s.Trusted[law.text] = text
			} else {
				s.Unresolved[law.text] = text
			}
		} else {
			entry := p.name()
			p.expect("=")
			start := p.at
			value := p.expr(0)
			if _, dup := s.bindings[entry.text]; dup {
				p.fail(entry, "duplicate binding "+entry.text)
			}
			s.bindings[entry.text] = append([]token(nil), p.tokens[start:p.at]...)
			s.bindingSpans[entry.text] = entry.span
			text := ""
			for _, t := range p.tokens[start:p.at] {
				text += t.text
			}
			s.Bindings[entry.text] = text
			s.order = append(s.order, entry.text)
			_ = value
		}
		p.accept(";")
		p.accept(",")
	}
	return s
}

func (p *parser) evidenceDeclaration() *EvidenceDecl {
	p.expect("evidence")
	name := p.name()
	e := &EvidenceDecl{Name: name.text, Span: name.span}
	p.expectGenericOpen()
	p.name()
	p.expectGenericClose()
	p.expect("by")
	e.Contract = p.name().text
	p.expect(".")
	e.Entry = p.name().text
	return e
}

func lawIdent(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
		} else {
			out.WriteByte('_')
		}
	}
	return out.String()
}

// elaborateLaws reparses each contract law once per satisfaction, with the
// contract's type parameters and entries substituted by the satisfaction's
// arguments and bindings, into an ordinary function. The prototype checks a
// law per satisfaction (user generic functions are refused on main, EF127);
// production checks the law once against the contract's entry signatures.
func (p *parser) elaborateLaws(program *Program) {
	contracts := map[string]*Contract{}
	for _, c := range program.Contracts {
		if contracts[c.Name] != nil {
			p.failSpan(c.Span, "duplicate contract "+c.Name)
		}
		contracts[c.Name] = c
	}
	seen := map[string]bool{}
	for _, s := range program.Satisfactions {
		c := contracts[s.Contract]
		if c == nil {
			p.failSpan(s.ContractSpan, "unknown contract "+s.Contract)
		}
		key := s.Subject + " " + s.Contract
		if seen[key] {
			p.failSpan(s.SubjectSpan, s.Subject+" already satisfies "+s.Contract)
		}
		seen[key] = true
		if len(s.args) != len(c.Params) {
			p.failSpan(s.ContractSpan, fmt.Sprintf("%s takes %d type arguments, got %d", c.Name, len(c.Params), len(s.args)))
		}
		subst := map[string][]token{}
		for i, param := range c.Params {
			subst[param] = s.args[i]
		}
		for _, entry := range c.Entries {
			value, ok := s.bindings[entry.Name]
			if !ok {
				p.failSpan(s.SubjectSpan, s.Subject+" satisfies "+c.Name+" without binding entry "+entry.Name)
			}
			subst[entry.Name] = value
		}
		for _, name := range s.order {
			found := false
			for _, entry := range c.Entries {
				found = found || entry.Name == name
			}
			if !found {
				p.failSpan(s.bindingSpans[name], c.Name+" has no entry "+name)
			}
		}
		for _, marks := range []map[string]string{s.Trusted, s.Unresolved} {
			for name := range marks {
				found := false
				for _, law := range c.Laws {
					found = found || law.Name == name
				}
				if !found {
					p.failSpan(s.SubjectSpan, c.Name+" has no law "+name)
				}
				if s.Trusted[name] != "" && s.Unresolved[name] != "" {
					p.failSpan(s.SubjectSpan, "law "+name+" cannot be both trusted and unresolved")
				}
			}
		}
		for _, law := range c.Laws {
			instance := &LawInstance{Contract: c, Satisfaction: s, Law: law, Status: "run"}
			if reason, ok := s.Trusted[law.Name]; ok {
				instance.Status, instance.Justifier = "trusted", reason
			} else if reason, ok := s.Unresolved[law.Name]; ok {
				instance.Status, instance.Justifier = "unresolved", reason
			} else if !s.HasCases {
				instance.Status, instance.Justifier = "unresolved", "no case budget: add `cases N` to the satisfaction"
			}
			name := "law__" + lawIdent(c.Name) + "__" + lawIdent(s.Subject) + "__" + law.Name
			var toks []token
			for i := law.start; i < law.end; i++ {
				t := p.tokens[i]
				switch {
				case t.text == "law" && i < law.header:
					toks = append(toks, token{kind: "name", text: "fn", span: t.span})
					continue
				case i == law.header:
					toks = append(toks, token{kind: "name", text: name, span: t.span})
					continue
				}
				if replacement, ok := subst[t.text]; ok && t.kind == "name" && (i == 0 || p.tokens[i-1].text != ".") {
					for _, r := range replacement {
						r.span = t.span
						toks = append(toks, r)
					}
				} else {
					toks = append(toks, t)
				}
				if i == law.close {
					toks = append(toks, token{kind: "operator", text: "->", span: t.span}, token{kind: "name", text: "bool", span: t.span})
				}
			}
			toks = append(toks, token{kind: "eof", span: p.tokens[law.end-1].span})
			sub := &parser{tokens: toks, types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints}
			f := sub.function(true)
			f.Law = instance
			instance.Function = f
			s.Instances = append(s.Instances, instance)
			program.Functions = append(program.Functions, f)
			program.LawInstances = append(program.LawInstances, instance)
		}
	}
}

// lawSeed derives a law's seed from the root seed and its identity, so
// adding a law never changes the cases another law sees.
func lawSeed(root uint32, id string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strconv.FormatUint(uint64(root), 10) + "/" + id))
	return h.Sum32()
}

// checkEvidence enforces the evidence rules on checked functions:
//   - a mint names an evidence declaration whose index is a declaration bound
//     to the declared contract entry by a satisfaction with no unresolved law;
//   - an evidence-typed parameter or result receives exactly that evidence:
//     a mint, an evidence-typed parameter or local, or a call returning it;
//   - evidence flows into a carrier position freely (forgetting is safe).
func (c *checker) checkEvidence() {
	program := c.program
	decls := map[string]*EvidenceDecl{}
	for _, d := range program.EvidenceDecls {
		decls[d.Name] = d
	}
	check := func(ref *EvidenceRef) {
		if ref == nil {
			return
		}
		if decls[ref.Name] == nil {
			c.diagnostic("EF180", "unknown evidence "+ref.Name, ref.Span)
		}
	}
	for _, f := range program.Functions {
		for _, param := range f.Params {
			check(param.Evidence)
		}
		check(f.ReturnEvidence)
	}
	for expr, ref := range program.Mints {
		check(ref)
		decl := decls[ref.Name]
		if decl == nil {
			continue
		}
		if reason := c.mintAuthority(decl, ref); reason != "" {
			c.diagnostic("EF181", "cannot mint "+ref.String()+": "+reason, ref.IndexSpan)
		}
		if expr.Type.Success != "" && strings.ReplaceAll(expr.Type.Success, " ", "") != strings.ReplaceAll(ref.Carrier, " ", "") {
			c.diagnostic("EF182", "mint of "+ref.String()+" wraps "+expr.Type.Success+", not its carrier "+ref.Carrier, expr.Span)
		}
	}
	for _, f := range program.Functions {
		if f.Body == nil {
			continue
		}
		w := evidenceWalker{c: c, f: f, locals: map[string]*EvidenceRef{}}
		for _, param := range f.Params {
			if param.Evidence != nil {
				w.locals[param.Name] = param.Evidence
			}
		}
		result := w.block(f.Body)
		if f.ReturnEvidence != nil && !f.ReturnEvidence.same(result) {
			got := "the carrier " + f.ReturnEvidence.Carrier + " with no evidence"
			if result != nil {
				got = result.String()
			}
			span := f.ReturnSpan
			if last := lastValue(f.Body); last != nil {
				span = last.Span
			}
			c.diagnostic("EF183", f.Name+" returns "+f.ReturnEvidence.String()+", but its result is "+got, span)
		}
	}
}

// mintAuthority returns why a mint is refused, or "".
func (c *checker) mintAuthority(decl *EvidenceDecl, ref *EvidenceRef) string {
	if c.functions[ref.Index] == nil {
		return ref.Index + " is not a function declaration; only a declaration bound through a satisfied contract mints evidence"
	}
	for _, s := range c.program.Satisfactions {
		if s.Contract != decl.Contract || s.Bindings[decl.Entry] != ref.Index {
			continue
		}
		for _, instance := range s.Instances {
			if instance.Status == "unresolved" {
				return s.Subject + " satisfies " + s.Contract + " with law " + instance.Law.Name + " unresolved (" + instance.Justifier + "); evidence cannot rest on an unresolved law"
			}
		}
		return ""
	}
	return ref.Index + " is not bound to " + decl.Contract + "." + decl.Entry + " by any satisfaction; a bare function, a …By closure and a callable parameter mint nothing"
}

func lastValue(b *Block) *Expr {
	if b == nil || len(b.Statements) == 0 {
		return nil
	}
	return b.Statements[len(b.Statements)-1].Value
}

type evidenceWalker struct {
	c      *checker
	f      *Function
	locals map[string]*EvidenceRef
}

// block walks a block and returns the evidence of its result.
func (w *evidenceWalker) block(b *Block) *EvidenceRef {
	if b == nil {
		return nil
	}
	var result *EvidenceRef
	for i, s := range b.Statements {
		ev := w.expr(s.Value)
		w.expr(s.Payload)
		if s.Kind == "let" {
			if ev != nil {
				w.locals[s.Name] = ev
			} else {
				delete(w.locals, s.Name)
			}
		}
		if i == len(b.Statements)-1 && s.Kind == "expr" {
			result = ev
		}
	}
	return result
}

// expr checks evidence-typed call arguments under e and returns e's evidence.
func (w *evidenceWalker) expr(e *Expr) *EvidenceRef {
	if e == nil {
		return nil
	}
	var result *EvidenceRef
	if ref := w.c.program.Mints[e]; ref != nil {
		result = ref
	}
	switch e.Kind {
	case "if":
		w.expr(e.Left)
		a, b := w.block(e.Then), w.block(e.Else)
		if a.same(b) && result == nil {
			result = a
		}
		return result
	case "match":
		for _, arg := range e.Args {
			w.expr(arg)
		}
		var common *EvidenceRef
		for i, arm := range e.Arms {
			ev := w.block(arm.Body)
			if i == 0 {
				common = ev
			} else if !common.same(ev) {
				common = nil
			}
		}
		if result == nil {
			result = common
		}
		return result
	case "name":
		if result == nil && e.binding != nil {
			result = w.locals[e.Name]
		} else if result == nil {
			result = w.locals[e.Name]
		}
	}
	args := e.Args
	if len(e.BoundArguments) > 0 {
		args = e.BoundArguments
	}
	for _, child := range collectChildren(e) {
		isArg := false
		for _, a := range args {
			isArg = isArg || a == child
		}
		if !isArg || e.Kind != "call" {
			w.expr(child)
		}
	}
	if e.Kind == "call" && e.ResolvedFunction != nil {
		callee := e.ResolvedFunction
		for i, arg := range args {
			ev := w.expr(arg)
			param := i
			if len(e.BoundArguments) == 0 && i < len(e.ArgumentParameters) && e.ArgumentParameters != nil {
				param = e.ArgumentParameters[i]
			}
			if param < len(callee.Params) && callee.Params[param].Evidence != nil {
				want := callee.Params[param].Evidence
				if !want.same(ev) {
					got := "the carrier " + want.Carrier + " with no evidence"
					if ev != nil {
						got = ev.String()
					}
					w.c.diagnostic("EF184", callee.Name+" requires "+want.String()+" for "+callee.Params[param].Name+", but the argument is "+got, arg.Span)
				}
			}
		}
		if result == nil && callee.ReturnEvidence != nil {
			result = callee.ReturnEvidence
		}
	} else if e.Kind == "call" {
		for _, arg := range args {
			w.expr(arg)
		}
	}
	return result
}

func collectChildren(e *Expr) []*Expr {
	var out []*Expr
	forEachExprChild(e, func(child *Expr) { out = append(out, child) })
	return out
}

// skipType consumes a contract entry type without registering it: entry
// types mention contract parameters, which only satisfactions bind.
func (p *parser) skipType() string {
	start := p.at
	if p.accept("fn") {
		p.skipBalanced("(", ")")
		p.expect("->")
		p.skipType()
	} else {
		p.name()
		for p.accept(".") {
			p.name()
		}
		if p.peek().text == "<" {
			p.skipBalanced("<", ">")
		}
	}
	text := ""
	for _, t := range p.tokens[start:p.at] {
		text += t.text
	}
	return text
}
