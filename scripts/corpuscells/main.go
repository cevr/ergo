// Command corpuscells prints the AST shape table of production Ergo and
// the oracle corpora, and names every production cell the oracle never
// writes.
//
// A CELL line is
//
//	CELL Kind/Context/Shape prod=P oracle=O status=COVERED|UNCOVERED
//
// where prod counts the shape in compiler/, std/, modules/ and examples/
// (testdata excluded) and oracle counts it in the programs of
// compiler/nb2/testdata/agree-programs.txt and the Ergo sources embedded in
// internal/selfhostcheck/*_agree_test.go. A generated corpus joins the
// oracle with -extra DIR, the srcgen programs the generator draws.
//
// Usage, from the repository root:
//
//	go run ./scripts/corpuscells [-root DIR] [-extra DIR]...
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root")
	var extras listFlag
	flag.Var(&extras, "extra", "a directory of generated programs to count as oracle (repeatable)")
	flag.Parse()
	if err := run(*root, extras, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "corpuscells:", err)
		os.Exit(1)
	}
}

func run(root string, extras []string, w io.Writer) error {
	c, err := Load(root, extras)
	if err != nil {
		return err
	}
	rows := Build(c.Prod, c.Oracle)
	uncovered := 0
	for _, r := range rows {
		if r.Uncovered() {
			uncovered++
		}
		fmt.Fprintf(w, "CELL %s prod=%d oracle=%d status=%s\n", r.Key(), r.Prod, r.Oracle, r.Status())
	}
	fmt.Fprintf(w, "summary cells=%d covered=%d uncovered=%d prod_programs=%d oracle_programs=%d\n",
		len(rows), len(rows)-uncovered, uncovered, len(c.Prod), len(c.Oracle))
	return nil
}

// listFlag is a repeatable string flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }
