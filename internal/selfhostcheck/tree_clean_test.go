package selfhostcheck

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// TestCompilerTreeChecksClean holds every package of the compiler tree clean
// under the tree check: no diagnostic, and every package checked (the
// lint's own rule, lint.InputOf). A root the tree check leaves unchecked is
// linted as a second corpus by TestCompilerLintAgrees, which no other gate
// reads; this names the root and its diagnostics instead. It checks in
// process and builds no Go program.
func TestCompilerTreeChecksClean(t *testing.T) {
	dir := filepath.Join(repoRoot(), "compiler")
	as, _, err := stage0front.CheckTree(dir)
	if err != nil {
		t.Fatalf("CheckTree(%s): %v", dir, err)
	}
	for _, a := range as {
		if len(a.Diagnostics) == 0 && a.Checked() != nil {
			continue
		}
		root := a.Root().Path
		if root == "" {
			if d, _, _, ok := a.RootPackage(); ok {
				root = d
			}
		}
		var lines []string
		for i, d := range a.Diagnostics {
			if i == 10 {
				lines = append(lines, fmt.Sprintf("  … and %d more", len(a.Diagnostics)-10))
				break
			}
			msg := strings.ReplaceAll(d.Message, "\n", " ")
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			lines = append(lines, fmt.Sprintf("  %s %s:%d:%d: %s", d.Code, d.File, d.Span.Line, d.Span.Column, msg))
		}
		if a.Checked() == nil {
			lines = append(lines, "  a package of the program did not check")
		}
		t.Errorf("%s does not check clean under the tree check:\n%s", root, strings.Join(lines, "\n"))
	}
}
