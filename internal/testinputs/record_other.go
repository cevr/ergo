//go:build !linux

package testinputs

// UserNamespacesRefused begins Record.UserNamespaces when the probe could
// not make a user namespace.
const UserNamespacesRefused = "refused: "

// probeVariable marks the probe's test binary (record_linux.go).
const probeVariable = "ERGO_TESTINPUTS_USERNS_PROBE"

// probeUserNamespaces: no other system has the sweep's sandbox, so no run
// there is reused.
func probeUserNamespaces() string { return "unsupported off Linux" }

// recordedView: no other system has the sweep's sandbox to match.
func recordedView() string { return "unsupported off Linux" }
