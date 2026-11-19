package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Monomorphic instances (MONO1; plan IR-G §3 item 13). A call of a generic
// function, or of a method of a generic record, whose type arguments are
// all known Go types goes to a plain copy of the callee for those type
// arguments: a Go function with no type parameter, so Go compiles it as
// written, with no GC-shape stencil and no dictionary. Inside a copy every
// type parameter is a Go type, so a generic call there whose type
// arguments name the copy's own parameters is a known instance too, and
// the copies close over the program's instances.
//
//   - The copy is keyed by the callee and the Go spelling of its
//     type-kinded arguments, so two instantiations whose substituted
//     bodies are equal (the same Go types) share one function, and the
//     count of copies is bounded by the distinct instances, never by the
//     call sites. Row arguments are erased in Go, so they key nothing: the
//     stenciled form shares one body across rows too.
//   - A method of a generic record is copied as a plain function that
//     takes its receiver first; its call passes the receiver (its address
//     for a *T method, as the method call does).
//   - An instance used as a value, Fn[int], names its copy the same way.
//   - The instances are finite: the checker refuses an instantiation
//     cycle, a polymorphic recursion, before lowering (S108,
//     check/mono.go), so no copy instantiates a growing argument.
//   - What stays stenciled: a call with a type argument that names a type
//     parameter of a generic caller that is not a copy, a callee with
//     owned parameters (its wrapper copies them, values.go V5), a call to
//     an owned body, a known-callback variant (known.go), a known-record
//     copy (record.go), a checked Close, a native or extern body, and a
//     test build (shortcuts.go: the test build takes the reference).
//
// A copy is the generic body lowered again with each type parameter bound
// to its Go type (typeCtx.mono): its //line directives, polls, failures
// and defects are the generic function's own, so a defect report names
// the same Ergo frames. A witness parameter (witness.go) is still passed
// as a value.
//
// The copy's name is its callee's reserved base (reserveMono, in the
// naming pass) with "_i" and the instance's number: the namer never gives
// a local or another package entity a name of that form (namer.taken), so
// no name the pass did not reserve can capture one.
//
// The reference is genericLowering "stencil", set by a test or by a build
// with -ldflags=-X=ergo.local/prototype/internal/sketch/lower.genericLowering=stencil:
// every generic call takes the Go generic function, and Go stencils it.
// TestGenericLoweringsAgree runs generated generic programs under both and
// against a model.
//
// Prior art: Rust, C++, MLton and MoonBit monomorphize every instance;
// .NET shares code among reference types and specializes value types; Go
// stencils by GC shape with a dictionary; Swift passes witness tables and
// specializes as an optimization; OCaml has one uniform representation.
// Gleam, ReScript and Elixir erase types on a dynamic host and have
// nothing to instantiate.
var genericLowering string

// monoKey is one copy: the callee and its Go type arguments.
type monoKey struct {
	f    *check.Func
	args string
}

// monoBase is the reserved naming-pass key of f's copies.
func monoBase(f *check.Func) pkgKey { return pkgKey{"mono", f} }

// monoCandidate reports a function whose calls may go to a copy: generic
// (its own type-kinded parameters, or a method's receiver's), with an Ergo
// body, no extern, no native body, not a checked Close, not main, no
// owned parameter and no Go row (a Slot or held row).
func (l *lowerer) monoCandidate(f *check.Func) bool {
	if f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Pkg == nil || f.Pkg.Info == nil || f.Name == "main" {
		return false
	}
	generic := false
	for _, tp := range f.Sig.TParams {
		if tp.Kind == check.KindType {
			generic = true
		}
	}
	// A Slot or held row is a Go type parameter (rowslot.go) that the
	// copy would erase: Bad[F] would be Bad[error] in the copy and
	// Bad[E0] at its caller. The function stays stenciled, as the
	// inlining and the known-record copies leave it.
	if !generic || isClose(f) || nativeOf(f) != nil || len(l.ownedParams(f)) > 0 || l.hasGoRow(f.Sig) {
		return false
	}
	return true
}

// reserveMono reserves, in the naming pass, the base name of the copies of
// every candidate function of pkgs: the function's name, after its
// receiver record's for a method.
func (l *lowerer) reserveMono(pkgs []*check.Package) {
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if !l.monoCandidate(f) {
				continue
			}
			base := f.Name
			if td, _ := l.methodReceiver(f); td != nil {
				base = td.tn.Name + strings.ToUpper(f.Name[:1]) + f.Name[1:]
			}
			name := l.pkgName(monoBase(f), base+"Mono")
			if l.names.monoBases == nil {
				l.names.monoBases = map[string]bool{}
			}
			l.names.monoBases[name] = true
		}
	}
}

// monoAt is the copy that a use of f at the type arguments args goes to,
// made and queued for emission at its first use; nil when the use takes
// the generic function. x and c are the call, or nil for an instance used
// as a value. It is the admission function of the shortcut mono-instance
// (shortcuts.go).
func (fc *funcCtx) monoAt(x *syntax.CallExpr, c *check.Call, f *check.Func, args []check.Type) *specCopy {
	if c != nil {
		if c.Kind != check.CallFunc || c.Func != f || c.Site != nil || c.StartsTask {
			return nil
		}
		if fc.l.vals != nil && fc.l.vals.ownCall[x] {
			return nil // the owned body (values.go, V5)
		}
	}
	if !fc.l.takes("mono-instance") {
		return nil
	}
	sp := fc.monoFor(f, args)
	if sp != nil && x != nil {
		fc.monoWitnesses(sp, fc.l.info.Instances[x])
	}
	return sp
}

// monoWitnesses decides, at the first call that names the copy sp, whether
// sp takes its witness parameters: it takes none when every witness of
// the call's instance inst is known here (monoWitness), and then
// builds each it needs from those (decls.go). The copy is keyed by its Go
// types, and the implementing functions of a type's operations are one
// per type (coherence), so a later call's witnesses are the same
// functions. A copy whose first call passes a witness it does not know
// keeps the parameters for every call.
func (fc *funcCtx) monoWitnesses(sp *specCopy, inst *check.Instance) {
	if sp.witsDecided {
		return
	}
	sp.witsDecided = true
	params := witnessParams(sp.f.Sig)
	if len(params) == 0 || inst == nil || inst.Func != sp.f || witnessLowering == "dynamic" {
		return
	}
	wits := map[*check.TypeParam]*check.Witness{}
	for _, tp := range params {
		if isWireParam(tp) {
			return
		}
		for j := range inst.Witnesses {
			if inst.Witnesses[j].Param == tp {
				wits[tp] = fc.monoWitness(&inst.Witnesses[j])
			}
		}
		if wits[tp] == nil {
			return
		}
	}
	sp.wits = wits
}

// copyIsPure reports a copy sp of f for an instance whose witnesses are
// known (monoWitnesses) and whose frame is pure once they are: f's
// footprint is empty but for the operations of its type parameters
// (check.Footprint.TypeParams), and each of those is a function of the
// instance's witness whose own footprint is empty. Such a frame does not
// poll (rows.md, Footprints 3: a call specialised to a known function
// with an empty footprint is pure), so a probe loop that the table's size
// bounds runs no cancellation check (MAP-PROVIDER-PROBE c).
//
// An operation's function may itself be generic with witnesses of its own
// (the Ask of a provider generic over the provider it wraps,
// instanceWitness): it is pure when its frame is, by the same rule over
// its instance's witnesses, as deep as the instance tree (finite, S108).
func copyIsPure(f *check.Func, sp *specCopy) bool {
	if sp == nil || sp.wits == nil {
		return false
	}
	return frameIsPure(f, func(tp *check.TypeParam) *check.Witness { return sp.wits[tp] })
}

// frameIsPure reports f's frame pure when each type parameter's witness
// is wit's: copyIsPure's rule.
func frameIsPure(f *check.Func, wit func(*check.TypeParam) *check.Witness) bool {
	if f.Pkg == nil || f.Pkg.Info == nil {
		return false
	}
	fp, ok := f.Pkg.Info.Footprints[f.Decl]
	if !ok || len(fp.Caps) > 0 || fp.Tasks || fp.OpaqueRest || len(fp.Params) > 0 {
		return false
	}
	for _, i := range fp.TypeParams {
		if i >= len(f.Sig.TParams) {
			return false
		}
		w := wit(f.Sig.TParams[i])
		if w == nil {
			return false
		}
		for _, op := range w.Ops {
			g := op.Func
			if g == nil || g.Decl == nil || g.Pkg == nil || g.Pkg.Info == nil {
				return false
			}
			if op.Inst != nil && len(op.Inst.Witnesses) > 0 {
				inst := op.Inst
				if !frameIsPure(g, func(tp *check.TypeParam) *check.Witness {
					for j := range inst.Witnesses {
						if inst.Witnesses[j].Param == tp && !mentionsTypeParam(inst.Witnesses[j].Arg) {
							return &inst.Witnesses[j]
						}
					}
					return nil
				}) {
					return false
				}
				continue
			}
			if gfp, ok := g.Pkg.Info.Footprints[g.Decl]; !ok || !gfp.Empty() {
				return false
			}
		}
	}
	return true
}

// monoWitness is w as a witness whose every operation is a package
// function (staticWitness): w itself, or, when w's argument is a type
// parameter of a copy whose witness for it is known (fc.static), that
// witness's functions for w's operations; nil otherwise.
func (fc *funcCtx) monoWitness(w *check.Witness) *check.Witness {
	if staticWitness(w) || fc.instanceWitness(w) {
		return w
	}
	tp, ptr := paramSource(w.Arg)
	if tp == nil || ptr || fc.static[tp] == nil {
		return nil
	}
	st := fc.static[tp]
	out := &check.Witness{Param: w.Param, Arg: st.Arg}
	for _, op := range w.Ops {
		own := staticOp(st, op.Name)
		if own == nil {
			return nil
		}
		out.Ops = append(out.Ops, *own)
	}
	if !staticWitness(out) {
		return nil
	}
	return out
}

// instanceWitness reports a witness w whose argument is a closed instance
// of a generic Ergo type (GWrap[Leaf]) and whose every operation is a
// package function, generic or not, at an instance whose own witnesses
// are known in turn (monoWitness): a provider generic over the provider
// it wraps (OPS-ADAPTER). Its operation is then the implementing
// function's copy for its instance, which takes no witness either, so a
// closed stack of such providers is a chain of static calls.
//
// The recursion follows the checker's instance tree, whose witnesses'
// arguments are the type arguments of w's argument: it is as deep as the
// type is nested, and finite (the checker refuses an instantiation
// cycle, S108). It makes no copy beyond the instances' own: each copy is
// keyed by its Go types (monoKey), one per distinct instance, so a stack
// of depth d has d copies with or without the static calls
// (TestProviderStackCallsAreStatic counts them).
func (fc *funcCtx) instanceWitness(w *check.Witness) bool {
	if w == nil || len(w.Ops) == 0 || mentionsTypeParam(w.Arg) {
		return false
	}
	n, ok := w.Arg.(*check.Named)
	if !ok || len(n.TArgs) == 0 || n.Obj.Pkg == nil || n.Obj.Pkg.Host() || isOps(n) {
		return false
	}
	for _, op := range w.Ops {
		if op.Func == nil || op.Sig == nil {
			return false
		}
		if op.Inst == nil {
			if len(op.Func.Sig.TParams) > 0 {
				return false
			}
			continue
		}
		if mentionsTypeParamList(op.Inst.TypeArgs) {
			return false
		}
		for i := range op.Inst.Witnesses {
			if fc.monoWitness(&op.Inst.Witnesses[i]) == nil {
				return false
			}
		}
	}
	return true
}

// monoFor is the copy of f for the type arguments args (the checker's, in
// f's type-parameter order), or nil when f has none or an argument names a
// type parameter that is no Go type here.
func (fc *funcCtx) monoFor(f *check.Func, args []check.Type) *specCopy {
	l := fc.l
	base, ok := l.pkgNames[monoBase(f)]
	if !ok {
		return nil
	}
	fd := l.funcDecl(f)
	if fd.extern != "" {
		return nil
	}
	typeArgs := map[*check.TypeParam]string{}
	bound := map[*check.TypeParam]check.Type{}
	var spelled []string
	for i, tp := range f.Sig.TParams {
		if tp.Kind != check.KindType {
			continue
		}
		if i >= len(args) {
			return nil
		}
		if mentionsTypeParam(args[i]) && !fc.mono {
			return nil
		}
		g := fc.goType(args[i])
		typeArgs[tp] = g
		spelled = append(spelled, g)
		if t := fc.boundType(args[i]); !mentionsTypeParam(t) {
			bound[tp] = t
		}
	}
	if len(spelled) == 0 {
		return nil
	}
	key := monoKey{f, strings.Join(spelled, "\x00")}
	if sp := l.monos[key]; sp != nil {
		return sp
	}
	if l.monos == nil {
		l.monos = map[monoKey]*specCopy{}
		l.monoCount = map[*check.Func]int{}
	}
	l.monoCount[f]++
	name := base + "_i" + strconv.Itoa(l.monoCount[f])
	if l.names.used[name] {
		ice(f.Decl.Name, "the copy name %s is a reserved package name", name)
	}
	l.names.used[name] = true
	sp := &specCopy{f: f, fd: fd, name: name, param: -1, typeArgs: typeArgs, bound: bound}
	l.monos[key] = sp
	l.took("mono-instance")
	l.pending = append(l.pending, func() { l.emitBody(fd, false, sp, false) })
	return sp
}

// isMonoName reports a name of the form base_iN for a reserved copy base:
// the namer gives such a name to no local and no package entity.
func (n *namer) isMonoName(name string) bool {
	i := strings.LastIndex(name, "_i")
	if i <= 0 || i+2 >= len(name) {
		return false
	}
	for _, r := range name[i+2:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return n.monoBases[name[:i]]
}
