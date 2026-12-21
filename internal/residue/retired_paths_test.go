package residue_test

import (
	"bytes"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// retiredPermalink ends a link pinned to one commit: it names that
// commit's tree, where the retired path was right.
var retiredPermalink = regexp.MustCompile(`/(blob|tree|raw)/[0-9a-f]{7,40}/$`)

func retiredIdentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// retiredAt are the offsets where s names old as a path: not inside a
// longer path element on either side, and not inside a permalink.
func retiredAt(s, old string) []int {
	var at []int
	for from := 0; ; {
		i := strings.Index(s[from:], old)
		if i < 0 {
			return at
		}
		p := from + i
		end := p + len(old)
		from = p + 1
		escape := p >= 2 && s[p-2] == '\\' && strings.IndexByte("tnr", s[p-1]) >= 0
		if p > 0 && !escape && (retiredIdentByte(s[p-1]) || s[p-1] == '-' || s[p-1] == '.') {
			continue
		}
		if end < len(s) && (retiredIdentByte(s[end]) || s[end] == '-') {
			continue
		}
		if retiredPermalink.MatchString(s[max(0, p-60):p]) {
			continue
		}
		at = append(at, p)
	}
}

// retiredKept are the files that may name a retired path: history
// (docs/decisions.md, changelogs), this list, and register-sources.txt,
// whose lines quote the external Neon research files' headings word for
// word (scripts/registercheck -neon compares them), so a later rename
// does not edit them.
func retiredKept(name string) bool {
	return name == "docs/decisions.md" || strings.HasPrefix(path.Base(name), "CHANGELOG") ||
		name == "internal/residue/testdata/retired-paths.txt" || name == "docs/specs/native-backend/register-sources.txt"
}

// TestNoRetiredPathIsNamed holds the layout move and later retirements
// (docs/specs/repo-layout.md): once a path is retired, no tracked file
// names the old one, so a lane that merged an unmoved file or wrote an
// old path by hand is caught. The list is written by the move and by a
// retirement; before the first, the list holds no path and the test says
// so.
func TestNoRetiredPathIsNamed(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "internal", "residue", "testdata", "retired-paths.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var retired []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			retired = append(retired, line)
		}
	}
	if len(retired) == 0 {
		t.Log("retired-paths.txt holds no path: the layout move has not landed")
		return
	}
	out, err := exec.Command("git", "--no-optional-locks", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if _, err := os.Lstat(filepath.Join(root, name)); os.IsNotExist(err) {
			continue // tracked, deleted in the working tree
		}
		if retiredKept(name) {
			continue
		}
		for _, old := range retired {
			if name == old || strings.Contains("/"+name, "/"+old+"/") {
				t.Errorf("%s is tracked under the retired path %s", name, old)
			}
		}
		text, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || bytes.IndexByte(text[:min(len(text), 8000)], 0) >= 0 {
			continue
		}
		s := string(text)
		for _, old := range retired {
			for _, at := range retiredAt(s, old) {
				t.Errorf("%s:%d names the retired path %s; see internal/residue/testdata/retired-paths.txt", name, 1+strings.Count(s[:at], "\n"), old)
			}
		}
	}
}
