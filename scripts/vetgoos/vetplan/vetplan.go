// Package vetplan is the one place the repository's go vet plan lives: every
// package with every analyzer, but the packages the frozen Stage 0 lowering
// generates (internal/linked) without unreachable and assign, where its output
// has unreachable code and self-assignments (known-reds.md, stage 0, frozen),
// and every other analyzer stays on there. The repository gate (scripts/gate)
// and vetgoos both read it, so neither can drift from the other.
package vetplan

import "strings"

// Generated is the import path of the subtree the frozen Stage 0 lowering
// generates; go vet's unreachable and assign analyzers fire on its output.
const Generated = "internal/linked"

// Disabled are the vet analyzer flags the plan turns off for Generated's
// packages only.
var Disabled = []string{"-unreachable=false", "-assign=false"}

// IsGenerated reports whether pkg, an import path from go list
// (module-qualified, such as github.com/cevr/ergo/internal/linked/compiler),
// is in the generated subtree. It matches the /internal/linked segment the
// gate's grep matches.
func IsGenerated(pkg string) bool {
	return pkg == Generated ||
		strings.HasSuffix(pkg, "/"+Generated) ||
		strings.Contains(pkg, "/"+Generated+"/")
}

// GateScript returns the sh -c text of the gate's go vet step: every package
// but the generated subtree, then the generated subtree without Disabled's
// analyzers.
func GateScript() string {
	return `go vet $(go list ./... | grep -v -e '/` + Generated + `$' -e '/` + Generated + `/') && go vet ` + strings.Join(Disabled, " ") + ` ./` + Generated + `/...`
}
