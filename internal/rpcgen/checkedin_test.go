package rpcgen_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/apigen"
	"github.com/cevr/ergo/internal/genmark"
	"github.com/cevr/ergo/internal/rpcgen"
	"github.com/cevr/ergo/internal/stage0front"
)

// TestCheckedInRPCIsCurrent holds every rpc folder the repository checks in
// (a folder whose marker is kind rpc) to what rpcgen writes for its subject
// now, as TestLinkedGoIsFresh holds the linked Go: a change to the
// generator that changes its output fails here, in the generator's own
// suite, until the folders are written again by `ergo task gen`. Without it
// only the gate's generated-files step saw a stale folder, and a landing
// that ran this package's tests but not that step kept three stale rpc
// folders for days (ATLAS-SERVE-CORE r8; mutant rpc-checked-in-edited).
func TestCheckedInRPCIsCurrent(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var folders []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".work", "node_modules", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == genmark.Name {
			folders = append(folders, filepath.Dir(p))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, folder := range folders {
		m, ok, err := genmark.Read(folder)
		if err != nil {
			t.Fatal(err)
		}
		if !ok || m.Kind != "rpc" {
			continue
		}
		seen++
		rel, _ := filepath.Rel(root, folder)
		if len(m.Subjects) != 1 {
			t.Errorf("%s: an rpc folder has one subject, not %d", rel, len(m.Subjects))
			continue
		}
		path, op, ok := genmark.SplitSubject(m.Subjects[0])
		if !ok {
			t.Errorf("%s: subject %q is not PATH.NAME", rel, m.Subjects[0])
			continue
		}
		analysis, err := stage0front.CheckDir(filepath.Dir(folder))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		pkg := analysis.Root().Package
		if pkg == nil {
			t.Errorf("%s: its subject's package does not check", rel)
			continue
		}
		hub, err := apigen.Generate(pkg, path, op)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		out, err := rpcgen.Generate(pkg, path, op, path+"/"+hub.Dir)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		var stale []string
		for name, text := range out.Written() {
			have, err := os.ReadFile(filepath.Join(folder, name))
			if err != nil || string(have) != text {
				stale = append(stale, name)
			}
		}
		slices.Sort(stale)
		if len(stale) > 0 {
			t.Errorf("%s is stale (%s): run ergo task gen", rel, strings.Join(stale, ", "))
		}
	}
	if seen == 0 {
		t.Fatal("no checked-in rpc folder found; the walk is broken")
	}
}
