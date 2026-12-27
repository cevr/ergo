package stage0front

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// nativeOnlyTree is an in-memory tree of absolute paths.
type nativeOnlyTree fstest.MapFS

func nativeOnlyName(name string) string { return strings.TrimPrefix(filepath.ToSlash(name), "/") }

func (t nativeOnlyTree) ReadDir(dir string) ([]fs.DirEntry, error) {
	return fstest.MapFS(t).ReadDir(nativeOnlyName(dir))
}
func (t nativeOnlyTree) ReadFile(name string) ([]byte, error) {
	return fstest.MapFS(t).ReadFile(nativeOnlyName(name))
}
func (t nativeOnlyTree) Stat(name string) (fs.FileInfo, error) {
	return fstest.MapFS(t).Stat(nativeOnlyName(name))
}
func (t nativeOnlyTree) Lstat(name string) (fs.FileInfo, error) { return t.Stat(name) }

// TestNativeOnlyWalkIsTheRulesFixpoint holds NativeOnlyWalk to its rule
// over seeded programs of two modules, app requiring lib: a package is
// left out when it declares extern c (a func, or a type with no body) or
// imports a package that is left out, whichever module holds that one and
// whether or not the walk was given it; the others are kept, in order.
// The walk belongs to stage 0's loader, which no Ergo test reaches. It
// kills native-only-walk-keeps-extern-c,
// native-only-walk-keeps-importers-of-another-module and
// native-only-walk-of-a-part-keeps-importers.
func TestNativeOnlyWalkIsTheRulesFixpoint(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		r := rand.New(rand.NewSource(seed))
		tree := nativeOnlyTree{}
		write := func(name, text string) {
			tree[nativeOnlyName(name)] = &fstest.MapFile{Data: []byte(text), Mode: 0o644}
		}
		write("/w/app/ergo.mod", "module app\n")
		write("/w/app/go.mod", "module app\n\ngo 1.27\n\nrequire example.com/lib v0.0.0\n\nreplace example.com/lib => ../lib\n")
		write("/w/lib/ergo.mod", "module example.com/lib\n")
		write("/w/lib/go.mod", "module example.com/lib\n\ngo 1.27\n")
		// Packages 0 to 3 are lib's, 4 to 9 app's, in app/x and app/y. A
		// package imports earlier ones only: lib's import no app package.
		var paths, dirs []string
		imports := map[int][]int{}
		native := map[int]bool{}
		for i := range 10 {
			path, dir := fmt.Sprintf("example.com/lib/p%d", i), fmt.Sprintf("/w/lib/p%d", i)
			if i >= 4 {
				half := []string{"x", "y"}[i%2]
				path, dir = fmt.Sprintf("app/%s/p%d", half, i), fmt.Sprintf("/w/app/%s/p%d", half, i)
			}
			src := ""
			for j := range i {
				if r.Intn(5) == 0 {
					imports[i] = append(imports[i], j)
					src += "import " + paths[j] + "\n"
				}
			}
			src += fmt.Sprintf("\nfunc F%d() int32 { int32(1) }\n", i)
			switch r.Intn(12) {
			case 0:
				native[i] = true
				src += "\nextern c m type Db\n"
			case 1:
				native[i] = true
				src += "\nextern c m.abs func cAbs(x int32) int32 needs c.Foreign\n"
			}
			paths, dirs = append(paths, path), append(dirs, dir)
			write(dir+"/p.ergo", src)
		}
		for i := range 10 { // imports are earlier packages, so one pass is the fixpoint
			native[i] = native[i] || slices.ContainsFunc(imports[i], func(j int) bool { return native[j] })
		}
		under := []string{"app/", "app/x/", "app/y/"}[r.Intn(3)]
		var given []PackageTarget
		var keep, leave []string
		for i, p := range paths {
			if !strings.HasPrefix(p, under) {
				continue
			}
			given = append(given, PackageTarget{Path: p, Dir: dirs[i], Root: "/w/app"})
			if native[i] {
				leave = append(leave, p)
			} else {
				keep = append(keep, p)
			}
		}
		kept, left := NativeOnlyWalk(tree, given)
		var gotKept, gotLeft []string
		for _, k := range kept {
			gotKept = append(gotKept, k.Path)
		}
		for _, l := range left {
			gotLeft = append(gotLeft, l.Path)
		}
		if !slices.Equal(gotKept, keep) || !slices.Equal(gotLeft, leave) {
			var text strings.Builder
			for _, name := range slices.Sorted(maps.Keys(tree)) {
				fmt.Fprintf(&text, "-- %s --\n%s", name, tree[name].Data)
			}
			t.Fatalf("seed %d, walk of %s...: kept %q and left %q (%v); want %q and %q\n%s", seed, under, gotKept, gotLeft, left, keep, leave, text.String())
		}
	}
}

// TestCheckTreeLeavesNativeOnlyOut holds the tree check to the walk's rule:
// CheckTree checks only the packages NativeOnlyWalk keeps, and returns each
// other one with why, also when it keeps none. The rule belongs to stage
// 0's tree check, which no Ergo test reaches; the check runs in process and
// builds no Go program. It kills check-tree-keeps-native-only.
func TestCheckTreeLeavesNativeOnlyOut(t *testing.T) {
	native := map[string]string{
		"ergo.mod":       "module treenative\n",
		"db/db.ergo":     "// A C type.\nextern c m type Db\n",
		"user/user.ergo": "import treenative/db\n\ntype Session { db db.Db }\n",
	}
	mixed := maps.Clone(native)
	mixed["plain/plain.ergo"] = "func One() int32 { int32(1) }\n"
	wantLeft := []string{
		"native only: treenative/db (extern c at db/db.ergo:2)",
		"native only: treenative/user (imports treenative/db)",
	}
	for _, row := range []struct {
		name    string
		files   map[string]string
		checked []string
	}{
		{"a plain package beside them", mixed, []string{"treenative/plain"}},
		{"native-only packages alone", native, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, text := range row.files {
				path := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			as, left, _, err := CheckTree(dir)
			if err != nil {
				t.Fatalf("CheckTree: %v", err)
			}
			var checked, lines []string
			for _, a := range as {
				checked = append(checked, a.Root().Path)
				for _, d := range a.Diagnostics {
					t.Errorf("%s:%d: %s %s", d.File, d.Span.Line, d.Code, d.Message)
				}
			}
			for _, n := range left {
				lines = append(lines, n.Line())
			}
			if !slices.Equal(checked, row.checked) {
				t.Errorf("checked %q, want %q", checked, row.checked)
			}
			if !slices.Equal(lines, wantLeft) {
				t.Errorf("left out %q, want %q", lines, wantLeft)
			}
		})
	}
}
