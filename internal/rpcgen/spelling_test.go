package rpcgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/cligen"
	"ergo.local/prototype/internal/rpcgen"
	"ergo.local/prototype/internal/sketch/fix"
	"ergo.local/prototype/internal/sketchfront"
)

// TestGeneratedSpellsShort: the packages ergo gen rpc and ergo gen cli
// write are already in the one spelling ergo fix writes (OPTION-ONE): fix,
// run on them with their generated mark taken off, changes nothing. A
// generated file keeps its bytes (fix leaves it alone and gen --check
// compares them), so a generator that wrote a long form would leave it
// long for good. The contracts are TestCliArgsRoundTrip's (Options and
// slices of a basic, records two deep), each with its rpc package, and
// with json.Optional fields (TestMcpArgumentsRoundTrip's) every other
// seed, for the rpc walkers' json.Present arm. The seeds run until every
// short form a generator writes is reached: an rpc walker's Some arm
// binding the payload, its json.Present arm without type arguments, the
// cli's Print of an Option, its argText, and flag.Command literals. It
// checks only: no Go is built.
func TestGeneratedSpellsShort(t *testing.T) {
	// The forms, as the formatted output reads with its tabs taken out.
	reach := map[string]string{
		"rpc Some arm":    "case Some{Value: x}:",
		"rpc Present arm": "case json.Present as x:",
		"cli Print":       "case Some{Value: s}:\nout = out.Append(",
		"cli argText":     "case Some{Value: s}:\ns\n",
		"cli Command":     "flag.Command{Name: ",
	}
	reached := map[string]bool{}
	for seed := uint64(1); seed <= 40 && len(reached) < len(reach); seed++ {
		optional := seed%2 == 0
		p := newProgramOf(seed, optional)
		dir := t.TempDir()
		files := p.files()
		for name, src := range files {
			if !strings.HasPrefix(name, "probe/") {
				writeFile(t, filepath.Join(dir, name), src)
			}
		}
		gen := map[string]bool{}
		var genDirs []string
		write := func(pkgDir, sub string, out map[string]string) {
			genDirs = append(genDirs, filepath.Join(pkgDir, sub))
			for name, src := range out {
				path := filepath.Join(pkgDir, sub, name)
				files[strings.TrimPrefix(path, dir+"/")] = src
				// Unmarked, so fix reads the file as it reads any other.
				writeFile(t, path, strings.Replace(src, " DO NOT EDIT.", " (unmarked).", 1))
				gen[path] = true
				flat := strings.ReplaceAll(src, "\t", "")
				for k, form := range reach {
					if strings.Contains(flat, form) {
						reached[k] = true
					}
				}
			}
		}
		for _, c := range p.contracts {
			pkgDir := filepath.Join(dir, c.pkg())
			a, err := sketchfront.CheckDir(pkgDir)
			if err != nil || a.Root().Package == nil {
				t.Fatalf("seed %d: contract %s does not check: %v %v\n%s", seed, c.pkg(), err, a.Diagnostics, sources(files))
			}
			path := "loop/" + c.pkg()
			rpc, err := rpcgen.Generate(a.Root().Package, path, "Svc")
			if err != nil {
				t.Fatalf("seed %d: ergo gen rpc %s: %v\n%s", seed, c.pkg(), err, sources(files))
			}
			write(pkgDir, rpc.Dir, rpc.Files)
			if optional {
				continue // the CLI has no form for a json.Optional
			}
			cli, err := cligen.Generate(a.Root().Package, path, "Svc", path+"/"+rpc.Dir)
			if err != nil {
				t.Fatalf("seed %d: ergo gen cli %s: %v\n%s", seed, c.pkg(), err, sources(files))
			}
			write(pkgDir, cli.Dir, cli.Files)
		}
		// fix leaves a program that does not check as it is, so each
		// generated package must check for the spelling to be read.
		for _, d := range genDirs {
			a, err := sketchfront.CheckDir(d)
			if err != nil || len(a.Diagnostics) > 0 {
				t.Fatalf("seed %d: %s does not check: %v %v\n%s", seed, strings.TrimPrefix(d, dir+"/"), err, a.Diagnostics, sources(files))
			}
		}
		rep, err := fix.RunSpelling(fix.Options{Paths: []string{dir}})
		if err != nil {
			t.Fatal(err)
		}
		var long []string
		for _, s := range rep.Sites {
			if gen[s.File] {
				long = append(long, fmt.Sprintf("%s:%d:%d: %s -> %s", strings.TrimPrefix(s.File, dir+"/"), s.Line, s.Col, s.From, s.To))
			}
		}
		for _, u := range rep.Unchecked {
			if gen[u] || strings.HasPrefix(u, dir) {
				long = append(long, "does not check: "+strings.TrimPrefix(u, dir+"/"))
			}
		}
		if len(long) > 0 {
			t.Errorf("seed %d: the generated packages are not in the one spelling:\n%s\n%s", seed, strings.Join(long, "\n"), sources(files))
		}
	}
	for k, form := range reach {
		if !reached[k] {
			t.Errorf("no seed reached the %s (%q)", k, form)
		}
	}
}
