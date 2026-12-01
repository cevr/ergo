package residue

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"path/filepath"
	"slices"
	"strings"
)

// FastTierExamplesAreLedgerKillers checks the gate's fast-tier example
// list (scripts/examples/fast-tier.txt, gate-speed GS3) against the mutant
// ledgers: a listed program is a default program that some ledger row names
// as a killer (examples:PROG, examples:PROG/case, example:PROG test …), and
// a default program a ledger row names is listed, so the fast tier kills
// what it killed before it was narrowed. A program no row names runs in the
// full tier only. It lives in residue, which reads every ledger by design.
func FastTierExamplesAreLedgerKillers(t TB) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	data, err := readFile(filepath.Join(root, "scripts", "examples", "fast-tier.txt"))
	if err != nil {
		t.Fatal(err)
	}
	listed := fastTierListed(string(data))
	named := map[string][]string{} // program -> ledger rows naming it
	err = walkTree(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "tmp") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "mutants.json" || filepath.Base(filepath.Dir(path)) != "testdata" {
			return nil
		}
		data, err := readFile(path)
		if err != nil {
			return err
		}
		var ledger struct {
			Mutants []struct {
				Name    string   `json:"name"`
				Killers []string `json:"killers"`
			} `json:"mutants"`
		}
		if err := json.Unmarshal(data, &ledger); err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		for _, m := range ledger.Mutants {
			for _, killer := range m.Killers {
				if program := exampleKiller(killer); program != "" {
					named[program] = append(named[program], m.Name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	isDefault := func(program string) bool {
		tags, err := readFile(filepath.Join(root, "examples", program, "tags"))
		return err == nil && slices.Contains(strings.Fields(string(tags)), "default")
	}
	if fixing {
		text := fixFastTier(string(data), named, isDefault)
		if err := writeChanged(filepath.Join(root, "scripts", "examples", "fast-tier.txt"), text); err != nil {
			t.Fatal(err)
		}
		listed = fastTierListed(text)
	}
	for _, p := range fastTierProblems(listed, named, isDefault) {
		t.Error(p)
	}
}

// fastTierListed is the programs fast-tier.txt lists.
func fastTierListed(text string) []string {
	var listed []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			listed = append(listed, line)
		}
	}
	return listed
}

// fastTierProblems is what is wrong with the listed programs, given the
// ledger rows that name each program and which programs are defaults.
func fastTierProblems(listed []string, named map[string][]string, isDefault func(string) bool) []string {
	var problems []string
	for _, program := range listed {
		switch {
		case !isDefault(program):
			problems = append(problems, fmt.Sprintf("fast-tier.txt lists %q, which is not a default example program (go run ./scripts/residue -fix drops it)", program))
		case len(named[program]) == 0:
			problems = append(problems, fmt.Sprintf("fast-tier.txt lists %q, which no mutant ledger row names as a killer: it belongs to the full tier only (go run ./scripts/residue -fix drops it)", program))
		}
	}
	for program, rows := range named {
		if isDefault(program) && !slices.Contains(listed, program) {
			problems = append(problems, fmt.Sprintf("ledger rows %v name the default example %q as a killer; go run ./scripts/residue -fix lists it in scripts/examples/fast-tier.txt", rows, program))
		}
	}
	if len(listed) == 0 {
		problems = append(problems, "fast-tier.txt lists no program")
	}
	sort.Strings(problems)
	return problems
}

// fixFastTier is fast-tier.txt as its tool derives it: a line of a program
// that is not a default some row names is dropped, and each such program
// it lacks is appended, in name order; every other line stays as it is.
func fixFastTier(text string, named map[string][]string, isDefault func(string) bool) string {
	keep := func(p string) bool { return isDefault(p) && len(named[p]) > 0 }
	var lines, added []string
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		if p := strings.TrimSpace(line); p == "" || strings.HasPrefix(p, "#") || keep(p) {
			lines = append(lines, line)
		}
	}
	listed := fastTierListed(text)
	for program := range named {
		if keep(program) && !slices.Contains(listed, program) {
			added = append(added, program)
		}
	}
	slices.Sort(added)
	return strings.Join(append(lines, added...), "\n") + "\n"
}

// exampleKiller is the example program a killer names (examples:PROG,
// examples:PROG/case, example:PROG test …), or "" for a Go test of the
// examples runner (examples:TestX, scripts/examples:TestX).
func exampleKiller(killer string) string {
	rest, ok := strings.CutPrefix(killer, "examples:")
	if !ok {
		if rest, ok = strings.CutPrefix(killer, "example:"); !ok {
			return ""
		}
	}
	program, _, _ := strings.Cut(rest, "/")
	program, _, _ = strings.Cut(program, " ")
	if strings.HasPrefix(program, "Test") {
		return ""
	}
	return program
}
