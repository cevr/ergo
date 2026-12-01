package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/testwait"
)

// TestZZLiteral compares Go and ZZ_BIN on literalProgram seeds 1..ZZ_N.
func TestZZLiteral(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	n, _ := strconv.Atoi(os.Getenv("ZZ_N"))
	tmp := t.TempDir()
	var manifest []string
	var want [][]checkLine
	var srcs []string
	for seed := 1; seed <= n; seed++ {
		src := literalProgram(uint32(seed))
		switch os.Getenv("ZZ_GEN") {
		case "block":
			src = blockProgram(uint32(seed))
		case "flow":
			src = flowProgram(uint32(seed))
		case "borrow":
			src = borrowProgram(uint32(seed))
		}
		pkg, ds := check.CheckSource(src)
		if pkg == nil || (len(ds) > 0 && ds[0].Code == check.CodeSyntax) {
			t.Logf("seed %d: syntax %v\n%s", seed, ds, src)
			continue
		}
		dir := filepath.Join(tmp, strconv.Itoa(seed))
		os.MkdirAll(dir, 0o755)
		f := filepath.Join(dir, "p.ergo")
		writeLines(t, f, []string{strings.TrimSuffix(src, "\n")})
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		e, fo := filepath.Join(tmp, fmt.Sprintf("ext%d", seed)), filepath.Join(tmp, fmt.Sprintf("foreign%d", seed))
		writeLines(t, e, ext)
		writeLines(t, fo, foreign)
		manifest = append(manifest, strings.Join([]string{"main", e, fo, f}, " "))
		want = append(want, goCheckLines(ds, []string{"p.ergo"}))
		srcs = append(srcs, fmt.Sprintf("seed %d", seed))
	}
	m := filepath.Join(tmp, "manifest")
	writeLines(t, m, manifest)
	got := make([][]checkLine, len(want))
	at := -1
	for _, l := range runDump(t, ctx, os.Getenv("ZZ_BIN"), "-std", stdDir(), "-threads", "1", "-corpus", m) {
		if strings.HasPrefix(l, "@pkg ") {
			at++
			continue
		}
		var c checkLine
		json.Unmarshal([]byte(l), &c)
		got[at] = append(got[at], c)
	}
	diffs, gd := 0, 0
	for i := range want {
		gd += len(want[i])
		a, b := fmt.Sprint(want[i]), fmt.Sprint(got[i])
		if a != b {
			diffs++
			t.Logf("%s:\n go:   %v\n ergo: %v", srcs[i], want[i], got[i])
		}
	}
	t.Logf("%d seeds, %d Go diagnostics, %d differ", len(want), gd, diffs)
}
