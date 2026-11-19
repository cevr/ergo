// Package box is the sweep's view for a recorded test run (HEAVY-COST-2):
// the go test -exec program, with its arguments, that runs a test binary
// with the module root read-only (S1) and no user namespace (S3).
//
// The gate gives it to the merge tier's recorded steps (scripts/gate,
// recordForSweep), so the box is the gate's, which owns the sandboxes, and
// no test binary starts bwrap itself: a hermetic test binary that uses
// testinputs.Main still runs no program but itself
// (TestCachedGatePackagesAreHermetic). A run outside the box records what
// it saw (internal/testinputs, recordedView), and the sweep runs that
// package itself. The package holds no code that runs, so the gate links
// none of internal/testinputs' init functions.
package box

// Exec is the go test -exec program and its arguments for the module root
// root: bwrap, with the root bound read-only over a view of the host and
// user namespaces disabled, then "--" before the test binary.
func Exec(root string) []string {
	return []string{"bwrap", "--unshare-user", "--disable-userns", "--die-with-parent", "--dev-bind", "/", "/", "--ro-bind", root, root, "--"}
}
