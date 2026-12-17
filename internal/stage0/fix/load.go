package fix

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0front"
)

// Source is the Checker of a program of one source file, keyed by key.
func Source(key string) Checker {
	return func(texts map[string]string, opts check.Options) (Outcome, error) {
		text, ok := texts[key]
		if !ok {
			return Outcome{}, fmt.Errorf("fix: no text for %s", key)
		}
		a := stage0front.CheckOptions(text, opts)
		var out Outcome
		for _, d := range a.Diagnostics {
			out.Diagnostics = append(out.Diagnostics, Diagnostic{File: key, Diagnostic: d})
		}
		for _, c := range a.Clauses() {
			out.Clauses = append(out.Clauses, clause(key, c))
		}
		return out, nil
	}
}

// Dir is the Checker of the program in the folder dir (absolute): the
// package and the local packages it imports, keyed by absolute path.
func Dir(dir string) Checker { return DirWith(nil, dir) }

// DirWith is Dir through the run's shared session (Options.Session) when
// there is one: a package it already checked with these texts and options
// is taken, not checked again.
func DirWith(s *stage0front.CheckSession, dir string) Checker {
	return func(texts map[string]string, opts check.Options) (Outcome, error) {
		a, err := checkDirOptions(s, dir, texts, opts)
		if err != nil {
			return Outcome{}, err
		}
		paths := a.SourcePaths()
		key := func(rel string) string {
			if abs, ok := paths[rel]; ok {
				return abs
			}
			return rel
		}
		var out Outcome
		for _, d := range a.Diagnostics {
			out.Diagnostics = append(out.Diagnostics, Diagnostic{File: key(d.File), Diagnostic: d})
		}
		for _, c := range a.Clauses() {
			out.Clauses = append(out.Clauses, clause(key(c.File), c))
		}
		return out, nil
	}
}

func clause(key string, c stage0front.Clause) Diagnostic {
	fix := c.Fix
	d := Diagnostic{File: key}
	d.Fix = &fix
	return d
}

// Load reads the program at path, a source file or a package folder: its
// texts by key and its Checker.
func Load(path string) (map[string]string, Checker, error) { return LoadWith(nil, path) }

// LoadWith is Load reading a folder through the run's shared session
// (Options.Session) when there is one.
func LoadWith(s *stage0front.CheckSession, path string) (map[string]string, Checker, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, nil, err
		}
		return map[string]string{abs: string(data)}, Source(abs), nil
	}
	a, err := checkDir(s, abs)
	if err != nil {
		return nil, nil, err
	}
	generated := a.FileAssetSources()
	texts := map[string]string{}
	for _, p := range a.SourcePaths() {
		if generated[p] {
			// The text a file asset's mapper generated is no file on
			// disk (the asset's path with ".ergo" appended), so there is
			// nothing here for a fix to read or rewrite.
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, err
		}
		texts[p] = string(data)
	}
	return texts, DirWith(s, abs), nil
}
