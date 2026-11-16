package lower

// IR builder: owned parameters (V5) on the IR path (IR-OWN). A function
// whose parameter the value rule owns lowers twice (decls.go): its body,
// under a name of its own, takes each owned argument as it is passed and
// may write it in place; a wrapper under the function's name copies each
// owned argument, then calls the body. The owned body is an IR body like
// any other (ir.go body takes its Go name); the wrapper stays a generated
// helper, as a type's copy function does (ir_copy.go). Which call passes
// its owned arguments unshared is the shared analysis's fact
// (valueFacts.ownCall, values.go); the IR only reads it.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// ownedName is the Go name the call x of f calls: the owned body when x
// is an owned call (V5), which passes each owned argument unshared (a copy
// the value rule makes, or a value handed over), as the emitter's
// callText; any other call calls name, the wrapper that copies them.
func (b *irBuilder) ownedName(x *syntax.CallExpr, f *check.Func, name string) string {
	if b.l.vals == nil || !b.l.vals.ownCall[x] {
		return name
	}
	return b.l.pkgName(ownedKey(f), f.Name+"Owned")
}
