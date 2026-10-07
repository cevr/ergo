package compiler

import (
	"slices"
	"strconv"

	rt "effra.local/prototype/runtime/effra"
)

// codecDerivationCode refuses a codec request whose type, bounds or
// arguments cannot be represented by its profile. No partial plan is kept.
const codecDerivationCode = "EF138"

// maxCodecMaxBodyBytes is the ceiling of a plan's maxBodyBytes bound. Bounds
// have no default: every request states both, and the engines never supply
// one either.
const maxCodecMaxBodyBytes = 1 << 30

// removedDeriveDeclaration is the migration diagnostic of the retired
// `derive` declaration form. A witness is now an ordinary function whose body
// requests the bundled derivation; the old spelling names nothing else.
const removedDeriveDeclaration = "derive declarations were removed; name a codec with an ordinary function: fn userJson() -> Json.Codec<User> { Json.codec<User>(maxBodyBytes: 4096, maxDepth: 2) }"

// codecBounds are the named arguments every request states, in canonical
// order, with the ceiling of each.
var codecBounds = []codecBound{{"maxBodyBytes", maxCodecMaxBodyBytes}, {"maxDepth", rt.CodecMaxDepth}}

type codecBound struct {
	name    string
	ceiling int
}

// codecRequestSite is one call of a bundled derivation member, such as
//
//	Json.codec<User>(maxBodyBytes: 4096, maxDepth: 2)
//
// found by the bundled-import walk with the function whose body makes it.
type codecRequestSite struct {
	call  *Expr
	owner *Function
}

// codecRequest is the checked fulfilment of one request: the shared witness
// of its plan and the opaque bundled value the call evaluates to.
type codecRequest struct {
	alias      string
	derivation *codecDerivation
	owner      *Function
	domainID   TypeID
	witness    *codecWitness
	fulfilment *Expr
}

// codecWitness is shared by every request of one plan: the plan, its checked
// domain type and the two direction functions synthesized once for it.
type codecWitness struct {
	name       string
	derivation *codecDerivation
	plan       *CodecPlan
	domainID   TypeID
	decode     *Function
	encode     *Function
}

// codecDerivation is the contract of a compiler-distributed derivation: the
// profile its plans follow, the wire type and the named failure of each
// direction. Structural derivation introduces no service requirement.
type codecDerivation struct {
	Module string
	Member string
	// Witness is the opaque bundled template a request evaluates to; only
	// the fulfilment of a request constructs it.
	Witness       string
	Profile       string
	Wire          string
	DecodeFailure string
	EncodeFailure string
}

func (d *codecDerivation) identity() string { return d.Module + "." + d.Member }

var jsonCodecDerivation = &codecDerivation{Module: "effra/json", Member: "codec", Witness: "Codec", Profile: rt.CodecProfileJSON, Wire: "string", DecodeFailure: "JsonDecodeFailure", EncodeFailure: "JsonEncodeFailure"}

// bundledFailures are the failure declarations a bundled module's interface
// admits on import. They are tag failures whose payload is a bounded
// message, like the builtin failures, and their names are claimed against
// every other declaration.
var bundledFailures = map[string][]string{"effra/json": {jsonCodecDerivation.DecodeFailure, jsonCodecDerivation.EncodeFailure}}

// memberFunction resolves a qualified function member: a bundled module
// function through its import alias, or a direction of a codec witness,
// which only a fulfilment references under its unspellable plan identity.
func (p *Program) memberFunction(e *Expr) *Function {
	if f := p.bundledFunction(e); f != nil {
		return f
	}
	if e == nil || e.Kind != "member" || e.Left == nil || e.Left.Kind != "name" {
		return nil
	}
	return p.DerivedBindings[e.Left.Name][e.Name]
}

// admitBundledFailures registers the failure declarations of every imported
// bundled module that declares some.
func (c *checker) admitBundledFailures(claim func(string, Span)) {
	for _, imported := range c.program.BundledImports {
		for _, name := range bundledFailures[imported.Path] {
			if c.errors[name] != nil {
				continue
			}
			claim(name, imported.Span)
			c.errors[name] = &ErrorDecl{Name: name}
			c.program.Errors[name] = Span{}
		}
	}
}

// deriveCodecs checks every codec request, derives its plan and synthesizes
// the two direction functions of each distinct plan. It runs after data
// layouts are resolved and before function signatures are checked. A
// derivation member that is not the callee of a request is refused: a
// derivation is not a value.
func (c *checker) deriveCodecs() {
	c.program.DerivedBindings = map[string]map[string]*Function{}
	heads := map[*Expr]bool{}
	witnesses := map[string]*codecWitness{}
	for _, site := range c.program.codecRequests {
		heads[site.call.Left] = true
		site.call.codecRequest = c.deriveCodecRequest(site, witnesses)
	}
	for _, reference := range c.program.codecReferences {
		if !heads[reference] {
			name := expressionName(reference)
			c.diagnostic(codecDerivationCode, name+" is a codec derivation, not a value; request a codec with "+name+"<T>(maxBodyBytes: N, maxDepth: M)", reference.Span)
		}
	}
}

func (c *checker) deriveCodecRequest(site codecRequestSite, witnesses map[string]*codecWitness) *codecRequest {
	call, head := site.call, site.call.Left
	request := &codecRequest{alias: head.Left.Name, derivation: c.program.BundledDerivations[head.Left.Name][head.Name], owner: site.owner, domainID: invalidTypeID}
	if request.derivation == nil {
		return request
	}
	name := expressionName(head)
	explicit := head.constructorType
	if explicit == nil || len(explicit.ApplicationArguments) != 1 {
		c.diagnostic(codecDerivationCode, name+" requires exactly one explicit type argument: "+name+"<T>(maxBodyBytes: N, maxDepth: M)", call.Span)
		return request
	}
	spelling, source, typeSpan := explicit.ApplicationArguments[0], explicit.ApplicationArgumentTypes[0], call.Span
	if len(explicit.ApplicationArgumentSpans) == 1 {
		typeSpan = explicit.ApplicationArgumentSpans[0]
	}
	bounds, bounded := c.codecRequestBounds(name, call)
	if c.requiresTemplateArguments(spelling) {
		c.diagnostic("EF127", "generic type "+spelling+" requires complete application arguments", typeSpan)
		return request
	}
	if !c.typeKnown(spelling) {
		c.diagnostic("EF102", "unknown or unsupported value type "+spelling, typeSpan)
		return request
	}
	domainID := c.canonicalRef(c.typeRef(spelling))
	c.bindSourceSyntax(source, domainID)
	request.domainID = domainID
	if !bounded {
		return request
	}
	derivation := request.derivation
	plan, refusal := c.deriveCodecPlan(derivation.Profile, domainID, spelling, bounds)
	if refusal != "" {
		c.diagnostic(codecDerivationCode, name+" cannot derive "+derivation.Profile+" for "+spelling+": "+refusal, typeSpan)
		return request
	}
	witness := witnesses[plan.ID]
	if witness == nil {
		plan.index = len(c.result.CodecPlans)
		c.result.CodecPlans = append(c.result.CodecPlans, plan)
		witness = &codecWitness{derivation: derivation, plan: plan, domainID: domainID}
		witness.name = derivation.identity() + "<" + c.displayTypeID(domainID) + ">(maxBodyBytes: " + strconv.Itoa(bounds.MaxBodyBytes) + ", maxDepth: " + strconv.Itoa(bounds.MaxDepth) + ")"
		witness.decode = c.codecFunction(witness, call.Span, "decode", "input", derivation.Wire, nil, spelling, source, derivation.DecodeFailure)
		witness.encode = c.codecFunction(witness, call.Span, "encode", "value", spelling, source, derivation.Wire, nil, derivation.EncodeFailure)
		c.program.DerivedBindings[plan.ID] = map[string]*Function{"decode": witness.decode, "encode": witness.encode}
		c.program.DerivedFunctions = append(c.program.DerivedFunctions, witness.decode, witness.encode)
		witnesses[plan.ID] = witness
	}
	request.witness = witness
	return request
}

// codecRequestBounds resolves the named bound arguments of a request. Both
// bounds are required integer literals: a plan is fixed at compile time, and
// a missing bound has no default.
func (c *checker) codecRequestBounds(name string, call *Expr) (CodecPlanBounds, bool) {
	ok := true
	refuse := func(message string, span Span) {
		c.diagnostic(codecDerivationCode, name+" "+message, span)
		ok = false
	}
	if len(call.Fields) != len(call.Args) {
		refuse("bounds are named arguments: maxBodyBytes: N, maxDepth: M", call.Span)
		return CodecPlanBounds{}, false
	}
	values := map[string]int{}
	for _, field := range call.Fields {
		index := slices.IndexFunc(codecBounds, func(bound codecBound) bool { return bound.name == field.Name })
		if index < 0 {
			refuse("bound "+field.Name+" is unknown; the bounds are maxBodyBytes and maxDepth", field.Span)
			continue
		}
		if _, repeated := values[field.Name]; repeated {
			refuse("bound "+field.Name+" is repeated", field.Span)
			continue
		}
		values[field.Name] = 0
		if field.Value == nil || field.Value.Kind != "integer" {
			refuse("bound "+field.Name+" must be an integer literal", field.Span)
			continue
		}
		value, err := strconv.ParseInt(field.Value.Text, 10, 64)
		if ceiling := codecBounds[index].ceiling; err != nil || value < 1 || value > int64(ceiling) {
			refuse("bound "+field.Name+" must be between 1 and "+strconv.Itoa(ceiling), field.Span)
			continue
		}
		values[field.Name] = int(value)
	}
	for _, bound := range codecBounds {
		if _, given := values[bound.name]; !given {
			refuse("requires the explicit bound "+bound.name+"; codec bounds have no default", call.Span)
		}
	}
	return CodecPlanBounds{MaxBodyBytes: values["maxBodyBytes"], MaxDepth: values["maxDepth"]}, ok
}

// codecFunction synthesizes one direction as an ordinary effect function.
// Its body is a single compiler-owned codec operation on its parameter, so
// the common checker derives its rows and every consumer sees an ordinary
// function and value. Its name is the canonical request of its plan.
func (c *checker) codecFunction(witness *codecWitness, span Span, direction, parameter, parameterType string, parameterSource *sourceType, result string, resultSource *sourceType, failure string) *Function {
	name := witness.name + "." + direction
	operation := &Expr{Kind: "codec", Name: witness.name, Text: direction, Left: &Expr{Kind: "name", Name: parameter, Span: span}, Span: span, codec: witness}
	f := &Function{
		Name:         name,
		Module:       currentModuleIdentity,
		SourceID:     "source:user",
		Owner:        "module",
		EmissionName: strconv.Itoa(witness.plan.index) + "_" + direction,
		Params:       []Param{{Name: parameter, Type: parameterType, sourceType: parameterSource, Span: span}},
		Return:       result,
		returnType:   resultSource,
		Effect:       true,
		Errors:       []string{failure},
		Body:         &Block{Statements: []*Statement{{Kind: "expr", Value: operation, Span: span}}},
		Span:         span,
		DeclSpan:     span,
		codec:        witness,
	}
	f.Identity = c.declarationIdentity("function", f.Owner, name)
	return f
}

// codecRequestCall checks a request call. It evaluates to the fulfilment:
// the derivation's opaque bundled template holding the two direction
// functions of the request's plan, checked as an ordinary construction. The
// bound arguments are checked as the literals they are.
func (c *checker) codecRequestCall(e *Expr, env map[string]checkedExpression) checkedExpression {
	request := e.codecRequest
	c.observeModuleAlias(e.Left, e.Left.Left)
	for _, argument := range e.Args {
		c.expr(argument, env, false)
	}
	if request.witness == nil {
		// A refused request of a known type keeps its declared result type,
		// so the refusal is its only diagnostic.
		if request.derivation != nil && request.domainID != invalidTypeID {
			if id, err := c.templateApplication(c.templateByName(request.alias+"."+request.derivation.Witness), []TypeID{request.domainID}); err == nil {
				return c.checkedDataID(id, nil, nil)
			}
		}
		return c.checkedData("invalid")
	}
	if request.fulfilment == nil {
		direction := func(name string) *Expr {
			return &Expr{Kind: "member", Name: name, Left: &Expr{Kind: "name", Name: request.witness.plan.ID, Span: e.Span}, Span: e.Span}
		}
		template := &Expr{Kind: "member", Name: request.derivation.Witness, Left: &Expr{Kind: "name", Name: request.alias, Span: e.Span}, Span: e.Span}
		request.fulfilment = &Expr{Kind: "construct", Left: template, Fields: []FieldValue{{Name: "decode", Value: direction("decode"), Span: e.Span}, {Name: "encode", Value: direction("encode"), Span: e.Span}}, Span: e.Span, codecRequest: request}
	}
	e.Text = "codec-request"
	return c.expr(request.fulfilment, env, false)
}

// opaqueTemplate refuses a construction of a derivation's witness template
// other than a request's own fulfilment: a witness exists only with a plan.
func (c *checker) opaqueTemplate(r *Record, e *Expr) bool {
	if e.codecRequest != nil {
		return false
	}
	for _, derivation := range []*codecDerivation{jsonCodecDerivation} {
		if r.Module == derivation.Module && r.Name == derivation.Witness {
			c.diagnostic("EF127", derivation.Module+"."+derivation.Witness+" is opaque; request one with "+derivation.Module+"."+derivation.Member+"<T>(maxBodyBytes: N, maxDepth: M)", e.Span)
			return true
		}
	}
	return false
}

// codecOperation checks the body of a synthesized direction function. The
// operation executes now, inside its function's recipe: it yields the
// direction's result and contributes only the direction's named failure.
func (c *checker) codecOperation(e *Expr, env map[string]checkedExpression) checkedExpression {
	witness := e.codec
	c.expr(e.Left, env, false)
	if witness == nil {
		return c.checkedData("invalid")
	}
	result, failure := c.canonicalRef(typeRef(witness.derivation.Wire)), witness.derivation.EncodeFailure
	if e.Text == "decode" {
		result, failure = witness.domainID, witness.derivation.DecodeFailure
	}
	t := c.checkedDataID(result, nil, nil)
	t.evaluation = c.evaluation(c.internRow([]string{failure}), emptyRowID)
	c.reasons = append(c.reasons, Contribution{"failure", []string{failure}, e.Span})
	return t
}

// CodecInspection is the public, target-independent view of one codec
// request: the function that makes it, its domain and wire types, its plan
// and the checked contract of each direction of the witness it evaluates to.
type CodecInspection struct {
	Function   string                   `json:"function"`
	Derivation string                   `json:"derivation"`
	Profile    string                   `json:"profile"`
	Domain     string                   `json:"domain"`
	DomainType string                   `json:"domainType"`
	Wire       string                   `json:"wire"`
	Plan       string                   `json:"plan"`
	Decode     CodecDirectionInspection `json:"decode"`
	Encode     CodecDirectionInspection `json:"encode"`
	Span       Span                     `json:"span"`
}

// CodecDirectionInspection is the contract of one direction function.
type CodecDirectionInspection struct {
	Function     string   `json:"function"`
	Failures     []string `json:"failures"`
	Requirements []string `json:"requirements"`
}

// publishCodecs projects every fulfilled request in source order once the
// direction functions have been checked, reading their checked rows.
func (c *checker) publishCodecs() {
	direction := func(f *Function) CodecDirectionInspection {
		return CodecDirectionInspection{Function: f.Identity, Failures: append([]string{}, c.rowLabels(f.failureID)...), Requirements: append([]string{}, c.rowLabels(f.serviceID)...)}
	}
	for _, site := range c.program.codecRequests {
		request := site.call.codecRequest
		if request == nil || request.witness == nil {
			continue
		}
		witness := request.witness
		inspection := CodecInspection{
			Derivation: witness.derivation.identity(),
			Profile:    witness.derivation.Profile,
			Domain:     c.displayTypeID(witness.domainID),
			DomainType: c.ref(witness.domainID).ID,
			Wire:       witness.derivation.Wire,
			Plan:       witness.plan.ID,
			Decode:     direction(witness.decode),
			Encode:     direction(witness.encode),
			Span:       site.call.Span,
		}
		if request.owner != nil {
			inspection.Function = request.owner.Identity
		}
		c.result.Codecs = append(c.result.Codecs, inspection)
	}
}
