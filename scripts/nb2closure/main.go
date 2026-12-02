// Command nb2closure prints the build closure of an Ergo command package:
// the packages its build compiles (compiler, std, modules), the functions
// of each, the "import go" sites, and for each package the shortest import
// chain that pulls it in, with the declaration that names the last import.
// It is the self-host scoreboard's denominator (compiler/cmd/ergo) and the
// lean command's guard (compiler/cmd/ergo-nb2, main_test.go).
//
// Use: go run ./scripts/nb2closure [-cut from=to]... <cmd dir> [more roots...]
// (-cut leaves an import edge out: the closure once that edge is cut).
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

type cutFlags []string

func (c *cutFlags) String() string     { return strings.Join(*c, ",") }
func (c *cutFlags) Set(v string) error { *c = append(*c, v); return nil }

func main() {
	var cuts cutFlags
	flag.Var(&cuts, "cut", "leave out the import edge from=to (repeatable)")
	flag.Parse()
	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "use: nb2closure [-cut from=to]... <cmd dir> [more roots...]")
		os.Exit(2)
	}
	c, err := OfCut(".", cuts, flag.Args()...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nb2closure:", err)
		os.Exit(1)
	}
	fmt.Print(Report(c))
}

// Report is the closure as Markdown.
func Report(c Closure) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Build closure of %s\n\n", strings.Join(c.Roots, ", "))
	if len(c.Cuts) > 0 {
		fmt.Fprintf(&b, "Projection: with the import edges %s cut.\n\n", strings.Join(c.Cuts, ", "))
	}
	fmt.Fprintf(&b, "| group | packages | functions compiled |\n|---|---|---|\n")
	for _, k := range []string{"compiler", "std", "module"} {
		n, f := c.Count(k)
		fmt.Fprintf(&b, "| %s | %d | %d |\n", k, n, f)
	}
	n, f := c.Count("")
	fmt.Fprintf(&b, "| **all** | **%d** | **%d** |\n\n", n, f)
	for _, k := range []string{"compiler", "std"} {
		gi := c.GoImports(k)
		fmt.Fprintf(&b, "import go sites in %s packages: %d\n\n", k, len(gi))
		for _, g := range gi {
			fmt.Fprintf(&b, "- %s\n", g)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## Packages\n\n| package | kind | functions compiled / declared | shortest chain (via the declaration that names the last import) |\n|---|---|---|---|\n")
	for _, p := range c.Pkgs {
		via := ""
		if len(p.Chain) > 1 {
			parent, _ := c.Pkg(p.Chain[len(p.Chain)-2])
			via = " (" + parent.Deps[p.Path] + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %d / %d | %s%s |\n", p.Path, p.Kind, p.Funcs, p.AllFuncs, strings.Join(p.Chain, " -> "), via)
	}
	return b.String()
}
