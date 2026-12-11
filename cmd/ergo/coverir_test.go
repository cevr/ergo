package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0/build"
)

// TestCoverageBuildIsTheSourceLowering checks that a build under the
// mutant runner's coverage pass (build.CoverVariable set) asks for the
// source lowering and every other build for the IR one: go build -cover
// counts no IR body, and the counter it writes into a generic function's
// placeholder body makes the patched compile refuse the program
// (MUTANTS-COVERAGE-BUILD-OF-AN-ERGO-TEST-MEETS-NO-IR-BODY).
//
// Mutants (testdata/mutants.json): coverage-build-keeps-ir,
// coverage-emission-keeps-ir, build-drops-ir-without-coverage.
func TestCoverageBuildIsTheSourceLowering(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module coverir\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "main.ergo")
	if err := os.WriteFile(src, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := load(src, report.Target)
	if err != nil {
		t.Fatal(err)
	}
	for _, cover := range []string{"", filepath.Join(dir, "cover")} {
		t.Setenv(build.CoverVariable, cover)
		want := cover == ""
		if got := irLowering(build.HostToolchain()); got != want {
			t.Errorf("%s=%q: irLowering = %v, want %v", build.CoverVariable, cover, got, want)
		}
		for _, mode := range []build.Mode{build.ModeBuild, build.ModeTest} {
			if got := emissionRequest(fileOptions{file: src}, l, mode).IR; got != want {
				t.Errorf("%s=%q: emissionRequest(%v).IR = %v, want %v", build.CoverVariable, cover, mode, got, want)
			}
		}
	}
}
