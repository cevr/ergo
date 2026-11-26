package lint

import (
	"fmt"
)

// seamEntrypoints (layout, advisory): an import enters a configured
// logical seam at a non-entry internal package, or (when
// testThroughEntries is set) a test inside the seam uses an internal
// package directly. Queried via std codegraph's SeamEntrypoints through
// the linked `ergo graph seams`.
var seamEntrypoints = &Rule{
	Name:    "seam-entrypoints",
	Code:    "L169",
	Doc:     "An import crosses into a configured logical seam (option seams; absent: inactive) at a non-entry package, or a test inside the seam uses an internal package when testThroughEntries is enabled.",
	Instead: "import an allowed entry package of the seam instead of its internal package",
	Default: Hint,
	Check:   checkSeamEntrypoints,
	Options: options(func() seamOptions { return seamOptions{} }, validateSeamOptions),
}

func checkSeamEntrypoints(p *Pass) {
	opts := p.Options.(seamOptions)
	if len(opts.Seams) == 0 {
		return
	}
	g := p.run.shared.programGraph()
	found, ok := p.Memo(func() any {
		out, err := seamFindings(g, p.run.in.Units, opts)
		if err != nil {
			return err
		}
		return out
	}).([]seamFinding)
	if !ok {
		if p.bad == nil {
			p.bad = fmt.Errorf("seam-entrypoints: %v", p.run.memo)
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
