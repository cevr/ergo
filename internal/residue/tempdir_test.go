package residue

import (
	"strconv"
	"strings"
	"testing"
)

// TestTempLeakRule pins the reading: a leak, a removal by defer, by a
// Cleanup and by a file's name, a place that is not the system temporary
// directory, a function that removes nothing it made, and one that
// removes another directory than the one it made. It catches
// tempdir-remove-ignored, tempdir-place-ignored and tempdir-any-removal (this package's ledger), which the checkout
// alone does not once every leak is fixed.
func TestTempLeakRule(t *testing.T) {
	src := `package p

func init() { dir, _ := os.MkdirTemp("", "x-"); _ = dir }

func a() { dir, _ := os.MkdirTemp(os.TempDir(), "x-"); defer func() { os.RemoveAll(dir) }() }

func b(t *testing.T) { f, _ := os.CreateTemp("", "x-"); t.Cleanup(func() {}); _ = f }

func c(d string) { os.MkdirTemp(d, "x-") }

func (s *S) d() { os.CreateTemp("", "x-") }

func e() { s.dir, _ = os.MkdirTemp("", "x-"); b, _ := os.MkdirTemp("", "y-"); defer os.RemoveAll(b) }

func f() { g, _ := os.CreateTemp("", "x-"); os.Remove(g.Name()) }
`
	var got []string
	for _, l := range tempLeaks(t, "p_test.go", []byte(src)) {
		got = append(got, l.Function+":"+strconv.Itoa(l.Line))
	}
	if strings.Join(got, " ") != "init:3 S.d:11 e:13" {
		t.Fatalf("leaks %v; want init:3 S.d:11 e:13", got)
	}
}
