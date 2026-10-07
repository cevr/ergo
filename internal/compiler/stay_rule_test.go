package compiler

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// SPIKE: machine construct admission probes (a) and (b). Each program is real .ef source;
// the expectation is the exact multiset of diagnostic codes it produces.
func TestMachineAdmissionProbes(t *testing.T) {
	t.Setenv("EFFRA_SPIKE_USER_GENERICS", "1")
	expected := map[string][]string{
		// (a) Stay same-tag rule keyed on the bundled effra/machines Step.
		"a01-reject-idle-stay-active.ef":    {"EF138"},
		"a02-accept-stay-state.ef":          nil,
		"a03-accept-same-variant.ef":        nil,
		"a04-reject-helper-literal.ef":      {"EF138"},
		"a05-accept-helper-normalize.ef":    nil,
		"a06-accept-dynamic-payload.ef":     nil,
		"a07-reject-step-helper.ef":         {"EF138"},
		"a08-reject-aliased-import.ef":      {"EF138"},
		"a09-accept-user-step-lookalike.ef": nil,
		"a10-alias-state.ef":                {"EF138"},
		"a11-shadowed-state-name.ef":        nil,
		"a12-or-patterns.ef":                {"EF138", "EF138"},
		"a13-two-state-params.ef":           nil,
		"a14-reject-visible-if-path.ef":     {"EF138"},
		"a15-reject-effectful-step.ef":      {"EF138"},
		// Convention limit: the helper's only S parameter is not the current state.
		"a16-convention-false-positive.ef": {"EF138"},
		"a17-reject-let-bound-stay.ef":     {"EF138"},
		// Or-pattern arm Idle | Active { key: _ }: a literal Active is wrong for Idle.
		"a18-or-pattern-idle-active.ef": {"EF138"},
		// (b) Actor handles typed from the plan's step function type alone.
		"b01-accept-both-plans.ef":                   nil,
		"b02-reject-other-plan-event.ef":             {"EF106"},
		"b03-reject-missing-terminal-row.ef":         {"EF107"},
		"b04-reject-other-plan-handle.ef":            {"EF106"},
		"b05-reject-wrong-output.ef":                 {"EF106"},
		"b06-reject-drifted-annotation.ef":           {"EF106"},
		"b07-wider-annotation.ef":                    {"EF106"},
		"b08-reject-outcome-forging.ef":              {"EF106"},
		"b09-accept-same-protocol-other-plan.ef":     nil,
		"b10-reject-spawn-without-service.ef":        {"EF108"},
		"b11-reject-send-row-has-no-step-failure.ef": {"EF107"},
		// Two plans with identical State/Event/Output types and different rows.
		"b12-reject-same-types-other-rows.ef": {"EF106"},
		// Where rows can live: not as data-template row parameters, not erased
		// into a function-typed field, but in a callable-kind plan parameter.
		"b13-reject-row-parameter-on-plan.ef":    {"EF002"},
		"b14-reject-spec-plan-erasing-rows.ef":   {"EF127", "EF127", "EF106"},
		"b15-plan-rows-in-callable-parameter.ef": {"EF106"},
		// Prerequisite: rows are inferred only from direct callback arguments.
		"b16-blocked-spawn-from-plan-value.ef": {"EF125", "EF125", "EF127"},
	}
	files, err := filepath.Glob(filepath.Join("testdata", "machine-probes", "*.ef"))
	if err != nil || len(files) != len(expected) {
		t.Fatalf("probe files = %d (%v), expected %d", len(files), err, len(expected))
	}
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			result := Compile(string(source))
			codes := []string{}
			for _, d := range result.Diagnostics {
				codes = append(codes, d.Code)
			}
			want, ok := expected[name]
			if !ok {
				t.Fatalf("no expectation for %s", name)
			}
			if !slices.Equal(codes, append([]string{}, want...)) {
				t.Fatalf("codes = %v, want %v: %+v", codes, want, result.Diagnostics)
			}
		})
	}
}
