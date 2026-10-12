package compiler

// Evidence at the host boundary (spike #125 prototype).
//
// Four rules, each enforced here or in the emitted JavaScript:
//   - outward: only a mint indexed by a declaration bound through a satisfied
//     contract yields evidence (checkEvidence); an export whose method comes
//     from the caller has no evidence to project. Returned evidence projects
//     as `Carrier & EfEvidence<...>` in .d.mts and is deep-frozen.
//   - inward: host-originated evidence is never trusted. An exported function
//     with an evidence parameter projects the unbranded carrier and
//     re-establishes the evidence on entry through the module's declared
//     admission check; without one it is refused (EF185).
//   - stability: every data argument of a boundary export is snapshotted into
//     a fresh, deep-frozen, Effra-owned value before any check or mint, read
//     through own data properties only (accessors are refused).
//   - canonical bindings: the minting function, the admission check and the
//     canonical method are module-private `const` bindings; nothing is looked
//     up through an exported object.

import (
	"encoding/json"
	"strconv"
	"strings"
)

// EvidenceAdmission is `admit E<Carrier, index> by check`: the owner
// module's checked path from host data to evidence.
type EvidenceAdmission struct {
	Ref     *EvidenceRef
	Check   string
	Span    Span
	checker *Function
}

func (p *parser) admissionDeclaration() *EvidenceAdmission {
	start := p.expect("admit")
	if !p.evidenceAhead() {
		p.fail(p.peek(), "admit takes an evidence type E<Carrier, index>")
	}
	_, _, ref := p.evidenceType()
	p.expect("by")
	check := p.name()
	return &EvidenceAdmission{Ref: ref, Check: check.text, Span: start.span}
}

func (c *checker) admissionFor(ref *EvidenceRef) *EvidenceAdmission {
	for _, admission := range c.program.Admissions {
		if admission.Ref.same(ref) && admission.checker != nil {
			return admission
		}
	}
	return nil
}

// checkAdmissions validates admission declarations and refuses an exported
// function that would trust host-supplied evidence.
func (c *checker) checkAdmissions() {
	decls := map[string]*EvidenceDecl{}
	for _, d := range c.program.EvidenceDecls {
		decls[d.Name] = d
	}
	for _, admission := range c.program.Admissions {
		decl := decls[admission.Ref.Name]
		if decl == nil {
			c.diagnostic("EF187", "admit names unknown evidence "+admission.Ref.Name, admission.Ref.Span)
			continue
		}
		if reason := c.mintAuthority(decl, admission.Ref); reason != "" {
			c.diagnostic("EF187", "cannot admit "+admission.Ref.String()+": "+reason, admission.Ref.IndexSpan)
			continue
		}
		f := c.functions[admission.Check]
		if f == nil || f.Effect || len(f.Params) != 1 || f.Return != "bool" || f.Params[0].Evidence != nil || strings.ReplaceAll(f.Params[0].Type, " ", "") != strings.ReplaceAll(admission.Ref.Carrier, " ", "") {
			c.diagnostic("EF187", "admission check "+admission.Check+" must be a pure function declaration taking one "+admission.Ref.Carrier+" and returning bool", admission.Span)
			continue
		}
		admission.checker = f
	}
	plan := &lawPlan{}
	node := lawNodeBuilder(c, plan)
	for _, f := range c.program.Functions {
		if f.Law != nil || f.LawCheck != nil || f.Module != currentModuleIdentity {
			continue
		}
		if functionCrossesEvidence(f) {
			for _, param := range f.Params {
				if n := c.node(param.typeID); n != nil && (n.Kind == "callable" || n.Kind == "callable-shape") {
					continue
				}
				root := node(param.typeID)
				if path, what, ok := unsnapshotted(plan, root, param.Name, param.Type); ok {
					subject := "its parameter " + param.Name + ": " + param.Type + " has no snapshot plan"
					if path != param.Name {
						subject = "its parameter " + param.Name + " reaches " + path + ": " + what + ", which has no snapshot plan"
					}
					c.diagnostic("EF188", f.Name+" carries evidence across the host boundary, and "+subject+" (the prototype snapshots i64, string, bool, and records and enums without type parameters, at every depth); a value the adapter cannot copy cannot be re-established on entry, so the export is refused rather than passed through", param.Span)
				}
			}
		}
		for _, param := range f.Params {
			if param.Evidence != nil && c.admissionFor(param.Evidence) == nil {
				c.diagnostic("EF185", f.Name+" takes "+param.Evidence.String()+" from its caller, and a host caller cannot be trusted to supply evidence: declare `admit "+param.Evidence.String()+" by <check>` so the export re-establishes it on entry, or keep "+f.Name+" private", param.Span)
			}
		}
	}
}

// snapshotKinds are the node kinds __ef_snapshot copies. Every other kind
// is refused, at check time here and at run time by the snapshot's default.
var snapshotKinds = map[string]bool{"i64": true, "string": true, "bool": true, "record": true, "enum": true}

// unsnapshotted walks every node reachable from root, through record fields
// and enum variant fields, and returns the source path and type name of the
// first one with no snapshot plan. Reaching only the root was round 2's
// hole: a plain record holding a Holder<Trio> was snapshotted at the top and
// handed the host's own Holder to the body.
func unsnapshotted(plan *lawPlan, root int, name, typ string) (string, string, bool) {
	seen := map[int]bool{}
	var walk func(index int, path, typ string) (string, string, bool)
	walk = func(index int, path, typ string) (string, string, bool) {
		if seen[index] {
			return "", "", false
		}
		seen[index] = true
		n := plan.nodes[index]
		if !snapshotKinds[n.kind] {
			return path, typ, true
		}
		fields := n.fields
		for _, variant := range n.variants {
			fields = append(append([]lawField{}, fields...), variant.fields...)
		}
		for _, field := range fields {
			if p, what, ok := walk(field.node, path+"."+field.name, field.source); ok {
				return p, what, true
			}
		}
		return "", "", false
	}
	return walk(root, name, typ)
}

func functionCrossesEvidence(f *Function) bool {
	if f.ReturnEvidence != nil {
		return true
	}
	for _, param := range f.Params {
		if param.Evidence != nil {
			return true
		}
	}
	return false
}

// jsEvidenceBoundary returns the export adapter for a function whose
// signature carries evidence, and its .d.mts declaration.
func (r *Result) jsEvidenceBoundary(f *Function, declarations map[string]Declaration) (string, string) {
	c := r.Program.semantic
	plan := &lawPlan{}
	node := lawNodeBuilder(c, plan)
	params := []string{}
	args := []string{}
	var body strings.Builder
	for i, param := range f.Params {
		name := "a" + strconv.Itoa(i)
		params = append(params, name)
		index := node(param.typeID)
		if plan.nodes[index].kind == "opaque" {
			// Only a callable reaches here: checkAdmissions refuses an
			// evidence-carrying export with an opaque data parameter (EF188).
			args = append(args, name)
			continue
		}
		body.WriteString("const v" + strconv.Itoa(i) + "=__ef_snapshot(N," + strconv.Itoa(index) + "," + name + "," + quoted(param.Name) + ");")
		if param.Evidence != nil {
			admission := c.admissionFor(param.Evidence)
			body.WriteString("if(!" + admission.checker.jsEmissionName() + "(v" + strconv.Itoa(i) + "))throw new TypeError(" + quoted("EF186 "+f.Name+": "+param.Name+" is not "+param.Evidence.String()+"; host evidence is re-established on entry and this value fails "+admission.Check) + ");")
		}
		args = append(args, "v"+strconv.Itoa(i))
	}
	nodes := r.jsLawNodes(plan)
	call := f.jsEmissionName() + "(" + strings.Join(args, ",") + ")"
	if f.ReturnEvidence != nil && f.Effect {
		// An effect export returns a recipe: the evidence is its success
		// value, which is deep-frozen when the recipe succeeds.
		call = "Effect.map(" + call + ",__ef_deepFreeze)"
	} else if f.ReturnEvidence != nil {
		call = "__ef_deepFreeze(" + call + ")"
	}
	adapter := "const __ef_export_" + f.Name + "=(()=>{const N=" + nodes + ";return(" + strings.Join(params, ",") + ")=>{" + body.String() + "return " + call + ";};})();\nexport { __ef_export_" + f.Name + " as " + f.Name + " };\n"
	signature := jsRowFunctionSignature(r.Program, f, declarations)
	if f.ReturnEvidence != nil {
		signature = brandResult(signature, f.Effect, f.ReturnEvidence)
	}
	decl := "declare const __ef_export_" + f.Name + ": " + signature + ";\nexport { __ef_export_" + f.Name + " as " + f.Name + " };\n"
	return adapter, decl
}

// brandResult brands the result of a .d.mts function signature. An effect
// function's result is `Effect.Effect<A, E, R>`, and the brand goes on its
// success value A, never on the recipe.
func brandResult(signature string, effect bool, ref *EvidenceRef) string {
	arrow := strings.LastIndex(signature, "=> ")
	result := signature[arrow+3:]
	brand := func(t string) string { return ref.Name + "<" + t + ", " + quoted(ref.Index) + ">" }
	const recipe = "Effect.Effect<"
	if !effect || !strings.HasPrefix(result, recipe) {
		return signature[:arrow+3] + brand(result)
	}
	depth, end := 0, len(result)
	for i := len(recipe); i < len(result); i++ {
		switch result[i] {
		case '<', '{', '(', '[':
			depth++
		case '>', '}', ')', ']':
			if result[i] != '>' || result[i-1] != '=' {
				depth--
			}
		}
		if depth == 0 && result[i] == ',' {
			end = i
			break
		}
	}
	return signature[:arrow+3] + recipe + brand(result[len(recipe):end]) + result[end:]
}

func (r *Result) jsLawNodes(plan *lawPlan) string {
	type jsField struct {
		Name string `json:"name"`
		Node int    `json:"node"`
	}
	type jsVariant struct {
		Tag    string    `json:"tag"`
		Fields []jsField `json:"fields"`
	}
	type jsNode struct {
		Kind     string      `json:"kind"`
		Name     string      `json:"name"`
		Fields   []jsField   `json:"fields,omitempty"`
		Variants []jsVariant `json:"variants,omitempty"`
	}
	fields := func(in []lawField) []jsField {
		out := []jsField{}
		for _, f := range in {
			out = append(out, jsField{f.name, f.node})
		}
		return out
	}
	nodes := []jsNode{}
	for _, node := range plan.nodes {
		n := jsNode{Kind: node.kind, Name: node.name}
		if node.kind == "record" {
			n.Fields = fields(node.fields)
		}
		for _, v := range node.variants {
			n.Variants = append(n.Variants, jsVariant{v.tag, fields(v.fields)})
		}
		nodes = append(nodes, n)
	}
	data, err := json.Marshal(nodes)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// jsEvidenceSupport is the snapshot and freeze support the adapters share,
// and the .d.mts evidence types.
func (r *Result) jsEvidenceSupport() (string, string) {
	js := `const __ef_snapshot=(nodes,index,v,path)=>{const node=nodes[index];const refuse=what=>{throw new TypeError("EF186 "+path+" "+what);};
switch(node.kind){
case "i64":if(typeof v!=="bigint"||BigInt.asIntN(64,v)!==v)refuse("is not an i64");return v;
case "string":if(typeof v!=="string")refuse("is not a string");return v;
case "bool":if(typeof v!=="boolean")refuse("is not a bool");return v;
case "record":{if(v===null||typeof v!=="object")refuse("is not a "+node.name);const out={};for(const f of node.fields){const d=Object.getOwnPropertyDescriptor(v,f.name);if(!d||!("value" in d))refuse("."+f.name+" is not an own data property");out[f.name]=__ef_snapshot(nodes,f.node,d.value,path+"."+f.name);}return Object.freeze(out);}
case "enum":{if(v===null||typeof v!=="object")refuse("is not a "+node.name);const t=Object.getOwnPropertyDescriptor(v,"_tag");const variant=t&&("value" in t)?node.variants.find(x=>x.tag===t.value):undefined;if(!variant)refuse("has no "+node.name+" variant tag");const out={_tag:variant.tag};for(const f of variant.fields){const d=Object.getOwnPropertyDescriptor(v,f.name);if(!d||!("value" in d))refuse("."+f.name+" is not an own data property");out[f.name]=__ef_snapshot(nodes,f.node,d.value,path+"."+f.name);}return Object.freeze(out);}
default:refuse("has no snapshot plan ("+node.name+"); the adapter refuses a value it cannot copy rather than passing it through");}};
const __ef_deepFreeze=v=>{if(v!==null&&typeof v==="object"&&!Object.isFrozen(v)){for(const k of Object.keys(v))__ef_deepFreeze(v[k]);Object.freeze(v);}return v;};
`
	decl := "declare class EfEvidence<E extends string, S, I extends string> { private readonly __ef_evidence: readonly [E, S, I]; }\n"
	for _, d := range r.Program.EvidenceDecls {
		decl += "export type " + d.Name + "<S, I extends string> = S & EfEvidence<" + quoted(d.Name) + ", S, I>;\n"
	}
	return js, decl
}
