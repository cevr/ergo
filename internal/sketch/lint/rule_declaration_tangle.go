package lint

import (
	"fmt"
)

// declarationTangle (layout, advisory): a strongly connected component
// of two or more top-level declarations within one package that spans
// multiple files (or exceeds configured maxTangleMembers). Queried via
// std codegraph's DeclarationTanglesOf through the linked `ergo graph
// tangles`.
var declarationTangle = &Rule{
	Name:    "declaration-tangle",
	Code:    "L171",
	Doc:     "Two or more top-level declarations of one package of the linted module depend on one another outside tests and laws across more than one file (or exceed option maxTangleMembers when configured; absent: cross-file placement arm only).",
	Instead: "co-locate inseparable declarations in one file, or extract a one-way mediator for distinct responsibilities",
	Default: Hint,
	Check:   checkDeclarationTangle,
	Options: options(func() tangleOptions { return tangleOptions{} }, validateTangleOptions),
}

func checkDeclarationTangle(p *Pass) {
	max := p.Options.(tangleOptions).MaxTangleMembers
	g := p.run.shared.programGraph()
	found, ok := p.Memo(func() any {
		out, err := tangleFindings(g, p.run.in.Units, max)
		if err != nil {
			return err
		}
		return out
	}).([]tangleFinding)
	if !ok {
		if p.bad == nil {
			p.bad = fmt.Errorf("declaration-tangle: %v", p.run.memo)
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
