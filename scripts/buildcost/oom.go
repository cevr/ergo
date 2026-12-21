package main

// oom is the Orders-of-Magnitude table (compile-speed plan Q1, section
// o): for one subject, the Go route's counters beside the native route's
// across the nine dimensions, each a deterministic count (user
// instructions, VmHWM bytes, stat bytes, private cache bytes, heap
// allocation objects, static rc ops), never a wall-clock bound or ratio.
// The compiler rows (cold, body edit, peak, cache) need a self-hosted
// native compiler binary: -nb2-bin, or one the nb2 tool builds of itself.
// When the tool refuses, the cell is that tool's stderr, verbatim, and its
// ratio is "-": the table writes no refusal of its own, and a refusal is
// never a zero.
//
//	go run ./scripts/buildcost oom -subject PKG [-ergo BIN] [-nb2-bin BIN] [-args "..."] [-stdin FILE] [-rounds 5] [-json]

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/opcount"
	"github.com/cevr/ergo/internal/profmd"
)

// oomLimit bounds every process the table starts (8 GiB, the memory scope
// the checks run in): a counter is not worth an OOM.
const oomLimit = uint64(8 << 30)

// oomBound is oomLimit capped by the hard RLIMIT_DATA this process may
// raise itself to: setrlimit cannot raise a hard limit, and a harness such
// as scripts/mutants runs its children under 4 GiB. The programs still run
// under a kernel-enforced bound, just the tighter one.
func oomBound() uint64 {
	data, err := os.ReadFile("/proc/self/limits")
	if err != nil {
		return oomLimit
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "Max data size") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[4] == "unlimited" {
			break
		}
		hard, err := strconv.ParseUint(fields[4], 10, 64)
		if err == nil && hard < oomLimit {
			return hard
		}
		break
	}
	return oomLimit
}

// The nine rows, in section o's order.
const (
	oomCompileCold = iota + 1
	oomCompileEdit
	oomRun
	oomCompilerPeak
	oomProgramPeak
	oomBinarySize
	oomStartup
	oomCache
	oomRCWork
)

// oomOptions are the command's inputs.
type oomOptions struct {
	Subject string
	NB2Bin  string
	Args    []string
	Stdin   string
	Rounds  int
}

// oomCell is one box of the table. Exactly one of Value (a counted
// number), Refused (a tool's stderr, verbatim, with its Summary line) and
// Missing (the host has no counter, or the programs disagreed) is set. A
// refused cell has no Value, so its ratio is "-" and never 0. Note marks
// a measured cell (such as "workload ~ startup").
type oomCell struct {
	Value   *uint64
	Unit    string
	Refused string
	Summary string
	Missing string
	Note    string
}

// counted is a measured cell.
func measuredCell(v uint64, unit string) oomCell { return oomCell{Value: &v, Unit: unit} }

// text is the cell as the table prints it: its count, the tool's refusal
// with its summary line, or "-".
func (c oomCell) text() string {
	switch {
	case c.Refused != "":
		if c.Summary != "" {
			return "REFUSED (" + oneLine(c.Refused) + "; " + oneLine(c.Summary) + ")"
		}
		return "REFUSED (" + oneLine(c.Refused) + ")"
	case c.Value != nil:
		s := groupDigits(*c.Value)
		if c.Note != "" {
			s += " (" + c.Note + ")"
		}
		return s
	}
	return "-"
}

// oneLine keeps a tool's refusal text as written but for line breaks: a
// table cell is one line, and each line of the refusal is its own clause.
func oneLine(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "; ")
}

// oomRow is one dimension: the Go route's cell and the native route's.
type oomRow struct {
	Number    int
	Dimension string
	Go        oomCell
	Native    oomCell
	Ratio     string
}

// oomTable is the receipt.
type oomTable struct {
	Subject        string
	NativeCompiler string
	Args           []string
	Stdin          string
	Rows           []oomRow
	Notes          []string
}

// ratio is Go / native: how many times the native number is smaller. It is
// "-" whenever either side has no number or the sides count different
// units (an objects cell against an ops cell), so a refusal is never a zero
// and two counts of different things are never divided.
func ratio(g, n oomCell) string {
	if g.Value == nil || n.Value == nil || *n.Value == 0 || g.Unit == "" || g.Unit != n.Unit {
		return "-"
	}
	return fmt.Sprintf("%.2fx", float64(*g.Value)/float64(*n.Value))
}

// render prints the table as a Markdown receipt.
func (t oomTable) render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# buildcost oom subject=%s\n", t.Subject)
	if t.NativeCompiler != "" {
		fmt.Fprintf(&b, "# native compiler: %s\n", t.NativeCompiler)
	}
	argsText := "(none)"
	if len(t.Args) > 0 {
		argsText = fmt.Sprintf("%q", strings.Join(t.Args, " "))
	}
	stdinText := "(none)"
	if t.Stdin != "" {
		stdinText = fmt.Sprintf("%q", t.Stdin)
	}
	fmt.Fprintf(&b, "# workload: -args %s -stdin %s\n", argsText, stdinText)
	b.WriteString("\n| # | dimension | Go | native | Go/native |\n|---:|---|---:|---:|---:|\n")
	for _, r := range t.Rows {
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %s |\n", r.Number, r.Dimension, tableCell(r.Go), tableCell(r.Native), r.Ratio)
	}
	for _, n := range t.Notes {
		fmt.Fprintf(&b, "\n# %s\n", n)
	}
	return b.String()
}

// tableCell escapes the pipe a Markdown cell cannot hold; the JSON keeps
// the refusal text exactly as the tool wrote it.
func tableCell(c oomCell) string { return strings.ReplaceAll(c.text(), "|", "\\|") }

// firstRefusal is a tool's stderr as the table reports it: its first
// refusal line (the one that begins "ergo-nb2 build: counted native: ")
// and the trailing "nb2 refused N construct(s)" summary. Without either,
// the first non-empty line is the refusal (still the tool's own text).
func firstRefusal(stderr string) (first, summary string) {
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "", ""
	}
	first = lines[0]
	for _, line := range lines {
		if strings.HasPrefix(line, "ergo-nb2 build: counted native: ") {
			first = line
			break
		}
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "nb2 refused ") && strings.HasSuffix(lines[i], " construct(s)") {
			summary = lines[i]
			break
		}
	}
	return first, summary
}

// refusedCell is a refusing tool's stderr as a cell: verbatim, with no
// number (a refusal is not zero).
func refusedCell(stderr []byte) oomCell {
	first, summary := firstRefusal(string(stderr))
	if first == "" {
		return oomCell{Missing: "the tool refused without stderr"}
	}
	return oomCell{Refused: first, Summary: summary}
}

// oomCommand is one process the table started: its counted run and what it
// wrote on its files.
type oomCommand struct {
	run    opcount.Run
	stdout []byte
	stderr []byte
}

// exit is the process's exit status (0, the status, or -1 when signalled).
func (c oomCommand) exit() int { return exitOf(c.run.Wait) }

// ok reports a run that exited 0 and left no process behind.
func (c oomCommand) ok() bool { return c.run.Incomplete == "" }

// oomExecute starts argv in dir with env, its output on files under scratch
// (never pipes: a left process could hold one) and optional stdinPath fed as
// standard input (opened per run and closed after), under the instruction
// counter and oomLimit, and reads what it wrote.
func oomExecute(argv []string, dir string, env []string, scratch, stdinPath string) (oomCommand, error) {
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return oomCommand{}, err
	}
	outPath := filepath.Join(scratch, "stdout")
	errPath := filepath.Join(scratch, "stderr")
	out, err := os.Create(outPath)
	if err != nil {
		return oomCommand{}, err
	}
	defer out.Close()
	errFile, err := os.Create(errPath)
	if err != nil {
		return oomCommand{}, err
	}
	defer errFile.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = out, errFile
	if stdinPath != "" {
		inFile, err := os.Open(stdinPath)
		if err != nil {
			return oomCommand{}, err
		}
		defer inFile.Close()
		cmd.Stdin = inFile
	}
	run, err := opcount.Count(cmd, oomBound())
	if err != nil {
		return oomCommand{}, err
	}
	stdout, _ := os.ReadFile(outPath)
	stderr, _ := os.ReadFile(errPath)
	return oomCommand{run: run, stdout: stdout, stderr: stderr}, nil
}

// instructionCell is a run's user instructions, or why the host has none.
func instructionCell(c oomCommand) oomCell {
	if c.run.Uncounted != "" {
		return oomCell{Missing: string(c.run.Uncounted) + ": " + c.run.Why}
	}
	return measuredCell(c.run.Instructions, "instructions")
}

// peakCell is a run's largest resident set (the program's own VmHWM after
// its exec, in bytes; 0 when the host could not trace it).
func peakCell(c oomCommand) oomCell {
	if c.run.MaxRSSKiB <= 0 {
		return oomCell{Missing: "the run's peak RSS was not measured"}
	}
	return measuredCell(uint64(c.run.MaxRSSKiB)*1024, "bytes")
}

// oomBuild is one build of the subject by one compiler: its counted run
// and its private cache root.
type oomBuild struct {
	cache   string
	command oomCommand
}

// ok reports a build that exited 0.
func (b oomBuild) ok() bool { return b.command.ok() }

// buildCell is the counter a build leaves: its run's counter, or the
// refusing tool's stderr (never a number).
func buildCell(b oomBuild, counter func(oomCommand) oomCell) oomCell {
	if !b.ok() {
		return refusedCell(b.command.stderr)
	}
	return counter(b.command)
}

// oomCompile runs one build with a private cache root and XDG_CACHE_HOME,
// so the cache it leaves is the build's own.
func oomCompile(argv []string, dir, xdg, cache, scratch string) (oomBuild, error) {
	c, err := oomExecute(argv, dir, []string{"ERGO_CACHE=" + cache, "XDG_CACHE_HOME=" + xdg}, scratch, "")
	if err != nil {
		return oomBuild{}, err
	}
	return oomBuild{cache: cache, command: c}, nil
}

// oomModuleRoot is the module that holds subject: the first folder at or
// above it that has an ergo.mod.
func oomModuleRoot(subject string) (string, error) {
	abs, err := filepath.Abs(subject)
	if err != nil {
		return "", err
	}
	for cur := abs; ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(filepath.Join(cur, "ergo.mod")); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("%s is in no Ergo module (no ergo.mod above it)", subject)
		}
	}
}

// stdAbove is the first std folder at or above root ("" when none).
func stdAbove(root string) string {
	for cur := filepath.Clean(root); ; cur = filepath.Dir(cur) {
		cand := filepath.Join(cur, "std")
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
	}
}

// oomRepoRoot is the checkout the table runs from: the first folder at or
// above the working directory that holds compiler/ergo.mod. The nb2 tool
// and nb2rccost come from it, so the table works from any subfolder.
func oomRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for cur := dir; ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(filepath.Join(cur, "compiler", "ergo.mod")); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no compiler/ergo.mod above %s", dir)
		}
	}
}

// oomPrepare copies the subject's module to tree/BASE below a folder that
// holds the repository's std, as internal/selfhostcheck's self builds do:
// the direct backend finds std by walking up from the module.
func oomPrepare(tree, subject, repo string) (src, main string, err error) {
	if err := os.MkdirAll(tree, 0o755); err != nil {
		return "", "", err
	}
	subjectRoot, err := oomModuleRoot(subject)
	if err != nil {
		return "", "", err
	}
	std := stdAbove(subjectRoot)
	if std == "" {
		std = stdAbove(repo)
	}
	if std != "" {
		if err := os.Symlink(std, filepath.Join(tree, "std")); err != nil && !os.IsExist(err) {
			return "", "", err
		}
	}
	return copySubject(subject, filepath.Join(tree, filepath.Base(subjectRoot)))
}

// oomBodyEdit appends a dead function to helper and changes its body: one
// line, so the warm rebuild measures an edit and not a rewrite.
func oomBodyEdit(helper string) error {
	if err := appendFile(helper, "\nfunc oomEdited() int {\n\t1\n}\n"); err != nil {
		return err
	}
	data, err := os.ReadFile(helper)
	if err != nil {
		return err
	}
	from, to := []byte("\t1\n}\n"), []byte("\t2\n}\n")
	i := bytes.LastIndex(data, from)
	if i < 0 {
		return fmt.Errorf("the edited function is missing from %s", helper)
	}
	return os.WriteFile(helper, slices.Concat(data[:i], to, data[i+len(from):]), 0o644)
}

// dirBytes is the apparent size (du -sb) of the files under root; a root
// that does not exist has none.
func dirBytes(root string) (uint64, error) {
	var total uint64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += uint64(info.Size())
		return nil
	})
	return total, err
}

// oomStat is a file's size in bytes.
func oomStat(path string) oomCell {
	if path == "" {
		return oomCell{Missing: "no program"}
	}
	info, err := os.Stat(path)
	if err != nil {
		return oomCell{Missing: "stat: " + err.Error()}
	}
	return measuredCell(uint64(info.Size()), "bytes")
}

// oomEquivalent reports whether the two programs print the same stdout and
// exit with the same status on the workload.
func oomEquivalent(a, b string, args []string, stdinPath, scratch string) bool {
	ar, err := oomExecute(append([]string{a}, args...), "", nil, filepath.Join(scratch, "eq-a"), stdinPath)
	if err != nil {
		return false
	}
	br, err := oomExecute(append([]string{b}, args...), "", nil, filepath.Join(scratch, "eq-b"), stdinPath)
	if err != nil {
		return false
	}
	return ar.exit() == br.exit() && bytes.Equal(ar.stdout, br.stdout)
}

// instructionAnswer is a least count: a number, or why there is none.
func instructionAnswer(least uint64, why string) oomCell {
	if why != "" || least == 0 {
		if why == "" {
			why = "no instructions counted"
		}
		return oomCell{Missing: why}
	}
	return measuredCell(least, "instructions")
}

// peakAnswer is a largest peak: a number, or why there is none.
func peakAnswer(peak uint64) oomCell {
	if peak == 0 {
		return oomCell{Missing: "no peak RSS"}
	}
	return measuredCell(peak, "bytes")
}

// oomWorkload runs the programs with args and stdinPath on alternating
// sides, rounds times, and answers each side's least instructions and
// largest peak RSS. A side with no binary yields "-".
func oomWorkload(goBin, nativeBin string, args []string, stdinPath string, rounds int, scratch string) (goInstr, goPeak, nativeInstr, nativePeak oomCell) {
	bins := []string{goBin}
	if nativeBin != "" {
		bins = append(bins, nativeBin)
	}
	var least [2]uint64
	var peak [2]uint64
	var why [2]string
	for i := 0; i < rounds; i++ {
		order := []int{0}
		if len(bins) == 2 {
			order = []int{0, 1}
			if i%2 == 1 {
				order = []int{1, 0}
			}
		}
		for _, side := range order {
			c, err := oomExecute(append([]string{bins[side]}, args...), "", nil, filepath.Join(scratch, "run"), stdinPath)
			if err != nil {
				why[side] = err.Error()
				continue
			}
			if c.run.Incomplete != "" {
				why[side] = string(opcount.RunIncomplete) + ": " + c.run.Incomplete
				continue
			}
			if c.run.Uncounted != "" {
				why[side] = c.run.Why
			} else if least[side] == 0 || c.run.Instructions < least[side] {
				least[side] = c.run.Instructions
			}
			if v := uint64(c.run.MaxRSSKiB) * 1024; v > peak[side] {
				peak[side] = v
			}
		}
	}
	goInstr, goPeak = instructionAnswer(least[0], why[0]), peakAnswer(peak[0])
	if nativeBin != "" {
		nativeInstr, nativePeak = instructionAnswer(least[1], why[1]), peakAnswer(peak[1])
	} else {
		nativeInstr, nativePeak = oomCell{Missing: "no native program"}, oomCell{Missing: "no native program"}
	}
	return goInstr, goPeak, nativeInstr, nativePeak
}

// oomStartup runs the program with no arguments, rounds times, and answers
// its least instructions: what a spawn costs before the program does work.
func startupCell(bin string, rounds int, scratch string) oomCell {
	var least uint64
	var why string
	for i := 0; i < rounds; i++ {
		c, err := oomExecute([]string{bin}, "", nil, filepath.Join(scratch, "start"), "")
		if err != nil {
			why = err.Error()
			continue
		}
		if c.run.Uncounted != "" {
			why = c.run.Why
			continue
		}
		if least == 0 || c.run.Instructions < least {
			least = c.run.Instructions
		}
	}
	return instructionAnswer(least, why)
}

// withinStartup reports whether run's least instructions do not exceed
// startup's by more than 5%, indicating an empty workload.
func withinStartup(run, startup oomCell) bool {
	if run.Value == nil || startup.Value == nil || *startup.Value == 0 {
		return false
	}
	return *run.Value <= *startup.Value || *run.Value-*startup.Value <= *startup.Value/20
}

// allocObjects is a heap profile's total alloc_objects: the Go runtime's
// count of the build's heap allocations.
func allocObjects(path string) (uint64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	p, err := profmd.ParseProfile(data)
	if err != nil {
		return 0, false
	}
	idx := -1
	for i, t := range p.SampleType {
		if t.Type == "alloc_objects" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 0, false
	}
	var total uint64
	for _, s := range p.Sample {
		if idx < len(s.Value) && s.Value[idx] > 0 {
			total += uint64(s.Value[idx])
		}
	}
	return total, true
}

// rcOps is nb2rccost's static rc_ops, summed over the packages it printed
// ("pkg=... funcs=... rc_ops=N ..." a line).
func rcOps(text []byte) (uint64, bool) {
	var total uint64
	seen := false
	for _, line := range strings.Split(string(text), "\n") {
		for _, field := range strings.Fields(line) {
			if value, ok := strings.CutPrefix(field, "rc_ops="); ok {
				n, err := strconv.ParseUint(value, 10, 64)
				if err != nil {
					return 0, false
				}
				total += n
				seen = true
			}
		}
	}
	return total, seen
}

// oomNB2Tool is the command that runs the nb2 compiler: the -nb2-bin
// binary when given, else the Go route runs the repository's ergo-nb2.
func oomNB2Tool(r runner, opts oomOptions, repo string) []string {
	if opts.NB2Bin != "" {
		return []string{opts.NB2Bin}
	}
	return []string{r.ergo, "run", filepath.Join(repo, "compiler", "cmd", "ergo-nb2"), "--"}
}

// oomSelfCompiler answers the binary the compiler rows count: -nb2-bin,
// else a binary the nb2 tool builds of itself. When the tool refuses, its
// stderr is returned verbatim as the refusal the rows print.
func oomSelfCompiler(r runner, opts oomOptions, repo, tree, root string) (string, oomCell, error) {
	if opts.NB2Bin != "" {
		return opts.NB2Bin, oomCell{}, nil
	}
	tool := filepath.Join(repo, "compiler", "cmd", "ergo-nb2")
	out := filepath.Join(root, "ergo-nb2")
	c, err := oomExecute([]string{r.ergo, "run", tool, "--", "build", "-o", out, tool}, tree,
		[]string{"ERGO_CACHE=" + filepath.Join(root, "self-cache"), "XDG_CACHE_HOME=" + filepath.Join(root, "self-xdg")},
		filepath.Join(root, "self"), "")
	if err != nil {
		return "", oomCell{}, err
	}
	if !c.ok() {
		return "", refusedCell(c.stderr), nil
	}
	if _, err := os.Stat(out); err != nil {
		return "", oomCell{Missing: "the tool exited 0 but wrote no native compiler binary"}, nil
	}
	return out, oomCell{}, nil
}

// oomMeasure builds and runs the subject on both routes and fills the nine
// rows. It is the table's one authority: a cell is a counted run, or the
// refusing tool's own stderr.
func oomMeasure(r runner, opts oomOptions) (oomTable, error) {
	t := oomTable{Subject: opts.Subject, Args: slices.Clone(opts.Args), Stdin: opts.Stdin}
	if r.ergo != "" {
		abs, err := filepath.Abs(r.ergo)
		if err != nil {
			return t, fmt.Errorf("resolve ergo %s: %w", r.ergo, err)
		}
		r.ergo = abs
	}
	if opts.NB2Bin != "" {
		abs, err := filepath.Abs(opts.NB2Bin)
		if err != nil {
			return t, fmt.Errorf("resolve nb2-bin %s: %w", opts.NB2Bin, err)
		}
		opts.NB2Bin = abs
	}
	if opts.Rounds <= 0 {
		opts.Rounds = 5
	}
	if opts.Stdin != "" {
		info, err := os.Stat(opts.Stdin)
		if err != nil {
			return t, fmt.Errorf("stdin %s: %w", opts.Stdin, err)
		}
		if info.IsDir() {
			return t, fmt.Errorf("stdin %s: is a directory", opts.Stdin)
		}
	}
	repo, err := oomRepoRoot()
	if err != nil {
		return t, err
	}
	root := filepath.Join(r.work, "oom")
	tree := filepath.Join(root, "tree")
	src, main, err := oomPrepare(tree, opts.Subject, repo)
	if err != nil {
		return t, err
	}

	// The Go route's cold build of the subject, then the body edit's warm
	// rebuild; both in one private cache root.
	goCache := filepath.Join(root, "go-cache")
	goXDG := filepath.Join(root, "go-xdg")
	goOut := filepath.Join(root, "go.out")
	goCold, err := oomCompile([]string{r.ergo, "build", main, "-o", goOut}, src, goXDG, goCache, filepath.Join(root, "go-cold"))
	if err != nil {
		return t, err
	}
	if !goCold.ok() {
		return t, fmt.Errorf("the Go route failed to build %s: %s", opts.Subject, firstLine(string(goCold.command.stderr)))
	}

	nativeSelf, refusal, err := oomSelfCompiler(r, opts, repo, tree, root)
	if err != nil {
		return t, err
	}
	t.NativeCompiler = nativeSelf
	nativeCache := filepath.Join(root, "nb-cache")
	var nativeCold, nativeEdit oomBuild
	if nativeSelf != "" {
		nativeCold, err = oomCompile([]string{nativeSelf, "build", "-o", filepath.Join(root, "native.out"), main}, tree, filepath.Join(root, "nb-xdg"), nativeCache, filepath.Join(root, "nb-cold"))
		if err != nil {
			return t, err
		}
	}

	// The emitted-program side needs a native program even when the
	// self-hosted compiler cannot be built: the nb2 tool compiles it.
	program, programCell := "", oomCell{}
	if nativeSelf != "" {
		if nativeCold.ok() {
			program = filepath.Join(root, "native.out")
		} else {
			programCell = refusedCell(nativeCold.command.stderr)
		}
	} else {
		out := filepath.Join(root, "program.out")
		tool, err := oomCompile(append(oomNB2Tool(r, opts, repo), "build", "-o", out, main), tree, filepath.Join(root, "program-xdg"), filepath.Join(root, "program-cache"), filepath.Join(root, "program-build"))
		if err != nil {
			return t, err
		}
		if tool.ok() {
			program = out
		} else {
			programCell = refusedCell(tool.command.stderr)
		}
	}

	// One body edit, then both routes' warm rebuild.
	if err := oomBodyEdit(filepath.Join(main, "main.ergo")); err != nil {
		return t, err
	}
	goEdit, err := oomCompile([]string{r.ergo, "build", main, "-o", filepath.Join(root, "go-edit.out")}, src, goXDG, goCache, filepath.Join(root, "go-edit"))
	if err != nil {
		return t, err
	}
	if !goEdit.ok() {
		return t, fmt.Errorf("the Go route failed the body edit of %s: %s", opts.Subject, firstLine(string(goEdit.command.stderr)))
	}
	if nativeSelf != "" && nativeCold.ok() {
		nativeEdit, err = oomCompile([]string{nativeSelf, "build", "-o", filepath.Join(root, "native-edit.out"), main}, tree, filepath.Join(root, "nb-xdg"), nativeCache, filepath.Join(root, "nb-edit"))
		if err != nil {
			return t, err
		}
	}

	// The compiler rows. A refused tool's cells are its stderr, never a
	// number; the edit's own refusal is its own run's.
	unavailable := func() oomCell {
		if refusal.Refused != "" || refusal.Summary != "" || refusal.Missing != "" {
			return refusal
		}
		return oomCell{Missing: "no native compiler binary"}
	}
	nativeColdInstr, nativeEditInstr, nativePeakCell, nativeCacheCell := unavailable(), unavailable(), unavailable(), unavailable()
	if nativeSelf != "" {
		nativeColdInstr, nativePeakCell = buildCell(nativeCold, instructionCell), buildCell(nativeCold, peakCell)
		if nativeCold.ok() {
			nativeEditInstr = buildCell(nativeEdit, instructionCell)
			cacheBytes, err := dirBytes(nativeCache)
			if err != nil {
				return t, err
			}
			nativeCacheCell = measuredCell(cacheBytes, "bytes")
		} else {
			c := refusedCell(nativeCold.command.stderr)
			nativeEditInstr, nativeCacheCell = c, c
		}
	}
	goCacheBytes, err := dirBytes(goCache)
	if err != nil {
		return t, err
	}

	// The emitted-program rows: run both programs on the workload and, for
	// startup, with no arguments.
	goInstr, goPeak := oomCell{}, oomCell{}
	nativeInstr, nativePeak, nativeSize, nativeStart := programCell, programCell, programCell, programCell
	if program == "" {
		goInstr, goPeak, _, _ = oomWorkload(goOut, "", opts.Args, opts.Stdin, opts.Rounds, root)
	} else if oomEquivalent(goOut, program, opts.Args, opts.Stdin, root) {
		goInstr, goPeak, nativeInstr, nativePeak = oomWorkload(goOut, program, opts.Args, opts.Stdin, opts.Rounds, root)
	} else {
		notEquivalent := oomCell{Missing: "NotEquivalent: the programs' stdout or exit differs"}
		goInstr, goPeak, nativeInstr, nativePeak = notEquivalent, notEquivalent, notEquivalent, notEquivalent
	}
	goStart := startupCell(goOut, opts.Rounds, root)
	if program != "" {
		nativeStart, nativeSize = startupCell(program, opts.Rounds, root), oomStat(program)
	}
	if withinStartup(goInstr, goStart) {
		goInstr.Note = "workload ~ startup"
	}
	if withinStartup(nativeInstr, nativeStart) {
		nativeInstr.Note = "workload ~ startup"
	}

	// Row 9's Go side: the build's heap profile (alloc objects). Its own
	// cache, so row 8 keeps the cold and edit footprint only.
	heap := filepath.Join(root, "heap.pprof")
	prof, err := oomCompile([]string{r.ergo, "build", "--heap-prof=" + heap, main, "-o", filepath.Join(root, "alloc.out")}, src, filepath.Join(root, "go-prof-xdg"), filepath.Join(root, "go-prof-cache"), filepath.Join(root, "go-prof"))
	goAllocs := oomCell{Missing: "the profiling build did not run"}
	if err != nil {
		return t, err
	}
	if !prof.ok() {
		goAllocs = oomCell{Missing: "the profiling build failed: " + firstLine(string(prof.command.stderr))}
	} else if n, ok := allocObjects(heap); ok {
		goAllocs = measuredCell(n, "objects")
	} else {
		goAllocs = oomCell{Missing: "the build wrote no heap profile"}
	}
	// Row 9's native side: nb2rccost's static rc ops for the same subject.
	rc, err := oomExecute([]string{r.ergo, "run", filepath.Join(repo, "compiler", "nb2", "cmd", "nb2rccost"), "--", main}, tree,
		[]string{"ERGO_CACHE=" + filepath.Join(root, "rc-cache"), "XDG_CACHE_HOME=" + filepath.Join(root, "rc-xdg")},
		filepath.Join(root, "rc"), "")
	nativeRC := oomCell{}
	if err != nil {
		return t, err
	}
	if !rc.ok() {
		nativeRC = refusedCell(rc.stderr)
	} else if n, ok := rcOps(append(rc.stdout, rc.stderr...)); ok {
		nativeRC = measuredCell(n, "ops")
	} else {
		nativeRC = oomCell{Missing: "nb2rccost printed no rc_ops row"}
	}

	t.Rows = []oomRow{
		{Number: oomCompileCold, Dimension: "compile cold", Go: instructionCell(goCold.command), Native: nativeColdInstr},
		{Number: oomCompileEdit, Dimension: "compile body edit", Go: instructionCell(goEdit.command), Native: nativeEditInstr},
		{Number: oomRun, Dimension: "run instructions", Go: goInstr, Native: nativeInstr},
		{Number: oomCompilerPeak, Dimension: "compiler peak RSS", Go: peakCell(goCold.command), Native: nativePeakCell},
		{Number: oomProgramPeak, Dimension: "program peak RSS", Go: goPeak, Native: nativePeak},
		{Number: oomBinarySize, Dimension: "binary size", Go: oomStat(goOut), Native: nativeSize},
		{Number: oomStartup, Dimension: "startup instructions", Go: goStart, Native: nativeStart},
		{Number: oomCache, Dimension: "cache bytes", Go: measuredCell(goCacheBytes, "bytes"), Native: nativeCacheCell},
		{Number: oomRCWork, Dimension: "RC and allocation work", Go: goAllocs, Native: nativeRC},
	}
	for i := range t.Rows {
		t.Rows[i].Ratio = ratio(t.Rows[i].Go, t.Rows[i].Native)
	}
	t.Notes = []string{
		"cache bytes are the private ERGO_CACHE of the cold and edit builds; Go's shared GOCACHE is not private and is not counted.",
		"row 9 counts the Go build's heap alloc objects (Go's runtime profile) beside nb2rccost's static rc_ops; the units differ, so its ratio is -.",
	}
	return t, nil
}

// oomMain is buildcost oom.
func oomMain(args []string) int {
	fs := flag.NewFlagSet("buildcost oom", flag.ContinueOnError)
	subject := fs.String("subject", "", "the package to build (a main package)")
	ergo := fs.String("ergo", "", "the ergo binary (default: go build ./cmd/ergo into -work)")
	nb2Bin := fs.String("nb2-bin", "", "a self-hosted native compiler binary (default: the nb2 tool builds one; its refusal is printed verbatim)")
	argsFlag := fs.String("args", "", "arguments the emitted programs run with (space separated)")
	stdinFlag := fs.String("stdin", "", "file fed to the emitted programs' standard input")
	rounds := fs.Int("rounds", 5, "runs of each emitted program: the least instructions")
	jsonOut := fs.Bool("json", false, "print the table as JSON")
	work := fs.String("work", "", "scratch directory (default: a fresh one under /tmp/opencode, removed at the end)")
	keep := fs.Bool("keep", false, "keep -work")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *subject == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: buildcost oom -subject PKG [-ergo BIN] [-nb2-bin BIN] [-args \"...\"] [-stdin FILE] [-rounds N] [-json]")
		return 2
	}
	r, code := setUp(*work, *ergo, *keep, true)
	if code != 0 {
		return code
	}
	defer r.cleanUp()
	table, err := oomMeasure(r, oomOptions{Subject: *subject, NB2Bin: *nb2Bin, Args: strings.Fields(*argsFlag), Stdin: *stdinFlag, Rounds: *rounds})
	if err != nil {
		fmt.Fprintln(os.Stderr, "buildcost oom:", err)
		return 1
	}
	if *jsonOut {
		data, err := json.MarshalIndent(table, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "buildcost oom:", err)
			return 1
		}
		fmt.Fprintln(os.Stdout, string(data))
		return 0
	}
	io.WriteString(os.Stdout, table.render())
	return 0
}
