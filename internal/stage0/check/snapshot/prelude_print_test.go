package snapshot_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check/snapshot"
)

// TestDecodedPreludeReexportPrintsBare is the smallest repro of the wf10
// SELFHOST-REDS-2 finding behind TestStdSnapshotAgrees: a type the prelude
// re-exports (option.Option), decoded from the std snapshot, printed
// qualified (option.Option[V]) where the live checker prints it bare,
// because IsTransitionalPreludeType compared the decoded object's identity
// with the live prelude scope's.
func TestDecodedPreludeReexportPrintsBare(t *testing.T) {
	data, err := snapshot.ExportStd()
	if err != nil {
		t.Fatal(err)
	}
	dec, err := snapshot.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range dec.Paths {
		if path != "cache" {
			continue
		}
		for _, f := range dec.Packages[i].Funcs {
			if f.Name != "Peek" {
				continue
			}
			if s := f.Sig.String(); !strings.Contains(s, " Option[V]") || strings.Contains(s, "option.Option") {
				t.Fatalf("decoded cache.Peek prints %q, want its result as Option[V]", s)
			}
			return
		}
	}
	t.Fatal("the decoded std snapshot has no cache.Peek")
}
