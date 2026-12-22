package stage0front

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand"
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
