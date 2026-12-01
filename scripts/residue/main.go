// Command residue runs the rules of the tracked tree (internal/residue) at
// the repository root: what a document, a list, a spelling or a file's
// place must be. It prints each finding as "RULE: text" and exits 1 if
// there is one, and it writes no file of the tree. With -fix it first
// fixes in place what a tool can fix (a stale allow row, a missing docs
// row, a derived list) and prints only what a person must decide. It keeps its
// answers in Ergo's one store (residue/), so a run after an edit reruns
// only the rules the edit reaches. Run it from the repository root:
// go run ./scripts/residue [-fix].
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ergo.local/prototype/internal/residue"
	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/store"
)

func main() {
	fix := flag.Bool("fix", false, "rewrite what a tool can fix (stale rows, derived lists) before checking")
	flag.Parse()
	top, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "residue: run it inside the repository:", err)
		os.Exit(2)
	}
	repo := strings.TrimSpace(string(top))
	file := ""
	cache, err := build.DefaultRoot()
	if err == nil {
		sum := sha256.Sum256([]byte(repo))
		file = filepath.Join(cache, residue.StoreDir, hex.EncodeToString(sum[:8]))
	}
	res, err := residue.Run(repo, os.Stdout, residue.Options{Store: file, Fix: *fix})
	if err != nil {
		fmt.Fprintln(os.Stderr, "residue:", err)
		os.Exit(2)
	}
	if file != "" {
		store.Wrote(cache, res.Wrote)
	}
	if res.Failed > 0 {
		fmt.Fprintf(os.Stderr, "residue: %d of %d rules found something\n", res.Failed, len(residue.Rules))
		os.Exit(1)
	}
}
