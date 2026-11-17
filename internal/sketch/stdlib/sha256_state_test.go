package stdlib_test

import (
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/eval"
)

// TestStdSha256StateLawsEval runs std sha256's State laws as Ergo, in the
// reference interpreter (SSR WEB3c), where their ledger runner,
// runtime/v1/digest TestStdDigestLaws, restates them over the Go bodies:
// the Ergo bodies of State (Clone, Digest, Finish) are only read here.
// Mutant (stdlib ledger sha256-clone-is-new): a Clone that starts a new
// state loses the prefix, which only CloneThenWrite reads.
func TestStdSha256StateLawsEval(t *testing.T) {
	pkg, err := check.Std.Import("sha256")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := eval.Run(pkg, eval.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"law CloneThenWrite", "law DigestKeepsState"} {
		found := false
		for _, r := range rep.Results {
			if r.Name == name {
				found = true
				if r.Status != eval.Passed {
					t.Errorf("%s: %v %s", name, r.Status, r.Reason)
				}
			}
		}
		if !found {
			t.Errorf("%s did not run: %+v", name, rep.Results)
		}
	}
}
