package lower

import (
	"bytes"
	"fmt"
	"sort"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

type stdOverlayProvider struct {
	ov *check.StdOverlay
}

func (p stdOverlayProvider) Import(path string) (*check.Package, error) {
	return check.Std.Import(path)
}

func (p stdOverlayProvider) StdOverride() *check.StdOverlay {
	return p.ov
}

func (p stdOverlayProvider) TrustsGo() (string, bool) {
	return "github.com/cevr/ergo/std", true
}

func lowerSourceShardsTwice(t *testing.T, src string) []File {
	t.Helper()
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, diags := check.Check("main", []*syntax.File{f}, nil)
	if len(diags) > 0 {
		t.Fatalf("check diagnostics: %v", diags)
	}
	u := Unit{
		Package: pkg,
		Files:   []*syntax.File{f},
		Sources: []Source{{Path: testSourcePath, Text: src}},
	}
	out, _, _, err := LowerIRShards(u, true)
	if err != nil {
		t.Fatalf("LowerIRShards: %v", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func lowerStdPkgShardsOnce(t *testing.T, pkgPath string, overrides map[string]map[string]string) []File {
	t.Helper()
	srcs, ok := stdlib.Package(pkgPath)
	if !ok {
		t.Fatalf("unknown std pkg %s", pkgPath)
	}
	names := make([]string, 0, len(srcs))
	for k := range srcs {
		names = append(names, k)
	}
	sort.Strings(names)
	files := make([]*syntax.File, 0, len(names))
	sources := make([]Source, 0, len(names))
	for _, name := range names {
		text := srcs[name]
		if ov := overrides[pkgPath]; ov != nil {
			if t2, ok := ov[name]; ok {
				text = t2
			}
		}
		f, err := syntax.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		f.Name = name
		files = append(files, f)
		sources = append(sources, Source{Path: fmt.Sprintf("/std/%s/%s", pkgPath, name), Text: text})
	}
	ov := check.StdOverlayImporter(overrides)
	pkg, diags := check.CheckTestOptions("github.com/cevr/ergo/std/"+pkgPath, files, stdOverlayProvider{ov: ov}, nil, check.Options{})
	if len(diags) > 0 {
		t.Fatalf("check %s diagnostics: %v", pkgPath, diags)
	}
	u := Unit{
		Package: pkg,
		Files:   files,
		Sources: sources,
	}
	out, _, _, err := LowerIRShards(u, true)
	if err != nil {
		t.Fatalf("LowerIRShards %s: %v", pkgPath, err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func assertFilesAgree(t *testing.T, label string, a, b []File) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s: file count differs: %d vs %d", label, len(a), len(b))
	}
	for i := range a {
		if a[i].Path != b[i].Path || !bytes.Equal(a[i].Data, b[i].Data) {
			t.Fatalf("%s: file %d (%s vs %s) differs", label, i, a[i].Path, b[i].Path)
		}
	}
}

// TestSecondBuildInOneProcessAgrees holds that checking and lowering a program
// reaching std/actor's WaitFor via LowerIRShards(u, true) twice in one process
// produces identical bytes and does not panic on the second build. Previously,
// std/actor's standalone claimReader (p.lawSelf) accumulated type-budget work
// across builds until exceeding TypeLimit(0), causing instantiate to return
// cache[0] (Decision[[]int, int]) for Change[S]/Changed[S] and panic in
// irBuilder.narrow. Mutant: lower-second-build-lawself-budgeted.
func TestSecondBuildInOneProcessAgrees(t *testing.T) {
	a1 := lowerSourceShardsTwice(t, envMemoSource)
	a2 := lowerSourceShardsTwice(t, envMemoSource)
	assertFilesAgree(t, "envMemoSource", a1, a2)

	uiSrcs, ok := stdlib.Package("ui")
	if !ok {
		t.Fatal("missing std/ui")
	}
	ov := map[string]map[string]string{"ui": {"changes.ergo": uiSrcs["changes.ergo"]}}
	u1 := lowerStdPkgShardsOnce(t, "ui", ov)
	u2 := lowerStdPkgShardsOnce(t, "ui", ov)
	assertFilesAgree(t, "std/ui", u1, u2)
}
