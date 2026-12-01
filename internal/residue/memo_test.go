package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/cevr/ergo/internal/residue/source"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
