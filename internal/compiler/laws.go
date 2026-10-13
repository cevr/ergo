package compiler

// Laws prototype (spike #125, branch wf10/spike-laws-proto; never merged).
//
// A contract groups named entries with laws. A satisfaction binds the
// entries for one subject. Each law elaborates into one checked function per
// contract, which checks the body against the contract's typed entries with
// its type parameters abstract (LawCheck, never emitted), and one per
// (satisfaction, law) pair, the specialization the ordinary emitters lower
// (LawInstance). Nothing roots a law function in a build or a library, so
// laws are erased from ef build output by reachability; only ef test roots
// the instances.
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
	// witness is the derivation whose witness type the entry names, resolved
	// by declaration identity (resolveEntryWitnesses); nil for every other
	// entry. witnessName is the qualified name the entry type was written
	// with (for diagnostics only), and domainStart and domainEnd are the
	// token range of its type argument.
	witness                *codecDerivation
	witnessName            string
	domainStart, domainEnd int
}

// LawDecl is one law of a contract: its token range is parsed once for its
// check and once per satisfaction, with the contract parameters bound in
// type positions only.
type LawDecl struct {
	Name   string
	Span   Span
	Effect bool
	start  int
	end    int
	header int // token index of the law name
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
	// substituted, parsed by the type grammar into a type the checker
	// resolves (a witness entry's is its domain type).
	entryTypes map[string]string
	// entriesFailed records an entry binding refused by EF177: the
	// satisfaction does not conform to the contract, so its law instances are
	// not specialized (their diagnostics are discarded).
	entriesFailed bool
	Span          Span
	Instances     []*LawInstance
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
	// Check is the law's one check against the contract's typed entries.
	// This instance is its specialization: its diagnostics are discarded
	// when the check fails, so a satisfaction never reports what the
	// contract check refused.
	Check *LawCheck
	// index numbers the instance in the program; the emitted name is built
	// from it, in a namespace no user declaration can spell (review 4, o3).
	index int
}

// LawCheck is one contract law checked once against the contract's typed
// entries (review 4). Its function's leading parameters are the entries:
// an entry of function type is a callable value of that type, called
// positionally with exact arity, another entry is a value of its type, and
// a witness entry (`Json.Codec<T>`) is its derivation's two operations as
// effect callables. The contract's type parameters are
// abstract types whose values hold no handles (a law quantifies generated
// data). The function is never emitted; each satisfaction's LawInstance is
// the specialization that runs.
type LawCheck struct {
	Contract *Contract
	Law      *LawDecl
	Function *Function
	// Hidden is the number of leading entry parameters.
	Hidden  int
	entries []lawCheckEntry
	// typeVariables are the internal names of the contract's type
	// parameters, unspellable in source.
	typeVariables []string
	failed        bool
}

// lawCheckEntry is one contract entry as its law check sees it.
type lawCheckEntry struct {
	Name  string // the entry's name
	Entry string // Contract.entry
	Type  string // the entry type as written
	// Callable is the parameter of an entry that is not a witness; Witness
	// maps the operations of a witness entry to their parameters.
	Callable string
	Witness  map[string]string
}

// lawTypeVariable is the internal name of a contract type parameter in its
// law checks: it contains '@', so no source type can spell or capture it.
func lawTypeVariable(contract, param string) string { return param + "@" + contract }

// lawCheckName and the instance name contain a space, so no source
// declaration can spell or collide with them (review 4, o3).
func lawCheckName(contract, law string) string { return "law " + contract + "." + law }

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
			p.skipType()
			c.Entries = append(c.Entries, ContractEntry{Name: entry.text, Type: p.spelling(typeStart, p.at), Span: entry.span, typeStart: typeStart, typeEnd: p.at})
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

// refuseTypeParameterConstructor refuses a construction whose head is a
// contract type parameter while a law body is elaborated: `T { ... }`,
// `T<...> { ... }` or `T.Variant { ... }`. A type parameter names a type,
// abstract in the law check, and has no constructor; a global declaration
// spelled like it is not the parameter (review 4, m1).
func (p *parser) refuseTypeParameterConstructor(e *Expr) {
	head := e
	for head.Kind == "member" && head.Left != nil {
		head = head.Left
	}
	if head.Kind != "name" {
		return
	}
	if _, ok := p.typeParams[head.Name]; ok {
		p.failSpan(head.Span, head.Name+" is a contract type parameter in this law: it names an abstract type and has no constructor; a declaration spelled "+head.Name+" is not in scope here")
	}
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

// elaborateLaws parses each contract law twice (review 4):
//
//  1. once per contract into a LawCheck function, checked against the
//     contract's typed entries: each entry is a parameter of the entry's
//     declared type (a callable value, called positionally with exact arity,
//     EF106), and each contract type parameter is an abstract type with an
//     unspellable name. The result is the built-in bool. This is dictionary
//     passing (Haskell class methods, ML functor signatures, Rust trait
//     bodies checked generically): a satisfaction's labels, defaults and
//     types are invisible to the law.
//  2. once per satisfaction into a LawInstance function, the specialization
//     that runs: each entry resolves by binding to the declaration the
//     satisfaction binds, and each type parameter is the satisfaction's type
//     argument in type positions only. Its diagnostics are discarded when the
//     check failed (dropFailedSpecializations), so it adds only what depends
//     on the satisfaction: generators, evidence and target.
//
// Nothing in a law body is rewritten: type parameters are bound in type
// positions only (parser.typeParams), and entries are binders of the law's
// enclosing scope, so a parameter, local, pattern binder, label or named
// argument spelled like an entry or a bound declaration follows ordinary
// lexical scope.
func (p *parser) elaborateLaws(program *Program) {
	contracts := map[string]*Contract{}
	checks := map[*LawDecl]*LawCheck{}
	for _, c := range program.Contracts {
		if contracts[c.Name] != nil {
			p.failSpan(c.Span, "duplicate contract "+c.Name)
		}
		contracts[c.Name] = c
		resolveEntryWitnesses(program, p.tokens, c)
		for _, law := range c.Laws {
			check := p.lawCheck(c, law)
			checks[law] = check
			program.Functions = append(program.Functions, check.Function)
			program.LawChecks = append(program.LawChecks, check)
		}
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
		// Each entry type is parsed by the type grammar with the contract's
		// parameters bound to this satisfaction's arguments, so the checker
		// compares a binding with a resolved type, never with text. A witness
		// entry's derivation is already known by identity; only its domain is
		// a type.
		s.entryTypes = map[string]string{}
		for _, entry := range c.Entries {
			start, end, what := entry.typeStart, entry.typeEnd, "the contract entry type"
			if entry.witness != nil {
				start, end, what = entry.domainStart, entry.domainEnd, entry.witnessName+"'s one type argument"
			}
			s.entryTypes[entry.Name], _ = p.entryType(start, end, typeParams, what)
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
			instance.Check = checks[law]
			instance.index = len(program.LawInstances)
			sub := &parser{tokens: p.lawTokens(law, "law "+instance.ID()), types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints, typeParams: typeParams, lawHeader: true}
			f := sub.function(true)
			f.Law = instance
			instance.Function = f
			s.Instances = append(s.Instances, instance)
			program.Functions = append(program.Functions, f)
			program.LawInstances = append(program.LawInstances, instance)
		}
	}
}

// lawTokens is a law's own tokens with only its header made a function
// header: `law` becomes `fn` and the law name becomes name. Nothing else
// is synthesized as a token: the parser sets the result (lawHeader), and a
// law check adds its entry parameters as typed nodes (lawCheck), so no
// contract type parameter can substitute anything the law did not write
// (review 4, Major 2; review 5, m2).
func (p *parser) lawTokens(law *LawDecl, name string) []token {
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
	}
	return append(toks, token{kind: "eof", span: p.tokens[law.end-1].span})
}

// resolveEntryWitnesses resolves each entry type of the form Alias.M<X>
// through the program's bundled imports to the declaration it names. An
// entry whose declaration is a derivation's witness type
// (bundledDeclaration.Witness) is a witness entry of that derivation. The
// declaration's identity decides, never a spelling: a user type spelled M
// is not qualified by an import alias, so it stays the user's type, and a
// witness type imported under any alias is the same witness.
func resolveEntryWitnesses(program *Program, tokens []token, c *Contract) {
	for i := range c.Entries {
		entry := &c.Entries[i]
		typ := tokens[entry.typeStart:entry.typeEnd]
		if len(typ) < 6 || typ[0].kind != "name" || typ[1].text != "." || typ[3].text != "<" || typ[len(typ)-1].text != ">" {
			continue
		}
		for _, imp := range program.BundledImports {
			if decl := bundledIndex[imp.Path][typ[2].text]; imp.Alias == typ[0].text && decl.Witness != nil {
				entry.witness, entry.witnessName = decl.Witness, imp.Alias+"."+typ[2].text
				entry.domainStart, entry.domainEnd = entry.typeStart+4, entry.typeEnd-1
			}
		}
	}
}

// entryType parses an entry type's token range [start, end) with the type
// grammar, the contract's type parameters bound to typeParams, and
// registers it like any written type. It reads only the author's tokens.
func (p *parser) entryType(start, end int, typeParams map[string][]token, what string) (string, *typeSyntax) {
	toks := append(append([]token(nil), p.tokens[start:end]...), token{kind: "eof", span: p.tokens[end-1].span})
	sub := &parser{tokens: toks, types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints, typeParams: typeParams}
	name := sub.typ()
	if sub.peek().kind != "eof" {
		sub.fail(sub.peek(), "expected the end of "+what+", found "+sub.peek().text)
	}
	return name, sub.lastType
}

// lawCheck parses one contract law into the function that checks it once
// against the contract's typed entries (see elaborateLaws). Its leading
// parameters are the entries, built as typed nodes: an entry that is not a
// witness has the type its author wrote, parsed with the contract's type
// parameters abstract; a witness entry is its derivation's two operations,
// whose types are built from the derivation (wire type and failure rows)
// and the entry's domain, so no synthesized type passes through the
// substitution.
func (p *parser) lawCheck(c *Contract, law *LawDecl) *LawCheck {
	check := &LawCheck{Contract: c, Law: law}
	typeParams := map[string][]token{}
	for _, param := range c.Params {
		variable := lawTypeVariable(c.Name, param)
		typeParams[param] = []token{{kind: "name", text: variable, span: c.Span}}
		check.typeVariables = append(check.typeVariables, variable)
	}
	var hidden []Param
	parameter := func(name string, span Span, typ string, annotation *typeSyntax) {
		hidden = append(hidden, Param{Name: name, Type: typ, sourceType: p.types[typ], Span: span, TypeSpan: span, Extent: span, Annotation: annotation})
	}
	for _, entry := range c.Entries {
		info := lawCheckEntry{Name: entry.Name, Entry: c.Name + "." + entry.Name, Type: entry.Type}
		if d := entry.witness; d != nil {
			domain, _ := p.entryType(entry.domainStart, entry.domainEnd, typeParams, entry.witnessName+"'s one type argument")
			operation := func(parameter, result, failure string) string {
				t := &sourceType{Effect: true, Parameters: []string{parameter}, ParameterTypes: []*sourceType{p.types[parameter]}, Result: result, ResultType: p.types[result], Failures: []string{failure}, Span: entry.Span}
				name := t.display()
				p.types[name] = t
				return name
			}
			info.Witness = map[string]string{"encode": info.Entry + ".encode", "decode": info.Entry + ".decode"}
			parameter(info.Witness["encode"], entry.Span, operation(domain, d.Wire, d.EncodeFailure), nil)
			parameter(info.Witness["decode"], entry.Span, operation(d.Wire, domain, d.DecodeFailure), nil)
		} else {
			info.Callable = info.Entry
			typ, annotation := p.entryType(entry.typeStart, entry.typeEnd, typeParams, "the contract entry type")
			parameter(info.Callable, entry.Span, typ, annotation)
		}
		check.entries = append(check.entries, info)
	}
	sub := &parser{tokens: p.lawTokens(law, lawCheckName(c.Name, law.Name)), types: p.types, absent: &absentScan{}, genericAngles: map[int]bool{}, multiplications: map[int]bool{}, evidence: p.evidence, mints: p.mints, typeParams: typeParams, lawHeader: true}
	f := sub.function(true)
	f.Params = append(hidden, f.Params...)
	check.Hidden = len(hidden)
	for _, variable := range check.typeVariables {
		f.TypeParameters = append(f.TypeParameters, TemplateParameter{Name: variable, Kind: "type", Span: c.Span})
	}
	f.LawCheck = check
	check.Function = f
	return check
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
	case w.f.Law != nil || w.f.LawCheck != nil:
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
//   - every entry binding is resolved and typed, whatever the entry's kind
//     (EF177), as Rust's compare_impl_item compares every associated item
//     kind: an entry that is not a witness is bound to a declaration that is
//     a value of the entry type with the contract's parameters substituted
//     (checkValueEntry), and a witness entry to a witness its derivation
//     derived, of the substituted domain, with the witness's rows
//     (checkWitnessEntry). A binding is refused even when no law uses it.
//
// A satisfaction refused here is not specialized (entriesFailed).
func (c *checker) checkSatisfactions() {
	contracts := map[string]*Contract{}
	for _, contract := range c.program.Contracts {
		contracts[contract.Name] = contract
	}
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
		unknown := false
		for _, arg := range s.Args {
			if !c.knownEntryType(c.canonicalRef(c.typeRef(arg))) {
				// One refusal for the argument, not one per entry that uses it.
				unknown = true
				c.diagnostic("EF102", s.Subject+" satisfies "+s.Contract+" with type argument "+arg+", which names no known type", s.ContractSpan)
			}
		}
		if unknown {
			s.entriesFailed = true
			continue
		}
		for _, entry := range contracts[s.Contract].Entries {
			var refusal string
			if entry.witness != nil {
				refusal = c.checkWitnessEntry(s, entry)
			} else {
				refusal = c.checkValueEntry(s, entry)
			}
			if refusal == "" {
				continue
			}
			s.entriesFailed = true
			if !c.entryTypeRefusedByCheck(s.Contract, entry.Name) {
				c.diagnostic("EF177", s.Subject+" satisfies "+s.Contract+": entry "+entry.Name+" has type "+refusal, s.bindingSpans[entry.Name])
			}
		}
	}
}

// entryTypeRefusedByCheck reports whether a law check of the contract
// already refused the entry's declared type (an unknown type, EF102, in the
// contract's terms). The satisfaction is then not specialized, and it
// reports nothing more: a contract defect is reported once, by the check.
func (c *checker) entryTypeRefusedByCheck(contract, entry string) bool {
	for _, check := range c.program.LawChecks {
		if check.Contract.Name != contract {
			continue
		}
		at := 0
		for _, info := range check.entries {
			count := 1
			if info.Witness != nil {
				count = 2
			}
			if info.Name == entry {
				for _, p := range check.Function.Params[at : at+count] {
					if !c.knownEntryType(p.typeID) {
						return true
					}
				}
				return false
			}
			at += count
		}
	}
	return false
}

// checkValueEntry checks the binding of an entry that is not a witness: the
// bound declaration is a value of the entry type. A function is a value of
// its declared callable type, the type its name has as a value
// (checkedFunction), so an entry of function type takes a function of
// exactly that signature, rows included. No other declaration is a value:
// a const is a parameter default, a derived codec a witness. It returns the
// refusal after "has type", or "".
func (c *checker) checkValueEntry(s *Satisfaction, entry ContractEntry) string {
	bound := s.Bindings[entry.Name]
	want := c.canonicalRef(c.typeRef(s.entryTypes[entry.Name]))
	if !c.knownEntryType(want) {
		return s.entryTypes[entry.Name] + ", which names no known type"
	}
	if f := c.functions[bound]; f != nil && f.signatureChecked {
		if got := c.checkedFunction(f, true, false).value.contractID(); got != want {
			return c.entryTypeText(want) + ", but " + bound + " has type " + c.entryTypeText(got)
		}
		return ""
	}
	return c.entryTypeText(want) + ", but " + bound + " " + c.bindingKind(bound)
}

// checkWitnessEntry checks the binding of a witness entry: the bound
// declaration is a witness its derivation derived, compared by the
// derivation's identity, of the entry's substituted domain, whose decode
// raises only the derivation's decode failure and whose encode only its
// encode failure, using no service. That is the type the law check gave the
// entry's operations, so a witness whose transformations raise more or use
// a service does not satisfy it. It returns the refusal after "has type",
// or "".
func (c *checker) checkWitnessEntry(s *Satisfaction, entry ContractEntry) string {
	bound := s.Bindings[entry.Name]
	d := entry.witness
	domain := c.canonicalRef(c.typeRef(s.entryTypes[entry.Name]))
	if !c.knownEntryType(domain) {
		return entry.witnessName + "<" + s.entryTypes[entry.Name] + ">, which names no known type"
	}
	want := entry.witnessName + "<" + c.entryTypeText(domain) + ">"
	var decl *CodecDeclaration
	for _, codec := range c.program.Codecs {
		if codec.Name == bound {
			decl = codec
		}
	}
	operations := c.program.DerivedBindings[bound]
	switch {
	case decl == nil || operations == nil:
		return want + ", a witness derived by " + d.identity() + ", but " + bound + " " + c.bindingKind(bound)
	case decl.derivation != d:
		return want + ", a witness derived by " + d.identity() + ", but " + bound + " is derived by " + decl.derivation.identity()
	case decl.domainID != domain:
		return want + ", but " + bound + " is a " + entry.witnessName + "<" + c.entryTypeText(decl.domainID) + ">"
	}
	for _, operation := range []struct{ name, failure string }{{"decode", d.DecodeFailure}, {"encode", d.EncodeFailure}} {
		f := operations[operation.name]
		if f == nil {
			continue
		}
		if errors := normalized(f.Errors); len(errors) != 1 || errors[0] != operation.failure || len(normalized(f.Services)) > 0 {
			return want + ", whose " + operation.name + " raises only " + operation.failure + " and uses no service, but " + bound + "." + operation.name + " raises {" + strings.Join(errors, ", ") + "} and uses {" + strings.Join(normalized(f.Services), ", ") + "}"
		}
	}
	return ""
}

// knownEntryType reports whether a substituted entry type resolved to a
// type. An unknown one is also refused where the law check parses it.
func (c *checker) knownEntryType(id TypeID) bool {
	node := c.node(id)
	return node != nil && node.Kind != "invalid"
}

// entryTypeText displays a canonical type in source spelling for EF177,
// spelling a callable as its declaration is written (`effect fn(A, B) -> R
// raises {E}`), which displayTypeID leaves as its signature identity.
func (c *checker) entryTypeText(id TypeID) string {
	node := c.node(id)
	if node != nil && node.Kind == "application" {
		arguments := make([]string, len(node.Args))
		for i, arg := range node.Args {
			arguments[i] = c.entryTypeText(arg)
		}
		return node.Name + "<" + strings.Join(arguments, ", ") + ">"
	}
	if node == nil || node.Kind != "callable" {
		return c.displayTypeID(id)
	}
	parameters := make([]string, len(node.Args))
	for i, arg := range node.Args {
		parameters[i] = c.entryTypeText(arg)
	}
	text := "fn(" + strings.Join(parameters, ", ") + ") -> " + c.entryTypeText(node.Result)
	if node.Mode == "effect" {
		text = "effect " + text
	}
	if failures := c.rowLabels(node.FailureRow); len(failures) > 0 {
		text += " raises {" + strings.Join(failures, ", ") + "}"
	}
	if services := c.rowLabels(node.ServiceRow); len(services) > 0 {
		text += " uses {" + strings.Join(services, ", ") + "}"
	}
	return text
}

// bindingKind says what a satisfaction binding names when it is not the
// declaration its entry takes, by the declaration's kind (EF177).
func (c *checker) bindingKind(name string) string {
	if f := c.functions[name]; f != nil {
		if !f.signatureChecked {
			return "is a function whose signature did not check"
		}
		return "is a function of type " + c.entryTypeText(c.checkedFunction(f, true, false).value.contractID())
	}
	for _, codec := range c.program.Codecs {
		if codec.Name == name && codec.derivation != nil {
			return "is a witness derived by " + codec.derivation.identity() + " of " + codec.Type + ", not a value"
		}
	}
	for _, constant := range c.program.Constants {
		if constant.Name == name && (constant.Module == "" || constant.Module == currentModuleIdentity) {
			return "is a const of type " + constant.Type + ": a parameter default, not a value"
		}
	}
	if c.declaresType(name) {
		return "is a type, not a value"
	}
	if _, failure := c.program.Errors[name]; failure {
		return "is a failure, not a value"
	}
	for _, service := range c.program.Services {
		if service.Name == name {
			return "is a service, not a value"
		}
	}
	for _, provider := range c.program.Providers {
		if provider.Name == name {
			return "is a provider, not a value"
		}
	}
	return "names no declaration"
}

// enterLaw marks the diagnostics reported while f is checked as f's, when f
// is a law check or a law instance; the returned function closes the span.
func (c *checker) enterLaw(f *Function) func() {
	if f.Law == nil && f.LawCheck == nil {
		return func() {}
	}
	start := len(c.result.Diagnostics)
	return func() {
		if end := len(c.result.Diagnostics); end > start {
			c.lawDiagnostics = append(c.lawDiagnostics, lawDiagnostic{function: f, start: start, end: end})
		}
	}
}

// lawDiagnostic is a run of diagnostics reported while one law function was
// checked.
type lawDiagnostic struct {
	function   *Function
	start, end int
}

// dropFailedSpecializations keeps a law check's diagnostics and discards
// those of its specializations when the check failed: a satisfaction
// specializes a law only after the law checked against its contract's
// entries, so it never reports what the contract check refused, in the
// provider's terms (review 4). The same holds for a satisfaction whose entry
// bindings do not conform to the contract (EF177): the law check's result
// says nothing about a provider of another type. The prototype checks all of
// it in one pass and filters; a production checker specializes only after
// the check and the conformance succeed.
func (c *checker) dropFailedSpecializations() {
	for _, run := range c.lawDiagnostics {
		if run.function.LawCheck != nil {
			run.function.LawCheck.failed = true
		}
	}
	drop := map[int]bool{}
	for _, run := range c.lawDiagnostics {
		if law := run.function.Law; law != nil && (law.Check != nil && law.Check.failed || law.Satisfaction.entriesFailed) {
			for i := run.start; i < run.end; i++ {
				drop[i] = true
			}
		}
	}
	if len(drop) == 0 {
		return
	}
	kept := c.result.Diagnostics[:0:0]
	for i, d := range c.result.Diagnostics {
		if !drop[i] {
			kept = append(kept, d)
		}
	}
	c.result.Diagnostics = kept
}

// lawDataVariables records a law check's type variables as data: a law
// quantifies generated values, which hold no handle, so an abstract T owns
// nothing (ownership and field layout treat it as a leaf without handles).
func (c *checker) lawDataVariables(f *Function) {
	if c.lawData == nil {
		c.lawData = map[TypeID]bool{}
	}
	for _, p := range c.typeContext {
		c.lawData[p.typeID] = true
	}
}

// lawDataVariable reports whether id is a law check's abstract type.
func (c *checker) lawDataVariable(id TypeID) bool { return c.lawData[id] }

// refuseEvidenceLawParameter refuses a law parameter of evidence type
// (EF171): a law quantifies generated data, and evidence is established only
// by a mint at a satisfied declaration, so a generated value would forge it
// (review 4, m2).
func (c *checker) refuseEvidenceLawParameter(f *Function, p *Param) {
	if p.Evidence == nil {
		return
	}
	var law string
	switch {
	case f.LawCheck != nil:
		law = f.LawCheck.Contract.Name + "." + f.LawCheck.Law.Name
	case f.Law != nil:
		law = f.Law.ID()
	default:
		return
	}
	c.diagnostic("EF171", "law "+law+" quantifies "+p.Name+": "+p.Evidence.String()+", which has no generator: a law quantifies generated data, and evidence is established only by a mint at a satisfied declaration, so a generated value would forge it; quantify the carrier "+p.Evidence.Carrier+" instead", p.Span)
}

// refuseLawBinder refuses a reference to a law-body binder that has no
// value: a contract law (EF178), or a codec entry named other than through
// its operations.
func (c *checker) refuseLawBinder(e *Expr) {
	switch {
	case e.binding.Kind == "law":
		c.diagnostic("EF178", e.Name+" is the law "+e.binding.law+", and a law is not a value: it cannot be called, passed or stored, a law body included", e.Span)
	case e.binding.check != nil && e.binding.check.witness != nil:
		c.diagnostic("EF177", e.Name+" is the contract entry "+e.binding.check.Entry+" of type "+e.binding.check.Type+": a law uses a codec entry only through "+e.Name+".encode and "+e.Name+".decode", e.Span)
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
// types mention contract parameters, which only a law check (abstractly) or
// a satisfaction (concretely) binds, so each parses the range itself.
func (p *parser) skipType() {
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
}

// spelling is the source text of tokens [start, end), with each run of
// whitespace between two tokens written as one space: a declared type as
// its author wrote it.
func (p *parser) spelling(start, end int) string {
	text := ""
	for i := start; i < end; i++ {
		t := p.tokens[i]
		if i > start {
			if previous := p.tokens[i-1].span; t.span.Offset > previous.Offset+previous.Length {
				text += " "
			}
		}
		text += t.text
	}
	return text
}
