package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/cevr/ergo/internal/residue/source"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMemoKeepsWhatARuleReads is the store's law: a kept answer is the
// fresh one. A rule's answer is kept by the digests of the files its
// inputs name, and a rule's work on one file by that file's, so the run
// is right exactly when no rule (and no work kept per file) reads a file
// its key does not hold. The first run, with no kept answer and the rules
// at once, records every read and fails on one outside the reader's
// inputs; the second, from the answers the first kept, prints the same
// report. Neither run fixes, so neither changes a byte of the tree (a
// check writes no file). Mutants: residue-memo-input-dropped (a rule's
// inputs lose a glob), residue-memo-file-key-wrong (memoFile keys on no
// file).
func TestMemoKeepsWhatARuleReads(t *testing.T) {
	top, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(top))
	before := treeDigest(t, repo)
	store := filepath.Join(t.TempDir(), "answers")
	var fresh, kept strings.Builder
	res, err := Run(repo, &fresh, Options{Store: store, Law: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range sortedCopy(res.Faults) {
		t.Errorf("%s: add it to the rule's inputs (rules.go)", f)
	}
	if _, err := Run(repo, &kept, Options{Store: store}); err != nil {
		t.Fatal(err)
	}
	if a, b := strings.Split(fresh.String(), "\n"), strings.Split(kept.String(), "\n"); !slices.Equal(a, b) {
		t.Errorf("the kept answers differ from the fresh run:\nfresh:\n%s\nkept:\n%s", fresh.String(), kept.String())
	}
	if after := treeDigest(t, repo); after != before {
		t.Error("a check run changed a file of the tree")
	}
}

// TestReadIsBilledToItsReader: a read is billed to the work of the
// goroutine that makes it, never to a work waiting beside it. Work a
// holds its frame open on a gate while another goroutine reads b, which
// a does not name; with one processor the waiting goroutine's thread runs
// the reader next, so a record keyed by thread bills b to a. Then a reads
// b itself, which is a fault. Mutant: residue-memo-reader-thread (the
// reader is the thread).
func TestReadIsBilledToItsReader(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldRoot := memoState.root
	memoState.root = root
	recording.on, recording.faults, recording.frames = true, nil, map[uint64]*recordFrame{}
	defer func() {
		memoState.root = oldRoot
		recording.on, recording.faults, recording.frames = false, nil, nil
	}()
	read := func(name string) {
		if _, err := readFile(filepath.Join(root, name)); err != nil {
			t.Error(err)
		}
	}
	opened, gate, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		recordWork("a", []string{"a"}, nil, func() {
			read("a")
			close(opened)
			<-gate
		})
	}()
	<-opened
	reader := make(chan struct{})
	go func() {
		defer close(reader)
		read("b")
	}()
	<-reader
	close(gate)
	<-done
	if len(recording.faults) != 0 {
		t.Errorf("a read by another goroutine was billed to work a: %q", recording.faults)
	}
	recordWork("a", []string{"a"}, nil, func() { read("b") })
	if want := "a (file a) reads b, which its inputs do not name"; !slices.Equal(recording.faults, []string{want}) {
		t.Errorf("faults %q, want [%q]", recording.faults, want)
	}
}

// treeDigest is the digest of the tree's listing and every listed file's
// stat (size, modification and change times): a write changes them.
func treeDigest(t *testing.T, repo string) string {
	t.Helper()
	listing, err := treeListing(repo)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for _, p := range listing {
		st, err := source.StatOf(filepath.Join(repo, p))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		fmt.Fprintf(h, "%s\x00%d %d %d\n", p, st.Size, st.Mtime, st.Ctime)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestFixRerunsAKeptFailure holds -fix to the failure it has to reach
// past: a check run keeps an answer that failed, and the next -fix run
// reaches the rule anyway and makes its fix, where replaying the kept
// failure would call a stale row a person's (owner q393). A kept green
// answer still answers, since a rule that found nothing has nothing to
// fix. The two runs below cover Run's two reads of a kept answer: one
// rule's (the store is older than the tree, so the tree is not the last
// whole run's) and the whole tree's (the store is dated after it, so the
// tree is). Mutants: residue-fix-reruns-kept-failure (a kept failure
// answers a fixing run).
func TestFixRerunsAKeptFailure(t *testing.T) {
	old := Rules
	t.Cleanup(func() { Rules = old })
	Rules = []Rule{{Name: "StaleListRows", Check: staleListRows, Inputs: []string{td("list.txt")}}}
	for _, tc := range []struct {
		name      string
		unchanged bool
	}{
		{"one rule's kept answer", false},
		{"the tree the last whole run saw", true},
	} {
		t.Run(tc.name, func(t *testing.T) { testFixRerunsAKeptFailure(t, tc.unchanged) })
	}
}

// staleListRows is the one rule of TestFixRerunsAKeptFailure: it drops a
// stale row when the run fixes, and reports it otherwise (dropRows).
func staleListRows(t TB) {
	data, err := readFile("testdata/list.txt")
	if err != nil {
		t.Fatal(err)
	}
	var stale []string
	for _, row := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if row == "stale" {
			stale = append(stale, row)
		}
	}
	dropRows(t, "testdata/list.txt", stale, func(row string) string {
		return fmt.Sprintf("the row %q is stale (drop it: go run ./scripts/residue -fix)", row)
	})
}

func testFixRerunsAKeptFailure(t *testing.T, unchanged bool) {
	t.Helper()
	start, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	t.Cleanup(func() { os.Chdir(start) }) // before t.TempDir removes repo
	list := filepath.Join(repo, Dir, "testdata", "list.txt")
	if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte("kept\nstale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module ergo.test/fake\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "--no-optional-locks", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	store := filepath.Join(t.TempDir(), "answers")
	var out strings.Builder
	res, err := Run(repo, &out, Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || len(res.Ran) != 1 {
		t.Fatalf("the check run: Failed %d, Ran %v; want the one rule failed and run", res.Failed, res.Ran)
	}
	if data, err := os.ReadFile(list); err != nil || string(data) != "kept\nstale\n" {
		t.Errorf("the check run changed the list to %q, %v", data, err)
	}
	// A store older than the tree says the tree is not the last whole
	// run's; one dated after the tree says it is. The dates decide, so
	// each case takes one of Run's reads of a kept answer, with no wait.
	when := time.Now().Add(-time.Hour)
	if unchanged {
		when = time.Now().Add(4 * time.Second)
	}
	if err := os.Chtimes(store, when, when); err != nil {
		t.Fatal(err)
	}
	if unchanged {
		// A check takes the whole tree's read of the kept answer: proof
		// this case reaches it.
		res, err = Run(repo, &out, Options{Store: store})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Ran) != 0 || res.Failed != 1 {
			t.Fatalf("the unchanged check run: Ran %v, Failed %d; want the kept answer", res.Ran, res.Failed)
		}
	}
	res, err = Run(repo, &out, Options{Store: store, Fix: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 0 {
		t.Errorf("the fixing run failed %d rules: it replayed the kept failure instead of reaching the rule", res.Failed)
	}
	if data, err := os.ReadFile(list); err != nil || string(data) != "kept\n" {
		t.Errorf("the fixing run left the list %q, %v; want the stale row dropped", data, err)
	}
	res, err = Run(repo, &out, Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 0 || len(res.Ran) != 1 {
		t.Errorf("the check after the fix: Failed %d, Ran %v; want the rule run green", res.Failed, res.Ran)
	}
}

// TestCheckWritesNoFile: off a fix, writeChanged refuses and leaves the
// file as it was. Mutant: residue-check-writes (writeChanged writes in a
// check).
func TestCheckWritesNoFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(file, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixing = false
	if err := writeChanged(file, "b\n"); err == nil {
		t.Error("writeChanged wrote in a check")
	}
	if data, _ := os.ReadFile(file); string(data) != "a\n" {
		t.Errorf("the file holds %q after a check, want %q", data, "a\n")
	}
}
