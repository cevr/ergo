package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// -check-touched is the fast verification a worker runs after editing a
// production file: every existing ledger row whose file changed since BASE
// runs its recorded named killers once (phase A), and nothing else. It
// never measures coverage and never runs the covering tests of phase B,
// which a full run does for a row its named killers leave open. A row that
// survives, an edit that no longer applies (a refactor moved its from), or
// a named killer that fails on the unmutated tree is ledger rot and exits
// 1, named; the slow reference run (mutants PACKAGE) is not a substitute
// for noticing it now.

// touchedProductionFiles lists the files changed from BASE to HEAD that a
// mutant row can edit: a test file and testdata are not production files.
func touchedProductionFiles(root, base string) ([]string, error) {
	cmd := exec.Command("git", "--no-optional-locks", "-C", root, "diff", "--no-renames", "--name-only", "-z", base+"...HEAD", "--")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git diff %s...HEAD: %w: %s", base, err, strings.TrimSpace(stderr.String()))
	}
	var files []string
	for _, p := range bytes.Split(stdout.Bytes(), []byte{0}) {
		if len(p) == 0 {
			continue
		}
		rel := filepath.ToSlash(string(p))
		switch {
		case strings.HasSuffix(rel, "_test.go"), strings.HasSuffix(rel, "_test.ergo"):
			continue
		case strings.Contains("/"+rel+"/", "/testdata/"):
			continue
		}
		files = append(files, rel)
	}
	slices.Sort(files)
	return files, nil
}

// touchedJobs reads the ledgers and keeps the rows whose file changed: a
// row with a gap is a declared survivor and is not judged. sel, when set,
// narrows the rows by name.
func touchedJobs(root string, ledgers []string, changed map[string]bool, sel func(string) bool, stderr io.Writer) ([]Job, error) {
	var jobs []Job
	for _, p := range ledgers {
		l, err := readLedger(root, p, stderr)
		if err != nil {
			return nil, err
		}
		rows, _, err := goRows(p, l, stderr)
		if err != nil {
			return nil, err
		}
		var ms []*Mutant
		for _, m := range rows {
			if m.Gap != "" || !changed[m.File] || (sel != nil && !sel(m.Name)) {
				continue
			}
			ms = append(ms, m)
		}
		if len(ms) == 0 {
			continue
		}
		jobs = append(jobs, Job{Path: p, Ledger: &Ledger{
			About:    l.About,
			Env:      slices.Clone(l.Env),
			Commands: l.Commands,
			Mutants:  ms,
		}})
	}
	return jobs, nil
}

// runCheckTouched judges the touched rows by their named killers alone and
// reports each row that is not killed.
func runCheckTouched(cfg Config, base, selectRE string, scopeArgs []string, stdout, stderr io.Writer) int {
	if base == "" {
		fmt.Fprintln(stderr, "mutants: -check-touched requires a git rev")
		return 2
	}
	var sel func(string) bool
	if selectRE != "" {
		re, err := regexp.Compile(selectRE)
		if err != nil {
			fmt.Fprintf(stderr, "mutants: -run: %v\n", err)
			return 2
		}
		sel = re.MatchString
	}
	changed, err := touchedProductionFiles(cfg.Root, base)
	if err != nil {
		fmt.Fprintf(stderr, "mutants: -check-touched: %v\n", err)
		return 2
	}
	set := make(map[string]bool, len(changed))
	for _, f := range changed {
		set[f] = true
	}
	ledgers, err := discoverLedgers(cfg.Root, scopeArgs)
	if err != nil {
		fmt.Fprintf(stderr, "mutants: -check-touched: %v\n", err)
		return 2
	}
	jobs, err := touchedJobs(cfg.Root, ledgers, set, sel, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "mutants: -check-touched: %v\n", err)
		return 2
	}
	rows := 0
	for _, j := range jobs {
		rows += len(j.Ledger.Mutants)
	}
	if rows == 0 {
		fmt.Fprintln(stdout, "mutants-touched: 0 rows on touched files")
		return 0
	}
	if cfg.Work == "" {
		var done func()
		if cfg.Work, done, err = privateWork(); err != nil {
			fmt.Fprintf(stderr, "mutants: %v\n", err)
			return 2
		}
		defer done()
	}
	cfg.Sources = ergoSources
	cfg.CoverStore = ""
	cfg.JournalDir = ""
	cfg.Schemata = false
	if cfg.Cover, cfg.Tools, cfg.Suites, err = suitesFor(cfg.Root, jobs); err != nil {
		fmt.Fprintf(stderr, "mutants: -check-touched: %v\n", err)
		return 2
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	start := time.Now()
	results, err := judgeNamedOnly(ctx, cfg, jobs)
	if err != nil {
		fmt.Fprintf(stderr, "mutants: -check-touched: %v\n", err)
		return 2
	}
	code := reportTouched(stdout, jobs, results)
	fmt.Fprintf(stdout, "time: %s\n", time.Since(start).Round(time.Second))
	return code
}

// reportTouched prints the run's verdicts and exits 1 unless every row is
// killed by its named killers. Each row that is not is named with its file
// and why.
func reportTouched(w io.Writer, jobs []Job, results []Result) int {
	var files, names []string
	for _, j := range jobs {
		for _, m := range j.Ledger.Mutants {
			names = append(names, m.Name)
			if !slices.Contains(files, m.File) {
				files = append(files, m.File)
			}
		}
	}
	killed := 0
	var failures []string
	for _, r := range results {
		m := mutantNamed(jobs, r.Ledger, r.Name)
		switch r.Status {
		case Killed:
			killed++
			continue
		case "":
			by := "no killer"
			if m != nil {
				if ids := killerIDs(m); len(ids) > 0 {
					by = strings.Join(ids, " ")
				}
			}
			failures = append(failures, fmt.Sprintf("%s (%s): survived its named killers %s", r.Name, fileOf(m), by))
		case Stale:
			failures = append(failures, fmt.Sprintf("%s (%s): stale: %s", r.Name, fileOf(m), r.Detail))
		default:
			failures = append(failures, fmt.Sprintf("%s (%s): %s: %s", r.Name, fileOf(m), r.Status, r.Detail))
		}
	}
	failed := len(names) - killed
	if failed < 0 {
		failed = 0
	}
	if failed == 0 {
		fmt.Fprintf(w, "mutants-touched: %d rows on touched files (%s): %d killed\n", len(names), strings.Join(files, " "), killed)
		return 0
	}
	fmt.Fprintf(w, "mutants-touched: %d rows on touched files (%s): %d killed, %d failed\n", len(names), strings.Join(files, " "), killed, failed)
	for _, f := range failures {
		fmt.Fprintf(w, "mutants-touched: %s\n", f)
	}
	return 1
}

// mutantNamed finds the row a result names; nil when it is not among jobs.
func mutantNamed(jobs []Job, ledger, name string) *Mutant {
	for _, j := range jobs {
		if j.Path != ledger {
			continue
		}
		for _, m := range j.Ledger.Mutants {
			if m.Name == name {
				return m
			}
		}
	}
	return nil
}

func fileOf(m *Mutant) string {
	if m == nil {
		return "?"
	}
	return m.File
}
