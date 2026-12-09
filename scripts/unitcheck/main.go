// Command unitcheck reads a swarm unit JSON file directly (the 19/20-key
// array the planners write) and judges one unit: plan says whether its red
// line is a real red at its base and whether its writable paths can reach
// the failure; done runs the line and tees the output; accept checks the
// unit commit against its writable paths and bump flag before a detached
// merge, then runs the done line and the accept commands.
//
//	unitcheck plan   -units FILE -id ID [-repo DIR]
//	unitcheck done   -units FILE -id ID [-repo DIR] [-out FILE]
//	unitcheck accept -units FILE -id ID -head HASH [-merge REF] [-repo DIR]
//
// The tool adds no second spec format: the keys are the ones the unit files
// already carry, and the class key alone is optional: "class" in today's
// files, "cls" in the older ones, never both.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "plan":
		return runPlan(args[1:], stdout, stderr)
	case "done":
		return runDone(args[1:], stdout, stderr)
	case "accept":
		return runAccept(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unitcheck: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: unitcheck plan|done|accept -units FILE -id ID [-repo DIR]")
	fmt.Fprintln(w, "  plan   [-skip-run] [-timeout DUR]      red-at-base, timeout, bump and path-reachability checks")
	fmt.Fprintln(w, "  done   [-out FILE] [-timeout DUR]      run the done line and tee its output")
	fmt.Fprintln(w, "  accept -head HASH [-merge REF] [-timeout DUR]   diff, bump, case _ and merge checks, then the lines")
}

// unitFlags are the flags every subcommand shares.
type unitFlags struct {
	units, id, repo string
}

func addUnitFlags(fs *flag.FlagSet) *unitFlags {
	u := &unitFlags{}
	fs.StringVar(&u.units, "units", "", "swarm unit JSON file")
	fs.StringVar(&u.id, "id", "", "unit ID in the file")
	fs.StringVar(&u.repo, "repo", ".", "git checkout to judge")
	return u
}

// load loads the unit after the flags parse, writing a usage error for a
// missing flag.
func (u *unitFlags) load(stderr io.Writer) (unit, bool) {
	if u.units == "" || u.id == "" {
		fmt.Fprintln(stderr, "unitcheck: -units and -id are required")
		return unit{}, false
	}
	un, err := loadUnit(u.units, u.id)
	if err != nil {
		fmt.Fprintf(stderr, "unitcheck: %v\n", err)
		return unit{}, false
	}
	abs, err := filepath.Abs(u.repo)
	if err != nil {
		fmt.Fprintf(stderr, "unitcheck: %v\n", err)
		return unit{}, false
	}
	u.repo = abs
	return un, true
}

const defaultTimeout = 45 * time.Minute

// shellPath is the shell every unit line runs under.
const shellPath = "sh"
