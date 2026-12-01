package selfhostcheck

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketchfront"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/testwait"
)

// TestZZCorpus runs checkdump -corpus (ZZ_BIN) on ZZ_DIRS as the agreement's per-folder route does and logs its lines.
func TestZZCorpus(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	var dirs []string
	for _, d := range strings.Fields(os.Getenv("ZZ_DIRS")) {
		dirs = append(dirs, filepath.Join(repoRoot(), d))
	}
	tmp := t.TempDir()
	lines := make([]string, len(dirs))
	eachGoPackage(dirs, func(i int, pkg *check.Package) {
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		e, f := filepath.Join(tmp, "ext"+strconv.Itoa(i)), filepath.Join(tmp, "foreign"+strconv.Itoa(i))
		writeLines(t, e, ext)
		writeLines(t, f, foreign)
		lines[i] = strings.Join(append([]string{importPath(dirs[i], pkg), e, f}, ergoFiles(t, dirs[i])...), " ")
	})
	m := filepath.Join(tmp, "manifest")
	writeLines(t, m, lines)
	if g := os.Getenv("ZZ_GREP"); g != "" {
		eachGoPackage(dirs, func(i int, pkg *check.Package) {
			_, foreign := goTypes(pkg)
			for _, l := range foreign {
				if strings.Contains(l, g) {
					t.Logf("FOREIGN %d %s", i, l)
				}
			}
		})
	}
	for _, l := range runDump(t, ctx, os.Getenv("ZZ_BIN"), "-std", stdDir(), "-threads", "1", "-corpus", m) {
		t.Log(l)
	}
}

// TestZZFacts diffs Go's and checkdump's facts for ZZ_DIRS (space-separated, repo-relative), with ZZ_BIN a built checkdump.
func TestZZFacts(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	dirs := strings.Fields(os.Getenv("ZZ_DIRS"))
	bin := os.Getenv("ZZ_BIN")
	args := append([]string{"-std", stdDir(), "-threads", strconv.Itoa(4), "-facts", "-program", repoRoot()}, dirs...)
	got := map[string][]string{}
	for _, l := range runDump(t, ctx, bin, args...) {
		if f, ok := strings.CutPrefix(l, "@fact "); ok {
			dir, fact, _ := strings.Cut(f, " ")
			got[dir] = append(got[dir], fact)
		}
	}
	for _, d := range dirs {
		pkg := typesPackage(filepath.Join(repoRoot(), d))
		if pkg == nil {
			t.Logf("%s: Go refuses", d)
			continue
		}
		want := goFactLines(pkg)
		g := got[d]
		sort.Strings(g)
		have := map[string]bool{}
		for _, l := range g {
			have[l] = true
		}
		w := map[string]bool{}
		for _, l := range want {
			w[l] = true
			if !have[l] {
				t.Logf("%s MISSING %s", d, l)
			}
		}
		for _, l := range g {
			if !w[l] {
				t.Logf("%s EXTRA %s", d, l)
			}
		}
	}
}

func TestZZGoDiags(t *testing.T) {
	for _, d := range strings.Fields(os.Getenv("ZZ_DIRS")) {
		a, err := sketchfront.CheckDir(filepath.Join(repoRoot(), d))
		t.Logf("%s: %v", d, err)
		for _, x := range a.Diagnostics {
			t.Logf("%+v", x)
		}
	}
}
