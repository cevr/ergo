package lint_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/linked/compiler"
	"github.com/cevr/ergo/internal/stage0/lint"
)

// TestErgoRuleNamesAreKnownSuppressions: every rule the Ergo linter
// registers (compiler/lint BuiltinRules, the one list of rule names, read
// through the linked export LintRuleNames) is a known name to this
// linter's suppression check: a directive naming it is no L001 "unknown
// lint rule", and one naming a rule this linter does not run is
// not-evaluated with ReasonErgoLinterRule.
//
// Mutant (internal/stage0/lint ledger, suppress-ergo-rule-unknown): drop
// the ClaimedReach branch of Configuration.suppress, and duplicate-func
// is an unknown rule again (the 99 L001 of the root lint, 2026-11-30).
func TestErgoRuleNamesAreKnownSuppressions(t *testing.T) {
	text, err := compiler.LintRuleNames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(text)
	if len(names) == 0 {
		t.Fatal("the Ergo linter registers no rule")
	}
	reg := lint.Builtin()
	goRules := map[string]bool{}
	for _, r := range reg.Rules() {
		goRules[r.Name] = true
	}
	conf, err := reg.Configure(lint.DefaultConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		src := "// ergo-lint-disable-next-line " + name + " -- kept\nfunc f() int { 1 }\n"
		res := conf.Run(lintInput(src))
		for _, f := range res.Findings {
			if f.Code == lint.CodeSuppression && strings.Contains(f.Message, "unknown lint rule") {
				t.Errorf("%s: %s", name, f.Message)
			}
		}
		if goRules[name] {
			continue
		}
		if len(res.Suppressions) != 1 || res.Suppressions[0].Status != lint.NotEvaluated || res.Suppressions[0].Reason != lint.ReasonErgoLinterRule {
			t.Errorf("%s: suppressions %+v, want one not-evaluated %s", name, res.Suppressions, lint.ReasonErgoLinterRule)
		}
	}
}
