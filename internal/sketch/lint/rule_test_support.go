package lint

import (
	"fmt"
)

// productionUsesTestSupport (layout, advisory): an ordinary declaration
// outside configured test support uses a declaration of a designated
// test-support package. Queried via std codegraph's
// ProductionUsesTestSupport through the linked `ergo graph test-support`.
var productionUsesTestSupport = &Rule{
	Name:    "production-uses-test-support",
	Code:    "L168",
	Doc:     "An ordinary declaration outside configured test support (options packages and seams; absent: inactive) uses a declaration of a designated test-support package; tests and laws may use test support, and support packages within one named seam may use one another.",
	Instead: "move the fixture use into a test or law, or pass a capability provider bound at entry",
	Default: Hint,
	Check:   checkProductionUsesTestSupport,
	Options: options(func() testSupportOptions { return testSupportOptions{} }, validateTestSupportOptions),
}

func checkProductionUsesTestSupport(p *Pass) {
	opts := p.Options.(testSupportOptions)
	if len(opts.Packages) == 0 && len(opts.Seams) == 0 {
		return
	}
	g := p.run.shared.programGraph()
	found, ok := p.Memo(func() any {
		out, err := testSupportFindings(g, p.run.in.Units, opts)
		if err != nil {
			return err
		}
		return out
	}).([]testSupportFinding)
	if !ok {
		if p.bad == nil {
			p.bad = fmt.Errorf("production-uses-test-support: %v", p.run.memo)
		}
		return
	}
	file := g.fileOf(p)
	for _, f := range found {
		if f.file == file {
			line, column := p.File.Position(f.off)
			p.found = append(p.found, Finding{File: p.rel, Offset: int(f.off), Length: 1, Line: line, Column: column, Message: f.message, Related: f.related})
		}
	}
}
