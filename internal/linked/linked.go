// Package linked writes the Go of the Ergo packages the ergo binary links
// (docs/tooling.md, Linked Ergo packages). A feature written in Ergo
// reaches the binary as checked-in Go: its Ergo source is a module (by
// default under internal/linked/<name>/ergo; the compiler's packages are
// the module compiler/), `go run ./scripts/linked` lowers it into
// internal/linked/<name>/<name>.go, and Go packages call the exported Go
// functions. A row with IR set lowers through the IR (lower.LowerIRLibrary:
// the library form of `ergo lib`, with IR bodies) and writes the
// derivative's Go text of what it compiled (irspike.LibraryText; capstone
// §12 Decided 5); the others lower with lower.LowerLibrary (the lowering
// `ergo lib` uses). The Go is generated, never edited: TestLinkedGoIsFresh
// fails when the checked-in files differ from what Generate writes now.
//
// A command line in such a module (code's codecli) is checked-in Ergo that
// the `gen codecli` task of ergo.work writes with `ergo gen cli`; Generate
// reads it like the module's other sources.
//
// One list, one generator, one test: every Ergo package the binary links
// is a row of Packages. The package lasts through capstone S4; at S5
// `ergo` is compiler/cmd/ergo, built from the seed, and it is deleted.
package linked

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/experimental/irspike"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0front"
)

// Package is one Ergo module the binary links.
type Package struct {
	// Name is the Go package name and the folder internal/linked/<Name>.
	Name string
	// Source is the module's folder from the repository root; "" is
	// internal/linked/<Name>/ergo.
	Source string
	// Exports is the package, by folder in the module, whose exported
	// functions become the Go functions; "" is the module's root package.
	Exports string
	// IR lowers the module through the IR and writes the patched
	// compile's Go text of it; false lowers it with lower.LowerLibrary.
	IR bool
}

// Packages are the Ergo packages the ergo binary links.
var Packages = []Package{
	// ergo code (SEMTOOLS SEM1): std code's Reader over the fact tables.
	{Name: "code"},
	// ergo graph (CI-SELECT GRAPH-STD): std codegraph over the graph rows.
	{Name: "graph"},
	// The compiler written in Ergo, one package so the binary links
	// compiler/syntax once (capstone S1d): the formatter (S1a, S2c), which
	// internal/hostsyntax calls, and compiler/syntax/dump's entries passed
	// through compiler/api (S2a, S2b), which syntax.Parse decodes since
	// S2d: the columns, the tokens, the failure and the canonical dumps the
	// decoder property compares.
	{Name: "compiler", Source: "compiler", Exports: "api", IR: true},
	// ergo record, query, replay, bench and ps (OBS-API): the obs command
	// line over this host (compiler/obs/host), while the Go ergo lives.
	{Name: "obs", Source: "compiler", Exports: "obs/host", IR: true},
}

// Module is the Go module path of the repository.
const Module = "github.com/cevr/ergo"

// Dir is the folder of p, from the repository root.
func (p Package) Dir() string { return path.Join("internal/linked", p.Name) }

// ModuleDir is the folder of p's Ergo module, from the repository root.
func (p Package) ModuleDir() string {
	if p.Source != "" {
		return p.Source
	}
	return path.Join(p.Dir(), "ergo")
}

// Generate is every file that p's generation writes, by path from the
// repository root root: the lowered package (Go) and the assets it
// embeds.
func Generate(root string, p Package) (map[string][]byte, error) {
	out := map[string][]byte{}
	source := filepath.Join(root, filepath.FromSlash(p.ModuleDir()))
	module, err := readModule(source)
	if err != nil {
		return nil, fmt.Errorf("linked %s: %w", p.Name, err)
	}
	a, err := checkModule(module, p.Exports)
	if err != nil {
		return nil, fmt.Errorf("linked %s: %w", p.Name, err)
	}
	if len(a.Diagnostics) > 0 {
		return nil, fmt.Errorf("linked %s: %s does not check: %v", p.Name, source, a.Diagnostics[0])
	}
	var text []byte
	var assets []lower.File
	if p.IR {
		text, assets, err = irText(a, p)
	} else {
		text, assets, err = libraryText(a, p)
	}
	if err != nil {
		return nil, err
	}
	// gofmt to its fixed point: one pass leaves a /*line*/ comment before
	// a union's marker method on the method's line, and a second pass
	// moves it, so the gate's gofmt step and the checked-in file would
	// disagree (the 36 lines of codego-stale.md, SELFHOST-MERGE).
	src, err := gofmtFixpoint(text)
	if err != nil {
		return nil, fmt.Errorf("linked %s: gofmt: %w", p.Name, err)
	}
	out[path.Join(p.Dir(), p.Name+".go")] = src
	// An asset a package embeds (embed.File) sits beside the Go that embeds
	// it, under assets/, as the lowering names it.
	for _, f := range assets {
		out[path.Join(p.Dir(), f.Path)] = f.Data
	}
	return out, nil
}

// irText is the patched compile's Go text of a lowered through the IR,
// and the assets it embeds.
func irText(a stage0front.Analysis, p Package) ([]byte, []lower.File, error) {
	unit, err := stage0front.IRSpikeUnit(a, "")
	if err != nil {
		return nil, nil, fmt.Errorf("linked %s: %w", p.Name, err)
	}
	unit.NoFallback = os.Getenv("ERGO_FALLBACK") != "on"
	files, _, err := lower.LowerIRLibrary(unit, p.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("linked %s: %w", p.Name, err)
	}
	_, tc, err := irspike.ErgoToolchains()
	if err != nil {
		return nil, nil, fmt.Errorf("linked %s: the patched toolchain: %w", p.Name, err)
	}
	var stderr strings.Builder
	text, err := irspike.LibraryText(files, tc, p.Name, &stderr)
	if err != nil {
		return nil, nil, fmt.Errorf("linked %s: %w\n%s", p.Name, err, stderr.String())
	}
	return text, assetsOf(files), nil
}

// libraryText is the Go of a as `ergo lib` lowers it (lower.LowerLibrary),
// and the assets it embeds.
func libraryText(a stage0front.Analysis, p Package) ([]byte, []lower.File, error) {
	files, err := stage0front.Library(a, "", path.Join(Module, p.Dir()), p.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("linked %s: %w", p.Name, err)
	}
	for _, f := range files {
		if f.Path == p.Name+".go" {
			return f.Data, assetsOf(files), nil
		}
	}
	return nil, nil, fmt.Errorf("linked %s: the lowering wrote no %s.go", p.Name, p.Name)
}

// assetsOf is the asset files of a lowering's files (those under assets/).
func assetsOf(files []lower.File) []lower.File {
	var out []lower.File
	for _, f := range files {
		if strings.HasPrefix(f.Path, "assets/") {
			out = append(out, f)
		}
	}
	return out
}

// gofmtFixpoint formats src until gofmt leaves it unchanged.
func gofmtFixpoint(src []byte) ([]byte, error) {
	for range 4 {
		next, err := format.Source(src)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(next, src) {
			return src, nil
		}
		src = next
	}
	return nil, errors.New("gofmt does not reach a fixed point in 4 passes")
}

// Sorted is the paths of files in order.
func Sorted(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for p := range files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}
