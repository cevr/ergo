package lintpacks

import (
	"cmp"
	"slices"

	"ergo.local/prototype/internal/report"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
	sdk "ergo.local/prototype/lint"
)

const (
	DirectiveWord = "ergo-lint-disable-next-line"
	ConfigVersion = 1
	ConfigFile    = "ergo.lint.json"
	MaxConfigBytes = 1 << 20

	CodeRunner      = "L000"
	CodeSuppression = "L001"

	Recommended = "recommended"
	Justifiers  = "justifiers"
	Strict      = "strict"
	Layout      = "layout"
	Advisory    = "advisory"
	Speed       = "speed"
	Change      = "change"

	StatusCompleted         = "completed"
	StatusOff               = "off"
	StatusFailed            = "failed"
	StatusNotEvaluated      = "not-evaluated"
	ReasonUnchecked         = "unchecked-source"
	ReasonRuleOff           = "rule-off"
	ReasonPackNotSelected   = "pack-not-selected"
	ReasonFactsUnavailable  = "facts-unavailable"
	ReasonPackFailed        = "pack-failed"
	ReasonTargetUnsupported = "target-unsupported"

	Applied      = "applied"
	Unused       = "unused"
	NotEvaluated = "not-evaluated"
)

type File struct {
	Rel    string
	Src    string
	Syntax *syntax.File
}

type Unit struct {
	Package    *check.Package
	Path       string
	Module     string
	Files      []File
	Dependency bool
	HasEntry   bool
}

type Input struct {
	Checked bool
	Closed  bool
	Units   []Unit
}

// InputOf converts a checked analysis into lint Input with dependency units ordered first.
func InputOf(a sketchfront.Analysis) Input {
	in := Input{Checked: len(a.Diagnostics) == 0 && a.Checked() != nil}
	packages := a.Packages()
	if packages == nil {
		packages = append(packages, a.Root())
	}
	root := a.Root()
	rootPkg := root.Package
	if rootPkg == nil {
		rootPkg = root.Partial
	}
	in.Closed = rootPkg != nil && rootPkg.Entry() != nil
	for _, p := range packages {
		isEntry := p.Package != nil && p.Package.Entry() != nil
		unit := Unit{
			Package:    p.Package,
			Path:       p.Path,
			Module:     a.ModuleOf(p),
			Dependency: p.Module != "",
			HasEntry:   isEntry,
		}
		for _, f := range p.Files {
			src := ""
			if f.Syntax != nil {
				src = f.Syntax.Src
			}
			unit.Files = append(unit.Files, File{Rel: f.Rel, Src: src, Syntax: f.Syntax})
		}
		in.Units = append(in.Units, unit)
	}
	return in
}

type LineRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type FileChange struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

type CoChange struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Count int    `json:"count"`
}

type ChangeSet struct {
	Base     string       `json:"base"`
	Files    []FileChange `json:"files"`
	Packages []string     `json:"packages"`
	Subjects []string     `json:"subjects"`
	CoChange []CoChange   `json:"coChange"`
	Purpose  string       `json:"purpose"`
}

type RuleStatus struct {
	Rule     string `json:"rule"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

type Finding struct {
	Code        string
	Rule        string
	Severity    string
	Message     string
	Instead     string
	File        string
	Offset      int
	Length      int
	Line        int
	Column      int
	Precision   int
	HasPrecision bool
	Fix         *report.Fix
	Related     []sdk.Related
	Suggestions []sdk.Suggestion
}

type Suppression struct {
	Rule    string
	Status  string
	Reason  string
	File    string
	Offset  int
	Length  int
	Line    int
	Column  int
	Covered int
}

type Result struct {
	Checked      bool
	Complete     bool
	Findings     []Finding
	Rules        []RuleStatus
	Suppressions []Suppression
}

// SortFindings orders findings by file, offset, length, code, and message.
func SortFindings(fs []Finding) {
	slices.SortStableFunc(fs, func(a, b Finding) int {
		if c := cmp.Compare(a.File, b.File); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Offset, b.Offset); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Length, b.Length); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		return cmp.Compare(a.Message, b.Message)
	})
}

// Advice projects a lint Result into report.LintAdvice for CLI/JSON diagnostic rendering.
func (r Result) Advice() *report.LintAdvice {
	advice := &report.LintAdvice{Complete: r.Complete}
	for _, f := range r.Findings {
		var span report.Span
		if f.Line > 0 {
			span = report.Span{Offset: f.Offset, Length: f.Length, Line: f.Line, Column: f.Column}
		}
		var prec *float64
		if f.HasPrecision {
			v := float64(f.Precision) / 100
			prec = &v
		}
		advice.Findings = append(advice.Findings, report.LintFinding{
			Code:        f.Code,
			Rule:        f.Rule,
			Severity:    f.Severity,
			Message:     f.Message,
			Instead:     f.Instead,
			File:        f.File,
			Span:        span,
			Fix:         f.Fix,
			Related:     f.Related,
			Suggestions: f.Suggestions,
			Precision:   prec,
		})
	}
	for _, s := range r.Suppressions {
		advice.Suppressions = append(advice.Suppressions, report.SuppressionStatus{
			Rule:   s.Rule,
			Status: s.Status,
			Reason: s.Reason,
			File:   s.File,
			Line:   s.Covered,
			Span:   report.Span{Offset: s.Offset, Length: s.Length, Line: s.Line, Column: s.Column},
		})
	}
	return advice
}

// GateFails reports whether any finding has a published precision at or above minPrecision.
func GateFails(findings []Finding, minPrecision float64) bool {
	for _, f := range findings {
		if f.HasPrecision && float64(f.Precision)/100 >= minPrecision {
			return true
		}
	}
	return false
}
