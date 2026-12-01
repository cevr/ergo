package residue_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// atlasReveals are the places atlas's source reveals a key, each to a place no printer reads: the credential store's own file (owner-only, 0600), the HTTP credential of a provider's origin, the laws of the store and of OpenCode's import, which compare a key with itself, and the Program Resume mac, which writes only the SHA-256 of body, ":" and the token.
var atlasReveals = []string{
	"modules/atlas/credential/keys.ergo\tentries = entries.Append(keyEntry{Family: fam, Key: k.Value.Reveal()})",
	"modules/atlas/credential/keys.ergo\t\tv.Value.Reveal()",
	"modules/atlas/credential/keys.ergo\tfunc sameKey(a config.Redacted[string], b config.Redacted[string]) bool { a.Reveal() == b.Reveal() }",
	"modules/atlas/credential/opencode/opencode.ergo\tgot.Reveal() == key && oauth.Reveal() == \"\"",
	"modules/atlas/providers/direct/policy.ergo\tlet raw = b.Token.Reveal()",
	"modules/atlas/providers/direct/policy.ergo\tlet raw = k.Key.Reveal()",
	"modules/atlas/termstatus/resume.ergo\thex.Encode(sha256.Sum(body+\":\"+t.secret.Reveal()))",
}

var revealCall = regexp.MustCompile(`\.Reveal\(\)`)

// TestAtlasNeverPrintsAKey is the key's half of the never-printed list (learning 14 holds the login's): a key atlas stores or imports (a login of opencode-go) stays config.Redacted, and the source reveals it only at the places atlasReveals names, none of which prints. A new Reveal elsewhere in atlas's Ergo source fails here, so a printer cannot show a key by accident.
func TestAtlasNeverPrintsAKey(t *testing.T) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "modules/atlas/*.ergo", "examples/atlas/*.ergo")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	seen := map[string]bool{}
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
	lines:
		for n, line := range strings.Split(string(src), "\n") {
			if !revealCall.MatchString(line) {
				continue
			}
			for _, k := range atlasReveals {
				file, frag, _ := strings.Cut(k, "\t")
				if file == name && strings.Contains(line, frag) {
					seen[k] = true
					continue lines
				}
			}
			t.Errorf("%s:%d: reveals a key where atlasReveals does not list it; keep it config.Redacted, or list a place no printer reads", name, n+1)
		}
	}
	for _, k := range atlasReveals {
		if !seen[k] {
			t.Errorf("atlasReveals lists %q, which the source no longer has: drop it", k)
		}
	}
}
