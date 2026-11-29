package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/opcount"
	"ergo.local/prototype/internal/stage"
	"ergo.local/prototype/internal/testinputs/genprogram"
)

// cellOrder is the order of a build's cells (stage.Cell*), the residual
// last: the tree's work in no named cell (the process's start and exit,
// the command's own set-up).
var cellOrder = []string{stage.CellFront, stage.CellBackend, stage.CellLink, stage.CellWrite, stage.CellResidual}

// nativeTargets are the owner's ceilings for the subject compiler/cmd/ergo
// (architecture.md, Build budgets), in instructions; NB-7 enforces them,
// until then a cell over its target is printed, not refused.
var nativeTargets = map[string]map[string]uint64{
	"cold":      {stage.CellFront: 1_950e6, stage.CellBackend: 800e6, "link+write": 250e6, "total": 3_000e6},
	"edit-body": {"total": 3e6},
}

// ratchetNoise is the spread a cell's least of -runs may show above its
// ratchet before -ceiling refuses it, by scenario, and ratchetShare the
// share of the total below which a cell is not ratcheted. Measured on the
// Go route at 65d5d7d16 (docs/receipts/native-budgets.md): the cold build
// of the two-package subject spreads 1.2% in total between runs, the edit
// rebuild 13% between two least-of-3 totals (an open follow-up: its source
// is not found), and cells under 1% of the total (write, residual) move by
// more than their size. A rise past the band is a regression.
const ratchetShare = 0.01

var ratchetNoise = map[string]float64{"cold": 0.05, "edit-body": 0.20, "edit-signature": 0.20}

// nativeMain is `buildcost native`: one ergo build of a subject under the
// tree counter, split into cells by the build's regions
// (stage.RegionsVariable), conserved against the tree's total.
func nativeMain(args []string) int {
	fs := flag.NewFlagSet("buildcost native", flag.ContinueOnError)
	subject := fs.String("subject", "", "the package to build (a main package, or a module root with cmd/NAME/main.ergo), or wide: the generated wide package graph")
	cells := fs.Bool("cells", false, "print the cells (front, backend, link, write, residual) and check that they conserve the total")
	edit := fs.String("edit", "", "body or signature: after the cold build, edit one function of the main package and count the rebuild")
	resident := fs.Bool("resident", false, "count one request to the resident compiler instead of a process (waits NB-11)")
	ceiling := fs.Bool("ceiling", false, "refuse a cell above its ratchet (-ratchet) by more than its scenario's noise band")
	lower := fs.Bool("lower", false, "write each cell that fell below its ratchet into -ratchet")
	ratchet := fs.String("ratchet", "scripts/buildcost/native_ratchet.txt", "the ratchet file: SUBJECT SCENARIO CELL INSTRUCTIONS a line")
	runs := fs.Int("runs", 3, "runs of the scenario, each in a fresh cache root: the ratchet compares each cell's least")
	work := fs.String("work", "", "scratch directory (default: a fresh one under /tmp/opencode, removed at the end)")
	keep := fs.Bool("keep", false, "keep -work")
	ergo := fs.String("ergo", "", "the ergo binary (default: go build ./cmd/ergo into -work)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *subject == "" || fs.NArg() != 0 || (*edit != "" && *edit != "body" && *edit != "signature") {
		fmt.Fprintln(os.Stderr, "usage: buildcost native -subject PKG [-cells] [-edit body|signature] [-resident] [-ceiling] [-lower] [-ratchet FILE]")
		return 2
	}
	if *resident {
		fmt.Println("resident: unmeasured: waits NB-11 (the resident compiler holds no checked program yet)")
		return 1
	}
	r, code := setUp(*work, *ergo, *keep, true)
	if code != 0 {
		return code
	}
	defer r.cleanUp()
	load, _ := os.ReadFile("/proc/loadavg")
	fmt.Printf("# buildcost native %s/%s subject=%s runs=%d load %s", runtime.GOOS, runtime.GOARCH, *subject, *runs, firstField(string(load)))
	// least is each scenario's least cell of every run (the ratchet's
	// numbers); shown is each scenario's run of the least total (a
	// conserved table).
	var least, shown []nativeRun
	for i := range max(1, *runs) {
		measured, err := r.nativeScenario(*subject, *edit, filepath.Join(r.work, fmt.Sprintf("run%d", i)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "buildcost native:", err)
			return 1
		}
		if i == 0 {
			least, shown = measured, slices.Clone(measured)
			continue
		}
		for j, m := range measured {
			least[j] = leastOf(least[j], m)
			if m.table.total[0] < shown[j].table.total[0] {
				shown[j] = m
			}
		}
	}
	for _, m := range shown {
		m.print(*cells)
	}
	if !*ceiling && !*lower {
		return 0
	}
	return checkRatchet(*ratchet, *subject, least, *ceiling, *lower, os.Stdout)
}

// leastOf is a and b's least of each cell and of the total, event by
// event: no longer a conserved table, but the run-to-run floor a ratchet
// compares.
func leastOf(a, b nativeRun) nativeRun {
	out := nativeRun{scenario: a.scenario, table: cellTable{events: a.table.events, cells: map[string][]uint64{}, total: slices.Clone(a.table.total)}}
	for e := range out.table.total {
		out.table.total[e] = min(a.table.total[e], b.table.total[e])
	}
	for _, c := range cellOrder {
		out.table.cells[c] = slices.Clone(a.table.cells[c])
		for e := range out.table.cells[c] {
			out.table.cells[c][e] = min(a.table.cells[c][e], b.table.cells[c][e])
		}
	}
	return out
}

// nativeScenario counts one run of the scenario in dir: a copy of the
// subject, a cold build into an empty cache root and, with edit, the
// rebuild after the edit.
func (r runner) nativeScenario(subject, edit, dir string) ([]nativeRun, error) {
	src, main, err := copySubject(subject, filepath.Join(dir, "src"))
	if err != nil {
		return nil, err
	}
	helper := filepath.Join(main, "main.ergo")
	if edit != "" {
		if err := appendFile(helper, "\nfunc buildcostEdited() int {\n\t1\n}\n"); err != nil {
			return nil, err
		}
	}
	cache := filepath.Join(dir, "cache")
	out := filepath.Join(dir, "out", "subject")
	run, err := r.nativeBuild("cold", src, main, cache, out)
	if err != nil {
		return nil, err
	}
	measured := []nativeRun{run}
	if edit == "" {
		return measured, nil
	}
	from, to := "\t1\n}\n", "\t2\n}\n"
	if edit == "signature" {
		from, to = "buildcostEdited() int {\n\t1\n}\n", "buildcostEdited(n int) int {\n\tn\n}\n"
	}
	data, _ := os.ReadFile(helper)
	i := bytes.LastIndex(data, []byte(from))
	if i < 0 {
		return nil, fmt.Errorf("the edited function is missing from %s", helper)
	}
	if err := os.WriteFile(helper, slices.Concat(data[:i], []byte(to), data[i+len(from):]), 0o644); err != nil {
		return nil, err
	}
	run, err = r.nativeBuild("edit-"+edit, src, main, cache, out)
	if err != nil {
		return nil, err
	}
	return append(measured, run), nil
}

// nativeRun is one counted build: its scenario, the counter's events,
// and the cells, conserved against the tree's total.
type nativeRun struct {
	scenario string
	table    cellTable
}

// cellTable is a build's work by cell, one number an event; the residual
// is total less every region.
type cellTable struct {
	events []string
	cells  map[string][]uint64
	total  []uint64
}

func (m nativeRun) print(cells bool) {
	t := m.table
	if !cells {
		fmt.Printf("%-12s instr_M=%.1f\n", m.scenario, float64(t.total[0])/1e6)
		return
	}
	fmt.Printf("\n%s\n\n| cell | %s |\n|---|%s\n", m.scenario, strings.Join(t.events, " | "), strings.Repeat("---:|", len(t.events)))
	row := func(name string, v []uint64) {
		parts := make([]string, len(v))
		for i, n := range v {
			parts[i] = groupDigits(n)
		}
		fmt.Printf("| %s | %s |\n", name, strings.Join(parts, " | "))
	}
	for _, c := range cellOrder {
		row(c, t.cells[c])
	}
	row("**tree**", t.total)
	fmt.Printf("\nconserved: %s == tree (%s)\n", strings.Join(cellOrder, " + "), strings.Join(t.events, ", "))
}

func groupDigits(n uint64) string {
	s := strconv.FormatUint(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// nativeBuild runs one ergo build of the program at src (its main package
// main) with the cache root cache, under a tree counter it hands to ergo,
// and conserves the regions ergo wrote against the tree's total.
func (r runner) nativeBuild(scenario, src, main, cache, out string) (nativeRun, error) {
	regions := filepath.Join(r.work, scenario+".regions.json")
	cmd := exec.Command(r.ergo, "build", main, "-o", out)
	cmd.Dir = src
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	total, err := countTree(cmd, func(t *opcount.Tree) {
		cmd.ExtraFiles = t.Files()
		cmd.Env = append(os.Environ(), "ERGO_CACHE="+cache, stage.RegionsVariable+"="+regions, opcount.TreeVariable+"="+t.Spec(3))
	})
	if err != nil {
		return nativeRun{}, fmt.Errorf("%s: %v: %s", scenario, err, firstLine(stderr.String()))
	}
	data, err := os.ReadFile(regions)
	if err != nil {
		return nativeRun{}, fmt.Errorf("%s: ergo wrote no regions: %v", scenario, err)
	}
	var report stage.Regions
	if err := json.Unmarshal(data, &report); err != nil {
		return nativeRun{}, fmt.Errorf("%s: %s: %v", scenario, regions, err)
	}
	table, err := conserve(report, total)
	if err != nil {
		return nativeRun{}, fmt.Errorf("%s: %v", scenario, err)
	}
	return nativeRun{scenario: scenario, table: table}, nil
}

// countTree runs cmd under a tree counter of instructions and cache misses
// (instructions alone where the host refuses cache misses) and answers the
// tree's total; prepare hands the counter to cmd before it starts.
func countTree(cmd *exec.Cmd, prepare func(*opcount.Tree)) ([]uint64, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t, err := opcount.OpenTree(opcount.Instructions, opcount.CacheMisses)
	if err != nil {
		if t, err = opcount.OpenTree(opcount.Instructions); err != nil {
			return nil, err
		}
	}
	defer t.Close()
	prepare(t)
	if code := exitOf(cmd.Run()); code != 0 {
		return nil, fmt.Errorf("exit %d", code)
	}
	return t.Read()
}

// conserve splits a build's tree total into cells by its regions. The
// regions must tile the span from the start reading to the final one
// (stage.RegionsVariable): seq counts from 0 with no gap, the first record
// begins at start, each next one where the one before it ended, each ends
// where it began or later, the last ends at final, and final is within
// the total. So a lost record, a duplicated one or one out of order is
// refused, never folded into a cell. The residual is its own records and
// the tree's work outside the span; the cells and the residual sum to the
// total exactly.
func conserve(r stage.Regions, total []uint64) (cellTable, error) {
	if r.Error != "" {
		return cellTable{}, fmt.Errorf("regions not counted: %s", r.Error)
	}
	if len(r.Events) != len(total) {
		return cellTable{}, fmt.Errorf("regions count %d events, the tree %d", len(r.Events), len(total))
	}
	t := cellTable{events: r.Events, cells: map[string][]uint64{}, total: total}
	for _, c := range cellOrder {
		t.cells[c] = make([]uint64, len(total))
	}
	if len(r.Start) != len(total) || len(r.Final) != len(total) {
		return cellTable{}, errors.New("regions have no start or final reading")
	}
	prev := r.Start
	for i, rec := range r.Records {
		if rec.Seq != i {
			return cellTable{}, fmt.Errorf("record %d has seq %d: a record is lost or duplicated", i, rec.Seq)
		}
		if _, ok := t.cells[rec.Cell]; !ok {
			return cellTable{}, fmt.Errorf("record %d: unknown cell %q", i, rec.Cell)
		}
		if len(rec.Begin) != len(total) || len(rec.End) != len(total) {
			return cellTable{}, fmt.Errorf("record %d: %d and %d readings for %d events", i, len(rec.Begin), len(rec.End), len(total))
		}
		for e := range total {
			if rec.Begin[e] != prev[e] {
				return cellTable{}, fmt.Errorf("record %d begins at %d %s, the one before it (or the start) ended at %d: a record is lost or duplicated", i, rec.Begin[e], r.Events[e], prev[e])
			}
			if rec.End[e] < rec.Begin[e] {
				return cellTable{}, fmt.Errorf("record %d ends before it begins (%s)", i, r.Events[e])
			}
			t.cells[rec.Cell][e] += rec.End[e] - rec.Begin[e]
		}
		prev = rec.End
	}
	for e := range total {
		if prev[e] != r.Final[e] {
			return cellTable{}, fmt.Errorf("the last record ends at %d %s, the final reading is %d: a record is lost", prev[e], r.Events[e], r.Final[e])
		}
		if r.Final[e] > total[e] {
			return cellTable{}, fmt.Errorf("the regions span past the tree's total %d %s", total[e], r.Events[e])
		}
		// The tree's work outside the recorded span: the process's start
		// before the first reading and its exit after the last.
		t.cells[stage.CellResidual][e] += total[e] - (r.Final[e] - r.Start[e])
	}
	for e := range total {
		var sum uint64
		for _, c := range cellOrder {
			sum += t.cells[c][e]
		}
		if sum != total[e] {
			return cellTable{}, fmt.Errorf("cells sum to %d %s, the tree's total is %d", sum, r.Events[e], total[e])
		}
	}
	return t, nil
}

// copySubject copies the module that holds subject (the nearest folder
// with an ergo.mod) to dst, and answers dst and the main package's folder
// in the copy: subject itself when it has a main.ergo, else its only
// cmd/NAME/main.ergo.
func copySubject(subject, dst string) (src, main string, err error) {
	if subject == wideSubject {
		if err := writeProgram(dst, wideProgram(wideLeaves)); err != nil {
			return "", "", err
		}
		return dst, filepath.Join(dst, "cmd", "app"), nil
	}
	abs, err := filepath.Abs(subject)
	if err != nil {
		return "", "", err
	}
	root := abs
	for {
		if _, err := os.Stat(filepath.Join(root, "ergo.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", "", fmt.Errorf("%s is in no Ergo module (no ergo.mod above it)", subject)
		}
		root = parent
	}
	pkg := abs
	if _, err := os.Stat(filepath.Join(abs, "main.ergo")); err != nil {
		matches, _ := filepath.Glob(filepath.Join(abs, "cmd", "*", "main.ergo"))
		if len(matches) != 1 {
			return "", "", fmt.Errorf("%s has no main.ergo and %d cmd/NAME/main.ergo", subject, len(matches))
		}
		pkg = filepath.Dir(matches[0])
	}
	rel, _ := filepath.Rel(root, pkg)
	if err := os.CopyFS(dst, os.DirFS(root)); err != nil {
		return "", "", err
	}
	return dst, filepath.Join(dst, rel), nil
}

// wideSubject names the wide package graph, the parallel-build subject
// (MoonBit's build matrix: many small packages, shallow): wideLeaves leaf
// packages with no imports of each other, and one main that imports them
// all. Its cost is how a build spreads independent packages; deep chains
// are the generated programs' (genprogram, layers of Width).
const wideSubject = "wide"

const wideLeaves = 64

// wideProgram is the wide subject's source: leaves packages w000.. of one
// function each, and cmd/app summing them.
func wideProgram(leaves int) genprogram.Program {
	p := genprogram.Program{Module: "wide", Files: map[string]string{"ergo.mod": "module wide\n"}}
	var main strings.Builder
	main.WriteString("// app prints the total of the wide subject's leaves.\n\n")
	for i := range leaves {
		name := fmt.Sprintf("w%03d", i)
		p.Files[name+"/"+name+".ergo"] = fmt.Sprintf("// Package %s is a leaf of the wide subject.\n\n// Total is the leaf's share of n.\nfunc Total(n int) int {\n\tn * %d + %d\n}\n", name, i%7+2, i)
		main.WriteString("import wide/" + name + "\n")
	}
	main.WriteString("import io\nimport os\n\nfunc total(n int) int {\n\tlet mut t = 0\n")
	for i := range leaves {
		fmt.Fprintf(&main, "\tt = t + w%03d.Total(n)\n", i)
	}
	main.WriteString("\tt\n}\n\nfunc main() fails os.Exit needs Ambient {\n\twith context { io.Stdout: io.NewHost() } {\n\t\tio.Stdout.Println(\"total \\(total(3))\")\n\t}\n}\n")
	p.Files["cmd/app/main.ergo"] = main.String()
	return p
}

func appendFile(path, text string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, text...), 0o644)
}

// exitOf is a command's exit code from its Run error: 0, the exit status,
// or -1 for a command that did not start or was signalled.
func exitOf(err error) int {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		return ee.ExitCode()
	}
	return -1
}

// checkRatchet compares the instructions of each measured cell with the
// ratchet file's line for subject, scenario and cell: with ceiling a cell
// above its ratchet by more than ratchetNoise is refused (exit 1); with
// lower a cell below it, or with no line, is written in. A cell over the
// owner's target (nativeTargets) is printed beside it.
func checkRatchet(path, subject string, measured []nativeRun, ceiling, lower bool, w *os.File) int {
	lines, err := readRatchet(path)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "buildcost native:", err)
		return 1
	}
	code, changed := 0, false
	for _, m := range measured {
		values := map[string]uint64{"total": m.table.total[0]}
		for _, c := range cellOrder {
			values[c] = m.table.cells[c][0]
		}
		values["link+write"] = values[stage.CellLink] + values[stage.CellWrite]
		for _, cell := range slices.Sorted(mapKeysOf(values)) {
			got, key := values[cell], ratchetKey{subject, m.scenario, cell}
			if float64(got) < ratchetShare*float64(values["total"]) {
				if _, had := lines[key]; had && lower {
					delete(lines, key)
					changed = true
				}
				continue
			}
			have, ok := lines[key]
			switch {
			case ok && ceiling && float64(got) > float64(have)*(1+ratchetNoise[m.scenario]):
				fmt.Fprintf(w, "RAISED %s %s %s: %s instr, ratchet %s\n", subject, m.scenario, cell, groupDigits(got), groupDigits(have))
				code = 1
			case lower && (!ok || got < have):
				lines[key], changed = got, true
			}
			if target, ok := nativeTargets[m.scenario][cell]; ok && subject == "compiler/cmd/ergo" && got > target {
				fmt.Fprintf(w, "over target %s %s: %s instr, target %s (enforced at NB-7)\n", m.scenario, cell, groupDigits(got), groupDigits(target))
			}
		}
	}
	if changed {
		if err := writeRatchet(path, lines); err != nil {
			fmt.Fprintln(os.Stderr, "buildcost native:", err)
			return 1
		}
	}
	return code
}

type ratchetKey struct{ subject, scenario, cell string }

func mapKeysOf[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// readRatchet reads a ratchet file: "SUBJECT SCENARIO CELL INSTRUCTIONS"
// a line, # comments.
func readRatchet(path string) (map[ratchetKey]uint64, error) {
	lines := map[ratchetKey]uint64{}
	f, err := os.Open(path)
	if err != nil {
		return lines, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		v, err := strconv.ParseUint(strings.ReplaceAll(f[len(f)-1], ",", ""), 10, 64)
		if len(f) != 4 || err != nil {
			return nil, fmt.Errorf("%s:%d: want SUBJECT SCENARIO CELL INSTRUCTIONS", path, n)
		}
		lines[ratchetKey{f[0], f[1], f[2]}] = v
	}
	return lines, s.Err()
}

func writeRatchet(path string, lines map[ratchetKey]uint64) error {
	keys := slices.SortedFunc(func(yield func(ratchetKey) bool) {
		for k := range lines {
			if !yield(k) {
				return
			}
		}
	}, func(a, b ratchetKey) int {
		return strings.Compare(a.subject+" "+a.scenario+" "+a.cell, b.subject+" "+b.scenario+" "+b.cell)
	})
	var b strings.Builder
	b.WriteString("# The native budgets' ratchet (docs/receipts/native-budgets.md): SUBJECT SCENARIO CELL INSTRUCTIONS.\n")
	b.WriteString("# Written by `go run ./scripts/buildcost native -subject S [-edit E] -lower`; a number may only fall.\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %s %s %d\n", k.subject, k.scenario, k.cell, lines[k])
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
