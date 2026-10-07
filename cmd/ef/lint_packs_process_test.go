package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"effra.local/prototype/examples/lintpack"
	"effra.local/prototype/internal/compiler"
	"effra.local/prototype/lint"
)

// The CLI selects rule packs with --lint-config and --rules for lint,
// diagnostics, lint rules, mcp and lsp. A configuration that does not load
// is an invalid invocation (exit 2) and starts no pack.
func TestLintPackSelectionCLIProcess(t *testing.T) {
	binary := buildTestCLI(t)
	dir := t.TempDir()
	if output, err := exec.Command("go", "build", "-o", filepath.Join(dir, "packs", "policy-lint"), "../../examples/lintpack/cmd/policy-lint").CombinedOutput(); err != nil {
		t.Fatal(string(output))
	}
	manifest, err := lintpack.Pack.Manifest(lint.Executable{Path: "policy-lint"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(manifest)
	os.WriteFile(filepath.Join(dir, "packs", "policy.json"), data, 0o644)
	// The configuration lives in its own directory and names the manifest
	// relative to it; the CLI runs from elsewhere.
	os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	config := filepath.Join(dir, "config", "lint.json")
	os.WriteFile(config, []byte(`{"version":1,"packs":[{"manifest":"../packs/policy.json"}],"rules":{"policy/forbidden-failure":"off","policy/provider-boundary":{"options":{"provider":"LiveMail","allow":["main"]}}}}`), 0o644)
	source, _ := filepath.Abs("../../examples/lintpack/testdata/provider_boundary.ef")

	stdout, stderr, code := runTestCLI(t, binary, "lint", source, "--lint-config", config)
	var result compiler.LintResult
	if err := json.Unmarshal(stdout, &result); err != nil || code != 1 {
		t.Fatalf("lint: exit %d %s %s", code, stdout, stderr)
	}
	if result.LintPassed || !result.Complete || result.Errors != 2 || len(result.Packs) != 1 || result.LintDiagnostics[0].Rule != "policy/provider-boundary" {
		t.Fatalf("lint result %+v", result)
	}

	stdout, _, code = runTestCLI(t, binary, "diagnostics", source, "--json", "--lint-config", config)
	var report compiler.DiagnosticReport
	if err := json.Unmarshal(stdout, &report); err != nil || code != 1 || report.TotalCounts.Errors != 2 || !report.LintComplete {
		t.Fatalf("diagnostics: exit %d %s", code, stdout)
	}
	stdout, _, code = runTestCLI(t, binary, "diagnostics", source, "--lint-config", config)
	if code != 1 || !strings.Contains(string(stdout), "error policy/provider-boundary: aliased provides LiveMail") {
		t.Fatalf("diagnostics text: exit %d %s", code, stdout)
	}

	stdout, _, code = runTestCLI(t, binary, "lint", "rules", "--lint-config", config)
	var rules []lint.RuleInfo
	if err := json.Unmarshal(stdout, &rules); err != nil || code != 0 || len(rules) != 6 {
		t.Fatalf("lint rules: exit %d %s", code, stdout)
	}
	if rules[0].Rule != "invalid-suppression" || rules[1].Rule != "policy/forbidden-failure" || rules[1].Severity != lint.SeverityOff || rules[1].PackIdentity == "" {
		t.Fatalf("lint rules %+v", rules)
	}
	stdout, _, code = runTestCLI(t, binary, "lint", "rules")
	if json.Unmarshal(stdout, &rules); code != 0 || len(rules) != 4 || rules[0].Rule != "invalid-suppression" || !rules[0].Builtin {
		t.Fatalf("default lint rules: exit %d %s", code, stdout)
	}

	// The same manifest selected twice is refused before any pack starts:
	// the program is gone, so starting it could only fail differently.
	os.Remove(filepath.Join(dir, "packs", "policy-lint"))
	invalid := []struct {
		args []string
		want string
	}{
		{[]string{"lint", source, "--lint-config", config, "--rules", filepath.Join(dir, "packs", "policy.json")}, "duplicate"},
		{[]string{"lint", source, "--lint-config", filepath.Join(dir, "absent.json")}, "absent.json"},
		{[]string{"diagnostics", source, "--rules"}, "--rules requires a value"},
		// Selected alone, the policy pack lacks its required options.
		{[]string{"lint", "rules", "--rules", filepath.Join(dir, "packs", "policy.json")}, `missing required option "provider"`},
		{[]string{"lint", source, "--lint-config", config, "--lint-config", config}, "once"},
		{[]string{"lint", "rules", "--lint-config", filepath.Join(dir, "absent.json")}, "absent.json"},
		{[]string{"mcp", dir, "--lint-config", filepath.Join(dir, "absent.json")}, "absent.json"},
		{[]string{"lsp", "--lint-config", filepath.Join(dir, "absent.json")}, "absent.json"},
	}
	for _, c := range invalid {
		if _, stderr, code := runTestCLI(t, binary, c.args...); code != 2 || !strings.Contains(string(stderr), c.want) {
			t.Fatalf("%v: exit %d %s", c.args, code, stderr)
		}
	}
	if _, stderr, code := runTestCLI(t, binary, "check", source, "--lint-config", config); code == 0 || !strings.Contains(string(stderr), "only supported by lint and diagnostics") {
		t.Fatalf("check with a lint configuration: exit %d %s", code, stderr)
	}
	// The removed program is a pack failure at run time: lint reports a
	// lint-runner error and fails, with the built-in result intact.
	stdout, _, code = runTestCLI(t, binary, "lint", source, "--lint-config", config)
	if json.Unmarshal(stdout, &result); code != 1 || result.Complete || result.LintDiagnostics[0].Code != "EFL000" || !strings.Contains(result.LintDiagnostics[0].Message, "rule pack policy") {
		t.Fatalf("missing program: exit %d %s", code, stdout)
	}
}
