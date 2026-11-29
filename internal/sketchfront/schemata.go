package sketchfront

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ergo.local/prototype/internal/schemata"
	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/sketch/lower"
)

// A mutant schemata build (schemata.SpecEnv): every Build of a program
// that reads a file of the spec links the program with the spec's
// mutants of it folded in behind schemata.SwitchEnv, by the source
// lowering (the fold switches Go function bodies, which an IR body would
// replace), and writes what it folded into the spec's notes folder. A
// spec it cannot read, or a program none of its mutants changes, builds
// as before.

// buildFolded is Build with the spec at specPath folded in; ok is false
// when the spec does not apply (no program, an unreadable spec, no
// mutant in the program), and Build goes on as before.
func buildFolded(a Analysis, req BuildRequest, specPath string) (build.Module, bool, error) {
	if a.program == nil || a.program.checked == "" {
		return build.Module{}, false, nil
	}
	data, err := os.ReadFile(specPath)
	if err != nil {
		return build.Module{}, false, nil
	}
	var spec schemata.Spec
	if json.Unmarshal(data, &spec) != nil {
		return build.Module{}, false, nil
	}
	var mine []schemata.SpecVariant
	for _, v := range spec.Variants {
		if a.program.holds(v.File) {
			mine = append(mine, v)
		}
	}
	if len(mine) == 0 {
		return build.Module{}, false, nil
	}
	folded := req
	folded.IR, folded.NoFallback = false, false
	unit, err := foldUnit(a, folded)
	if err != nil {
		return build.Module{}, true, err
	}
	input, err := unitInput(unit, analysisDependencies(a), folded)
	if err != nil {
		return build.Module{}, true, err
	}
	sum := sha256.New()
	for _, v := range mine {
		fmt.Fprintf(sum, "%d %q %q %d:%s\n", v.ID, v.Name, v.File, len(v.Source), v.Source)
	}
	input.Emitter += "+schemata"
	input.Flags = append(input.Flags, "schemata="+hex.EncodeToString(sum.Sum(nil)))
	module, err := req.Cache.Module(input, func() ([]build.File, error) {
		base, err := lowerUnit(a, unit, foldLowering(folded))
		if err != nil {
			return nil, err
		}
		files, note := foldVariants(a, folded, base, mine)
		note.Program, note.Mode = req.Source, string(req.Mode)
		data, err := json.MarshalIndent(note, "", "  ")
		if err != nil {
			return nil, err
		}
		out := make([]build.File, 0, len(files)+1)
		for _, f := range files {
			out = append(out, build.File{Path: f.Path, Data: f.Data})
		}
		// The note rides in the module, so a reused module reports
		// what its first build folded.
		return append(out, build.File{Path: schemataNoteFile, Data: data}), nil
	})
	if err != nil {
		return build.Module{}, true, err
	}
	if data, err := os.ReadFile(filepath.Join(module.Dir, schemataNoteFile)); err == nil {
		writeNote(specPath, module.Key, data)
	}
	return module, true, link(module, req)
}

// schemataNoteFile is the note's file in a folded module; go build reads
// no .json file.
const schemataNoteFile = "ergo-schemata.json"

// foldUnit is the unit a folded build lowers: emission's, with the
// lowering fixed by foldLowering.
func foldUnit(a Analysis, req BuildRequest) (lower.Unit, error) {
	unit, _, _, err := emission(a, req)
	return unit, err
}

// foldLowering is the one lowering of a folded build and of each of its
// mutants: the package split of the source lowering, never shards or a
// single file, so the baseline and every mutant lower to the same files
// and differ in function bodies alone; no rewrite-law ledger, whose
// rewrites a mutant may not keep.
func foldLowering(req BuildRequest) func(lower.Unit) ([]lower.File, error) {
	return splitLowerer(req.Mode == build.ModeTest, false, false)
}

// holds says whether the program reads the file at abs: one of its
// packages' files, or a std file (which the overlay replaces in the std
// the program imports).
func (p *program) holds(abs string) bool {
	if _, ok := p.file(filepath.Clean(abs)); ok {
		return true
	}
	return strings.Contains(filepath.ToSlash(abs), "/internal/sketch/std/")
}

// foldVariants lowers the program once per mutant, with its file
// replaced, and folds the mutants whose Go differs from base in function
// bodies alone (schemata.Fold). A mutant that does not check, does not
// lower, or changes the lowered files' set is left out with why.
func foldVariants(a Analysis, req BuildRequest, base []lower.File, variants []schemata.SpecVariant) ([]lower.File, schemata.Note) {
	note := schemata.Note{Isolated: map[int]string{}}
	baseFiles := make([]schemata.File, len(base))
	paths := make([]string, len(base))
	for i, f := range base {
		baseFiles[i] = schemata.File{Path: f.Path, Data: f.Data}
		paths[i] = f.Path
	}
	slices.Sort(paths)
	var folds []schemata.Variant
	for _, v := range variants {
		av, err := checkDirFull(OverlayFS(map[string]string{filepath.Clean(v.File): v.Source}), a.program.checked, a.program.platform, a.program.rootCheck.modCache, a.program.rootCheck.opts, nil)
		if err != nil {
			note.Isolated[v.ID] = "the mutated program does not load: " + err.Error()
			continue
		}
		if len(av.Diagnostics) > 0 {
			note.Isolated[v.ID] = "the mutated program does not check: " + av.Diagnostics[0].Code + " " + av.Diagnostics[0].Message
			continue
		}
		unit, err := foldUnit(av, req)
		if err != nil {
			note.Isolated[v.ID] = "the mutated program does not lower: " + err.Error()
			continue
		}
		files, err := lowerUnit(av, unit, foldLowering(req))
		if err != nil {
			note.Isolated[v.ID] = "the mutated program does not lower: " + err.Error()
			continue
		}
		got := make([]string, len(files))
		vf := make([]schemata.File, len(files))
		for i, f := range files {
			got[i] = f.Path
			vf[i] = schemata.File{Path: f.Path, Data: f.Data}
		}
		slices.Sort(got)
		if !slices.Equal(got, paths) {
			note.Isolated[v.ID] = "the mutant changes the lowered files' set"
			continue
		}
		folds = append(folds, schemata.Variant{ID: v.ID, Name: v.Name, Files: vf})
	}
	res := schemata.Fold(baseFiles, folds)
	for id, why := range res.Isolated {
		note.Isolated[id] = why
	}
	for id := range res.Folded {
		note.Folded = append(note.Folded, id)
	}
	slices.Sort(note.Folded)
	changed := map[string][]byte{}
	for _, f := range res.Files {
		changed[f.Path] = f.Data
	}
	out := make([]lower.File, len(base))
	for i, f := range base {
		if data, ok := changed[f.Path]; ok {
			f.Data = data
		}
		out[i] = f
	}
	return out, note
}

// writeNote writes a folded module's note into the spec's notes folder,
// by the module's key; a note it cannot write leaves the build alone.
func writeNote(specPath, key string, data []byte) {
	dir := schemata.NotesDir(specPath)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	sum := sha256.Sum256([]byte(key))
	_ = os.WriteFile(filepath.Join(dir, hex.EncodeToString(sum[:8])+".json"), data, 0o644)
}
