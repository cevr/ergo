package lint

import (
	"fmt"
)

// wideDirectory (layout, advisory): a directory whose immediate checked
// source files and child directories containing checked source exceed
// the repository's configured maxDirectoryMembers. Queried via std
// codegraph's Directories/WideDirectory through the linked `ergo graph
// directories`.
var wideDirectory = &Rule{
	Name:    "wide-directory",
	Code:    "L166",
	Doc:     "A directory of the linted module holds more immediate checked source files and child directories containing checked source than the configured directory max (option maxDirectoryMembers; none, no finding).",
	Instead: "split the directory into coherent concept subpackages rather than moving files arbitrarily",
	Default: Hint,
	Check:   checkWideDirectory,
	Options: options(func() wideDirOptions { return wideDirOptions{} }, validateWideDirOptions),
}

func checkWideDirectory(p *Pass) {
	max := p.Options.(wideDirOptions).MaxDirectoryMembers
	if max <= 0 {
		return
	}
	g := p.run.shared.programGraph()
	found, ok := p.Memo(func() any {
		byFile, err := wideDirFindings(g, p.run.in.Units, max)
		if err != nil {
			return err
		}
		return byFile
	}).(map[uint32][]directoryRow)
	if !ok {
		if p.bad == nil {
			p.bad = fmt.Errorf("wide-directory: %v", p.run.memo)
		}
		return
	}
	for _, d := range found[g.fileOf(p)] {
		p.found = append(p.found, Finding{
			File:    p.rel,
			Offset:  0,
			Length:  1,
			Line:    1,
			Column:  1,
			Message: wideDirMessage(d, max),
		})
	}
}
