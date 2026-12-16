package check_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// wantMarker is `// want CODE`, or `// want CODE CODE` for two diagnostics on
// one line.
var wantMarker = regexp.MustCompile(`// want (S\d{3}(?: S\d{3})*)\s*$`)

// expected lists the `// want CODE` markers of a source as CODE@LINE, one per
// code.
func expected(src string) []string {
	var out []string
	for i, line := range strings.Split(src, "\n") {
		if m := wantMarker.FindStringSubmatch(line); m != nil {
			for _, code := range strings.Fields(m[1]) {
				out = append(out, fmt.Sprintf("%s@%d", code, i+1))
			}
		}
	}
	sort.Strings(out)
	return out
}

// wantAtLine reports whether src carries per-line markers (outside line 1).
func wantAtLine(src string) bool {
	for i, line := range strings.Split(src, "\n") {
		if i > 0 && wantMarker.MatchString(line) {
			return true
		}
	}
	return false
}

func got(diags []check.Diagnostic) []string {
	var out []string
	for _, d := range diags {
		out = append(out, fmt.Sprintf("%s@%d", d.Code, d.Line))
	}
	sort.Strings(out)
	return out
}

func describe(diags []check.Diagnostic) string {
	var parts []string
	for _, d := range diags {
		parts = append(parts, d.String())
	}
	return strings.Join(parts, "\n\t")
}

// TestParity checks the prototype's fixtures: each keeps its `// want` code
// (or stays clean), except the overrides the designed rules change (spec
// D11, mirrored in testdata/parity.overrides). It reads their decided
// translations in the shared corpus conformance/check (the v1 language).
func TestParity(t *testing.T) {
	base := filepath.Join("..", "..", "..", "conformance", "check")
	overrides := map[string]string{}
	data, err := os.ReadFile(filepath.Join("testdata", "parity.overrides"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		rel, code, _ := strings.Cut(line, " ")
		overrides[rel] = code
	}
	var files []string
	for _, pattern := range []string{"accept/stage0/*.ergo", "probes/*.ergo", "reject/*.ergo"} {
		m, _ := filepath.Glob(filepath.Join(base, pattern))
		files = append(files, m...)
	}
	if len(files) < 100 {
		t.Fatalf("found %d prototype fixtures", len(files))
	}
	want := regexp.MustCompile(`^// want (S\d{3})`)
	for _, file := range files {
		rel, _ := filepath.Rel(base, file)
		rel = filepath.ToSlash(rel)
		t.Run(rel, func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			expect := "clean"
			if m := want.FindStringSubmatch(strings.SplitN(src, "\n", 2)[0]); m != nil {
				expect = m[1]
			}
			if o, ok := overrides[rel]; ok {
				expect = o
			}
			if expect == "skip" {
				t.Skip("restated as a fixture")
			}
			_, diags := check.CheckSource(src)
			if expect == "clean" && wantAtLine(src) {
				if w, h := expected(src), got(diags); strings.Join(w, " ") != strings.Join(h, " ") {
					t.Errorf("want %v, got %v\n\t%s", w, h, describe(diags))
				}
				return
			}
			if expect == "clean" {
				if len(diags) > 0 {
					t.Errorf("want no diagnostics, got\n\t%s", describe(diags))
				}
				return
			}
			for _, d := range diags {
				if d.Code == expect {
					return
				}
			}
			t.Errorf("want %s, got\n\t%s", expect, describe(diags))
		})
	}
}
