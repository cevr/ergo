package residue_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// loginWord is an expression that names a login or an account's id.
var loginWord = regexp.MustCompile(`(?i)login|accountid|account\.id`)

// unmaskedField is a projection turning an account's id into text as it is.

// maskingCalls are the calls that print a login masked: the mask itself, and the refusal desk's scope line, which masks inside.
var maskingCalls = []string{"MaskLogin(", "Masked(", "DescribeScope("}
var unmaskedField = regexp.MustCompile(`\bAccountID:\s*string\(`)

// atlasLoginKeys are the interpolations of a login that build a key or an id, never printed: a reset claim's key, a store key, a hold's command id, a fake provider's token and a turn's command id.
var atlasLoginKeys = []string{
	"modules/atlas/memory/state.ergo\t\"\\(string(accountID))|",
	"modules/atlas/memory/refusal.ergo\t\"hold\\n\\(h.Scope)\\n\\(h.Login)",
	"modules/atlas/refusal/desk.ergo\t\"refusal-hold-\\(h.Scope)-\\(h.Login)",
	"modules/atlas/refusal/scope.ergo\tfunc modelKey(",
	"examples/atlas/cmd/atlas/pool.ergo\tconfig.NewRedacted(\"fake-\\(login)\")",
	"examples/atlas/cmd/atlas/pool.ergo\t\"\\(start.StartID)-\\(login)-turn-\\(i)\"",
}

// interpolations is every `\(…)` of line, with its parentheses balanced.
func interpolations(line string) []string {
	var out []string
	for i := 0; i+1 < len(line); i++ {
		if line[i] != '\\' || line[i+1] != '(' {
			continue
		}
		depth := 0
		for j := i + 1; j < len(line); j++ {
			if line[j] == '(' {
				depth++
			} else if line[j] == ')' {
				depth--
				if depth == 0 {
					out = append(out, line[i+2:j])
					i = j
					break
				}
			}
		}
	}
	return out
}

// unmaskedLogins is each place of line that prints a login unmasked.
func unmaskedLogins(line string) []string {
	var out []string
	for _, e := range interpolations(line) {
		masked := false
		for _, c := range maskingCalls {
			masked = masked || strings.Contains(e, c)
		}
		if loginWord.MatchString(e) && !masked {
			out = append(out, `\(`+e+`)`)
		}
	}
	if m := unmaskedField.FindString(line); m != "" {
		out = append(out, m)
	}
	return out
}

// TestAtlasPrintersMaskLogins is learning 14 of the atlas serve core: every printer of account state (pool-view, pool-held, the wellness report, a daemon's lines) masks a login label inside its query projection, through session.MaskLogin or session.Masked, so a new printer cannot print one whole. The rule is syntactic: in atlas's Ergo source (its generated Api surfaces and its test files aside), an interpolation that names a login or an account's id calls the mask (or a line that masks inside), and a projection field AccountID is never a bare string conversion; the interpolations that build a key, not a line, are listed in atlasLoginKeys.
func TestAtlasPrintersMaskLogins(t *testing.T) {
	for line, want := range map[string]int{
		`		"login \(login)"`:                           1,
		`	out("on login \(r.Entry.Config.Login) now")`: 1,
		`		AccountID:      string(a.ID),`:              1,
		`		"login \(session.MaskLogin(login))"`:        0,
		`		AccountID:      session.Masked(a.ID),`:      0,
		`	"model \(model) until \(u)"`:                 0,
	} {
		if got := len(unmaskedLogins(line)); got != want {
			t.Fatalf("the rule finds %d unmasked logins in %q, want %d", got, line, want)
		}
	}
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", "modules/atlas/*.ergo", "examples/atlas/*.ergo")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	files := 0
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		base := filepath.Base(name)
		if name == "" || base == "tests.ergo" || strings.HasSuffix(base, "_tests.ergo") || regexp.MustCompile(`^modules/atlas/api/api(cli|rpc|mcp|api)/`).MatchString(name) {
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
		files++
	lines:
		for n, line := range strings.Split(string(src), "\n") {
			for _, k := range atlasLoginKeys {
				file, frag, _ := strings.Cut(k, "\t")
				if file == name && strings.Contains(line, frag) {
					continue lines
				}
			}
			for _, at := range unmaskedLogins(line) {
				t.Errorf("%s:%d: %s prints a login unmasked; print it through session.MaskLogin (learning 14), or list a key in atlasLoginKeys", name, n+1, at)
			}
		}
	}
	if files == 0 {
		t.Fatal("no atlas source was read")
	}
}
