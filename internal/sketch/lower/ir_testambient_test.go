package lower

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestIRWithOfTestAmbientOpensTheFolder is the smallest repro of the
// SPLIT F2 bug: on the IR path, a test's `with` of a context that needs
// TestAmbient copied the environment and built the providers, but never
// opened the case's folder nor put the runner's TestAmbient in the copy,
// so exec.NewTestHost read a nil TestAmbient and the test panicked (nil
// pointer dereference in prelude TestFolder; modules/work git and reflink
// tests). The IR now opens the folder itself and defers the provider's
// end, which removes it at the case's end (G10). The check is the
// promised fact: the test's lowered body opens the folder, and no body
// falls back to the emitter. A with in a loop opens a folder each pass
// into the test's TestAmbients, whose removal its entry defers once (the
// IR decoder takes no defer in a loop; the emitter defers each).
// Mutants (testdata/mutants.json): ir-with-test-ambient-not-opened,
// ir-with-test-ambient-loop-not-removed.
func TestIRWithOfTestAmbientOpensTheFolder(t *testing.T) {
	t.Run("once", func(t *testing.T) { withTestAmbientBody(t, testAmbientOnce, `"TestFolderOpen"`) })
	t.Run("literal", func(t *testing.T) {
		// The literal's own entry declares its TestAmbients and defers
		// their removal; the test's other defer is the folder of the with
		// that calls the literal (a test reaches TestAmbient only in one).
		body := withTestAmbientBody(t, testAmbientLiteral, `"`+goHelper("ergoTestAmbientOpen")+`"`)
		if n := strings.Count(body, `"k":"defer"`); n != 2 || !strings.Contains(body, `"`+goHelper("ergoTestAmbientsEnd")+`"`) {
			t.Fatalf("the literal defers %d statements, want the with's folder and one removal of the literal's TestAmbients:\n%s", n, body)
		}
	})
	t.Run("loop", func(t *testing.T) {
		body := withTestAmbientBody(t, testAmbientLoop, `"`+goHelper("ergoTestAmbientOpen")+`"`)
		if n := strings.Count(body, `"k":"defer"`); n != 1 || !strings.Contains(body, `"`+goHelper("ergoTestAmbientsEnd")+`"`) {
			t.Fatalf("the test's entry defers %d statements, want the with's folder and one removal of the literal's TestAmbients:\n%s", n, body)
		}
	})
}

const testAmbientLoop = `import os

let onShell = context needs TestAmbient {
	os.Process: os.NewTestHost(),
}

test Wd {
	for _ in 0..2 {
		with onShell {
			let w = try os.Process.Getwd()
			assert w != ""
		}
	}
}
`

const testAmbientLiteral = `// Where names a folder.
type Where { Path() string }

type At { dir string } implements Where

func Path(a At) string { a.dir }

let onShell = context needs TestAmbient { Where: At{dir: TestFolder()} }

test Wd {
	let passes = func() string {
		let mut last = ""
		for _ in 0..2 {
			with onShell {
				last = Where.Path()
			}
		}
		last
	}
	with onShell {
		assert passes() != ""
	}
}
`

const testAmbientOnce = `import os

let onShell = context needs TestAmbient {
	os.Process: os.NewTestHost(),
}

test Wd {
	with onShell {
		let w = try os.Process.Getwd()
		assert w != ""
	}
}
`

// withTestAmbientBody lowers src's tests on the IR, requires that no body
// falls back and that ergoTestWd's IR body holds open, and returns it.
func withTestAmbientBody(t *testing.T, src, open string) string {
	t.Helper()
	u := checkPackage(t, "main", []pkgSource{{testSourcePath, src}}, nil)
	files, report, err := LowerIRTests(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) > 0 {
		t.Fatalf("bodies fall back to the emitter: %v", report.Fallback)
	}
	// No body is Go text, so the folder's opening is in the test's IR
	// body, which the patched compiler reads (ergoir.json). The law
	// runner's cases under onShell open folders of their own, so only
	// ergoTestWd's body counts.
	for _, f := range files {
		if !strings.HasSuffix(f.Path, IRFileName) {
			continue
		}
		var ir irFile
		if err := json.Unmarshal(f.Data, &ir); err != nil {
			t.Fatal(err)
		}
		for _, fn := range ir.Funcs {
			if fn.Name != goHelper("ergoTestWd") {
				continue
			}
			body, err := json.Marshal(fn.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), open) {
				t.Fatalf("the test's with of a context that needs TestAmbient does not open the case's folder:\n%s", body)
			}
			return string(body)
		}
	}
	t.Fatal("no IR file holds " + goHelper("ergoTestWd") + "'s body")
	return ""
}
