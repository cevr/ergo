package lintpacks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	sdk "ergo.local/prototype/lint"
)

// Expectation describes expected pack rules, findings, and qualified suppressions for a lint test fixture.
type Expectation struct {
	Complete     bool                  `json:"complete"`
	Rules        []RuleStatus          `json:"rules"`
	Findings     []ExpectedFinding     `json:"findings"`
	Suppressions []ExpectedSuppression `json:"suppressions,omitempty"`
}

// ExpectedFinding is a single pack finding or lint-runner diagnostic in a test expectation.
type ExpectedFinding struct {
	Code        string           `json:"code"`
	Severity    string           `json:"severity"`
	Message     string           `json:"message"`
	Span        *sdk.Span        `json:"span,omitempty"`
	Related     []sdk.Related    `json:"related,omitempty"`
	Suggestions []sdk.Suggestion `json:"suggestions,omitempty"`
}

// ExpectedSuppression is the expected evaluation state of a qualified suppression directive.
type ExpectedSuppression struct {
	Rule   string `json:"rule"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Line   int    `json:"line"`
}

// ExpectationOf projects a combined lint Result to its external-pack expectation view.
func ExpectationOf(r Result) Expectation {
	e := Expectation{Complete: r.Complete, Rules: []RuleStatus{}, Findings: []ExpectedFinding{}}
	for _, st := range r.Rules {
		if Qualified(st.Rule) {
			e.Rules = append(e.Rules, st)
		}
	}
	for _, f := range r.Findings {
		if !Qualified(f.Rule) && f.Code != CodeRunner {
			continue
		}
		out := ExpectedFinding{Code: f.Code, Severity: f.Severity, Message: f.Message, Related: f.Related, Suggestions: f.Suggestions}
		if f.Line > 0 {
			out.Span = &sdk.Span{File: f.File, Offset: f.Offset, Length: f.Length, Line: f.Line, Column: f.Column}
		}
		e.Findings = append(e.Findings, out)
	}
	for _, s := range r.Suppressions {
		if Qualified(s.Rule) {
			e.Suppressions = append(e.Suppressions, ExpectedSuppression{Rule: s.Rule, Status: s.Status, Reason: s.Reason, Line: s.Covered})
		}
	}
	return e
}

// Encode formats an Expectation as canonical indented JSON with trailing newline.
func (e Expectation) Encode() []byte {
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

// ParseExpectation decodes an expectation file strictly.
func ParseExpectation(data []byte) (Expectation, error) {
	var e Expectation
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return Expectation{}, err
	}
	var rest json.RawMessage
	if err := dec.Decode(&rest); !errors.Is(err, io.EOF) {
		return Expectation{}, fmt.Errorf("data follows the expectation")
	}
	return e, nil
}

// Diff compares two expectations and returns "" when identical.
func (e Expectation) Diff(got Expectation) string {
	want, have := e.Encode(), got.Encode()
	if bytes.Equal(want, have) {
		return ""
	}
	return "want:\n" + strings.TrimSpace(string(want)) + "\ngot:\n" + strings.TrimSpace(string(have))
}
