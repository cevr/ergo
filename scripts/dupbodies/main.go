// Command dupbodies counts the top-level Ergo functions whose bodies are
// textually identical across at least three directories, over the trees the
// duplicate survey reads (examples, modules, internal/sketch/std, benchmarks,
// models). It prints one line per duplicated body (copies, lines, name, the
// directories) and a summary line "bodies N lines M", where M is the lines
// the copies beyond the first repeat.
//
// Usage: go run ./scripts/dupbodies [-max N] [-v]
//
// With -max it exits 1 when the count of duplicated bodies is above N, so a
// ratchet can pin the count and only let it fall.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var roots = []string{"examples", "modules", "internal/sketch/std", "benchmarks", "models"}

const (
	minLines = 4 // a body shorter than this is not counted
	minDirs  = 3 // a body must appear in this many directories
)

type copyOf struct {
	name string
	dir  string
}

func main() {
	max := flag.Int("max", -1, "exit 1 when more duplicated bodies than this are found")
	verbose := flag.Bool("v", false, "print every duplicated body")
	flag.Parse()
	bodies := map[string][]copyOf{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".ergo") {
				return nil
			}
			return scan(path, bodies)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "dupbodies:", err)
			os.Exit(2)
		}
	}
	type group struct {
		body   string
		copies []copyOf
		dirs   []string
	}
	var groups []group
	for body, copies := range bodies {
		seen := map[string]bool{}
		var dirs []string
		for _, c := range copies {
			if !seen[c.dir] {
				seen[c.dir] = true
				dirs = append(dirs, c.dir)
			}
		}
		if len(dirs) >= minDirs {
			sort.Strings(dirs)
			groups = append(groups, group{body, copies, dirs})
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		wi := (len(groups[i].copies) - 1) * lines(groups[i].body)
		wj := (len(groups[j].copies) - 1) * lines(groups[j].body)
		if wi != wj {
			return wi > wj
		}
		return groups[i].body < groups[j].body
	})
	total := 0
	for _, g := range groups {
		n := lines(g.body)
		total += (len(g.copies) - 1) * n
		if *verbose {
			fmt.Printf("%dx%d %s %s\n", len(g.copies), n, g.copies[0].name, strings.Join(g.dirs, " "))
		}
	}
	fmt.Printf("bodies %d lines %d\n", len(groups), total)
	if *max >= 0 && len(groups) > *max {
		fmt.Fprintf(os.Stderr, "dupbodies: %d duplicated bodies, above the pinned %d\n", len(groups), *max)
		os.Exit(1)
	}
}

func lines(body string) int { return strings.Count(body, "\n") }

// scan adds the body of each top-level function in path: the lines after a
// column-0 "func" line ending in "{" up to the next column-0 "}".
func scan(path string, bodies map[string][]copyOf) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var name string
	var body strings.Builder
	in := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case !in && strings.HasPrefix(line, "func ") && strings.HasSuffix(strings.TrimRight(line, " "), "{"):
			in = true
			name = funcName(line)
			body.Reset()
		case in && line == "}":
			in = false
			if b := body.String(); lines(b) >= minLines {
				bodies[b] = append(bodies[b], copyOf{name, filepath.Dir(path)})
			}
		case in:
			body.WriteString(line)
			body.WriteByte('\n')
		}
	}
	return sc.Err()
}

func funcName(line string) string {
	rest := strings.TrimPrefix(line, "func ")
	if i := strings.IndexAny(rest, "[("); i >= 0 {
		return rest[:i]
	}
	return rest
}
