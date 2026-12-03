// Command agreejudge judges a run of compiler/nb2/nb2agree.sh: it reads the
// run's outcomes, one line per (program, tier), and the two lists of
// excused rows, compiler/nb2/testdata/oracle-wrong.txt and known-found.txt,
// and prints the failures, the excused rows, the stale rows and the four
// count lines nb2agree.sh has always printed.
//
//	go run ./scripts/agreejudge -outcomes FILE -lists DIR -oracle TEXT
//
// An outcome line is "NAME TIER KIND DETAIL": TIER is go (the oracle, KIND
// oracle), interp, native or rcnative; KIND is agree, refused, disagree,
// leak or crash; DETAIL, to the end of the line, is the tier's observation
// (agree, refused, disagree), the first stderr line (leak) or "exit N"
// (crash), its newlines written as the two characters \n.
//
// A row is "NAME TIERS KIND TEXT -- REASON": TIERS is a comma-separated set
// of interp, native and rcnative; KIND is disagree, leak or crash (leak and
// crash only on rcnative, oracle-wrong.txt only disagree); TEXT, up to the
// first " -- ", must occur in the DETAIL of the failure it excuses. A
// (NAME, tier) pair has at most one row across both lists.
//
// Per program and per tier a failure (disagree, leak, crash) is excused
// only by a row naming that tier and that kind whose TEXT its DETAIL
// contains; every other failure counts in its tier's count and fails the
// run, printed with the program's rows beside it. A row is stale, and
// fails the run, for each tier it names that does not fail (agrees, is
// refused or did not run), and when its program is not in the run.
// "oracle wrong W known found K" counts the programs with at least one
// tier excused by that list; a program excused on one tier and failing on
// another counts there and in the failing tier's count.
//
// It exits 1 when a failure counts or a row is stale, 2 when an input is
// malformed, 0 otherwise.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var tiers = []string{"interp", "native", "rcnative"}

var kinds = map[string][]string{
	"interp":   {"disagree"},
	"native":   {"disagree"},
	"rcnative": {"disagree", "leak", "crash"},
}

var lists = []string{"oracle-wrong.txt", "known-found.txt"}

type outcome struct {
	kind, detail string
}

type row struct {
	list, line, name, kind, text, reason string
	tiers                                []string
}

func failing(kind string) bool {
	return kind == "disagree" || kind == "leak" || kind == "crash"
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func parseOutcomes(data string) ([]string, map[string]map[string]outcome, error) {
	var names []string
	got := map[string]map[string]outcome{}
	for i, line := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, " ", 4)
		if len(f) < 3 {
			return nil, nil, fmt.Errorf("outcomes line %d: want NAME TIER KIND DETAIL: %q", i+1, line)
		}
		name, tier, kind := f[0], f[1], f[2]
		detail := ""
		if len(f) == 4 {
			detail = f[3]
		}
		ok := tier == "go" && kind == "oracle" || has(tiers, tier) && (kind == "agree" || kind == "refused" || has(kinds[tier], kind))
		if !ok {
			return nil, nil, fmt.Errorf("outcomes line %d: no %s outcome %s", i+1, tier, kind)
		}
		if got[name] == nil {
			got[name] = map[string]outcome{}
			names = append(names, name)
		}
		if _, dup := got[name][tier]; dup {
			return nil, nil, fmt.Errorf("outcomes line %d: %s %s repeats", i+1, name, tier)
		}
		got[name][tier] = outcome{kind, detail}
	}
	for _, name := range names {
		for _, tier := range append([]string{"go"}, tiers...) {
			if _, ok := got[name][tier]; !ok {
				return nil, nil, fmt.Errorf("outcomes: %s has no %s line", name, tier)
			}
		}
	}
	return names, got, nil
}

func parseRows(list, data string, seen map[string]bool) ([]row, error) {
	var rows []row
	for i, line := range strings.Split(data, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		head, reason, ok := strings.Cut(line, " -- ")
		f := strings.SplitN(head, " ", 4)
		if !ok || len(f) < 4 || f[3] == "" || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s:%d: want NAME TIERS KIND TEXT -- REASON", list, i+1)
		}
		r := row{list: list, line: line, name: f[0], kind: f[2], text: f[3], reason: reason, tiers: strings.Split(f[1], ",")}
		for _, tier := range r.tiers {
			if !has(kinds[tier], r.kind) || list == "oracle-wrong.txt" && r.kind != "disagree" {
				return nil, fmt.Errorf("%s:%d: tier %s has no failure %s here", list, i+1, tier, r.kind)
			}
			if seen[r.name+" "+tier] {
				return nil, fmt.Errorf("%s:%d: %s %s has another row", list, i+1, r.name, tier)
			}
			seen[r.name+" "+tier] = true
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func excuses(r row, tier string, o outcome) bool {
	return has(r.tiers, tier) && r.kind == o.kind && strings.Contains(o.detail, r.text)
}

type counts struct {
	agree, refused, fail   map[string]int
	leak, crash, rcdis     int
	n, wrong, found, stale int
}

func failLine(name, tier string, o, g outcome) string {
	switch {
	case tier == "interp":
		return fmt.Sprintf("DISAGREE %s: nb2 [%s] go [%s]", name, o.detail, g.detail)
	case tier == "native":
		return fmt.Sprintf("NATIVE DISAGREE %s: native [%s] go [%s]", name, o.detail, g.detail)
	case o.kind == "leak":
		return fmt.Sprintf("RC NATIVE LEAK %s: %s", name, o.detail)
	case o.kind == "crash":
		return fmt.Sprintf("RC NATIVE CRASH %s: %s", name, o.detail)
	}
	return fmt.Sprintf("RC NATIVE DISAGREE %s: rc [%s] go [%s]", name, o.detail, g.detail)
}

func judge(w io.Writer, names []string, got map[string]map[string]outcome, rows []row, oracle string) bool {
	c := counts{agree: map[string]int{}, refused: map[string]int{}, fail: map[string]int{}, n: len(names)}
	byName := map[string][]row{}
	for _, r := range rows {
		byName[r.name] = append(byName[r.name], r)
	}
	for _, name := range names {
		g := got[name]["go"]
		excused := map[int][]string{}
		for _, tier := range tiers {
			o := got[name][tier]
			switch o.kind {
			case "agree":
				c.agree[tier]++
				continue
			case "refused":
				c.refused[tier]++
				if tier == "interp" {
					fmt.Fprintf(w, "REFUSED %s: %s\n", name, o.detail)
				}
				continue
			}
			by := -1
			for i, r := range byName[name] {
				if excuses(r, tier, o) {
					by = i
				}
			}
			if by >= 0 {
				excused[by] = append(excused[by], tier)
				continue
			}
			switch {
			case o.kind == "leak":
				c.leak++
			case o.kind == "crash":
				c.crash++
			case tier == "rcnative":
				c.rcdis++
			default:
				c.fail[tier]++
			}
			fmt.Fprintln(w, failLine(name, tier, o, g))
			for _, r := range byName[name] {
				fmt.Fprintf(w, "  row %s excuses only %s %s %q: %s\n", r.list, strings.Join(r.tiers, ","), r.kind, r.text, r.line)
			}
		}
		wrong, found := false, false
		for i, r := range byName[name] {
			if ts := excused[i]; len(ts) > 0 {
				if r.list == "oracle-wrong.txt" {
					wrong = true
					fmt.Fprintf(w, "ORACLE WRONG %s %s: %s\n", name, strings.Join(ts, ","), r.reason)
				} else {
					found = true
					fmt.Fprintf(w, "KNOWN FOUND %s %s %s (%s)\n", name, strings.Join(ts, ","), r.kind, r.reason)
				}
			}
			for _, tier := range r.tiers {
				if o := got[name][tier]; !failing(o.kind) {
					c.stale++
					fmt.Fprintf(w, "STALE ROW %s %s: %s names it but it is %s; delete the tier from its row\n", name, tier, r.list, o.kind)
				}
			}
		}
		if wrong {
			c.wrong++
		}
		if found {
			c.found++
		}
	}
	var gone []string
	for name := range byName {
		if got[name] == nil {
			gone = append(gone, name)
		}
	}
	sort.Strings(gone)
	for _, name := range gone {
		for _, r := range byName[name] {
			c.stale += len(r.tiers)
			fmt.Fprintf(w, "STALE ROW %s: %s names a program the corpus does not hold; delete its row\n", name, r.list)
		}
	}
	fmt.Fprintf(w, "agree %d refused %d disagree %d of %d (%s)\n", c.agree["interp"], c.refused["interp"], c.fail["interp"], c.n, oracle)
	fmt.Fprintf(w, "native agree %d refused %d disagree %d of %d (%s)\n", c.agree["native"], c.refused["native"], c.fail["native"], c.n, oracle)
	if c.rcdis == 0 {
		fmt.Fprintf(w, "rc native agree %d leak %d crash %d refused %d of %d (%s)\n", c.agree["rcnative"], c.leak, c.crash, c.refused["rcnative"], c.n, oracle)
	} else {
		fmt.Fprintf(w, "rc native agree %d leak %d crash %d disagree %d refused %d of %d (%s)\n", c.agree["rcnative"], c.leak, c.crash, c.rcdis, c.refused["rcnative"], c.n, oracle)
	}
	fmt.Fprintf(w, "oracle wrong %d known found %d stale rows %d\n", c.wrong, c.found, c.stale)
	return c.fail["interp"] == 0 && c.fail["native"] == 0 && c.leak == 0 && c.crash == 0 && c.rcdis == 0 && c.stale == 0
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("agreejudge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outcomes := fs.String("outcomes", "", "the run loop's outcome file")
	dir := fs.String("lists", "compiler/nb2/testdata", "the directory of oracle-wrong.txt and known-found.txt")
	oracle := fs.String("oracle", "oracle", "the oracle text of the count lines")
	if err := fs.Parse(args); err != nil || *outcomes == "" {
		fmt.Fprintln(stderr, "usage: agreejudge -outcomes FILE [-lists DIR] [-oracle TEXT]")
		return 2
	}
	data, err := os.ReadFile(*outcomes)
	if err != nil {
		fmt.Fprintln(stderr, "agreejudge:", err)
		return 2
	}
	names, got, err := parseOutcomes(string(data))
	if err != nil {
		fmt.Fprintln(stderr, "agreejudge:", err)
		return 2
	}
	var rows []row
	seen := map[string]bool{}
	for _, list := range lists {
		data, err := os.ReadFile(filepath.Join(*dir, list))
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
		rs, err := parseRows(list, string(data), seen)
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
		rows = append(rows, rs...)
	}
	if !judge(stdout, names, got, rows, *oracle) {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
