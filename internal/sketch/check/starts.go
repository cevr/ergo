package check

import (
	"slices"

	v1 "ergo.local/prototype/runtime/v1"
)

// StartsTasks reports whether code of p may start a task: a goroutine that
// runs while the task that started it goes on (FORK-REFFUSE). A Go package
// (import go) may, unless it is pure (pureGoPackage); so may a package with an extern whose runtime body may
// start a goroutine (v1.StartsTasks: the reviewed table of runtime/rt,
// runtime/v1 and its leaves) or whose body was not reviewed (a module's
// own body, a user extern of a Go package's function). A Go builtin
// (append, copy, …) starts none. The rule is the package's, not the
// call's: an extern a program never calls still counts, so the fact needs
// no call graph of the program and errs toward "starts".
//
// A program none of whose packages starts a task runs all of its code on
// one task, so no value of it is reached from two goroutines at once: the
// lowering may update its sync.Refs with no lock.
func StartsTasks(p *Package) bool {
	if p == nil {
		return false
	}
	if p.Host() {
		return !pureGoPackage(p.Path)
	}
	for _, f := range p.Funcs {
		if f.Decl == nil || f.Decl.Extern == nil {
			continue
		}
		path, name := f.Decl.Extern.Split()
		if path == "" {
			continue // a Go builtin
		}
		if starts, _ := v1.StartsTasks(path, name); starts {
			return true
		}
	}
	return false
}

// pureGoPackage reports whether the Go package path is pure (v1.PureImports:
// math/bits, strings, …): it computes on values and starts no goroutine.
// Follow-up: POLL-ENTRY's per-function fact (Footprint.Inert, MAPCOPY
// 492e4045d: a Go call that is memory-only and takes no function) answers
// this for any Go package, with no list.
func pureGoPackage(path string) bool {
	return slices.Contains(v1.PureImports, path)
}
