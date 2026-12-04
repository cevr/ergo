package residue

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0front"
)

// TestTrackedLawsFilesAreCurrent: every tracked module ledger (ergo.laws)
// outside a testdata fixture holds the digest the current sources and
// toolchain give each entry the module's builds read, so a toolchain or
// runtime bump that leaves one stale fails here, by name, and not later
// as a build that silently stops applying its rewrites
// (EXAMPLES-LAWS-STALE). An entry's runtime/v1@ key is the hash of the
// runtime code that entry reaches, not one key of the toolchain, so the
// test recomputes currency as the run build does: in process, each
// binary's rewrite sites (stage0front.InspectRewrites) and each
// package's top-level rewrite laws (AdviseLicences). std/ergo.laws is
// scripts/stdlaws's, held by its own test, and is not read here. The
// same check over a copy of each ledger with every digest changed must
// fail, so a check that reads no entry passes nothing.
//
// Mutant (residue's ledger): tracked-ledger-left-stale (a digest of
// examples/counter/ergo.laws changed; no other test reads that file).
func TestTrackedLawsFilesAreCurrent(t *testing.T) {
	top, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(top))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", "*ergo.laws")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var ledgers []string
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name == "" || name == "std/ergo.laws" || strings.Contains("/"+name, "/testdata/") || filepath.Base(name) != "ergo.laws" {
			continue
		}
		ledgers = append(ledgers, name)
	}
	if len(ledgers) == 0 {
		t.Fatal("git ls-files names no tracked ergo.laws outside testdata")
	}
	digest := regexp.MustCompile(`h1:[A-Za-z0-9+/=]+`)
	for _, name := range ledgers {
		as, _, err := stage0front.CheckTree(filepath.Join(repo, filepath.Dir(name)))
		if err != nil {
			t.Fatalf("%s: check the module: %v", name, err)
		}
		path := filepath.Join(repo, name)
		for _, p := range lawsNotCurrent(t, as, path) {
			t.Errorf("%s: %s; run ergo test --fresh ./... in %s", name, p, filepath.Dir(name))
		}
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		flipped := filepath.Join(t.TempDir(), "ergo.laws")
		if err := os.WriteFile(flipped, digest.ReplaceAll(text, []byte("h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")), 0o644); err != nil {
			t.Fatal(err)
		}
		if len(lawsNotCurrent(t, as, flipped)) == 0 {
			t.Errorf("%s: a copy with every digest changed reads as current: the check reads no entry", name)
		}
	}
}

// lawsNotCurrent names each entry of the ledger at path that a package of
// as reads and that is stale or missing: a binary's rewrite site, and a
// top-level rewrite law, whose verdict (skipped included) is the
// licence's and not this test's.
func lawsNotCurrent(t *testing.T, as []stage0front.Analysis, path string) []string {
	t.Helper()
	var out []string
	for _, a := range as {
		root := a.Root()
		if root.Package == nil {
			t.Fatalf("%s does not check", root.Dir)
		}
		if stage0front.HasMain(root.Package) {
			sites, err := stage0front.InspectRewrites(a, root.Dir, path)
			if err != nil {
				t.Fatalf("%s: inspect rewrites: %v", root.Dir, err)
			}
			for _, s := range sites {
				if s.State != "current" {
					out = append(out, root.Path+": site "+s.Law+" for "+s.Provider+" "+s.Instance+" is "+s.State)
				}
			}
		}
		e := &report.Evaluation{}
		for _, law := range root.Package.FunctionRewrites() {
			e.Obligations = append(e.Obligations, report.Obligation{Name: "law " + law.Name})
		}
		if err := a.AdviseLicences(e, nil, path); err != nil {
			t.Fatalf("%s: read the ledger: %v", root.Dir, err)
		}
		for _, o := range e.Obligations {
			if strings.Contains(o.Advice, " is stale") || strings.Contains(o.Advice, "has no entry") {
				out = append(out, root.Path+": "+o.Advice)
			}
		}
	}
	return out
}
