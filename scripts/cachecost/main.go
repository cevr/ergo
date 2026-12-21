// Command cachecost prints the bytes of Ergo's cache root by class (one
// line a top-level folder or file of the root, measured with `du -sb`),
// and runs the store scenario of the native budgets (architecture.md,
// "Store and artefact budget"; NB-B0).
//
//	go run ./scripts/cachecost [-ceiling]
//	go run ./scripts/cachecost -scenario SUBJECT [-work DIR] [-keep] [-ergo PATH] [-ceiling]
//
// With no -scenario it measures the cache root a build would use
// (ERGO_CACHE, else XDG_CACHE_HOME/ergo, else the user cache's ergo); with
// -ceiling it exits 1 when the root is over the machine cap (10 GiB).
//
// -scenario runs the subject's scenario in a fresh cache root: a cold
// build of SUBJECT (a main package, or a module root with one
// cmd/NAME/main.ergo), `ergo test ./...` of its module, then ten
// workspaces, each a copy of the module with one function body edited,
// each built; then it prints that root's classes. With -ceiling it exits 1
// when the root is over the scenario's ceiling (200 MiB).
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/ergobuild"
	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/store"
)

// The ceilings of architecture.md's store budget.
const (
	machineCap      = 10 << 30  // every artefact on one machine (NB-12)
	scenarioCeiling = 200 << 20 // the subject's scenario (NB-12, NB-7)
	workspaces      = 10
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("cachecost", flag.ContinueOnError)
	scenario := fs.String("scenario", "", "run the store scenario of this subject in a fresh cache root")
	ceiling := fs.Bool("ceiling", false, "exit 1 when the root is over its ceiling (10 GiB; 200 MiB for -scenario)")
	work := fs.String("work", "", "-scenario's scratch directory (default: a fresh one under /tmp/opencode, removed at the end)")
	keep := fs.Bool("keep", false, "keep -work")
	ergo := fs.String("ergo", "", "-scenario's ergo binary (default: go build ./cmd/ergo into -work)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: cachecost [-scenario SUBJECT] [-ceiling]")
		return 2
	}
	root, limit := "", uint64(machineCap)
	if *scenario == "" {
		var err error
		if root, err = build.DefaultRoot(); err != nil {
			fmt.Fprintln(os.Stderr, "cachecost:", err)
			return 1
		}
	} else {
		dir, err := scratch(*work)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cachecost:", err)
			return 1
		}
		if *work == "" && !*keep {
			defer os.RemoveAll(dir)
		}
		if root, err = runScenario(dir, *ergo, *scenario); err != nil {
			fmt.Fprintln(os.Stderr, "cachecost:", err)
			return 1
		}
		limit = scenarioCeiling
	}
	classes, err := measure(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cachecost:", err)
		return 1
	}
	total := printTable(os.Stdout, root, classes)
	printPlan(os.Stdout, store.Plan(root, store.LoadHeads(root), int64(machineCap)))
	if *ceiling && total > limit {
		fmt.Printf("OVER: %s bytes, ceiling %s\n", group(total), group(limit))
		return 1
	}
	return 0
}

// class is one top-level entry of a cache root and its bytes.
type class struct {
	name  string
	bytes uint64
}

// measure is root's classes, largest first: one `du -sb` of every entry.
func measure(root string) ([]class, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}
	args := []string{"-sb"}
	for _, e := range entries {
		args = append(args, filepath.Join(root, e.Name()))
	}
	var stderr bytes.Buffer
	cmd := exec.Command("du", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("du -sb: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	// du exits 1 when an entry vanished while it ran (a build's staging
	// folder): the entries it did read are still measured.
	var classes []class
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		size, path, ok := strings.Cut(line, "\t")
		n, perr := strconv.ParseUint(size, 10, 64)
		if !ok || perr != nil {
			return nil, fmt.Errorf("du -sb: unreadable line %q", line)
		}
		classes = append(classes, class{name: filepath.Base(path), bytes: n})
	}
	slices.SortFunc(classes, func(a, b class) int {
		if a.bytes != b.bytes {
			if a.bytes > b.bytes {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	return classes, nil
}

func printTable(w *os.File, root string, classes []class) uint64 {
	fmt.Fprintf(w, "# cachecost %s\n\n| class | bytes |\n|---|---:|\n", root)
	var total uint64
	for _, c := range classes {
		fmt.Fprintf(w, "| %s | %s |\n", c.name, group(c.bytes))
		total += c.bytes
	}
	fmt.Fprintf(w, "| **total** | %s |\n", group(total))
	return total
}

// printPlan prints the store's kinds (internal/store, Kinds) and what an
// eviction to the machine cap would remove from each, against the heads
// the root records; it removes nothing.
func printPlan(w *os.File, r store.Result) {
	fmt.Fprintf(w, "\n| kind | entries | bytes | live bytes | would remove | bytes removed |\n|---|---:|---:|---:|---:|---:|\n")
	for _, k := range r.ByKind {
		fmt.Fprintf(w, "| %s | %d | %s | %s | %d | %s |\n", k.Kind, k.Entries, group(uint64(k.Bytes)), group(uint64(k.LiveBytes)), k.Removed, group(uint64(k.RemovedBytes)))
	}
	fmt.Fprintf(w, "| **store** | %d | %s | | %d | after: %s |\n", r.Entries, group(uint64(r.Before)), len(r.Removed), group(uint64(r.After)))
	if r.Over != nil {
		fmt.Fprintln(w, r.Over.String())
	}
}

func group(n uint64) string {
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

func scratch(work string) (string, error) {
	if work != "" {
		return work, os.MkdirAll(work, 0o755)
	}
	if err := os.MkdirAll("/tmp/opencode", 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp("/tmp/opencode", "cachecost-")
}

// editedBody is the function the scenario adds to the main package before
// the cold build; each workspace edits its body.
const editedBody = "\nfunc cachecostEdited() int {\n\t1\n}\n"

// runScenario runs the store scenario of subject under dir and answers
// its cache root.
func runScenario(dir, ergo, subject string) (string, error) {
	if ergo == "" {
		ergo = filepath.Join(dir, "bin", "ergo")
		b := ergobuild.Command(ergo, "./cmd/ergo")
		b.Stdout, b.Stderr = os.Stderr, os.Stderr
		if err := b.Run(); err != nil {
			return "", fmt.Errorf("go build ./cmd/ergo: %v", err)
		}
	}
	root := filepath.Join(dir, "cache")
	modRoot, rel, err := locate(subject)
	if err != nil {
		return "", err
	}
	src := filepath.Join(dir, "src")
	if err := os.CopyFS(src, os.DirFS(modRoot)); err != nil {
		return "", err
	}
	mainFile := filepath.Join(src, rel, "main.ergo")
	data, err := os.ReadFile(mainFile)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(mainFile, append(data, editedBody...), 0o644); err != nil {
		return "", err
	}
	ergoRun := func(in string, args ...string) error {
		cmd := exec.Command(ergo, args...)
		cmd.Dir = in
		cmd.Env = append(os.Environ(), build.RootVariable+"="+root)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			line, _, _ := strings.Cut(stderr.String(), "\n")
			return fmt.Errorf("ergo %s in %s: %v: %s", strings.Join(args, " "), in, err, line)
		}
		fmt.Fprintf(os.Stderr, "cachecost: ergo %s in %s\n", strings.Join(args, " "), in)
		return nil
	}
	if err := ergoRun(src, "build", "./"+rel, "-o", filepath.Join(dir, "out", "cold")); err != nil {
		return "", err
	}
	if err := ergoRun(src, "test", "./..."); err != nil {
		// A subject's failing test is still a run whose artefacts count.
		fmt.Fprintln(os.Stderr, "cachecost:", err)
	}
	for i := range workspaces {
		ws := filepath.Join(dir, fmt.Sprintf("ws%02d", i))
		if err := os.CopyFS(ws, os.DirFS(src)); err != nil {
			return "", err
		}
		edited := string(data) + strings.Replace(editedBody, "\t1\n", fmt.Sprintf("\t%d\n", i+2), 1)
		if err := os.WriteFile(filepath.Join(ws, rel, "main.ergo"), []byte(edited), 0o644); err != nil {
			return "", err
		}
		if err := ergoRun(ws, "build", "./"+rel, "-o", filepath.Join(dir, "out", filepath.Base(ws))); err != nil {
			return "", err
		}
	}
	return root, nil
}

// locate is the root of the module that holds subject (the nearest folder
// with an ergo.mod) and the main package's folder relative to it: subject
// itself when it has a main.ergo, else its only cmd/NAME/main.ergo.
func locate(subject string) (root, rel string, err error) {
	abs, err := filepath.Abs(subject)
	if err != nil {
		return "", "", err
	}
	pkg := abs
	if _, err := os.Stat(filepath.Join(abs, "main.ergo")); err != nil {
		matches, _ := filepath.Glob(filepath.Join(abs, "cmd", "*", "main.ergo"))
		if len(matches) != 1 {
			return "", "", fmt.Errorf("%s has no main.ergo and %d cmd/NAME/main.ergo", subject, len(matches))
		}
		pkg = filepath.Dir(matches[0])
	}
	for root = abs; ; root = filepath.Dir(root) {
		if _, err := os.Stat(filepath.Join(root, "ergo.mod")); err == nil {
			break
		}
		if filepath.Dir(root) == root {
			return "", "", fmt.Errorf("%s is in no Ergo module (no ergo.mod above it)", subject)
		}
	}
	rel, err = filepath.Rel(root, pkg)
	return root, rel, err
}
