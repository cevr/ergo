package residue

import (
	"strings"
	"testing"
)

// TestIssueRefsRules holds the matching on fixed text, so a copy of the
// package without .git (the mutant runner's) judges it too.
func TestIssueRefsRules(t *testing.T) {
	for _, c := range []struct {
		line       string
		link, code bool
		tags       int
	}{
		{"see [#49](@L49)", true, false, 0},
		{"see @R12 for it", true, false, 0},
		{"https://github.com/cevr/ergo/pull/3 and https://github.com/cevr/ergo", false, false, 0},
		{"https://github.com/other/ergo/issues/4", false, false, 0},
		{`refuse("no shadowing (@Tv rule 2)")`, false, true, 1},
		{`x := 1 // stage @Tb, as @Tl says`, false, false, 2},
		{`"\x1b[38;5;196m" and 0x196a and a196b and #@Tc`, false, false, 0},
		{"refusals196u(@Tu)", false, true, 1},
	} {
		c.line = fixture.Replace(c.line)
		if got := issueLink.MatchString(c.line); got != c.link {
			t.Errorf("issueLink(%q) = %v, want %v", c.line, got, c.link)
		}
		if got := codeTag(c.line); got != c.code {
			t.Errorf("codeTag(%q) = %v, want %v", c.line, got, c.code)
		}
		if got := countTags(c.line); got != c.tags {
			t.Errorf("countTags(%q) = %d, want %d", c.line, got, c.tags)
		}
	}
	files := map[string]string{
		"a.md":            "[#1](@L1)",
		"old/b.md":        "@L2",
		"c.go":            "package c\n\nvar m = \"(@Tu)\" // @Tu\n",
		"c_test.go":       "var m = \"(@Tu)\"\n",
		"d.md":            "@Tb and @Tm\n",
		"x/testdata/e.go": "var m = \"@Tu @L3\"\n",
		"f.go":            "package f\n\nvar m = \"(@Tc)\"\n",
	}
	links := map[string]string{"old/": "DEL", "gone.md": "DEL"}
	tags := map[string]int{"c.go": 2, "c_test.go": 1, "d.md": 1, "gone.md": 1, "f.go": 1}
	mirrored := map[string]bool{"f.go": true}
	want := []string{
		"a.md:1 links an issue; name what it stood for in words: [#1](@L1)",
		"c.go:3: a message names an item tag of the v1 goal; say the rule in words: var m = \"(@Tu)\" // @Tu",
		"testdata/issue-links-allow.txt: row gone.md admits no issue link; remove it",
		"testdata/issue-tags-allow.txt: d.md has 2 item tags, its row says 1; set the row to 2 (0: remove it)",
		"testdata/issue-tags-allow.txt: row gone.md names no tracked file; remove it",
		"x/testdata/e.go:1 links an issue; name what it stood for in words: var m = \"@Tu @L3\"",
	}
	for name, text := range files {
		files[name] = fixture.Replace(text)
	}
	for i, w := range want {
		want[i] = fixture.Replace(w)
	}
	got := judgeIssueRefs(files, links, tags, mirrored)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("judgeIssueRefs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
