// Command atlascmds writes examples/atlas/cmd/atlas/commands_gen.ergo, the
// list of atlas's commands, from the files of that package: each command
// is declared in its own file as `func <name>Command() Command`, so adding
// one edits only its file and this derived list (ergo.work's atlascmds
// generator; `ergo task gen --check` says whether it is current).
//
// Usage: go run ./scripts/atlascmds
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const dir = "examples/atlas/cmd/atlas"

const out = "commands_gen.ergo"

var decl = regexp.MustCompile(`(?m)^func ([a-z][A-Za-z0-9]*Command)\(\) Command \{`)

func main() {
	text, err := derive(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "atlascmds:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(dir, out), text, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "atlascmds:", err)
		os.Exit(1)
	}
}

// derive is the text of the list: every command declaration of the
// package's files but the list itself, by name, once each.
func derive(root string) ([]byte, error) {
	files, err := filepath.Glob(filepath.Join(root, "*.ergo"))
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	var names []string
	for _, f := range files {
		if filepath.Base(f) == out {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for _, m := range decl.FindAllSubmatch(src, -1) {
			name := string(m[1])
			if prev, ok := seen[name]; ok {
				return nil, fmt.Errorf("%s is declared in %s and %s", name, prev, f)
			}
			seen[name] = f
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("// Commands is every command of atlas, one per `func <name>Command() Command` in the files of this package, in name order; scripts/atlascmds writes it (ergo task gen).\n")
	b.WriteString("func Commands() []Command {\n\t[]Command{\n")
	for _, n := range names {
		fmt.Fprintf(&b, "\t\t%s(),\n", n)
	}
	b.WriteString("\t}\n}\n")
	return []byte(b.String()), nil
}
