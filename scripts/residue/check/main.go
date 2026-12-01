// Command check is the rules of the tracked tree (internal/residue) as one
// process. go run ./scripts/residue builds it, keyed by its sources, and
// runs it with -root, the repository it was built from; it refuses to run
// from a directory outside that root, so it never reads or writes another
// checkout. It prints each finding as one line, "residue: RULE: text", and
// exits 1 if there is one; it writes no file of the tree. With -fix it
// first fixes in place what a tool can fix (a stale allow row, a missing
// docs row, a derived list), and the lines it prints are what a person
// must decide. Its answers live in Ergo's one store (residue/).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"ergo.local/prototype/internal/residue"
	"ergo.local/prototype/internal/residue/source"
	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/store"
)

func main() {
	// A run makes much short-lived garbage and exits: collect less often.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(400)
	}
	fix := flag.Bool("fix", false, "rewrite what a tool can fix (stale rows, derived lists) before checking")
	ran := flag.Bool("ran", false, "print to stderr each rule that ran (not answered from the store) and its time")
	root := flag.String("root", "", "the repository go run ./scripts/residue built this from")
	flag.Parse()
	cwd, err := os.Getwd()
	if err == nil {
		err = source.Inside(cwd, *root)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "residue:", err, "(run go run ./scripts/residue in the repository)")
		os.Exit(2)
	}
	file := ""
	cache, err := build.DefaultRoot()
	if err == nil {
		sum := sha256.Sum256([]byte(*root))
		file = filepath.Join(cache, residue.StoreDir, hex.EncodeToString(sum[:8]))
	}
	out := io.Writer(os.Stdout)
	if *fix {
		out = io.Discard // printed below, one line each
	}
	res, err := residue.Run(*root, out, residue.Options{Store: file, Fix: *fix})
	if err != nil {
		fmt.Fprintln(os.Stderr, "residue:", err)
		os.Exit(2)
	}
	if *ran {
		for _, r := range res.Ran {
			fmt.Fprintln(os.Stderr, "ran", r)
		}
	}
	if file != "" {
		store.Wrote(cache, res.Wrote)
	}
	if *fix {
		// One line a finding, its text on that line, so a landing log
		// greps them: grep "^residue: unfixed: ".
		for _, f := range res.Findings {
			fmt.Printf("residue: unfixed: %s: %s\n", f.Rule, strings.Join(strings.Fields(f.Text), " "))
		}
	}
	if res.Failed > 0 {
		what := "found something"
		if *fix {
			what = "found what -fix cannot fix; each \"residue: unfixed: \" line above needs a person"
		}
		fmt.Fprintf(os.Stderr, "residue: %d of %d rules %s\n", res.Failed, len(residue.Rules), what)
		os.Exit(1)
	}
}
