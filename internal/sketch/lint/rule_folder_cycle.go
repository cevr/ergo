package lint

import (
	"fmt"
)

// siblingFolderCycle (layout, advisory): two or more sibling folders
// under a common parent have mutually dependent declarations across
// packages in the same module. Queried via std codegraph's
// SiblingFolderCycles through the linked `ergo graph folder-cycles`.
var siblingFolderCycle = &Rule{
	Name:    "sibling-folder-cycle",
	Code:    "L170",
	Doc:     "Sibling folders under a common parent in the linted module have no dependency order: declarations in different packages under those folders depend on one another outside tests and laws.",
	Instead: "move shared policy into a dependency both folders can import, or compose them from a layer above",
	Default: Hint,
	Check:   checkSiblingFolderCycle,
}

func checkSiblingFolderCycle(p *Pass) {
	g := p.run.shared.programGraph()
	found, ok := p.Memo(func() any {
		out, err := folderCycleFindings(g, p.run.in.Units)
		if err != nil {
			return err
		}
		return out
	}).([]folderCycleFinding)
	if !ok {
		if p.bad == nil {
			p.bad = fmt.Errorf("sibling-folder-cycle: %v", p.run.memo)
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
