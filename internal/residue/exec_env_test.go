package residue

import (
	"testing"
)

// TestExecEnvRule pins ExecEnvIsAValue's rule on fixed sources.
func TestExecEnvRule(t *testing.T) {
	for _, c := range []struct {
		rel, src string
		bad      int
		name     string
	}{
		{"host.go", "func OSEnviron(p string) []string { return os.Environ() }", 0, "the host function"},
		{"host.go", "func other() []string { return os.Environ() }", 1, "another runtime function"},
		{"exec/exec.go", "func OSEnviron() []string { return os.Environ() }", 1, "the name in another package"},
		{"exec/exec.go", "func f() { cmd.Env = append(os.Environ(), kv) }", 1, "the parent's environment under a child's"},
		{"exec/exec.go", "func f() { _ = syscall.Environ() }", 1, "syscall's copy"},
		{"exec/exec.go", "func f() { cmd.Env = cmd.Environ() }", 1, "a Cmd's environment"},
		{"exec/exec.go", "func f() { _ = exec.Command(name, args...) }", 1, "a lookup on this PATH"},
		{"exec/exec.go", "func f() { _, _ = exec.LookPath(name) }", 1, "LookPath"},
		{"exec/exec_sandbox_linux.go", "func f() { _ = exec.Command(\"/proc/self/exe\", arg) }", 0, "the helper by its path"},
		{"exec/exec.go", "func f() { _ = os.Getenv(\"PATH\") }", 1, "this PATH read"},
		{"exec/exec.go", "func f() { _, _ = ExecLookPath(name, env[\"PATH\"]) }", 0, "the child's PATH"},
		{"trace.go", "func f() { _ = os.Getenv(TraceEnv) }", 0, "a runtime setting outside exec"},
	} {
		src := "package p\n\n" + c.src + "\n"
		if got := envReads(t, c.rel, []byte(src)); len(got) != c.bad {
			t.Errorf("%s: %s: %d calls flagged, want %d", c.name, c.src, len(got), c.bad)
		}
	}
}
