package residue

import (
	"strings"
	"testing"
)

// TestSplitPinRule pins the split rule on fixed sources.
func TestSplitPinRule(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
		name string
	}{
		{`var s = check.NewSplit(check.Split[int]{Name: "TestA", Parts: 2, Count: 3, Digest: "ab"})`, []string{"TestA", "TestA"}, "an exported split with both pins"},
		{`var s = newSplit(split[int]{name: "TestB", parts: 2, digest: "ab"})`, []string{"TestB"}, "lower's split with a digest"},
		{`var s = newSplit(split[int]{name: "TestC", parts: 2, unpinned: true})`, nil, "an unpinned split"},
		{`var s = newSplit(split[int]{name: "TestD", count: 0, digest: ""})`, nil, "zero pins"},
		{`func pinned[C any](s *split[C], n int, d string) *split[C] { s.count, s.digest = n, d; return s }`, []string{"pinned", "pinned"}, "a pin set through a helper"},
		{`func init() { i1Split.count = 17131 }
var i1Split = newSplit(split[int]{name: "TestE"})`, []string{"init"}, "a pin assigned to a split of the file"},
		{`func f() { s := &check.Split[int]{Name: "TestF"}; s.Count = 4; _ = s }`, []string{"f"}, "a local split, then its pin"},
		{`func f(r result) { r.count = 4 }`, nil, "a count of something that is no split"},
		{`type Split[C any] struct { Count int; Digest string }`, nil, "the harness's own type"},
	} {
		src := "package p\n\n" + c.src + "\n"
		var got []string
		for _, f := range splitPins(t, "internal/stage0/p_test.go", []byte(src)) {
			got = append(got, f.name)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: %s: pins %q, want %q", c.name, c.src, got, c.want)
		}
	}
}

// TestBuildsGoRule pins the build rule on fixed sources.
func TestBuildsGoRule(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
		name string
	}{
		{"func TestA(t *testing.T) { buildAll(t, programs, true) }", []string{"TestA"}, "buildAll with no doc"},
		{"// TestA runs a program.\nfunc TestA(t *testing.T) { _ = ergoCLI(t) }", []string{"TestA"}, "ergoCLI with a doc that gives no reason"},
		{"// TestA builds Go because only gc sees it.\nfunc TestA(t *testing.T) { buildAll(t, programs, true) }", nil, "a reason"},
		{"// TestA builds Go because it must.\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) { buildAll(t, programs, false) }", []string{"TestB"}, "a reason in another function's doc"},
		{"func TestA(t *testing.T) {\n\t// builds Go because a comment in the body is no doc\n\texec.Command(\"go\", \"build\").Run()\n}", []string{"TestA"}, "a reason inside the body"},
		{`func TestA(t *testing.T) { exec.CommandContext(ctx, "go", "test").Run() }`, []string{"TestA"}, "the go command with a context"},
		{`func (h *harness) run() { exec.Command("go", "vet").Run() }`, []string{"harness.run"}, "a method"},
		{`var s = newSplit(split[int]{run: func(t *testing.T, _ iter.Seq[int]) { buildAll(t, nil, true) }})`, []string{"s"}, "a split's run"},
		{`func TestA(t *testing.T) { exec.Command("git", "status").Run(); exec.Command(goTool, "build").Run() }`, nil, "another program, or go by a name (a known gap)"},
	} {
		src := "package p\n\n" + c.src + "\n"
		var got []string
		for _, f := range unexplainedBuilds(t, "internal/stage0/p_test.go", []byte(src)) {
			got = append(got, f.name)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: %q: refused %q, want %q", c.name, c.src, got, c.want)
		}
	}
}

// TestSketchRulesReadTheWholeRepository holds both sketch rules to every
// tracked test file, not only internal/stage0: the listing holds a path
// outside it, and each rule reports its finding at that path. Mutant:
// residue-sketch-rules-stage0-only (sketchTestFiles lists only the
// internal/stage0 tree).
func TestSketchRulesReadTheWholeRepository(t *testing.T) {
	outside := ""
	for name := range sketchTestFiles(t) {
		if !strings.HasPrefix(name, sketchTests) {
			outside = name
			break
		}
	}
	if outside == "" {
		t.Fatalf("sketchTestFiles read no test file outside %s: the rules cover the repository", sketchTests)
	}
	buildSrc := []byte("package p\n\nfunc TestA(t *testing.T) { buildAll(t, nil, true) }\n")
	if got := unexplainedBuilds(t, outside, buildSrc); len(got) != 1 || !strings.HasPrefix(got[0].at, outside+":") {
		t.Errorf("unexplainedBuilds at %s: got %v, want one finding there", outside, got)
	}
	pinSrc := []byte("package p\n\nvar s = newSplit(split[int]{name: \"TestA\", count: 3})\n")
	if got := splitPins(t, outside, pinSrc); len(got) != 1 || got[0].name != "TestA" || !strings.HasPrefix(got[0].at, outside+":") {
		t.Errorf("splitPins at %s: got %v, want the pin TestA there", outside, got)
	}
}
