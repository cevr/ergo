package lower

import (
	"encoding/json"
	"strings"
	"testing"

	v1 "github.com/cevr/ergo/runtime/v1"
)

// headReportRuntime are the Go route's failures of a binding's records:
// the IR spelling of each and a value whose Error is what the Go route's
// report prints after "error: ". Test-only: the head is written from the
// checker's resolution, and this is the oracle it is held to.
var headReportRuntime = map[string]struct {
	err    error
	fields map[string]string
}{
	"github.com/cevr/ergo/runtime/v1.NotFound":   {v1.NotFound{Path: "p q"}, map[string]string{"Path": "p q"}},
	"github.com/cevr/ergo/runtime/v1.Denied":     {v1.Denied{Path: "/d"}, map[string]string{"Path": "/d"}},
	"github.com/cevr/ergo/runtime/v1.Failed":     {v1.Failed{Path: "f", Reason: "is a directory"}, map[string]string{"Path": "f", "Reason": "is a directory"}},
	"github.com/cevr/ergo/runtime/v1.ReadFailed": {v1.ReadFailed{Reason: "r"}, map[string]string{"Reason": "r"}},
	"github.com/cevr/ergo/runtime/v1.NoWorkdir":  {v1.NoWorkdir{Message: "m"}, map[string]string{"Message": "m"}},
}

// TestHeadReportsEachFailure: the IR head names each type of the entry's
// failure row (Entry.Failures, the row's order) and gives each record the
// report the Go route prints: for a binding's record (std's host
// failures, Go types of runtime/v1) "error: " + Ergo + "{" + each Text
// entry's "Label:" + the field's value, joined by a space + "}" equals the
// Go type's Error; for a record whose Error the program writes (its own,
// a user package's, one with no field), Ergo is the record's name and
// Text its fields in order.
//
// Mutants: ir-head-failures-unlisted (Entry.Failures stays empty),
// ir-head-failure-unnamed (no Ergo name is written).
func TestHeadReportsEachFailure(t *testing.T) {
	lib := checkPackage(t, "lib", []pkgSource{{"/ergo-test/lib/lib.ergo", headPathsLib}}, nil)
	src := `import fs
import io
import lib
import os

type Missing { Key int, Why string }

type Empty {}

func main() fails fs.NotFound | fs.Denied | fs.Failed | io.ReadFailed | os.NoWorkdir | lib.Gone | Missing | Empty needs Console {
	Console.Println("x")
}
`
	root := checkPackage(t, "main", []pkgSource{{"/ergo-test/main/main.ergo", src}}, pkgImporter{"lib": lib.Package})
	root.Imports = []Unit{lib}
	files, _, err := LowerIR(root)
	if err != nil {
		t.Fatalf("LowerIR: %v\n%s", err, src)
	}
	var head *irHead
	for _, f := range files {
		if h, ok := irHeadOf(f.Data); ok && h.Entry != nil {
			head = &h
		}
	}
	if head == nil {
		t.Fatal("no IR file carries the entry")
	}
	types := map[string]irHeadType{}
	for _, ht := range head.Types {
		types[ht.Name] = ht
	}
	want := []string{
		"github.com/cevr/ergo/runtime/v1.NotFound", "github.com/cevr/ergo/runtime/v1.Denied", "github.com/cevr/ergo/runtime/v1.Failed",
		"github.com/cevr/ergo/runtime/v1.ReadFailed", "github.com/cevr/ergo/runtime/v1.NoWorkdir", "lib__Gone", "Missing", "Empty",
	}
	entry, _ := json.Marshal(head.Entry)
	if strings.Join(head.Entry.Failures, " ") != strings.Join(want, " ") {
		t.Fatalf("Entry.Failures %v, want the row's types in its order %v\n%s", head.Entry.Failures, want, entry)
	}
	for _, name := range want {
		ht, ok := types[name]
		if !ok {
			t.Errorf("the head declares no %s, a type of the entry's failure row", name)
			continue
		}
		if rt, ok := headReportRuntime[name]; ok {
			var parts []string
			for _, x := range ht.Text {
				parts = append(parts, x.Label+":"+rt.fields[x.Field])
			}
			got := ht.Ergo + "{" + strings.Join(parts, " ") + "}"
			if got != rt.err.Error() {
				t.Errorf("%s: the head's report is %q, the Go route prints %q", name, got, rt.err.Error())
			}
			continue
		}
		wantText := map[string]string{"lib__Gone": "Key Why", "Missing": "Key Why", "Empty": ""}[name]
		var labels []string
		for _, x := range ht.Text {
			labels = append(labels, x.Label)
		}
		wantErgo := strings.TrimPrefix(name, "lib__")
		if ht.Ergo != wantErgo || strings.Join(labels, " ") != wantText {
			t.Errorf("%s: Ergo %q, text %v; want %q and %q", name, ht.Ergo, labels, wantErgo, wantText)
		}
	}
}
