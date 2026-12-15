// Command agreejudge judges the oracle runs of compiler/nb2: the run of
// compiler/nb2/nb2agree.sh (programs against the Go route) and, with -laws,
// the run of compiler/nb2/nb2laws.sh (the repository's laws). It reads the
// run's outcomes and the lists of excused rows and prints the failures, the
// excused rows, the stale rows and the run's count lines.
//
//	go run ./scripts/agreejudge -outcomes FILE -wrong FILE -known FILE -interp-bound FILE -oracle TEXT
//	go run ./scripts/agreejudge -laws -outcomes FILE -known FILE
//
// An outcome line is "NAME TIER KIND DETAIL": TIER is go (the oracle, KIND
// oracle), interp, native, rcnative or record (non-laws runs only, KIND
// agree or disagree); KIND is agree, refused, disagree,
// leak or crash; DETAIL, to the end of the line, is the tier's observation
// (agree, refused, disagree), the first stderr line (leak) or "exit N"
// (crash), its newlines written as the two characters \n. nb2agree.sh
// writes one line per (program, tier). nb2 laws reports only its failures,
// so with -laws the file holds one line per failing (law, tier), NAME
// being PKG.LAW and DETAIL the FOUND line's text, plus what a program
// outcome needs no field for: "@scope TARGET" lines (the packages the run
// covered, "all" for the default set; a (law, tier) in scope with no line
// held or was refused) and "@count TIER HOLDS REFUSED TOTAL" per tier.
//
// A row is "NAME TIERS KIND TEXT -- REASON": TIERS is a comma-separated set
// of interp, native and rcnative; KIND is disagree, leak or crash (leak and
// crash only on rcnative, an oracle-wrong row only disagree); TEXT, up to
// the first " -- ", must occur in the DETAIL of the failure it excuses. A
// (NAME, tier) pair has at most one row across the lists.
//
// Per program (or law) and per tier a failure is excused only by a row
// naming that tier and that kind whose TEXT its DETAIL contains; every
// other failure counts in its tier's count and fails the run, printed with
// the program's rows beside it. A row is stale, and fails the run, for each
// tier it names that does not fail, when its program is in the run's scope
// (always, for nb2agree.sh: a program the corpus no longer holds is stale).
// "oracle wrong W known found K" counts the programs with at least one
// tier excused by that list; a program excused on one tier and failing on
// another counts there and in the failing tier's count.
//
// An interpreter-bound refusal (TIER interp, KIND refused, DETAIL holding
// one of interpBounds) is a program the interpreter cannot run although the
// Go route and the native tiers do. A program named in -interp-bound FILE
// (one name per line, # a comment) is pinned: it prints "INTERP BOUND NAME:
// DETAIL" and counts apart from agree, refused and disagree, and it is
// stale (the run fails) when its interp is not refused by a bound or its
// native or rcnative tier fails, a disagreement only oracle-wrong.txt
// excusing. A bound refusal neither list names fails with "FOUND NAME
// interp: unlisted interpreter bound refusal".
//
// A record outcome is a program's recorded observation: agree counts apart,
// disagree prints "FOUND NAME record: DETAIL" and fails the run. When any
// record line ran, "record agree A disagree D of N" follows the tier count
// lines; a run with no record line prints none, so its output is unchanged.
//
// A program's result may also carry one "NAME rccost dups=D drops=R ins=I"
// row: nb2rccost's static counts for the code the program emitted. The judge
// adds an agreement run's rows into one "rc cost dups D drops R ins I" line
// after the count lines; a run with no rccost row prints none, so its output
// is unchanged.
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
	"strconv"
	"strings"
)

var tiers = []string{"interp", "native", "rcnative"}

var kinds = map[string][]string{
	"interp":   {"disagree"},
	"native":   {"disagree"},
	"rcnative": {"disagree", "leak", "crash"},
}

// interpBounds are the interpreter's own bounds: a program they refuse runs
// on the Go route and the native tiers. compiler/nb2/testdata/interp-bound.txt
// pins the programs the interpreter may refuse this way (INTERP BOUND); one
// it does not pin fails (FOUND).
var interpBounds = []string{
	"interp: the call stack passes the interpreter's bound",
	"nb2 interp: step budget spent",
}

// interpBound reports whether the interpreter refused a program at one of
// its own bounds, rather than for a reason the language shares.
func interpBound(o outcome) bool {
	if o.kind != "refused" {
		return false
	}
	for _, b := range interpBounds {
		if strings.Contains(o.detail, b) {
			return true
		}
	}
	return false
}

type outcome struct {
	kind, detail string
}

type row struct {
	list, line, name, kind, text, reason string
	tiers                                []string
	wrong                                bool
}

// cost is one program's static RC cost as its result file records it. The
// judge adds a run's rows into one "rc cost" scoreboard line.
type cost struct {
	name             string
	dups, drops, ins int
}

type outcomes struct {
	laws   bool
	names  []string
	got    map[string]map[string]outcome
	scope  []string
	totals map[string][3]int
	costs  []cost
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

func parseOutcomes(data string, laws bool) (*outcomes, error) {
	v := &outcomes{laws: laws, got: map[string]map[string]outcome{}, totals: map[string][3]int{}}
	for i, line := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, " ", 4)
		if laws && f[0] == "@scope" && len(f) == 2 {
			v.scope = append(v.scope, f[1])
			continue
		}
		if laws && f[0] == "@count" && len(f) == 4 {
			var n [3]int
			var err error
			for j, s := range strings.Fields(f[2] + " " + f[3]) {
				if j < 3 {
					n[j], err = strconv.Atoi(s)
				}
			}
			if _, ok := kinds[f[1]]; !ok || err != nil || len(strings.Fields(f[2]+" "+f[3])) != 3 {
				return nil, fmt.Errorf("outcomes line %d: want @count TIER HOLDS REFUSED TOTAL: %q", i+1, line)
			}
			v.totals[f[1]] = n
			continue
		}
		if !laws && len(f) >= 2 && f[1] == "rccost" {
			c, err := parseCost(f[0], strings.Join(f[2:], " "))
			if err != nil {
				return nil, fmt.Errorf("outcomes line %d: %v: %q", i+1, err, line)
			}
			for _, old := range v.costs {
				if old.name == c.name {
					return nil, fmt.Errorf("outcomes line %d: %s rccost repeats", i+1, c.name)
				}
			}
			v.costs = append(v.costs, c)
			continue
		}
		if len(f) < 3 {
			return nil, fmt.Errorf("outcomes line %d: want NAME TIER KIND DETAIL: %q", i+1, line)
		}
		name, tier, kind := f[0], f[1], f[2]
		detail := ""
		if len(f) == 4 {
			detail = f[3]
		}
		ok := !laws && tier == "go" && kind == "oracle" || has(tiers, tier) && (kind == "agree" || kind == "refused" || has(kinds[tier], kind)) || !laws && tier == "record" && (kind == "agree" || kind == "disagree")
		if !ok || laws && !failing(kind) {
			return nil, fmt.Errorf("outcomes line %d: no %s outcome %s", i+1, tier, kind)
		}
		if v.got[name] == nil {
			v.got[name] = map[string]outcome{}
			v.names = append(v.names, name)
		}
		if _, dup := v.got[name][tier]; dup {
			return nil, fmt.Errorf("outcomes line %d: %s %s repeats", i+1, name, tier)
		}
		v.got[name][tier] = outcome{kind, detail}
	}
	if laws {
		for _, tier := range tiers {
			if _, ok := v.totals[tier]; !ok {
				return nil, fmt.Errorf("outcomes: no @count line for %s", tier)
			}
		}
		return v, nil
	}
	for _, name := range v.names {
		for _, tier := range append([]string{"go"}, tiers...) {
			if _, ok := v.got[name][tier]; !ok {
				return nil, fmt.Errorf("outcomes: %s has no %s line", name, tier)
			}
		}
	}
	return v, nil
}

func (v *outcomes) inScope(name string) bool {
	if !v.laws {
		return true
	}
	pkg := name
	if dot := strings.LastIndex(name, "."); dot > 0 {
		pkg = name[:dot]
	}
	for _, t := range v.scope {
		t = strings.TrimPrefix(t, "./")
		tree, isTree := strings.CutSuffix(t, "/...")
		switch {
		case t == "all", t == pkg, t == "std/"+pkg:
			return true
		case t == "std/..." && !strings.Contains(pkg, "/"):
			return true
		case isTree && (pkg == tree || strings.HasPrefix(pkg, tree+"/")):
			return true
		}
	}
	return false
}

// parseCost reads a cost row's tail, "dups=D drops=R ins=I": all three
// counts, in that order, each a non-negative integer.
func parseCost(name, tail string) (cost, error) {
	c := cost{name: name}
	f := strings.Fields(tail)
	if len(f) != 3 {
		return c, fmt.Errorf("rccost row wants dups=D drops=R ins=I, not %q", tail)
	}
	vals := []*int{&c.dups, &c.drops, &c.ins}
	for j, key := range []string{"dups=", "drops=", "ins="} {
		if !strings.HasPrefix(f[j], key) {
			return c, fmt.Errorf("rccost row wants dups=D drops=R ins=I, not %q", tail)
		}
		n, err := strconv.Atoi(strings.TrimPrefix(f[j], key))
		if err != nil || n < 0 {
			return c, fmt.Errorf("rccost %s is not a count: %q", strings.TrimSuffix(key, "="), f[j])
		}
		*vals[j] = n
	}
	return c, nil
}

func parseRows(list, data string, wrong bool, seen map[string]bool) ([]row, error) {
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
		r := row{list: list, line: line, name: f[0], kind: f[2], text: f[3], reason: reason, tiers: strings.Split(f[1], ","), wrong: wrong}
		for _, tier := range r.tiers {
			if !has(kinds[tier], r.kind) || wrong && r.kind != "disagree" {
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

// parseBound reads the interpreter-bound list: one program name per line, a
// line starting with # a comment. A line of more than one field or a
// repeated name is malformed.
func parseBound(list, data string) ([]string, error) {
	var names []string
	seen := map[string]bool{}
	for i, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(strings.Fields(line)) != 1 {
			return nil, fmt.Errorf("%s:%d: want one program name per line: %q", list, i+1, line)
		}
		if seen[line] {
			return nil, fmt.Errorf("%s:%d: %s repeats", list, i+1, line)
		}
		seen[line] = true
		names = append(names, line)
	}
	return names, nil
}

func excuses(r row, tier string, o outcome) bool {
	return has(r.tiers, tier) && r.kind == o.kind && strings.Contains(o.detail, r.text)
}

// excusedWrong reports whether an oracle-wrong row excuses a failure: the
// Go route is wrong, so the language's tiers are held to the row, not Go.
// Only that list excuses an interpreter-bound line's native tier.
func excusedWrong(rows []row, name, tier string, o outcome) bool {
	for _, r := range rows {
		if r.wrong && excuses(r, tier, o) {
			return true
		}
	}
	return false
}

type counts struct {
	agree, refused, fail   map[string]int
	leak, crash, rcdis     int
	recordAgree, recordDis int
	wrong, found, stale    int
}

func failLine(laws bool, name, tier string, o, g outcome) string {
	switch {
	case laws && tier == "rcnative":
		return fmt.Sprintf("FOUND %s rc-native: %s", name, o.detail)
	case laws:
		return fmt.Sprintf("FOUND %s %s: %s", name, tier, o.detail)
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

func judge(w io.Writer, v *outcomes, rows []row, bound []string, oracle string) bool {
	c := counts{agree: map[string]int{}, refused: map[string]int{}, fail: map[string]int{}}
	byName := map[string][]row{}
	for _, r := range rows {
		byName[r.name] = append(byName[r.name], r)
	}
	pinned := map[string]bool{}
	for _, name := range bound {
		pinned[name] = true
	}
	for _, name := range v.names {
		g := v.got[name]["go"]
		// pin: the program is refused at an interpreter bound and its line
		// promises the native tiers run it, so it counts apart from agree,
		// refused and disagree and its native tiers must agree below.
		pin := interpBound(v.got[name]["interp"]) && pinned[name]
		excused := map[int][]string{}
		for _, tier := range tiers {
			o, ran := v.got[name][tier]
			switch {
			case !ran:
				continue
			case tier == "interp" && interpBound(o):
				if !pinned[name] {
					c.fail["interp"]++
					fmt.Fprintf(w, "FOUND %s interp: unlisted interpreter bound refusal: %s\n", name, o.detail)
				}
				continue
			case o.kind == "agree":
				c.agree[tier]++
				continue
			case o.kind == "refused":
				if pin {
					// A pinned program's native tier that did not run makes
					// the line stale, named by the bound pass below.
					continue
				}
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
			if pin {
				// The bound pass names the failing tier of the line.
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
			fmt.Fprintln(w, failLine(v.laws, name, tier, o, g))
			for _, r := range byName[name] {
				fmt.Fprintf(w, "  row %s excuses only %s %s %q: %s\n", r.list, strings.Join(r.tiers, ","), r.kind, r.text, r.line)
			}
		}
		if o, ran := v.got[name]["record"]; ran {
			if o.kind == "agree" {
				c.recordAgree++
			} else {
				c.recordDis++
				fmt.Fprintf(w, "FOUND %s record: %s\n", name, o.detail)
			}
		}
		wrong, found := false, false
		for i, r := range byName[name] {
			ts := excused[i]
			switch {
			case len(ts) == 0:
			case r.wrong:
				wrong = true
				fmt.Fprintf(w, "ORACLE WRONG %s %s: %s\n", name, strings.Join(ts, ","), r.reason)
			default:
				found = true
				fmt.Fprintf(w, "KNOWN FOUND %s %s %s (%s)\n", name, strings.Join(ts, ","), r.kind, r.reason)
			}
		}
		if wrong {
			c.wrong++
		}
		if found {
			c.found++
		}
	}
	// The interpreter-bound lines: each pins a program the interpreter
	// refuses at its own bound while the Go route and the native tiers run
	// it. A line whose program is no longer refused that way, or whose
	// native or rcnative tier fails (a disagreement only oracle-wrong.txt
	// excuses), is stale and names why.
	for _, name := range bound {
		if !v.inScope(name) {
			continue
		}
		o := v.got[name]["interp"]
		if !interpBound(o) {
			c.stale++
			state := o.kind
			if state == "" {
				state = "not in the run"
			}
			fmt.Fprintf(w, "STALE ROW interp-bound %s: its interp is %s, not an interpreter bound refusal; delete its line\n", name, state)
			continue
		}
		bad := ""
		for _, tier := range []string{"native", "rcnative"} {
			t := v.got[name][tier]
			if t.kind == "agree" || excusedWrong(rows, name, tier, t) {
				continue
			}
			state := t.kind
			if state == "" {
				state = "not in the run"
			}
			bad = fmt.Sprintf("%s is %s %s", tier, state, strings.TrimSpace(t.detail))
			break
		}
		if bad != "" {
			c.stale++
			fmt.Fprintf(w, "STALE ROW interp-bound %s: %s; its line promises native and rcnative agree\n", name, bad)
			continue
		}
		fmt.Fprintf(w, "INTERP BOUND %s: %s\n", name, strings.TrimSpace(o.detail))
	}
	for _, r := range rows {
		for _, tier := range r.tiers {
			if o := v.got[r.name][tier]; !failing(o.kind) && v.inScope(r.name) {
				c.stale++
				state := o.kind
				if state == "" && v.laws {
					state = "holding or refused"
				} else if state == "" {
					state = "not in the run"
				}
				fmt.Fprintf(w, "STALE ROW %s %s: %s names it but it is %s; delete the tier from its row\n", r.name, tier, r.list, state)
			}
		}
	}
	rcfail := ""
	if c.rcdis > 0 {
		rcfail = fmt.Sprintf(" disagree %d", c.rcdis)
	}
	if v.laws {
		t := v.totals
		fmt.Fprintf(w, "laws holds %d refused %d disagree %d of %d\n", t["interp"][0], t["interp"][1], c.fail["interp"], t["interp"][2])
		fmt.Fprintf(w, "native laws holds %d refused %d disagree %d of %d\n", t["native"][0], t["native"][1], c.fail["native"], t["native"][2])
		fmt.Fprintf(w, "rc native laws holds %d leak %d crash %d%s refused %d of %d\n", t["rcnative"][0], c.leak, c.crash, rcfail, t["rcnative"][1], t["rcnative"][2])
		fmt.Fprintf(w, "known found %d stale rows %d\n", c.found, c.stale)
	} else {
		n := len(v.names)
		fmt.Fprintf(w, "agree %d refused %d disagree %d of %d (%s)\n", c.agree["interp"], c.refused["interp"], c.fail["interp"], n, oracle)
		fmt.Fprintf(w, "native agree %d refused %d disagree %d of %d (%s)\n", c.agree["native"], c.refused["native"], c.fail["native"], n, oracle)
		fmt.Fprintf(w, "rc native agree %d leak %d crash %d%s refused %d of %d (%s)\n", c.agree["rcnative"], c.leak, c.crash, rcfail, c.refused["rcnative"], n, oracle)
		if c.recordAgree+c.recordDis > 0 {
			fmt.Fprintf(w, "record agree %d disagree %d of %d\n", c.recordAgree, c.recordDis, n)
		}
		fmt.Fprintf(w, "oracle wrong %d known found %d stale rows %d\n", c.wrong, c.found, c.stale)
		if len(v.costs) > 0 {
			dups, drops, ins := 0, 0, 0
			for _, x := range v.costs {
				dups, drops, ins = dups+x.dups, drops+x.drops, ins+x.ins
			}
			fmt.Fprintf(w, "rc cost dups %d drops %d ins %d\n", dups, drops, ins)
		}
	}
	return c.fail["interp"] == 0 && c.fail["native"] == 0 && c.leak == 0 && c.crash == 0 && c.rcdis == 0 && c.recordDis == 0 && c.stale == 0
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("agreejudge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("outcomes", "", "the run loop's outcome file")
	wrongFile := fs.String("wrong", "", "the oracle-wrong list")
	knownFile := fs.String("known", "", "the known-found list")
	boundFile := fs.String("interp-bound", "", "the interpreter-bound list")
	oracle := fs.String("oracle", "oracle", "the oracle text of nb2agree's count lines")
	laws := fs.Bool("laws", false, "judge an nb2laws.sh run")
	if err := fs.Parse(args); err != nil || *file == "" {
		fmt.Fprintln(stderr, "usage: agreejudge [-laws] -outcomes FILE [-wrong FILE] [-known FILE] [-interp-bound FILE] [-oracle TEXT]")
		return 2
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintln(stderr, "agreejudge:", err)
		return 2
	}
	v, err := parseOutcomes(string(data), *laws)
	if err != nil {
		fmt.Fprintln(stderr, "agreejudge:", err)
		return 2
	}
	var rows []row
	seen := map[string]bool{}
	for _, l := range []struct {
		path  string
		wrong bool
	}{{*wrongFile, true}, {*knownFile, false}} {
		if l.path == "" {
			continue
		}
		data, err := os.ReadFile(l.path)
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
		rs, err := parseRows(filepath.Base(l.path), string(data), l.wrong, seen)
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
		rows = append(rows, rs...)
	}
	var bound []string
	if *boundFile != "" {
		data, err := os.ReadFile(*boundFile)
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
		bound, err = parseBound(filepath.Base(*boundFile), string(data))
		if err != nil {
			fmt.Fprintln(stderr, "agreejudge:", err)
			return 2
		}
	}
	if !judge(stdout, v, rows, bound, *oracle) {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
