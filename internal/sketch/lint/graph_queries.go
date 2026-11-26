package lint

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/graphrows"
	"ergo.local/prototype/internal/sketch/syntax"
	sdk "ergo.local/prototype/lint"
)

type wideDirOptions struct {
	MaxDirectoryMembers int `json:"maxDirectoryMembers"`
}

type directoryRow struct {
	Path    string
	Members []string
	Anchor  int
	Wide    bool
}

func validateWideDirOptions(o wideDirOptions) error {
	if o.MaxDirectoryMembers < 0 {
		return fmt.Errorf("maxDirectoryMembers is %d; it is a positive number of entries, or absent for no finding", o.MaxDirectoryMembers)
	}
	return nil
}

func wideDirFindings(g *programGraph, units []Unit, max int) (map[uint32][]directoryRow, error) {
	raw, err := g.query(units, "directories", "--max", strconv.Itoa(max), "--json")
	if err != nil {
		return nil, err
	}
	var rows []directoryRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	byFile := map[uint32][]directoryRow{}
	for _, r := range rows {
		if r.Anchor >= 0 {
			byFile[uint32(r.Anchor)] = append(byFile[uint32(r.Anchor)], r)
		}
	}
	return byFile, nil
}

func wideDirMessage(d directoryRow, max int) string {
	preview := strings.Join(d.Members, ", ")
	if len(d.Members) > 5 {
		preview = fmt.Sprintf("%s, and %d more", strings.Join(d.Members[:5], ", "), len(d.Members)-5)
	}
	return fmt.Sprintf("%s/ holds %d source entries (configured directory max: %d): %s", d.Path, len(d.Members), max, preview)
}

type tangleOptions struct {
	MaxTangleMembers int `json:"maxTangleMembers"`
}

type tangleRow struct {
	Package   string
	Members   []string
	Files     []string
	Path      []string
	Sites     []int
	CrossFile bool
}

type tangleFinding struct {
	file    uint32
	off     syntax.Pos
	message string
	related []sdk.Related
}

func validateTangleOptions(o tangleOptions) error {
	if o.MaxTangleMembers < 0 {
		return fmt.Errorf("maxTangleMembers is %d; it is a positive number of declarations, or absent for cross-file tangles only", o.MaxTangleMembers)
	}
	return nil
}

func tangleFindings(g *programGraph, units []Unit, max int) ([]tangleFinding, error) {
	raw, err := g.query(units, "tangles", "--max", strconv.Itoa(max), "--json")
	if err != nil {
		return nil, err
	}
	var rows []tangleRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	sorted := g.sortedEdges()
	var out []tangleFinding
	for _, t := range rows {
		if len(t.Sites) == 0 {
			continue
		}
		first := sorted[t.Sites[0]]
		at := g.t.EdgeAt[first]
		if at.File == graphrows.NoNode {
			continue
		}
		var related []sdk.Related
		for _, s := range t.Sites {
			i := sorted[s]
			e, eat := g.t.Edges[i], g.t.EdgeAt[i]
			if eat.File == graphrows.NoNode {
				continue
			}
			related = append(related, sdk.Related{
				Message: fmt.Sprintf("%s -> %s (%s)", g.fullName(e.From), g.fullName(e.To), e.How),
				Span:    sdk.Span{File: g.t.Str(g.t.Nodes[eat.File].Name), Offset: int(eat.Off), Length: 1, Line: int(eat.Line), Column: int(eat.Col)},
			})
		}
		var msg string
		if t.CrossFile {
			msg = fmt.Sprintf("%d declarations in %s are mutually dependent across %d files: %s", len(t.Members), t.Package, len(t.Files), strings.Join(t.Path, " -> "))
		} else {
			msg = fmt.Sprintf("%d declarations in %s are mutually dependent (configured tangle max: %d): %s", len(t.Members), t.Package, max, strings.Join(t.Path, " -> "))
		}
		out = append(out, tangleFinding{file: at.File, off: syntax.Pos(at.Off), message: msg, related: related})
	}
	return out, nil
}

type folderCycleRow struct {
	Parent  string
	Members []string
	Path    []string
	Sites   []int
}

type folderCycleFinding struct {
	file    uint32
	off     syntax.Pos
	message string
	related []sdk.Related
}

func folderCycleFindings(g *programGraph, units []Unit) ([]folderCycleFinding, error) {
	raw, err := g.query(units, "folder-cycles", "--json")
	if err != nil {
		return nil, err
	}
	var rows []folderCycleRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	sorted := g.sortedEdges()
	var out []folderCycleFinding
	for _, c := range rows {
		if len(c.Sites) == 0 {
			continue
		}
		first := sorted[c.Sites[0]]
		at := g.t.EdgeAt[first]
		if at.File == graphrows.NoNode {
			continue
		}
		var related []sdk.Related
		for _, s := range c.Sites {
			i := sorted[s]
			e, eat := g.t.Edges[i], g.t.EdgeAt[i]
			if eat.File == graphrows.NoNode {
				continue
			}
			related = append(related, sdk.Related{
				Message: g.fullName(e.From) + " -> " + g.fullName(e.To),
				Span:    sdk.Span{File: g.t.Str(g.t.Nodes[eat.File].Name), Offset: int(eat.Off), Length: 1, Line: int(eat.Line), Column: int(eat.Col)},
			})
		}
		msg := fmt.Sprintf("folders under %s have no dependency order: %s (%d folders)", c.Parent, strings.Join(c.Path, " -> "), len(c.Members))
		out = append(out, folderCycleFinding{file: at.File, off: syntax.Pos(at.Off), message: msg, related: related})
	}
	return out, nil
}

type seamConfig struct {
	Root               string   `json:"root"`
	Packages           []string `json:"packages"`
	Entries            []string `json:"entries"`
	TestSupport        []string `json:"testSupport"`
	TestThroughEntries bool     `json:"testThroughEntries"`
}

type seamOptions struct {
	Seams []seamConfig `json:"seams"`
}

type seamViolationRow struct {
	Seam      int
	Import    int
	File      int
	CallerPkg string
	TargetPkg string
	Inside    bool
	TestSites []int
}

type seamFinding struct {
	file    uint32
	off     syntax.Pos
	message string
	related []sdk.Related
}

func validateSeamOptions(o seamOptions) error {
	for i, s := range o.Seams {
		if s.Root == "" && len(s.Packages) == 0 {
			return fmt.Errorf("seams[%d] needs root or packages", i)
		}
		for _, p := range s.Packages {
			if p == "" {
				return fmt.Errorf("seams[%d].packages holds an empty package path", i)
			}
		}
		if len(s.Entries) == 0 {
			return fmt.Errorf("seams[%d] needs at least one entry package", i)
		}
		for _, e := range s.Entries {
			if e == "" {
				return fmt.Errorf("seams[%d].entries holds an empty package path", i)
			}
			if !inSeamArea(e, s) {
				return fmt.Errorf("seams[%d]: entry %q is outside the seam area", i, e)
			}
		}
		for _, ts := range s.TestSupport {
			if ts == "" {
				return fmt.Errorf("seams[%d].testSupport holds an empty package path", i)
			}
			if !inSeamArea(ts, s) {
				return fmt.Errorf("seams[%d]: testSupport %q is outside the seam area", i, ts)
			}
		}
	}
	return nil
}

func inSeamArea(pkg string, s seamConfig) bool {
	if slices.Contains(s.Packages, pkg) {
		return true
	}
	return s.Root != "" && (pkg == s.Root || strings.HasPrefix(pkg, s.Root+"/"))
}

func seamFindings(g *programGraph, units []Unit, opts seamOptions) ([]seamFinding, error) {
	args := []string{"seams", "--json"}
	for _, s := range opts.Seams {
		norm := seamConfig{
			Root:               s.Root,
			Packages:           nonNilStrings(s.Packages),
			Entries:            nonNilStrings(s.Entries),
			TestSupport:        nonNilStrings(s.TestSupport),
			TestThroughEntries: s.TestThroughEntries,
		}
		b, err := json.Marshal(norm)
		if err != nil {
			return nil, err
		}
		args = append(args, "--seam", string(b))
	}
	raw, err := g.query(units, args...)
	if err != nil {
		return nil, err
	}
	var rows []seamViolationRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	sorted := g.sortedEdges()
	var out []seamFinding
	for _, v := range rows {
		i := sorted[v.Import]
		at := g.t.EdgeAt[i]
		if at.File == graphrows.NoNode {
			continue
		}
		seam := opts.Seams[v.Seam]
		label := seam.Root
		if label == "" {
			label = seam.Entries[0]
		}
		entries := strings.Join(seam.Entries, " or ")
		var msg string
		if v.Inside {
			msg = fmt.Sprintf("test in %s enters %s at internal package %s; enter at %s", v.CallerPkg, label, v.TargetPkg, entries)
		} else {
			msg = fmt.Sprintf("%s enters %s at %s; enter at %s", v.CallerPkg, label, v.TargetPkg, entries)
		}
		var related []sdk.Related
		for _, ts := range v.TestSites {
			ti := sorted[ts]
			te, tat := g.t.Edges[ti], g.t.EdgeAt[ti]
			if tat.File == graphrows.NoNode {
				continue
			}
			related = append(related, sdk.Related{
				Message: g.fullName(te.From) + " uses " + g.fullName(te.To),
				Span:    sdk.Span{File: g.t.Str(g.t.Nodes[tat.File].Name), Offset: int(tat.Off), Length: 1, Line: int(tat.Line), Column: int(tat.Col)},
			})
		}
		out = append(out, seamFinding{file: at.File, off: syntax.Pos(at.Off), message: msg, related: related})
	}
	return out, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type testSupportOptions struct {
	Packages []string            `json:"packages"`
	Seams    map[string][]string `json:"seams"`
}

type testSupportRow struct {
	CallerId int
	Caller   string
	TargetId int
	Target   string
	Site     int
	Import   int
}

type testSupportFinding struct {
	file    uint32
	off     syntax.Pos
	message string
	related []sdk.Related
}

func validateTestSupportOptions(o testSupportOptions) error {
	for _, p := range o.Packages {
		if p == "" {
			return fmt.Errorf("packages holds an empty package path")
		}
	}
	for seam, pkgs := range o.Seams {
		if seam == "" {
			return fmt.Errorf("seams holds an empty seam name")
		}
		for _, p := range pkgs {
			if p == "" {
				return fmt.Errorf("seams[%q] holds an empty package path", seam)
			}
		}
	}
	return nil
}

func testSupportFindings(g *programGraph, units []Unit, opts testSupportOptions) ([]testSupportFinding, error) {
	args := []string{"test-support", "--json"}
	for _, pkg := range opts.Packages {
		args = append(args, "--support", pkg)
	}
	var seamNames []string
	for name := range opts.Seams {
		seamNames = append(seamNames, name)
	}
	slices.Sort(seamNames)
	for _, name := range seamNames {
		for _, pkg := range opts.Seams[name] {
			args = append(args, "--support-seam", name+"="+pkg)
		}
	}
	raw, err := g.query(units, args...)
	if err != nil {
		return nil, err
	}
	var rows []testSupportRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	sorted := g.sortedEdges()
	var out []testSupportFinding
	for _, u := range rows {
		i := sorted[u.Site]
		e, at := g.t.Edges[i], g.t.EdgeAt[i]
		if at.File == graphrows.NoNode {
			continue
		}
		var related []sdk.Related
		if u.Import >= 0 {
			ii := sorted[u.Import]
			iat := g.t.EdgeAt[ii]
			if iat.File != graphrows.NoNode {
				related = append(related, sdk.Related{
					Message: "imports configured test support " + u.Target,
					Span:    sdk.Span{File: g.t.Str(g.t.Nodes[iat.File].Name), Offset: int(iat.Off), Length: 1, Line: int(iat.Line), Column: int(iat.Col)},
				})
			}
		}
		msg := fmt.Sprintf("%s uses %s from configured test support %s", u.Caller, g.fullName(e.To), u.Target)
		out = append(out, testSupportFinding{file: at.File, off: syntax.Pos(at.Off), message: msg, related: related})
	}
	return out, nil
}
