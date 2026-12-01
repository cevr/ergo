package store

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/ergobuild"
	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// TestPlanAgreesWithErgo checks that the Ergo port of this policy
// (compiler/evict) plans the same eviction as Plan, in the same order, on
// the seeded stores of seedStore: the same Kinds, liveness, inode
// counting and order. The Go side runs in process. The Ergo side runs
// through bin/ergo test, once for every case: each store is described
// (every path's lstat under the root: folder or file, size, modification
// time, device and inode; the JSON texts the kinds and heads read; the
// executables the head records name) into one generated Ergo test that
// loads each description into an evict.MemoryDisk and compares
// evict.Plan's removals with Go's. The test sits beside a copy of
// compiler/evict, which imports std only, in a temporary module, so one
// `bin/ergo test --fresh` builds one program for all cases; it builds Go
// because the Ergo side is a program the Ergo tool compiles and runs.
// Replay one seed with ERGO_STORE_AGREE_SEED. Mutant (compiler/evict
// ledger): evict-std-ignores-inodes.
func TestPlanAgreesWithErgo(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	seeds := []uint64{}
	if s := os.Getenv("ERGO_STORE_AGREE_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = append(seeds, n)
	} else {
		for s := uint64(1); s <= 24; s++ {
			seeds = append(seeds, s)
		}
	}
	var src strings.Builder
	src.WriteString("import strings\n\ntest PlanAgreesWithGo {\n\tlet mut bad = []string{}\n")
	for _, seed := range seeds {
		fmt.Fprintf(&src, "\tbad = bad.Concat(agreeSeed%d())\n", seed)
	}
	src.WriteString("\tassert strings.Join(bad, \"\\n\") == \"\"\n}\n")
	for _, seed := range seeds {
		f := seedStore(t, seed)
		want := Plan(f.root, LoadHeads(f.root, f.self), f.cap).Removed
		describeCase(t, &src, seed, f, want)
		for _, h := range f.holds {
			h.Close()
		}
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod := t.TempDir()
	pkg := filepath.Join(mod, "evict")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, "ergo.mod"), []byte("module agree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(repo, "compiler", "evict", "*.ergo"))
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkg, filepath.Base(file)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(pkg, "agree.ergo"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := os.Getenv("ERGO_TEST_CLI")
	if cli == "" {
		cli = filepath.Join(t.TempDir(), "ergo")
		build := ergobuild.CommandContext(ctx, cli, "./cmd/ergo", "-buildvcs=false")
		build.Dir = repo
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build ./cmd/ergo: %v\n%s", err, out)
		}
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, cli, "test", "--fresh", "-k", "PlanAgreesWithGo", "./evict")
	cmd.Dir = mod
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out

	err = proclimit.Run(cmd, limit)
	t.Logf("%s", out.String())
	if err != nil || !strings.Contains(out.String(), "ok PlanAgreesWithGo") {
		t.Fatalf("bin/ergo test of the Ergo plan against Go's (seeds %v): %v\n%s\nreplay: ERGO_STORE_AGREE_SEED=<seed> go test ./internal/store -run TestPlanAgreesWithErgo", seeds, err, out.String())
	}
}

// describeCase writes the Ergo function agreeSeedN: the store of f as a
// MemoryDisk, its plan, and why it differs from want.
func describeCase(t *testing.T, src *strings.Builder, seed uint64, f *fixture, want []string) {
	t.Helper()
	fmt.Fprintf(src, "\nfunc agreeSeed%d() []string {\n\tlet d = NewMemoryDisk()\n", seed)
	put := func(p string, info fs.FileInfo, text string) {
		k, _ := inodeOf(info)
		fmt.Fprintf(src, "\tPut(d, %s, Item{Name: %s, Dir: %v, Regular: %v, Size: int64(%d), MTime: int64(%d), Dev: uint64(%d), Ino: uint64(%d)}, %s)\n",
			strconv.Quote(p), strconv.Quote(filepath.Base(p)), info.IsDir(), info.Mode().IsRegular(), info.Size(), info.ModTime().UnixNano(), k.dev, k.ino, strconv.Quote(text))
	}
	var exes []string
	filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil {
			return nil
		}
		text := ""
		if strings.HasSuffix(p, ".json") {
			data, _ := os.ReadFile(p)
			text = string(data)
			var h Head
			if json.Unmarshal(data, &h) == nil && h.Exe != "" {
				exes = append(exes, h.Exe)
			}
		}
		put(p, info, text)
		return nil
	})
	for _, exe := range exes {
		if info, err := os.Stat(exe); err == nil {
			put(exe, info, "")
		}
	}
	quoted := func(xs []string) string {
		var q []string
		for _, x := range xs {
			q = append(q, strconv.Quote(x))
		}
		return "[]string{" + strings.Join(q, ", ") + "}"
	}
	self := fmt.Sprintf("Head{Identity: %s, Exe: %s, Patches: %s, Releases: %s}", strconv.Quote(f.self.Identity), strconv.Quote(f.self.Exe), quoted(f.self.Patches), quoted(f.self.Releases))
	fmt.Fprintf(src, "\tlet got = Plan(d, %s, LoadHeads(d, %s, []Head{%s}), int64(%d)).Removed\n", strconv.Quote(f.root), strconv.Quote(f.root), self, f.cap)
	fmt.Fprintf(src, "\tlet want = %s\n", quoted(want))
	fmt.Fprintf(src, "\tif got == want {\n\t\treturn []string{}\n\t}\n\t[]string{\"seed %d: Ergo removes \" + strings.Join(got, \" \") + \"; Go removes \" + strings.Join(want, \" \")}\n}\n", seed)
}
