package compiler

import "strings"

// spike-where prototype (never merged): where-clause dispatch.
//
// A function may declare `where T.method: fn(...) -> R`. The parser
// elaborates each constraint into a trailing hidden callable parameter
// (Param.witness) and rewrites `T.method` in the body to that parameter. At
// a call site the checker binds T from the authored arguments, then resolves
// each witness through the owner of T's binding:
//
//   - T bound to the caller's own type parameter U: the caller's witness for
//     U.method (constraint propagation; the caller must declare it);
//   - T bound to a nominal type N: the receiver method `fn (x: N) method`
//     declared by N's owner module (the current module for its own types, a
//     bundled module for predeclared types);
//   - anything else (callables, effects, handles, generic applications in
//     this prototype): no owner method, so the call is refused (EF160).
//
// The resolved witness is appended to the call's arguments, so both
// emitters, reachability and the .d.mts see an ordinary argument. Nothing
// here names a particular method: the method name comes from the where
// clause the library author wrote.

// authoredParams is the parameter prefix a call site writes.
func authoredParams(params []Param) []Param {
	for i, p := range params {
		if p.witness {
			return params[:i]
		}
	}
	return params
}

func (c *checker) resolveWitnesses(e *Expr, f *Function, typeBindings map[TypeID]TypeID, parameterIDs []TypeID, argumentTypes []checkedExpression, env localEnv, inEffect bool) {
	for i, p := range f.Params {
		if !p.witness {
			continue
		}
		var variable TypeID
		for _, tp := range f.TypeParameters {
			if tp.Name == p.whereType {
				variable = tp.typeID
			}
		}
		if variable == invalidTypeID {
			c.diagnostic("EF160", "where clause names "+p.whereType+", which is not a type parameter of "+f.Name, p.Span)
			continue
		}
		actual, ok := typeBindings[variable]
		if !ok {
			continue
		}
		arg, owner := c.witnessArgument(e, p, actual)
		if arg == nil {
			name := c.displayTypeID(actual)
			hint := "; " + name + " has no owner module that can declare methods"
			if node := c.node(actual); node != nil && node.Kind == "type-variable" {
				hint = "; add `where " + name + "." + p.whereMethod + ": ...` to the calling function's signature"
			} else if c.ownsDeclaration(name) {
				hint = "; declare `fn (value: " + name + ") " + p.whereMethod + "(...)` beside " + name + ", or derive it"
			}
			c.diagnostic("EF160", name+" has no method "+p.whereMethod+": "+f.Name+" requires "+p.whereType+"."+p.whereMethod+": "+p.Type+hint, e.Span)
			continue
		}
		var checked checkedExpression
		if owner != nil {
			checked = c.checkedFunction(owner, true, false)
			checked.setOwnership(nil)
			arg.ResolvedFunction = owner
			arg.Text = "function"
		} else {
			checked = c.expr(arg, env, inEffect)
		}
		if i < len(parameterIDs) && !c.assignable(checked.valueID(), parameterIDs[i], 0) {
			have := "a different type"
			if owner != nil {
				types := []string{}
				for _, q := range owner.Params {
					types = append(types, q.Type)
				}
				have = "fn(" + strings.Join(types, ", ") + ") -> " + owner.Return
			}
			c.diagnostic("EF160", "method "+c.displayTypeID(actual)+"."+p.whereMethod+" is "+have+", but "+f.Name+" requires "+p.whereType+"."+p.whereMethod+": "+p.Type+" with "+p.whereType+" = "+c.displayTypeID(actual), e.Span)
			continue
		}
		argumentTypes[i] = checked
		e.Args = append(e.Args, arg)
		e.whereWitnesses++
		if e.BoundArguments != nil {
			e.BoundArguments = append(e.BoundArguments, arg)
		}
		if e.ArgumentParameters != nil {
			e.ArgumentParameters = append(e.ArgumentParameters, i)
		}
	}
}

// witnessArgument returns the expression that supplies p for a binding of
// its type parameter to actual, and the owner method when it is a function.
func (c *checker) witnessArgument(e *Expr, p Param, actual TypeID) (*Expr, *Function) {
	node := c.node(actual)
	if node == nil {
		return nil, nil
	}
	if node.Kind == "type-variable" {
		caller := c.reportingFunction
		if caller == nil {
			return nil, nil
		}
		for _, tp := range caller.TypeParameters {
			if tp.typeID != actual {
				continue
			}
			for _, q := range caller.Params {
				if q.witness && q.whereType == tp.Name && q.whereMethod == p.whereMethod {
					return &Expr{Kind: "name", Name: q.Name, Span: e.Span, Extent: e.Span, binding: q.binding}, nil
				}
			}
		}
		return nil, nil
	}
	name := node.Name
	if name == "" {
		return nil, nil
	}
	for _, candidate := range c.program.Functions {
		if candidate.Receiver == name && candidate.Method == p.whereMethod {
			return &Expr{Kind: "name", Name: candidate.Name, Span: e.Span, Extent: e.Span}, candidate
		}
	}
	for _, candidate := range c.program.BundledFunctions {
		if candidate.Receiver == name && candidate.Method == p.whereMethod {
			return &Expr{Kind: "name", Name: candidate.Name, Span: e.Span, Extent: e.Span}, candidate
		}
	}
	return nil, nil
}

// explicitTypeArguments instantiates a generic module function explicitly at
// a Go call (spike-where prototype). Variant markers take no type arguments
// (SH1), so Go cannot infer a parameter that appears only inside an enum
// type; the Effra checker already knows every binding.
func (g *goEmitter) explicitTypeArguments(f *Function, bindings map[TypeID]goLayout) string {
	if f == nil || len(f.TypeParameters) == 0 || g.program.semantic == nil {
		return ""
	}
	parts := []string{}
	for _, tp := range f.TypeParameters {
		layout, ok := bindings[tp.typeID]
		if !ok {
			return ""
		}
		parts = append(parts, layout.render(g.program.semantic))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// checkReceiverOwner admits a receiver method only in the module that owns
// the receiver type (no orphan methods, Roc and Go rule). In this prototype a
// user module owns exactly its own records and enums; a bundled module owns
// the predeclared types it is indexed for.
func (c *checker) checkReceiverOwner(f *Function) {
	if f.Receiver == "" || (f.Module != "" && f.Module != currentModuleIdentity) {
		return
	}
	for _, data := range append(append([]*DataDeclaration{}, c.program.Records...), c.program.Enums...) {
		if data.Name == f.Receiver {
			return
		}
	}
	c.diagnostic("EF160", "receiver method "+f.Method+" on "+f.Receiver+": methods are declared only by the module that owns "+f.Receiver, f.Span)
}

// primitiveMethodsModule is the bundled owner module of the predeclared
// types in this prototype.
const primitiveMethodsModule = "effra/primitive-methods"

func programHasWhere(p *Program) bool {
	for _, f := range p.Functions {
		for _, q := range f.Params {
			if q.witness {
				return true
			}
		}
	}
	return false
}

func (c *checker) ownsDeclaration(name string) bool {
	for _, data := range append(append([]*DataDeclaration{}, c.program.Records...), c.program.Enums...) {
		if data.Name == name {
			return true
		}
	}
	return false
}
