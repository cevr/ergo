package compiler

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// This index is compiler-distributed. It never resolves paths through the
// filesystem, Go importer, network or an untrusted user interface file.
//
//go:embed bundled/functions/*.ef bundled/conversions/*.ef bundled/data/*.ef bundled/constants/*.ef bundled/i64/*.ef
var bundledSources embed.FS

type bundledDeclaration struct {
	Source       string
	Dependencies []string
	// Derivation marks a compiler-owned structural derivation. It has no
	// source body: a derive declaration names it and the checker derives a
	// plan from the derived type.
	Derivation *codecDerivation
	// Witness marks the witness type of a derivation (`Json.Codec<X>`, the
	// type of a derived witness of X). It has no source and names nothing
	// outside a contract entry: a law check gives an entry of this type the
	// derivation's two operations. The law check finds it by resolving the
	// entry type's qualified name through the program's imports to this
	// declaration, whose Witness pointer is the identity it compares, so a
	// user type of the same spelling is never captured and no compiler
	// branch reads a spelling (Rust's lang items resolve the same way, an
	// attribute on a declaration mapped to its DefId). It is still a
	// compiler-known library identity (compiler-known constructs audit,
	// 1-P5), which #100's derive-profile syntax retires (T4).
	Witness *codecDerivation
	// Intrinsic names the compiler-owned operation that replaces the body
	// marker of a function source (see admitBundledIntrinsic).
	Intrinsic string
}

var bundledIndex = map[string]map[string]bundledDeclaration{
	"effra/functions":   {"call": {Source: "bundled/functions/call.ef"}, "identity": {Source: "bundled/functions/identity.ef"}, "forwardFile": {Source: "bundled/functions/forward-file.ef"}, "suffixed": {Source: "bundled/functions/suffixed.ef"}},
	"effra/conversions": {"Codec": {Source: "bundled/conversions/codec.ef"}, "witness": {Source: "bundled/conversions/witness.ef", Dependencies: []string{"Codec"}}},
	"effra/data":        {"Option": {Source: "bundled/data/option.ef"}, "Result": {Source: "bundled/data/result.ef"}},
	"effra/constants":   {"defaultSuffix": {Source: "bundled/constants/default-suffix.ef"}},
	"effra/json":        {"codec": {Derivation: jsonCodecDerivation}, "Codec": {Witness: jsonCodecDerivation}},
	i64TextModule:       {"format": {Source: "bundled/i64/format.ef", Intrinsic: i64FormatOp}, "parse": {Source: "bundled/i64/parse.ef", Intrinsic: i64ParseOp}},
}

const bundledInterfaceVersion = "1"
const SemanticProducerIdentity = "effra/checker-abi-10/bundled-interface-5"
const maxBundledDeclarations = 256
const maxBundledReferences = 4096
const maxBundledSourceBytes = 1 << 20

type BundledImport struct {
	Alias string `json:"alias"`
	Path  string `json:"path"`
	Span  Span   `json:"span"`
}

// SourceInfo identifies offsets independently of the caller's import alias.
// Source text remains separately parsed; there is no offset-shifting prelude.
type SourceInfo struct {
	ID      string `json:"id"`
	Module  string `json:"module"`
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
}

type BundledBinding struct {
	Module      string `json:"module"`
	Name        string `json:"name"`
	Declaration string `json:"declaration"`
	Source      string `json:"source"`
	Span        Span   `json:"span"`
	Content     string `json:"content"`
}

type BundledInterfaceInfo struct {
	Module             string `json:"module"`
	InterfaceSchema    int    `json:"interfaceSchema"`
	OwnershipSchema    int    `json:"ownershipSchema"`
	InterfaceHash      string `json:"interfaceHash"`
	SourceInput        string `json:"sourceInput"`
	Producer           string `json:"producer"`
	ImplementationHash string `json:"implementationHash"`
}

func (f *Function) goEmissionName() string {
	if f.Law != nil {
		// A law instance has its own namespace, so no user function can
		// collide with it (review 4, o3).
		return "efLaw_" + strconv.Itoa(f.Law.index)
	}
	if f.codec != nil {
		return "efCodecFunction_" + f.EmissionName
	}
	if f.EmissionName != "" {
		return "efBundledFunction_" + f.EmissionName
	}
	return "efFunction_" + f.Name
}

func (f *Function) jsEmissionName() string {
	if f.Law != nil {
		return "__ef_law_" + strconv.Itoa(f.Law.index)
	}
	if f.codec != nil {
		return "__ef_codec_function_" + f.EmissionName
	}
	if f.EmissionName != "" {
		return "__ef_bundled_function_" + f.EmissionName
	}
	return "__ef_function_" + f.Name
}

func (p *Program) checkedFunctions() []*Function {
	return append(append(append([]*Function{}, p.Functions...), p.BundledFunctions...), p.DerivedFunctions...)
}

func (p *Program) bundledFunction(e *Expr) *Function {
	if e == nil || e.Kind != "member" || e.Left == nil || e.Left.Kind != "name" {
		return nil
	}
	return p.BundledBindings[e.Left.Name][e.Name]
}

func (c *checker) namedFunction(name string) *Function {
	if c.functionModule == "" || c.functionModule == currentModuleIdentity {
		return c.functions[name]
	}
	for _, f := range c.program.BundledFunctions {
		if f.Module == c.functionModule && f.Name == name {
			return f
		}
	}
	return nil
}

// AddSourceInputs supplies the same bounded source provenance to CLI/MCP
// projections. Their existing complete-response byte checks include it.
func (r *Result) AddSourceInputs(response map[string]any) {
	r.AddProducer(response)
	response["producerIdentity"] = r.ProducerIdentity
	response["sources"] = append([]SourceInfo{}, r.Sources...)
	response["bundledBindings"] = append([]BundledBinding{}, r.BundledBindings...)
	response["bundledInterfaces"] = append([]BundledInterfaceInfo{}, r.BundledInterfaces...)
}

// loadBundledImports uses a bounded declaration queue, with aliases as lookup
// bindings only. Each admitted body enters the ordinary checker; interface
// availability by itself does not admit or emit a function body.
func (r *Result) loadBundledImports(source string) {
	p := r.Program
	p.BundledBindings = map[string]map[string]*Function{}
	p.BundledTypeBindings = map[string]map[string]*Record{}
	p.BundledConstantBindings = map[string]map[string]*Constant{}
	p.BundledDerivations = map[string]map[string]*codecDerivation{}
	r.Sources = []SourceInfo{{ID: "source:user", Module: currentModuleIdentity, Digest: formatDigest(source)}}
	r.ProducerIdentity = SemanticProducerIdentity
	aliases := map[string]string{}
	for _, imp := range p.BundledImports {
		if _, exists := bundledIndex[imp.Path]; !exists {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "unsupported bundled module " + imp.Path + "; user package resolution is unavailable", Span: imp.Span})
			continue
		}
		aliases[imp.Alias] = imp.Path
		p.BundledBindings[imp.Alias] = map[string]*Function{}
		p.BundledTypeBindings[imp.Alias] = map[string]*Record{}
		p.BundledConstantBindings[imp.Alias] = map[string]*Constant{}
		p.BundledDerivations[imp.Alias] = map[string]*codecDerivation{}
	}
	type request struct {
		module, member string
		span           Span
	}
	queue := []request{}
	exhausted := false
	// Admission order allocates bundled templates' type identities, so the
	// spelling map is walked in a stable order rather than map order.
	for _, spelling := range slices.Sorted(maps.Keys(p.typeExpressions)) {
		typ := p.typeExpressions[spelling]
		if alias, member, qualified := strings.Cut(typ.Application, "."); qualified && aliases[alias] != "" {
			if len(queue) >= maxBundledReferences {
				exhausted = true
			} else {
				queue = append(queue, request{module: aliases[alias], member: member, span: typ.Span})
			}
		}
	}
	var visit func(*Expr, map[string]bool)
	var block func(*Block, map[string]bool)
	visit = func(e *Expr, locals map[string]bool) {
		if e == nil {
			return
		}
		if e.Kind == "member" && e.Left.Kind == "name" && !locals[e.Left.Name] {
			if module := aliases[e.Left.Name]; module != "" {
				if len(queue) >= maxBundledReferences {
					exhausted = true
				} else {
					queue = append(queue, request{module, e.Name, e.Span})
				}
			}
		}
		forEachExprChild(e, func(child *Expr) { visit(child, locals) })
		block(e.Then, locals)
		block(e.Else, locals)
		for _, arm := range e.Arms {
			bound := cloneBoundNames(locals)
			arm.EachPattern(func(_ int, pattern *MatchPattern) {
				for _, name := range pattern.Bindings {
					bound[name] = true
				}
			})
			block(arm.Body, bound)
		}
	}
	block = func(b *Block, locals map[string]bool) {
		if b == nil {
			return
		}
		bound := cloneBoundNames(locals)
		for _, s := range b.Statements {
			visit(s.Value, bound)
			visit(s.Payload, bound)
			if s.Kind == "let" {
				bound[s.Name] = true
			}
		}
	}
	root := func(f *Function, extras []Param, includeDefaults bool) {
		bound := map[string]bool{}
		for _, param := range append(append([]Param{}, f.Params...), extras...) {
			bound[param.Name] = true
		}
		if includeDefaults {
			for _, param := range f.Params {
				visit(param.defaultExpr, bound)
			}
		}
		block(f.Body, bound)
	}
	for _, f := range p.Functions {
		root(f, nil, true)
	}
	for _, service := range p.Services {
		for _, f := range service.Methods {
			root(f, nil, true)
		}
	}
	for _, constant := range p.Constants {
		visit(constant.Expr, map[string]bool{})
	}
	for _, codec := range p.Codecs {
		if module := aliases[codec.Alias]; module != "" {
			if len(queue) >= maxBundledReferences {
				exhausted = true
			} else {
				queue = append(queue, request{module, codec.Member, codec.DerivationSpan})
			}
		}
	}
	for _, provider := range p.Providers {
		for _, f := range provider.Methods {
			// Implementation declarations never own defaults. Their default
			// syntax is rejected by signature admission and adds no import roots.
			root(f, provider.Params, false)
		}
	}
	if len(p.Imports) > 0 && r.Target == "go" {
		// Nullable native values and native errors adapt through bundled
		// Option; there is no host-only nullable type.
		queue = append(queue, request{module: hostOptionModule, member: hostOptionMember})
	}
	loaded := map[string]bool{}
	if exhausted {
		r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "bundled reference admission exceeds budget", Span: Span{}})
		return
	}
	bytes := 0
	for head := 0; head < len(queue); head++ {
		req := queue[head]
		key := req.module + "/" + req.member
		if loaded[key] {
			continue
		}
		entry := bundledIndex[req.module][req.member]
		if entry.Derivation != nil {
			loaded[key] = true
			identity := "derivation:" + req.module + ":module:" + req.member
			content := formatDigest(identity + "\x00" + entry.Derivation.Profile + "\x00" + entry.Derivation.Wire + "\x00" + entry.Derivation.DecodeFailure + "\x00" + entry.Derivation.EncodeFailure)
			for alias, module := range aliases {
				if module == req.module {
					p.BundledDerivations[alias][req.member] = entry.Derivation
				}
			}
			r.BundledBindings = append(r.BundledBindings, BundledBinding{Module: req.module, Name: req.member, Declaration: identity, Content: content})
			continue
		}
		if entry.Witness != nil {
			// A contract entry's type is never a request (skipType registers
			// nothing), so any request for a witness type is a use outside one.
			loaded[key] = true
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: req.module + "." + req.member + " is the witness type of " + entry.Witness.identity() + ": it names only a contract entry's type, qualified by an import alias of " + req.module + "; a value of it is a derive declaration", Span: req.span})
			continue
		}
		if entry.Source == "" {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "unknown bundled declaration " + key, Span: req.span})
			continue
		}
		data, err := bundledSources.ReadFile(entry.Source)
		bytes += len(data)
		if err != nil || bytes > maxBundledSourceBytes || len(loaded) >= maxBundledDeclarations {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "bundled source admission unavailable or exceeds budget", Span: req.span})
			return
		}
		bundle, diagnostics := parse(string(data))
		if len(diagnostics) != 0 || bundle == nil || len(bundle.Items) != 1 || (len(bundle.Functions) == 0 && len(bundle.Records) == 0 && len(bundle.Enums) == 0 && len(bundle.Constants) == 0) {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "invalid distributed function source " + key, Span: req.span})
			return
		}
		loaded[key] = true
		for _, dependency := range entry.Dependencies {
			if len(queue) >= maxBundledReferences {
				r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "bundled declaration closure exceeds budget", Span: req.span})
				return
			}
			queue = append(queue, request{req.module, dependency, req.span})
		}
		name, identity, source, span := "", "", "source:"+key, Span{}
		if len(bundle.Functions) == 1 {
			f := bundle.Functions[0]
			if !admitBundledIntrinsic(entry.Intrinsic, f) {
				r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "invalid distributed function source " + key, Span: req.span})
				return
			}
			name, identity, span = f.Name, "function:"+req.module+":module:"+f.Name, f.DeclSpan
			f.Module, f.SourceID, f.Identity = req.module, source, identity
			sum := sha256.Sum256([]byte(identity))
			f.EmissionName = "bundle_" + hex.EncodeToString(sum[:8])
			p.BundledFunctions = append(p.BundledFunctions, f)
			for alias, module := range aliases {
				if module == req.module {
					p.BundledBindings[alias][name] = f
				}
			}
		} else if data := append(append([]*DataDeclaration{}, bundle.Records...), bundle.Enums...); len(data) == 1 {
			r := data[0]
			name, identity, span = r.Name, "template:"+req.module+":module:"+r.Name, r.Span
			r.Module, r.SourceID, r.Identity = req.module, source, identity
			sum := sha256.Sum256([]byte(identity))
			r.EmissionName = "bundle_" + hex.EncodeToString(sum[:8])
			p.BundledTemplates = append(p.BundledTemplates, r)
			for alias, module := range aliases {
				if module == req.module {
					p.BundledTypeBindings[alias][name] = r
				}
			}
		} else if len(bundle.Constants) == 1 {
			constant := bundle.Constants[0]
			name, identity, span = constant.Name, constantIdentity(req.module, constant.Name), constant.Span
			constant.Module, constant.SourceID, constant.Identity = req.module, source, identity
			p.Constants = append(p.Constants, constant)
			for alias, module := range aliases {
				if module == req.module {
					p.BundledConstantBindings[alias][name] = constant
				}
			}
		} else {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "unsupported distributed declaration shape", Span: req.span})
			return
		}
		if name != req.member {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Code: "EF126", Message: "distributed declaration index mismatch", Span: req.span})
			return
		}
		for name, typ := range bundle.typeExpressions {
			p.typeExpressions[name] = typ
		}
		content := formatDigest(string(data))
		r.Sources = append(r.Sources, SourceInfo{ID: source, Module: req.module, Digest: content, Version: bundledInterfaceVersion})
		r.BundledBindings = append(r.BundledBindings, BundledBinding{Module: req.module, Name: name, Declaration: identity, Source: source, Span: span, Content: content})
		// Dependencies use checked module members, rather than arbitrary source
		// lookup. The first distribution has self-contained ordinary helpers;
		// unsupported names are diagnosed by the common checker below.
	}
	slices.SortFunc(r.BundledBindings, func(a, b BundledBinding) int { return compareStrings(a.Declaration, b.Declaration) })
	slices.SortFunc(r.Sources, func(a, b SourceInfo) int { return compareStrings(a.ID, b.ID) })
	if len(r.BundledBindings) > 0 {
		h := sha256.New()
		fmt.Fprint(h, r.Revision, "\x00", r.Target)
		for _, b := range r.BundledBindings {
			fmt.Fprint(h, "\x00", b.Declaration, "\x00", b.Content, "\x00", bundledInterfaceVersion)
		}
		r.Revision = hex.EncodeToString(h.Sum(nil))
	}
}

func cloneBoundNames(locals map[string]bool) map[string]bool {
	copy := make(map[string]bool, len(locals))
	for name, value := range locals {
		copy[name] = value
	}
	return copy
}

func compareStrings(a, b string) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
