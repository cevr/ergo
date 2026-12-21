package main

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A C row (compiler/nativert's runtime) is compiled as a Go row is, so a
// mutant that does not compile is invalid, never killed by its make
// target's compile step (GT-COMPILE). Each C file it reaches, the file or
// the .c files of its folder that include the mutated header, directly or
// through another header there, is checked with the compiler and the flags
// of the folder's Makefile ($(CC) $(CFLAGS) -fsyntax-only), hosted and with
// $(FREE_FLAGS) (nativert's freestanding build). A file that fails one way
// on the unmutated tree too is that way's baseline, not the mutant.

// cFile says whether file is C source or a C header.
func cFile(file string) bool {
	return strings.HasSuffix(file, ".c") || strings.HasSuffix(file, ".h")
}

// cError is a C compiler's error line: FILE:LINE:COL: error: message.
var cError = regexp.MustCompile(`(?m)^\S+\.[ch]:\d+(:\d+)?: (fatal )?error: .*$`)

// cSyntaxRules are the targets the runner adds to the folder's Makefile
// (make -f Makefile -f this): its own compiler and flags check one file.
const cSyntaxRules = `ergo-mutants-hosted:
	$(CC) $(CFLAGS) -fsyntax-only $(ERGO_MUTANTS_C)
ergo-mutants-free:
	$(CC) $(CFLAGS) $(FREE_FLAGS) -fsyntax-only $(ERGO_MUTANTS_C)
`

// compilesC is compiles for a C row: why the mutated file at path does not
// compile where the unmutated one does, or "". It leaves the mutant
// applied.
func (w *worker) compilesC(ctx context.Context, file, path string, original []byte) string {
	dir := filepath.Dir(path)
	makefile := ""
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			makefile = name
			break
		}
	}
	if makefile == "" {
		return "" // no Makefile: no flags to compile it with
	}
	rules := filepath.Join(w.bin, "ergo-mutants-c.mk")
	if err := os.WriteFile(rules, []byte(cSyntaxRules), 0o644); err != nil {
		w.err = errors.Join(w.err, err)
		return ""
	}
	units := cUnits(dir, path)
	check := func(only map[string]bool) map[string]string {
		failed := map[string]string{}
		for _, unit := range units {
			for _, way := range []string{"hosted", "free"} {
				key := way + " " + unit
				if only != nil && !only[key] {
					continue
				}
				argv := []string{"make", "-s", "-C", dir, "-f", makefile, "-f", rules, "ergo-mutants-" + way, "ERGO_MUTANTS_C=" + unit}
				if o := w.e.exec(ctx, dir, argv, w.e.env(), buildFloor); o.reason != "" {
					failed[key] = cmp.Or(cError.FindString(o.tail), firstLine(o.tail))
				}
			}
		}
		return failed
	}
	mutated := check(nil)
	if len(mutated) == 0 || ctx.Err() != nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		w.err = errors.Join(w.err, err)
		return ""
	}
	now, err := os.ReadFile(path)
	if err != nil {
		w.err = errors.Join(w.err, err)
		return ""
	}
	if err := os.WriteFile(path, original, info.Mode().Perm()); err != nil {
		w.err = errors.Join(w.err, err)
		return ""
	}
	only := map[string]bool{}
	for key := range mutated {
		only[key] = true
	}
	base := check(only)
	if err := os.WriteFile(path, now, info.Mode().Perm()); err != nil {
		w.err = errors.Join(w.err, err)
	}
	for _, key := range slices.Sorted(maps.Keys(mutated)) {
		if _, red := base[key]; !red {
			return "does not compile (" + key + "): " + mutated[key]
		}
	}
	return "" // every failure is the unmutated tree's too
}

// cUnits are the .c files of dir that the C file reaches: itself,
// or for a header the .c files that include it, directly or through
// another header of dir (#include "name").
func cUnits(dir, file string) []string {
	base := filepath.Base(file)
	if strings.HasSuffix(base, ".c") {
		return []string{base}
	}
	entries, _ := os.ReadDir(dir)
	texts := map[string]string{}
	for _, e := range entries {
		if n := e.Name(); !e.IsDir() && cFile(n) {
			if data, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
				texts[n] = string(data)
			}
		}
	}
	reached := map[string]bool{base: true}
	for grew := true; grew; {
		grew = false
		for n, text := range texts {
			if reached[n] {
				continue
			}
			for h := range reached {
				if strings.HasSuffix(h, ".h") && strings.Contains(text, `#include "`+h+`"`) {
					reached[n], grew = true, true
					break
				}
			}
		}
	}
	var units []string
	for n := range reached {
		if strings.HasSuffix(n, ".c") {
			units = append(units, n)
		}
	}
	slices.Sort(units)
	return units
}
