package fix

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFixWritesPrintable: literal(v) of an unconstrained type parameter's
// value is S108 with the clause to declare (types.md, Text forms 6;
// DTF2), and ergo fix writes it, `[T]` to `[T printable]`, when the
// parameter's group has no constraint and it is written first, so the
// constraint is its own; before comparable, ordered or number, which
// printable joins, `[K comparable]` to `[K printable comparable]`
// (DTF2b). A group that ends in another constraint or in any is left to
// the author.
//
// Mutants it kills (check ledger): dtf-fix-not-attached (the S108 carries
// no edit, so fix writes nothing) and dtf-fix-any-group (an edit after a
// name whose group ends in any, which writes `[E printable any, …]`) and
// dtf-fix-join (no edit before comparable).
func TestFixWritesPrintable(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"alone", "func Show[T](v T) string { literal(v) }\n", "func Show[T printable](v T) string { literal(v) }\n"},
		{"first of a group", "func First[K, V](k K, v V) string { literal(k) }\n", "func First[K printable, V](k K, v V) string { literal(k) }\n"},
		{"group ends in any", "func Keyed[E any, K comparable](e E, k K) string { literal(e) }\n", ""},
		{"second of a group", "func Second[K, V](k K, v V) string { literal(v) }\n", ""},
		{"joins comparable", "func Keyed[K comparable](k K) string { literal(Map[K, int]{k: 1}) }\n", "func Keyed[K printable comparable](k K) string { literal(Map[K, int]{k: 1}) }\n"},
	} {
		dir := t.TempDir()
		key := filepath.Join(dir, "main.ergo")
		src := c.src + "\nfunc main() {}\n"
		if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module m\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(key, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := Rows(map[string]string{key: src}, Dir(dir))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want := src
		if c.want != "" {
			want = c.want + "\nfunc main() {}\n"
		}
		if res.Texts[key] != want {
			t.Errorf("%s: fix wrote\n%s\nwant\n%s", c.name, res.Texts[key], want)
		}
		if remains := len(res.Remaining) > 0; remains != (c.want == "") {
			t.Errorf("%s: remaining diagnostics %v", c.name, res.Remaining)
		}
	}
}
