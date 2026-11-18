package lower

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/toolchain"
)

// The helpers of TestLiteralIRAgreesWithEval (literal_ir_test.go), which is
// in package lower_test.

// NeedsBuildForTest is needsBuild for package lower_test.
func NeedsBuildForTest(t *testing.T) {
	t.Helper()
	needsBuild(t)
}

// LiteralRunForTest builds and runs the module at dir's app with the ergo
// CLI whose unionLowering is layout: its stdout.
func LiteralRunForTest(t *testing.T, layout, dir string) string {
	t.Helper()
	return literalRun(t, literalCLI(t, layout), dir)
}

// literalRun runs the module at dir's app with the ergo CLI cli: its
// stdout. The program runs under the memory limit TestMain sets for ergo
// run (proclimit).
func literalRun(t *testing.T, cli, dir string) string {
	t.Helper()
	cmd := exec.Command(cli, "run", filepath.Join(dir, "app"))
	cmd.Dir = dir
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := runProgram(t, cmd); err != nil {
		t.Fatalf("ergo run: %v\n%s", err, stderr.String())
	}
	out := stdout.String()
	if note, rest, ok := strings.Cut(out, "\n"); ok && strings.HasPrefix(note, toolchain.BuildNote) {
		out = rest
	}
	return out
}

// literalCLI is the ergo CLI built with unionLowering set to layout; the
// default layout is the tests' CLI (ergoCLI). The layout "simple" is the
// default union layout with literalLowering "simple": DTF1's lowering of
// the text functions' callers, the floor's reference (DTF3).
//
// It builds Go because the union layout is a link-time setting of the CLI
// (unionLowering, set by -ldflags -X), and the IR path runs only in the
// CLI's build, through the patched compile.
func literalCLI(t *testing.T, layout string) string {
	t.Helper()
	if layout == "" {
		return ergoCLI(t)
	}
	fastTierGuard(t, "the ergo CLI")
	path := filepath.Join(t.TempDir(), "ergo-"+layout)
	flag := "-ldflags=-X=ergo.local/prototype/internal/sketch/lower.unionLowering=" + layout
	if layout == "simple" {
		flag = "-ldflags=-X=ergo.local/prototype/internal/sketch/lower.literalLowering=simple"
	}
	cmd := exec.Command("go", "build", "-buildvcs=false", flag, "-o", path, "./cmd/ergo")
	cmd.Dir = filepath.Clean(moduleRoot)
	cmd.Env = testCLI.environment
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the ergo CLI with unionLowering=%s: %v\n%s", layout, err, out)
	}
	return path
}
