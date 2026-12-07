package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnitCheckSwarmJsonPlanDoneAcceptAndBlockedPaths(t *testing.T) {
	t.Run("schema", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"pkg/x.go": "package pkg\n"})
		base := headOf(t, repo)
		u19 := baseUnit("U19", base)
		u20 := with(baseUnit("U20", base), "cls", "hard")
		uf := unitsFile(t, u19, u20)
		code, out := runTool(t, "plan", "-units", uf, "-id", "U19", "-repo", repo, "-skip-run")
		if code != 0 || !strings.Contains(out, "plan: OK U19") {
			t.Fatalf("19-key unit: exit %d, output:\n%s", code, out)
		}
		code, out = runTool(t, "plan", "-units", uf, "-id", "U20", "-repo", repo, "-skip-run")
		if code != 0 || !strings.Contains(out, "plan: OK U20") {
			t.Fatalf("20-key unit: exit %d, output:\n%s", code, out)
		}

		missing := baseUnit("BAD", base)
		delete(missing, "minutes")
		code, out = runTool(t, "plan", "-units", unitsFile(t, missing), "-id", "BAD", "-repo", repo)
		if code != 2 || !strings.Contains(out, "missing key \"minutes\"") {
			t.Fatalf("missing key: exit %d, output:\n%s", code, out)
		}
		unknown := with(baseUnit("BAD", base), "extra", 1)
		code, out = runTool(t, "plan", "-units", unitsFile(t, unknown), "-id", "BAD", "-repo", repo)
		if code != 2 || !strings.Contains(out, "unknown key \"extra\"") {
			t.Fatalf("unknown key: exit %d, output:\n%s", code, out)
		}
		code, out = runTool(t, "plan", "-units", uf, "-id", "NOPE", "-repo", repo)
		if code != 2 || !strings.Contains(out, "not found") {
			t.Fatalf("unknown id: exit %d, output:\n%s", code, out)
		}
		if code, out = runTool(t, "plan", "-id", "U19"); code != 2 || !strings.Contains(out, "-units and -id are required") {
			t.Fatalf("missing flag: exit %d, output:\n%s", code, out)
		}
		if code, _ = runTool(t, "nonsense"); code != 2 {
			t.Fatalf("unknown command: exit %d, want 2", code)
		}
		if code, _ = runTool(t, "help"); code != 0 {
			t.Fatalf("help: exit %d, want 0", code)
		}
	})

	t.Run("plan", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"present.txt": "present\n", "x.txt": "x\n"})
		base := headOf(t, repo)

		red := with(baseUnit("U", base), "done_cmd", "grep missing x.txt")
		code, out := planArgs(t, repo, red)
		if code != 0 || !strings.Contains(out, "plan: OK U") || !strings.Contains(out, "OK done-at-base") {
			t.Fatalf("a real red must plan OK: exit %d, output:\n%s", code, out)
		}

		green := with(baseUnit("G", base), "done_cmd", "grep present present.txt")
		if code, out = planArgs(t, repo, green); code != 1 || !strings.Contains(out, "FAIL done-at-base: exit 0") {
			t.Fatalf("green at base: exit %d, output:\n%s", code, out)
		}

		two := with(baseUnit("E2", base), "done_cmd", "exit 2")
		if code, out = planArgs(t, repo, two); code != 1 || !strings.Contains(out, "FAIL done-at-base: exit 2") {
			t.Fatalf("exit 2 at base: exit %d, output:\n%s", code, out)
		}

		masked := with(baseUnit("M", base), "done_cmd", "grep missing x.txt && grep present present.txt")
		if code, out = planArgs(t, repo, masked); code != 1 || !strings.Contains(out, "FAIL masked-guard") {
			t.Fatalf("masked guard: exit %d, output:\n%s", code, out)
		}

		syntax := with(baseUnit("S", base), "done_cmd", "if")
		if code, out = planArgs(t, repo, syntax); code != 1 || !strings.Contains(out, "FAIL syntax") {
			t.Fatalf("bad syntax: exit %d, output:\n%s", code, out)
		}

		quiet := with(baseUnit("Q", base), "done_cmd", "grep -q missing x.txt | cat")
		if code, out = planArgs(t, repo, quiet); code != 1 || !strings.Contains(out, "FAIL quiet-grep") {
			t.Fatalf("quiet grep: exit %d, output:\n%s", code, out)
		}

		teed := with(baseUnit("QT", base), "done_cmd", "grep -q missing x.txt | tee log.txt; false")
		if code, out = planArgs(t, repo, teed); code != 0 || strings.Contains(out, "FAIL quiet-grep") {
			t.Fatalf("quiet grep behind tee must be allowed: exit %d, output:\n%s", code, out)
		}

		ratchet := with(baseUnit("R", base), "accept_cmds", "ERGO_RAISE_RATCHET=1 true; true")
		if code, out = planArgs(t, repo, ratchet); code != 1 || !strings.Contains(out, "FAIL raise-ratchet") {
			t.Fatalf("raise ratchet: exit %d, output:\n%s", code, out)
		}

		short := with(baseUnit("T", base), "done_cmd", "timeout 600s false")
		if code, out = planArgs(t, repo, short); code != 1 || !strings.Contains(out, "FAIL short-timeout") {
			t.Fatalf("600s bound: exit %d, output:\n%s", code, out)
		}
		shortGo := with(baseUnit("TG", base), "done_cmd", "go test -timeout 10m ./x")
		if code, out = planArgs(t, repo, shortGo); code != 1 || !strings.Contains(out, "FAIL short-timeout") {
			t.Fatalf("10m go test bound: exit %d, output:\n%s", code, out)
		}
		long := with(baseUnit("TL", base), "done_cmd", "timeout 1800s false")
		if code, out = planArgs(t, repo, long); code != 0 {
			t.Fatalf("1800s bound must be allowed: exit %d, output:\n%s", code, out)
		}
		longGo := with(baseUnit("TLG", base), "done_cmd", "go test -timeout 30m ./x")
		if code, out = planArgs(t, repo, longGo); code != 0 {
			t.Fatalf("30m go test bound must be allowed: exit %d, output:\n%s", code, out)
		}

		nb := with(baseUnit("NB", base), "writable_paths", "compiler/nb2/fromcheck/types.ergo")
		if code, out = planArgs(t, repo, nb); code != 1 || !strings.Contains(out, "FAIL bump") {
			t.Fatalf("bump false on compiler path: exit %d, output:\n%s", code, out)
		}
		nbOK := with(nb, "bump", true)
		if code, out = planArgs(t, repo, nbOK); code != 0 || !strings.Contains(out, "WARN nb2-calls") {
			t.Fatalf("bump true on compiler path: exit %d, output:\n%s", code, out)
		}
		std := with(baseUnit("STD", base), "writable_paths", "std/sha256/**")
		if code, out = planArgs(t, repo, std); code != 1 || !strings.Contains(out, "FAIL bump") {
			t.Fatalf("bump false on std glob: exit %d, output:\n%s", code, out)
		}
		comp := with(baseUnit("CMP", base), "writable_paths", "compiler/**", "bump", true)
		if code, out = planArgs(t, repo, comp); code != 0 {
			t.Fatalf("bump true on compiler glob: exit %d, output:\n%s", code, out)
		}
		allGlob := with(baseUnit("ALL", base), "writable_paths", "**", "bump", true)
		if code, out = planArgs(t, repo, allGlob); code != 0 {
			t.Fatalf("bump true on a leading glob: exit %d, output:\n%s", code, out)
		}
		overBump := with(baseUnit("OB", base), "bump", true)
		if code, out = planArgs(t, repo, overBump); code != 1 || !strings.Contains(out, "FAIL bump") {
			t.Fatalf("bump true with no lagging path: exit %d, output:\n%s", code, out)
		}

		notHex := with(baseUnit("NH", "abc"), "done_cmd", "false")
		if code, out = planArgs(t, repo, notHex); code != 1 || !strings.Contains(out, "FAIL base-commit") {
			t.Fatalf("base not 40-hex: exit %d, output:\n%s", code, out)
		}
		notCommit := with(baseUnit("NC", strings.Repeat("0", 40)), "done_cmd", "false")
		if code, out = planArgs(t, repo, notCommit); code != 1 || !strings.Contains(out, "FAIL base-commit") {
			t.Fatalf("base not a commit: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("blind-spot", func(t *testing.T) {
		repo := newRepo(t, map[string]string{
			"std/impl_test.go":                  "package std\n\nfunc TestImpl(t *testing.T) {}\n",
			"compiler/nb2/fromcheck/types.ergo": "x\n",
		})
		base := headOf(t, repo)
		blocked := with(baseUnit("B", base),
			"done_cmd", "echo std/impl_test.go:12: boom; exit 1",
			"accept_cmds", "go test -run '^TestImpl$' ./std",
			"writable_paths", "compiler/nb2/fromcheck/types.ergo,compiler/nb2/fromcheck/externs.ergo",
			"bump", true)
		code, out := planArgs(t, repo, blocked)
		if code != 1 || !strings.Contains(out, "BLOCKED-OUTSIDE-PATHS") || !strings.Contains(out, "WARN nb2-calls") {
			t.Fatalf("blocked outside paths: exit %d, output:\n%s", code, out)
		}
		fixed := with(blocked, "writable_paths", "std/**")
		if code, out = planArgs(t, repo, fixed); code != 0 || !strings.Contains(out, "OK blind-spot") {
			t.Fatalf("reachable std paths must plan OK: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("accept", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"pkg/inside.go": "package pkg\n"})
		base := headOf(t, repo)
		outside := commitOn(t, repo, "outside", map[string]string{"pkg/outside.go": "package pkg\n"}, "outside")
		u := with(baseUnit("A", base), "done_cmd", "true", "accept_cmds", "touch ran.txt",
			"writable_paths", "pkg/inside.go")
		code, out := acceptArgs(t, repo, u, outside)
		if code != 1 || !strings.Contains(out, "FAIL diff-outside-paths") || !strings.Contains(out, "before the merge") {
			t.Fatalf("outside path: exit %d, output:\n%s", code, out)
		}
		if _, err := os.Stat(filepath.Join(repo, "ran.txt")); err == nil {
			t.Fatal("accept ran an accept_cmd before the diff check passed")
		}

		gitT(t, repo, "checkout", "-q", "main")
		head := commitOn(t, repo, "head", map[string]string{"pkg/inside.go": "package pkg\n\ncase _:\n"}, "head")
		cw := with(baseUnit("CW", base), "done_cmd", "true", "accept_cmds", "true", "writable_paths", "pkg/inside.go")
		if code, out = acceptArgs(t, repo, cw, head); code != 1 || !strings.Contains(out, "FAIL case-wildcard") {
			t.Fatalf("unexcused case _: exit %d, output:\n%s", code, out)
		}
		cwOK := with(cw, "method", "this unit is a total match: case _ is the excuse")
		if code, out = acceptArgs(t, repo, cwOK, head); code != 0 || !strings.Contains(out, "accept: OK") {
			t.Fatalf("excused case _: exit %d, output:\n%s", code, out)
		}

		if code, out = runTool(t, "accept", "-units", unitsFile(t, u), "-id", "A", "-repo", repo); code != 2 || !strings.Contains(out, "-head is required") {
			t.Fatalf("missing head: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("accept-bump", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"compiler/x.ergo": "x\n"})
		base := headOf(t, repo)
		head := commitOn(t, repo, "head", map[string]string{"compiler/x.ergo": "x\n// head\n"}, "head")
		u := with(baseUnit("B", base), "done_cmd", "true", "accept_cmds", "true", "writable_paths", "compiler/**")
		code, out := acceptArgs(t, repo, u, head)
		if code != 1 || !strings.Contains(out, "FAIL bump") {
			t.Fatalf("bump false over a lagging diff: exit %d, output:\n%s", code, out)
		}
		uOK := with(u, "bump", true)
		if code, out = acceptArgs(t, repo, uOK, head); code != 0 || !strings.Contains(out, "accept: OK") {
			t.Fatalf("bump true over a lagging diff: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("accept-mutants", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"pkg/inside.go": "package pkg\n"})
		base := headOf(t, repo)
		head := commitOn(t, repo, "head", map[string]string{"pkg/inside.go": "package pkg\n// head\n"}, "head")
		mk := func(seg string) map[string]any {
			return with(baseUnit("M", base), "done_cmd", "true", "accept_cmds", seg, "writable_paths", "pkg/inside.go")
		}
		good := mk("sh -c \"echo scripts/mutants; printf 'mutants: 3 judged: 3 killed\\n'\"")
		if code, out := acceptArgs(t, repo, good, head); code != 0 {
			t.Fatalf("good receipt: exit %d, output:\n%s", code, out)
		}
		mismatch := mk("sh -c \"echo scripts/mutants; printf 'mutants: 3 judged: 2 killed\\n'\"")
		if code, out := acceptArgs(t, repo, mismatch, head); code != 1 || !strings.Contains(out, "must judge and kill at least one") {
			t.Fatalf("partial receipt: exit %d, output:\n%s", code, out)
		}
		zero := mk("sh -c \"echo scripts/mutants; printf 'mutants: 0 judged: 0 killed\\n'\"")
		if code, out := acceptArgs(t, repo, zero, head); code != 1 || !strings.Contains(out, "must judge and kill at least one") {
			t.Fatalf("zero receipt: exit %d, output:\n%s", code, out)
		}
		noReceipt := mk("echo scripts/mutants")
		if code, out := acceptArgs(t, repo, noReceipt, head); code != 1 || !strings.Contains(out, "no 'mutants: K judged: K killed' receipt") {
			t.Fatalf("missing receipt: exit %d, output:\n%s", code, out)
		}
		failing := mk("false")
		if code, out := acceptArgs(t, repo, failing, head); code != 1 || !strings.Contains(out, "FAIL accept-1: exit 1") {
			t.Fatalf("failing segment: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("accept-merge", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"pkg/inside.go": "package pkg\n"})
		base := headOf(t, repo)
		head := commitOn(t, repo, "head", map[string]string{"pkg/inside.go": "package pkg\n// head\n"}, "head")
		gitT(t, repo, "checkout", "-q", "main")
		writeFile(t, repo, "merged.txt", "merged\n")
		gitT(t, repo, "add", "-A")
		gitT(t, repo, "commit", "-q", "-m", "main moves")
		gitT(t, repo, "checkout", "-q", "head")
		u := with(baseUnit("M", base), "done_cmd", "test -f merged.txt", "accept_cmds", "test -f merged.txt",
			"writable_paths", "pkg/inside.go")
		code, out := acceptArgs(t, repo, u, head, "-merge", "main")
		if code != 0 || !strings.Contains(out, "accept: OK") {
			t.Fatalf("merge: exit %d, output:\n%s", code, out)
		}
		if got := gitT(t, repo, "symbolic-ref", "--short", "HEAD"); got != "head" {
			t.Fatalf("accept left HEAD on %q, want head", got)
		}
		if got := headOf(t, repo); got != head {
			t.Fatalf("accept left HEAD at %s, want %s", got, head)
		}
		if _, err := os.Stat(filepath.Join(repo, "merged.txt")); err == nil {
			t.Fatal("accept left the merge's file in the working tree")
		}
		writeFile(t, repo, "dirty.txt", "dirty\n")
		if code, out = acceptArgs(t, repo, u, head, "-merge", "main"); code != 1 || !strings.Contains(out, "working tree is not clean") {
			t.Fatalf("dirty tree: exit %d, output:\n%s", code, out)
		}
	})

	t.Run("done", func(t *testing.T) {
		repo := newRepo(t, map[string]string{"present.txt": "present\n"})
		u := with(baseUnit("D", headOf(t, repo)), "done_cmd", "echo hello; test -f present.txt")
		uf := unitsFile(t, u)
		log := filepath.Join(t.TempDir(), "done.log")
		code, out := runTool(t, "done", "-units", uf, "-id", "D", "-repo", repo, "-out", log)
		if code != 0 || !strings.Contains(out, "hello") {
			t.Fatalf("done: exit %d, output:\n%s", code, out)
		}
		data, err := os.ReadFile(log)
		if err != nil || !strings.Contains(string(data), "hello") || !strings.Contains(string(data), "done: exit 0") {
			t.Fatalf("done log: %v, content:\n%s", err, data)
		}
		bad := with(baseUnit("F", headOf(t, repo)), "done_cmd", "exit 1")
		code, _ = runTool(t, "done", "-units", unitsFile(t, bad), "-id", "F", "-repo", repo)
		if code != 1 {
			t.Fatalf("done of a red line: exit %d, want 1", code)
		}
	})
}

// baseUnit is a complete 19-key unit; the caller overrides the fields it
// judges. cls stays absent unless a test adds it.
func baseUnit(id, base string) map[string]any {
	return map[string]any{
		"id": id, "who": "HYDROGEN", "wave": 1, "depends_on": []string{},
		"base": base, "bump": false, "ergo": false, "goal": "g", "red": "r",
		"done_cmd": "false", "done_at_base": "d", "accept_cmds": "true",
		"writable_paths": "pkg/x.go", "read": "r", "method": "m", "ask": "a",
		"short": "s", "screen": "s", "minutes": 1,
	}
}

func with(m map[string]any, kv ...any) map[string]any {
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func unitsFile(t *testing.T, units ...map[string]any) string {
	t.Helper()
	data, err := json.MarshalIndent(units, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "units.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func planArgs(t *testing.T, repo string, u map[string]any, extra ...string) (int, string) {
	t.Helper()
	args := append([]string{"plan", "-units", unitsFile(t, u), "-id", u["id"].(string), "-repo", repo}, extra...)
	return runTool(t, args...)
}

func acceptArgs(t *testing.T, repo string, u map[string]any, head string, extra ...string) (int, string) {
	t.Helper()
	args := append([]string{"accept", "-units", unitsFile(t, u), "-id", u["id"].(string), "-repo", repo, "-head", head}, extra...)
	return runTool(t, args...)
}

func runTool(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String() + errb.String()
}

func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	for rel, body := range files {
		writeFile(t, dir, rel, body)
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func commitOn(t *testing.T, repo, branch string, files map[string]string, msg string) string {
	t.Helper()
	gitT(t, repo, "checkout", "-q", "-b", branch)
	for rel, body := range files {
		writeFile(t, repo, rel, body)
	}
	gitT(t, repo, "add", "-A")
	gitT(t, repo, "commit", "-q", "-m", msg)
	return headOf(t, repo)
}

func headOf(t *testing.T, repo string) string {
	t.Helper()
	return gitT(t, repo, "rev-parse", "HEAD")
}

func writeFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+dir,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
