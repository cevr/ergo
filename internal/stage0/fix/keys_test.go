package fix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// TestFixWritesRecordKeys: ergo fix writes the keys of a positional
// literal of a record of two or more fields, in field order, keeping the
// text between the values (a comment, a line break), and the fixed
// program checks clean (types.md, Structs 2). A one-field positional
// literal stays as written.
//
// Mutants it kills (ledger: rsi-keys-*): the fix not attached to the
// S108, and the fix dropping the text between the values.
func TestFixWritesRecordKeys(t *testing.T) {
	dir := t.TempDir()
	src := "type Pair { First int, Second string }\n\ntype Id { Text string }\n\nfunc pair() Pair {\n\tPair{\n\t\t1, // one\n\t\t\"one\",\n\t}\n}\n\nfunc id() Id { Id{\"7\"} }\n\nfunc main() {\n\tlet _ = pair()\n\tlet _ = id()\n}\n"
	path := filepath.Join(dir, "main.ergo")
	for name, text := range map[string]string{"ergo.mod": "module m\n", "main.ergo": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	texts := map[string]string{path: src}
	res, err := Rows(texts, Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\tPair{\n\t\tFirst: 1, // one\n\t\tSecond: \"one\",\n\t}", "Id{\"7\"}"} {
		if !strings.Contains(res.Texts[path], want) {
			t.Errorf("fixed main.ergo lacks %q:\n%s", want, res.Texts[path])
		}
	}
	if len(res.Remaining) != 0 {
		t.Errorf("the fixed program still has %v", res.Remaining)
	}
	if out, err := Dir(dir)(texts, check.Options{}); err != nil || len(out.Diagnostics) != 1 {
		t.Errorf("want the one S108 of the positional Pair before the fix, got %v %v", out.Diagnostics, err)
	}
}
