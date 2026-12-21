package eval

import (
	"fmt"
	"sort"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Initialization (plan section 4: initialization is an execution
// dependency). The native runner runs every package's initializers before
// its first test: each imported package's before the package that imports
// it, and within a package in Info.InitOrder, Go's order. Check-time
// evaluation runs the same set in the same order, all of them, not only
// those an obligation reads, so an initializer that defects is never left
// out to make the two agree. An initializer whose footprint is not empty,
// or that uses a form the evaluator does not run, skips every obligation:
// no obligation runs under a world the native runner would not build.

// initSteps is the initializer bound (runtime.md, Tests 9): it bounds the
// work of a run's package initializers, all of them together, apart from
// each obligation's budget; as foldLetSteps bounds one let a fold reads, a
// world a law reads may take more than one obligation's budget to build.
// When the obligation budget is larger, the initializers have that.
var initSteps int64 = 50_000_000

// initFailure is why the initializers did not all run.
type initFailure struct {
	status Status
	reason string
	site   Site
}

// initStopsRun is the one decision of whether res ends the run: only a
// defect or an exhausted budget in the package's initialization does, and
// then every later obligation is not run. A defect in a test's or law's
// body fails only that obligation and the run goes on: the package's
// world (globals, a machine's initial values and entries) is built before
// any obligation and is immutable (S108: Ergo has no mutable package
// state), while each obligation starts in a fresh task state (rootTask)
// with its own budget (begin), so no defect can reach a later one.
func initStopsRun(initFail *initFailure, res Result) bool {
	return initFail != nil && (res.Status == Defect || res.Status == Incomplete)
}

// initialize runs the initializers of pkg and of every package it
// imports, and binds their lets in in.globals.
func (in *interp) initialize(pkg *check.Package) *initFailure {
	in.globals = map[*check.Var]*slot{}
	// The initializers run once a run, under a bound of their own
	// (initSteps), not one obligation's: an obligation's budget bounds the
	// work of its own cases, and a package let that decodes a large text
	// is the world every obligation reads (LITERAL-LET). The first
	// obligation's begin starts its own budget after them.
	steps := in.budget.Steps
	if !in.strictMapper {
		in.budget.Steps = max(steps, initSteps)
	}
	in.begin()
	defer func() { in.budget.Steps = steps }()
	var order []*check.Package
	seen := map[*check.Package]bool{}
	var visit func(p *check.Package)
	visit = func(p *check.Package) {
		if p == nil || seen[p] || p.Host() || p.Info == nil {
			return
		}
		seen[p] = true
		for _, dep := range imports(p) {
			visit(dep)
		}
		order = append(order, p)
	}
	visit(pkg)
	for _, p := range order {
		if f := in.initPackage(p); f != nil {
			return f
		}
	}
	// Then each package's machines' initial values, in the same order
	// (lower/decls.go initFunc).
	for _, p := range order {
		if f := in.initMachines(p); f != nil {
			return f
		}
	}
	return nil
}

// imports are the packages p names, sorted by path, as gc orders the
// initialization of a package's imports. An import is used (an unused
// one is a diagnostic), so its name is in Uses.
func imports(p *check.Package) []*check.Package {
	var out []*check.Package
	seen := map[*check.Package]bool{}
	for _, o := range p.Info.Uses {
		if pn, ok := o.(*check.PkgName); ok && pn.Pkg != nil && !seen[pn.Pkg] {
			seen[pn.Pkg] = true
			out = append(out, pn.Pkg)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// initPackage runs p's initializers in InitOrder.
func (in *interp) initPackage(p *check.Package) *initFailure {
	if len(p.Info.InitOrder) == 0 {
		return nil
	}
	specs := map[syntax.Expr]*syntax.VarSpec{}
	decls := map[*syntax.VarSpec]*syntax.VarDecl{}
	for _, f := range p.Files() {
		for _, d := range f.Decls {
			vd, ok := d.(*syntax.VarDecl)
			if !ok {
				continue
			}
			for _, s := range vd.Specs {
				decls[s] = vd
				for _, v := range s.Values {
					specs[v] = s
				}
			}
		}
	}
	done := map[*syntax.VarSpec]bool{}
	for _, ini := range p.Info.InitOrder {
		if in.skipInitExpr != nil && ini.Value == in.skipInitExpr {
			continue
		}
		spec := specs[ini.Value]
		if spec == nil {
			ice("the initializer at %d of %s has no let", ini.Value.Pos(), p.Path)
		}
		if done[spec] {
			continue
		}
		done[spec] = true
		decl := decls[spec]
		site := in.site(p, decl, spec.Pos())
		if decl.Extern != nil {
			return &initFailure{Skipped, fmt.Sprintf("the package let at %s is a Go value, which check-time evaluation never reads", siteText(site)), site}
		}
		// An opaque footprint (a Go function, a function value, an
		// operation) is decided at the call, as in any body: a native
		// runs, anything else is a skip at its site (ORACLE O2).
		if fp := p.Info.Footprints[spec]; fp.Opaque && !fp.Tasks && len(fp.Caps) == 0 {
		} else if why := in.impure(p, spec); why != "" {
			return &initFailure{Skipped, fmt.Sprintf("the package initializer at %s cannot run at check time: %s", siteText(site), why), site}
		}
		fr := in.newFrame(p, decl)
		ab := in.letSpec(fr, spec)
		if ab != nil {
			at := in.site(ab.pkg, ab.decl, ab.at)
			switch ab.kind {
			case ctlDefect:
				return &initFailure{Defect, "a package initializer hit a defect: " + ab.msg, at}
			case ctlExhausted:
				if in.steps-in.stepsAt >= in.budget.Steps {
					return &initFailure{Incomplete, fmt.Sprintf("the package initializers of %s used the initializer bound of %d steps (the bound of the initializers, not a law's budget)", p.Path, in.budget.Steps), at}
				}
				return &initFailure{Incomplete, "a package initializer: " + ab.msg, at}
			case ctlUnsupported:
				return &initFailure{Skipped, fmt.Sprintf("the package initializer at %s cannot run at check time: %s", siteText(site), ab.msg), site}
			case ctlFail, ctlEscape:
				return &initFailure{Defect, "a package initializer failed: " + describeWithRoot(in.root, ab.val), at}
			}
			ice("the control %d left a package initializer", ab.kind)
		}
		fr.vars.each(func(v *check.Var, s *slot) {
			s.lend()
			in.globals[v] = s
		})
	}
	return nil
}

func siteText(s Site) string {
	return fmt.Sprintf("%s:%d:%d", s.File, s.Line, s.Column)
}
