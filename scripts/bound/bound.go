// Package bound holds bound.sh, the one body that runs a command under a
// memory bound the kernel enforces (a user-manager scope, else a child
// cgroup of the caller's own, else on darwin none). The shell callers run
// the file; the mutants runner, whose suites run in any checkout, runs its
// text.
package bound

import _ "embed"

// Script is the text of bound.sh, for "sh -c Script bound.sh run MEM -- CMD...".
//
//go:embed bound.sh
var Script string
