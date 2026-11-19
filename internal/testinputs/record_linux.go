package testinputs

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// UserNamespacesRefused begins Record.UserNamespaces when the probe could
// not make a user namespace.
const UserNamespacesRefused = "refused: "

// probeVariable marks the test binary that probeUserNamespaces starts in a
// new user namespace: MainFunc returns at once, running no test.
const probeVariable = "ERGO_TESTINPUTS_USERNS_PROBE"

// probeUserNamespaces starts the test binary itself in a new user
// namespace, where it exits at once (probeVariable). The sweep's sandbox
// sets max_user_namespaces to 0 and bwrap --disable-userns refuses it
// otherwise, so the probe asks the kernel, not a setting. It starts no
// other program: a package of a hermetic test binary runs only the binary
// itself (scripts/gate/hermetic).
func probeUserNamespaces() string {
	self, err := os.Executable()
	if err != nil {
		return "unknown: " + err.Error()
	}
	cmd := exec.Command(self, "-test.run=^$")
	cmd.Env = append(os.Environ(), probeVariable+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	if err := cmd.Run(); err != nil {
		return UserNamespacesRefused + err.Error()
	}
	return "allowed"
}

// recordedView is "" when the recorded run has the sweep's view, the root
// read-only and no user namespace (the gate's box, internal/testinputs/box,
// gives it; no test binary boxes itself), and else why not: the
// record's probes then say so, and the sweep runs the package itself.
func recordedView() string {
	root, err := moduleRoot()
	if err != nil {
		return err.Error()
	}
	readOnly, tree := probeTree(root)
	userns := probeUserNamespaces()
	if readOnly && strings.HasPrefix(userns, UserNamespacesRefused) {
		return ""
	}
	return "the run is not in the sweep's view (go test -exec internal/testinputs/box): " + tree + "; user namespaces " + userns
}
