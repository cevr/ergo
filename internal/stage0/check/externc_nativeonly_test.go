package check

import (
	"testing"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestExternCTypeWithoutABodyIsNativeOnly holds a package whose first
// extern c declaration is a type with no body (modules/sqlite/csqlite's
// cDb, which ended stage 0 in a nil dereference): its check is the one
// S109 "extern c is native only" at that declaration, and the collection
// itself says the same of the type, over the declaration's whole span,
// never that it waits for Go interop. The text and position of stage 0's
// diagnostic are the subject, so no Ergo test can hold them: the
// self-hosted checker admits extern c. It kills syntax-type-end-nil-spec
// and stage0-extern-c-type-waits-for-go.
func TestExternCTypeWithoutABodyIsNativeOnly(t *testing.T) {
	const decl = "extern c sqlite3 type Db"
	src := "func Plain() int32 { int32(1) }\n\n" + decl + "\n\nextern c sqlite3.sqlite3_errcode func errcode(d Db) int32 needs c.Foreign\n"
	parse := func() []*syntax.File {
		t.Helper()
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		return []*syntax.File{f}
	}
	_, ds := Check("tree/a", parse(), nil)
	if len(ds) != 1 || ds[0].Code != CodeOutside || ds[0].Message != "extern c is native only" || ds[0].Line != 3 || ds[0].Column != 1 {
		t.Fatalf("got %v; want one S109 \"extern c is native only\" at 3:1", ds)
	}
	c := newChecker("tree/a", Std, prelude().scope)
	c.run(parse())
	var said []string
	for _, d := range c.sorted() {
		if d.Line == 3 {
			said = append(said, d.Message+": "+src[d.Offset:d.Offset+d.Length])
		}
	}
	if len(said) != 1 || said[0] != "extern c is native only: "+decl {
		t.Fatalf("the collection says %q of the type; want \"extern c is native only\" over %q", said, decl)
	}
}
