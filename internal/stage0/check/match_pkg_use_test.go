package check_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// TestMatchCaseTypeQualifierCountsAsImportUse: a package that a match case
// names (case Some[layout.Box] as b, case layout.Box) is used, whether the
// subject checks or not; an invalid subject's cascade adds no S110, which
// ergo fix would answer by deleting the live import (the editor-gui bug).
func TestMatchCaseTypeQualifierCountsAsImportUse(t *testing.T) {
	valid := "import ui/layout\n\nfunc f(o Option[layout.Box]) float32 {\n\tmatch o {\n\tcase Some[layout.Box] as b:\n\t\treturn b.Value.X\n\tcase None:\n\t\treturn 0\n\t}\n}\n"
	if _, d := check.CheckSource(valid); len(d) != 0 {
		t.Errorf("valid subject: want no diagnostics, got %s", describe(d))
	}
	for _, c := range []string{"case Some[layout.Box] as b:\n\t\treturn b.Value.X", "case layout.Box:\n\t\treturn 1"} {
		src := "import ui/layout\n\nfunc f() float32 {\n\tmatch unknownCall() {\n\t" + c + "\n\tcase _:\n\t\treturn 0\n\t}\n}\n"
		_, d := check.CheckSource(src)
		unknown := 0
		for _, x := range d {
			if x.Code == check.CodeUnused || strings.Contains(x.Message, "imported and not used") {
				t.Errorf("%q: unwanted %s", c, describe([]check.Diagnostic{x}))
			}
			if strings.Contains(x.Message, "unknownCall") {
				unknown++
			}
		}
		if unknown != 1 || len(d) != 1 {
			t.Errorf("%q: want only the unknown-call diagnostic, got %s", c, describe(d))
		}
	}
}
