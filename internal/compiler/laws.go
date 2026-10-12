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
	"maps"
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
	// typeStart and typeEnd are the entry type's token range; a satisfaction
	// substitutes the contract's type parameters into it (EF177).
	typeStart int
	typeEnd   int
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
	// Target binds the satisfaction to one target (`target go`): a runtime
	// provider such as GoRuntime exists only on its own target.
	Target string
	// entryTypes is each entry's type with the contract parameters
	// substituted, as source text without spaces.
	entryTypes map[string]string
	Span       Span
	Instances  []*LawInstance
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
	// entries is the law body's enclosing entry scope: each contract entry
	// and the declaration this satisfaction binds to it.
	entries map[string]lawEntryBinding
}

// ID is the law instance identity used in receipts: the logical law and
// the provider that discharges it.
func (l *LawInstance) ID() string {
	return l.Contract.Name + "." + l.Law.Name + "@" + l.Satisfaction.Subject
}

// LogicalID is the provider-independent law identity: the contract, its
// type arguments and the law. Seeds derive from it, so every provider of one
// logical law (two codecs for one type, GoRuntime and EffectRuntime, a
// userland provider) runs the same scenarios and their receipts compare.
func (l *LawInstance) LogicalID() string {
	id := l.Contract.Name
	if len(l.Satisfaction.Args) > 0 {
		args := []string{}
		for _, arg := range l.Satisfaction.Args {
			args = append(args, strings.ReplaceAll(arg, " ", ""))
		}
		id += "<" + strings.Join(args, ",") + ">"
	}
	return id + "." + l.Law.Name
}

// Provider is the subject that discharges the law.
func (l *LawInstance) Provider() string { return l.Satisfaction.Subject }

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
	// recipe marks a recipe whose success value is this evidence: the
	// result of calling an effect function declared to return evidence.
	// `run` turns it back into the evidence.
	recipe bool
}

func (e *EvidenceRef) String() string {
	text := e.Name + "<" + e.Carrier + ", " + e.Index + ">"
	if e.recipe {
		return "a recipe of " + text
	}
	return text
}

func (e *EvidenceRef) same(o *EvidenceRef) bool {
	return e != nil && o != nil && e.Name == o.Name && strings.ReplaceAll(e.Carrier, " ", "") == strings.ReplaceAll(o.Carrier, " ", "") && e.Index == o.Index && e.recipe == o.recipe
}

func (e *EvidenceRef) asRecipe() *EvidenceRef {
	out := *e
	out.recipe = true
	return &out
}

func (e *EvidenceRef) success() *EvidenceRef {
	out := *e
	out.recipe = false
	return &out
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
			typeStart := p.at
			typ := p.skipType()
			c.Entries = append(c.Entries, ContractEntry{Name: entry.text, Type: typ, Span: entry.span, typeStart: typeStart, typeEnd: p.at})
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
	if p.peek().text == "target" {
		p.take()
		target := p.name()
		if target.text != "go" && target.text != "js" {
			p.fail(target, "a satisfaction's target is go or js")
		}
		s.Target = target.text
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

// typeArgument is a contract type parameter read in a type position of a law
// body: the satisfaction's type argument, parsed as written at the
// satisfaction. The argument's tokens come from the satisfaction site, where
// the contract's parameters are not in scope, so it is parsed without them.
func (p *parser) typeArgument(param token, argument []token, start Span) (string, Span) {
	if next := p.peek().text; next == "." || next == "<" {
		p.fail(p.peek(), "contract type parameter "+param.text+" names a whole type; it takes no member or type arguments")
	}
	tokens := make([]token, 0, len(argument)+1)
	for _, t := range argument {
		t.span = param.span
		tokens = append(tokens, t)
	}
	tokens = append(tokens, token{kind: "eof", span: param.span})
	sub := &parser{tokens: tokens, types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints}
	text, _ := sub.typeAnnotation()
	occurrence := sub.lastType
	if occurrence == nil {
		occurrence = &typeSyntax{}
	}
	occurrence.Extent = p.extent(start)
	p.lastType = occurrence
	return text, occurrence.Extent
}

// lawEntryBinding is the declaration a satisfaction binds to one contract
// entry. A law body refers to the entry by the entry's name, and name
// resolution (resolveBindings) resolves that reference through the law's
// enclosing entry scope to this declaration, by binding, never by spelling.
type lawEntryBinding struct {
	Entry       string // Contract.entry
	Declaration string
}

// elaborateLaws parses each contract law once per satisfaction into an
// ordinary function. Nothing in the law body is rewritten:
//   - the contract's type parameters are bound in type positions only
//     (parser.typeParams), so a value, label or field spelled like one is
//     untouched;
//   - the contract's entries are binders of the law's enclosing scope
//     (LawInstance.entries), which resolveBindings resolves to the bound
//     declarations. A law parameter, local, pattern binder, label or named
//     argument spelled like a bound declaration cannot capture the entry, and
//     one spelled like an entry follows ordinary lexical scope.
//
// The prototype checks a law per satisfaction (user generic functions are
// refused on main, EF127); production checks the law once against the
// contract's entry signatures.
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
		typeParams := map[string][]token{}
		for i, param := range c.Params {
			typeParams[param] = s.args[i]
		}
		// An entry's type range was read by skipType, the type grammar, so
		// every name in it is in a type position.
		s.entryTypes = map[string]string{}
		for _, entry := range c.Entries {
			text := ""
			for i := entry.typeStart; i < entry.typeEnd; i++ {
				t := p.tokens[i]
				if argument, ok := typeParams[t.text]; ok && t.kind == "name" {
					for _, r := range argument {
						text += r.text
					}
				} else {
					text += t.text
				}
			}
			s.entryTypes[entry.Name] = text
		}
		entries := map[string]lawEntryBinding{}
		for _, entry := range c.Entries {
			value, ok := s.bindings[entry.Name]
			if !ok {
				p.failSpan(s.SubjectSpan, s.Subject+" satisfies "+c.Name+" without binding entry "+entry.Name)
			}
			if len(value) != 1 || value[0].kind != "name" {
				p.failSpan(s.bindingSpans[entry.Name], s.Subject+" satisfies "+c.Name+": entry "+entry.Name+" binds a declaration, named on its own; a law resolves the entry to that declaration's identity")
			}
			entries[entry.Name] = lawEntryBinding{Entry: c.Name + "." + entry.Name, Declaration: value[0].text}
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
			instance := &LawInstance{Contract: c, Satisfaction: s, Law: law, Status: "run", entries: entries}
			if reason, ok := s.Trusted[law.Name]; ok {
				instance.Status, instance.Justifier = "trusted", reason
			} else if reason, ok := s.Unresolved[law.Name]; ok {
				instance.Status, instance.Justifier = "unresolved", reason
			}
			name := "law__" + lawIdent(c.Name) + "__" + lawIdent(s.Subject) + "__" + law.Name
			// The law's own tokens, with only its header made a function
			// header: `law` becomes `fn`, the law name the elaborated name,
			// and the result `-> bool` follows the parameters.
			var toks []token
			for i := law.start; i < law.end; i++ {
				t := p.tokens[i]
				switch {
				case t.text == "law" && i < law.header:
					toks = append(toks, token{kind: "name", text: "fn", span: t.span})
				case i == law.header:
					toks = append(toks, token{kind: "name", text: name, span: t.span})
				default:
					toks = append(toks, t)
				}
				if i == law.close {
					toks = append(toks, token{kind: "operator", text: "->", span: t.span}, token{kind: "name", text: "bool", span: t.span})
				}
			}
			toks = append(toks, token{kind: "eof", span: p.tokens[law.end-1].span})
			sub := &parser{tokens: toks, types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints, typeParams: typeParams}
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
//   - an evidence index names the declaration bound at its site: a
//     parameter, local or pattern binder of the same spelling is not that
//     declaration, so it neither indexes a signature nor mints (EF181);
//   - a mint names an evidence declaration whose index is a declaration bound
//     to the declared contract entry by a satisfaction with no unresolved law,
//     and no law body mints (EF181);
//   - an evidence-typed parameter or result receives exactly that evidence:
//     a mint, an evidence-typed parameter or local (tracked by binder
//     identity, never by spelling), a call returning it, or `run` of a recipe
//     whose success value is evidence;
//   - every expression is walked, including `scope` bodies and match arms;
//   - a function that requires evidence is never used as a value: a function
//     type carries no evidence in its parameters, so the value would erase the
//     requirement (evidence is contravariant in parameter position) (EF189);
//   - a law is not a value: no function calls or passes a law (EF178);
//   - evidence flows into a carrier position freely (forgetting is safe).
func (c *checker) checkEvidence() {
	program := c.program
	decls := map[string]*EvidenceDecl{}
	for _, d := range program.EvidenceDecls {
		decls[d.Name] = d
	}
	check := func(f *Function, ref *EvidenceRef) {
		if ref == nil {
			return
		}
		if decls[ref.Name] == nil {
			c.diagnostic("EF180", "unknown evidence "+ref.Name, ref.Span)
		}
		for _, param := range f.Params {
			if param.Name == ref.Index {
				c.diagnostic("EF181", "evidence index "+ref.Index+" in the signature of "+f.Name+" resolves to its parameter "+param.Name+", not to the declaration "+ref.Index+"; an index names the declaration bound at its site, and a caller-supplied method indexes nothing", ref.IndexSpan)
				return
			}
		}
	}
	for _, f := range program.Functions {
		for _, param := range f.Params {
			check(f, param.Evidence)
		}
		check(f, f.ReturnEvidence)
	}
	visited := map[*Expr]bool{}
	for _, f := range program.Functions {
		if f.Body == nil {
			continue
		}
		w := evidenceWalker{c: c, f: f, decls: decls, visited: visited, ev: map[*localBinding]*EvidenceRef{}, scope: map[string]*localBinding{}}
		for i := range f.Params {
			param := &f.Params[i]
			w.scope[param.Name] = param.binding
			if param.Evidence != nil && param.binding != nil {
				w.ev[param.binding] = param.Evidence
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
	// Fail-safe: a mint the walker did not reach is refused, never admitted.
	for expr, ref := range program.Mints {
		if !visited[expr] {
			c.diagnostic("EF181", "cannot mint "+ref.String()+": the mint is outside a checked function body", ref.IndexSpan)
		}
	}
}

// mintAuthority returns why a mint is refused, or "".
func (c *checker) mintAuthority(decl *EvidenceDecl, ref *EvidenceRef) string {
	if c.functions[ref.Index] == nil {
		return ref.Index + " is not a function declaration; only a declaration bound through a satisfied contract mints evidence"
	}
	target := c.result.Target
	if found := c.satisfactionsFor(decl, ref, target); len(found) > 0 {
		for _, s := range found {
			for _, instance := range s.Instances {
				if instance.Status == "unresolved" {
					return s.Subject + " satisfies " + s.Contract + " with law " + instance.Law.Name + " unresolved (" + instance.Justifier + "); evidence cannot rest on an unresolved law, and it rests on every satisfaction that binds " + ref.Index + " to " + decl.Contract + "." + decl.Entry
				}
			}
		}
		return ""
	}
	for _, s := range c.program.Satisfactions {
		if s.Contract == decl.Contract && s.Bindings[decl.Entry] == ref.Index {
			return ref.Index + " is bound to " + decl.Contract + "." + decl.Entry + " only on " + s.Target + ", by " + s.Subject + " satisfies " + s.Contract + " target " + s.Target + "; on " + target + " no satisfaction binds it, its laws never run here, and it mints nothing"
		}
	}
	return ref.Index + " is not bound to " + decl.Contract + "." + decl.Entry + " by any satisfaction; a bare function, a …By closure and a callable parameter mint nothing"
}

// satisfactionsFor lists every satisfaction that binds ref's index to decl's
// entry on target, in declaration order. Evidence rests on all of them: a
// declaration is lawful for the entry only when every claim about it is, so
// declaration order never decides authority (review 3, q1). A satisfaction
// bound to another target (`target go` on a js build) authorizes nothing
// here: its laws never run on this target, so no evidence can rest on them.
func (c *checker) satisfactionsFor(decl *EvidenceDecl, ref *EvidenceRef, target string) []*Satisfaction {
	var out []*Satisfaction
	for _, s := range c.program.Satisfactions {
		if s.Contract == decl.Contract && s.Bindings[decl.Entry] == ref.Index && (s.Target == "" || s.Target == target) {
			out = append(out, s)
		}
	}
	return out
}

func lastValue(b *Block) *Expr {
	if b == nil || len(b.Statements) == 0 {
		return nil
	}
	return b.Statements[len(b.Statements)-1].Value
}

type evidenceWalker struct {
	c       *checker
	f       *Function
	decls   map[string]*EvidenceDecl
	visited map[*Expr]bool
	// ev is the evidence of each binder in scope, keyed by binder identity.
	ev map[*localBinding]*EvidenceRef
	// scope maps each visible local spelling to its binder; an evidence
	// index with a visible local spelling names that local, not a
	// declaration.
	scope map[string]*localBinding
}

// block walks a block and returns the evidence of its result.
func (w *evidenceWalker) block(b *Block) *EvidenceRef {
	if b == nil {
		return nil
	}
	saved := maps.Clone(w.scope)
	defer func() { w.scope = saved }()
	var result *EvidenceRef
	for i, s := range b.Statements {
		ev := w.expr(s.Value)
		w.expr(s.Payload)
		if s.Kind == "let" {
			if s.binding != nil {
				if ev != nil {
					w.ev[s.binding] = ev
				} else {
					delete(w.ev, s.binding)
				}
			}
			if s.Name != "" {
				w.scope[s.Name] = s.binding
			}
		}
		if i == len(b.Statements)-1 && s.Kind == "expr" {
			result = ev
		}
	}
	return result
}

// mint checks one mint site.
func (w *evidenceWalker) mint(e *Expr, ref *EvidenceRef) {
	w.visited[e] = true
	decl := w.decls[ref.Name]
	if decl == nil {
		w.c.diagnostic("EF180", "unknown evidence "+ref.Name, ref.Span)
		return
	}
	switch binder := w.scope[ref.Index]; {
	case w.f.Law != nil:
		w.c.diagnostic("EF181", "cannot mint "+ref.String()+": a law body states an obligation and is never a construction site for evidence", ref.IndexSpan)
	case binder != nil:
		w.c.diagnostic("EF181", "cannot mint "+ref.String()+": "+ref.Index+" here is the "+binder.Kind+" "+ref.Index+" of "+w.f.Name+", not the declaration "+ref.Index+"; an index names the declaration bound at the mint site, and a caller-supplied method mints nothing", ref.IndexSpan)
	default:
		if reason := w.c.mintAuthority(decl, ref); reason != "" {
			w.c.diagnostic("EF181", "cannot mint "+ref.String()+": "+reason, ref.IndexSpan)
		}
	}
	if e.Type.Success != "" && strings.ReplaceAll(e.Type.Success, " ", "") != strings.ReplaceAll(ref.Carrier, " ", "") {
		w.c.diagnostic("EF182", "mint of "+ref.String()+" wraps "+e.Type.Success+", not its carrier "+ref.Carrier, e.Span)
	}
}

// functionValue refuses a global function used as a value when that would
// erase an evidence requirement, and any use of a law as a value.
func (w *evidenceWalker) functionValue(e *Expr) {
	f := w.c.functions[e.Name]
	if f == nil {
		return
	}
	if f.Law != nil {
		w.c.diagnostic("EF178", e.Name+" is the law "+f.Law.ID()+", and a law is not a value: it cannot be called, passed or stored, a law body included", e.Span)
		return
	}
	for _, param := range f.Params {
		if param.Evidence != nil {
			w.c.diagnostic("EF189", f.Name+" requires "+param.Evidence.String()+" for "+param.Name+", so it cannot be used as a function value: a function type carries no evidence in its parameters, and the value would erase the requirement (evidence is contravariant in parameter position); call "+f.Name+" directly", e.Span)
			return
		}
	}
}

// expr checks evidence under e and returns e's evidence.
func (w *evidenceWalker) expr(e *Expr) *EvidenceRef {
	if e == nil {
		return nil
	}
	minted := w.c.program.Mints[e]
	if minted != nil {
		w.mint(e, minted)
	}
	var result *EvidenceRef
	switch e.Kind {
	case "if":
		w.expr(e.Left)
		a, b := w.block(e.Then), w.block(e.Else)
		if a.same(b) {
			result = a
		}
	case "match":
		for _, arg := range e.Args {
			w.expr(arg)
		}
		var common *EvidenceRef
		for i, arm := range e.Arms {
			saved := maps.Clone(w.scope)
			for name, binder := range arm.binders {
				// A pattern binder is a fresh binder: it has no evidence,
				// whatever an outer evidence binder of the same spelling has.
				w.scope[name] = binder
				delete(w.ev, binder)
			}
			ev := w.block(arm.Body)
			w.scope = saved
			if i == 0 {
				common = ev
			} else if !common.same(ev) {
				common = nil
			}
		}
		result = common
	case "scope":
		result = w.block(e.Then)
	case "run":
		if inner := w.expr(e.Left); inner != nil && inner.recipe {
			result = inner.success()
		}
	case "name":
		if e.binding != nil {
			result = w.ev[e.binding]
		} else {
			w.functionValue(e)
		}
	case "call":
		result = w.call(e)
	default:
		for _, child := range collectChildren(e) {
			w.expr(child)
		}
		w.block(e.Then)
		w.block(e.Else)
		for _, arm := range e.Arms {
			w.block(arm.Body)
		}
	}
	if minted != nil {
		return minted
	}
	return result
}

// call checks the evidence-typed arguments of a call and returns the
// evidence of its result: the callee's declared result evidence, wrapped as
// a recipe's success value when the callee is an effect function.
func (w *evidenceWalker) call(e *Expr) *EvidenceRef {
	callee := e.ResolvedFunction
	if e.Left != nil && !(e.Left.Kind == "name" && e.Left.binding == nil && callee != nil && callee.Name == e.Left.Name) {
		w.expr(e.Left)
	}
	if callee != nil && callee.Law != nil {
		w.c.diagnostic("EF178", callee.Name+" is the law "+callee.Law.ID()+", and a law is not a value: it cannot be called, passed or stored, a law body included", e.Span)
	}
	// The bound vector is in evaluation order: authored arguments in source
	// order with omitted defaults in their slots. Its parameter mapping is
	// the call's own (argumentParameter), the one emission uses, so a
	// reordered named argument is checked against the parameter it binds.
	for i, arg := range e.boundArguments() {
		ev := w.expr(arg)
		if callee == nil {
			continue
		}
		param := e.argumentParameter(i)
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
	if callee != nil && callee.ReturnEvidence != nil {
		if callee.Effect {
			return callee.ReturnEvidence.asRecipe()
		}
		return callee.ReturnEvidence
	}
	return nil
}

func collectChildren(e *Expr) []*Expr {
	var out []*Expr
	forEachExprChild(e, func(child *Expr) { out = append(out, child) })
	return out
}

// checkSatisfactions checks each satisfaction against its contract:
//   - a satisfaction with a law to run states its case budget (EF175);
//   - an entry of function type is bound to a function declaration whose
//     signature is the entry type with the contract's parameters
//     substituted (EF177). An entry of another type (a codec witness) is
//     checked where the elaborated laws use it, because witnesses are not
//     values in the prototype.
func (c *checker) checkSatisfactions() {
	for _, s := range c.program.Satisfactions {
		runs := false
		for _, instance := range s.Instances {
			runs = runs || instance.Status == "run"
		}
		if s.Target != "" && c.declaresType(s.Subject) {
			// A type has one representation on both targets, so its laws are
			// the same obligation on both: binding them to one target would let
			// evidence rest on laws the other target never runs. `target` is
			// for a provider that exists on one target only (GoRuntime).
			c.diagnostic("EF190", s.Subject+" satisfies "+s.Contract+" target "+s.Target+", but "+s.Subject+" is a type with one representation on both targets: its laws hold on both or on neither; `target` binds a provider that exists on one target only", s.SubjectSpan)
		}
		if runs && !s.HasCases {
			c.diagnostic("EF175", s.Subject+" satisfies "+s.Contract+" with laws to run and no case budget: add `cases N`; a budget is a required choice, and `unresolved law: \"why\"` names a deliberate gap", s.SubjectSpan)
		}
		for _, entry := range s.order {
			want := s.entryTypes[entry]
			if !strings.HasPrefix(want, "fn(") && !strings.HasPrefix(want, "effectfn(") {
				continue
			}
			bound := s.Bindings[entry]
			f := c.functions[bound]
			if f == nil {
				c.diagnostic("EF177", s.Subject+" satisfies "+s.Contract+": entry "+entry+": "+want+" must be bound to a function declaration, not "+bound, s.bindingSpans[entry])
				continue
			}
			params := []string{}
			for _, param := range f.Params {
				params = append(params, strings.ReplaceAll(param.Type, " ", ""))
			}
			got := "fn(" + strings.Join(params, ",") + ")->" + strings.ReplaceAll(f.Return, " ", "")
			if f.Effect {
				got = "effect" + got
			}
			if got != want {
				c.diagnostic("EF177", s.Subject+" satisfies "+s.Contract+": entry "+entry+" has type "+want+", but "+bound+" has type "+got, s.bindingSpans[entry])
			}
		}
	}
}

// declaresType reports whether a satisfaction's subject names a type, by the
// kind of its declaration: a builtin or declared type, or a generic record or
// enum, whose bare name is no valid annotation (typeKnown is false for it)
// but is still a type with one representation on both targets.
func (c *checker) declaresType(name string) bool {
	return c.typeKnown(name) || c.templateByName(name) != nil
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
