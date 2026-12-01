// Command registercheck holds the native backend's idea register
// (docs/specs/native-backend/register.md) to its sources.
//
//	go run ./scripts/registercheck [-neon DIR]
//
// register-sources.txt lists one heading of the ten Neon research files
// per line: "<abbr>:<line>\t<file>\t<heading>". The check fails when a
// listed id is cited by no register row, when a row cites an id the list
// does not have, or when a row's status or tag cell does not start with
// one of the register's words. With -neon DIR it also reads the ten
// files in DIR and fails when their "##" and "###" headings differ from
// the list, so the committed list cannot drift from the files.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	registerPath = "docs/specs/native-backend/register.md"
	sourcesPath  = "docs/specs/native-backend/register-sources.txt"
)

// neonFiles maps each abbreviation to its research file, in list order.
var neonFiles = []struct{ abbr, file string }{
	{"r1", "neon-round-1.md"},
	{"r2", "neon-round-2.md"},
	{"plan", "neon-plan-round-1.md"},
	{"wild", "neon-wild-round-1.md"},
	{"self", "neon-wild-self-contracts.md"},
	{"cons", "neon-constructs-round-1.md"},
	{"slate", "neon-cleanslate-round-1.md"},
	{"tn1", "neon-tn1-round-1.md"},
	{"nbp", "neon-nb2-plan-round-1.md"},
	{"nbq", "neon-nb2-plan-round-2.md"},
}

var statuses = []string{"checked-true", "checked-false", "reproduced", "unverified", "withdrawn by its author"}

var tags = []string{"NOW", "WITH", "AFTER-SELFHOST", "EXPERIMENT", "LANGUAGE", "DROPPED"}

var citation = regexp.MustCompile(`\b(r1|r2|plan|wild|self|cons|slate|tn1|nbp|nbq):(\d+)\b`)

var heading = regexp.MustCompile(`^#{2,3} `)

func main() {
	neon := flag.String("neon", "", "directory of the ten Neon files; compare their headings with the list")
	flag.Parse()
	problems, err := check(*neon)
	if err != nil {
		fmt.Fprintln(os.Stderr, "registercheck:", err)
		os.Exit(2)
	}
	for _, p := range problems {
		fmt.Println(p)
	}
	if len(problems) > 0 {
		fmt.Printf("registercheck: %d problems\n", len(problems))
		os.Exit(1)
	}
	fmt.Println("registercheck: every source heading is cited; every row has a status and a tag")
}

func check(neon string) ([]string, error) {
	sources, err := os.ReadFile(sourcesPath)
	if err != nil {
		return nil, err
	}
	register, err := os.ReadFile(registerPath)
	if err != nil {
		return nil, err
	}
	var problems []string
	listed := map[string]bool{}
	var order []string
	for i, line := range strings.Split(strings.TrimRight(string(sources), "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || !citation.MatchString(fields[0]) {
			problems = append(problems, fmt.Sprintf("%s:%d: want <abbr>:<line><TAB><file><TAB><heading>", sourcesPath, i+1))
			continue
		}
		listed[fields[0]] = true
		order = append(order, fields[0])
	}
	if neon != "" {
		want, err := headings(neon)
		if err != nil {
			return nil, err
		}
		if got := strings.TrimRight(string(sources), "\n"); got != strings.Join(want, "\n") {
			problems = append(problems, fmt.Sprintf("%s: differs from the headings in %s", sourcesPath, neon))
		}
	}
	cited := map[string]bool{}
	rows := 0
	for i, line := range strings.Split(string(register), "\n") {
		if !strings.HasPrefix(line, "| R-") {
			continue
		}
		rows++
		cells := strings.Split(strings.Trim(line, "| "), " | ")
		if len(cells) != 8 {
			problems = append(problems, fmt.Sprintf("%s:%d: a row has 8 cells, this one %d", registerPath, i+1, len(cells)))
			continue
		}
		for _, m := range citation.FindAllString(cells[2], -1) {
			cited[m] = true
			if !listed[m] {
				problems = append(problems, fmt.Sprintf("%s:%d: %s cites %s, which register-sources.txt does not list", registerPath, i+1, cells[0], m))
			}
		}
		if !startsWithOne(cells[3], statuses) {
			problems = append(problems, fmt.Sprintf("%s:%d: %s has no status (one of %s)", registerPath, i+1, cells[0], strings.Join(statuses, ", ")))
		}
		if !startsWithOne(cells[5], tags) {
			problems = append(problems, fmt.Sprintf("%s:%d: %s has no tag (one of %s)", registerPath, i+1, cells[0], strings.Join(tags, ", ")))
		}
	}
	if rows == 0 {
		problems = append(problems, registerPath+": no rows")
	}
	for _, id := range order {
		if !cited[id] {
			problems = append(problems, fmt.Sprintf("%s: %s is cited by no row", sourcesPath, id))
		}
	}
	return problems, nil
}

// startsWithOne reports whether cell starts with one of words, as a whole word.
func startsWithOne(cell string, words []string) bool {
	for _, w := range words {
		if cell == w || strings.HasPrefix(cell, w+" ") || strings.HasPrefix(cell, w+":") || strings.HasPrefix(cell, w+";") {
			return true
		}
	}
	return false
}

// headings lists the "##" and "###" headings of the Neon files in dir in
// register-sources.txt's form.
func headings(dir string) ([]string, error) {
	var out []string
	for _, nf := range neonFiles {
		f, err := os.Open(filepath.Join(dir, nf.file))
		if err != nil {
			return nil, err
		}
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 1<<20), 1<<24)
		for n := 1; s.Scan(); n++ {
			if heading.MatchString(s.Text()) {
				out = append(out, fmt.Sprintf("%s:%d\t%s\t%s", nf.abbr, n, nf.file, s.Text()))
			}
		}
		err = s.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
