package check_test

import (
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestFootprintsCallbackOnly: a call of sync.Modify, whose runtime body
// runs only its function parameter (v1.Body.CallbacksOnly), runs its callback's
// frame and nothing else (FORK POLL-LEAF). With a pure literal or a pure
// named function it adds nothing, so the caller has no entry poll, as
// rand.Seeded's Uint64 needs; a callback that is a parameter of the caller
// is a hole of the caller (H2-fp); a callback that is an unknown value
// leaves the caller opaque, with its entry poll. Mutant:
// f7p-callback-ignored (callbackCall reports false) makes bump and named opaque.
func TestFootprintsCallbackOnly(t *testing.T) {
	src := `import sync

type S { N int }

func step(s S) (int, S) { (s.N, S{N: s.N + 1}) }

func pick() func(s S) (int, S) { step }

func bump(r sync.Ref[S]) int {
	sync.Modify(r) func(s S) (int, S) { (s.N, S{N: s.N * 2}) }
}

func named(r sync.Ref[S]) int { sync.Modify(r, step) }

func passes(r sync.Ref[S], f func(s S) (int, S)) int { sync.Modify(r, f) }

func unknown(r sync.Ref[S]) int {
	let f = pick()
	sync.Modify(r, f)
}
`
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, diags := check.Check("main", []*syntax.File{file}, nil)
	if len(diags) > 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	fps := map[string]check.Footprint{}
	for _, f := range pkg.Funcs {
		if f.Decl != nil && f.Decl.Body != nil {
			fps[f.Name] = pkg.Info.Footprints[f.Decl]
		}
	}
	for _, name := range []string{"bump", "named"} {
		if fp := fps[name]; !fp.Empty() || fp.EntryPoll {
			t.Errorf("%s: footprint %+v, want empty with no entry poll", name, fp)
		}
	}
	if fp := fps["passes"]; fp.OpaqueRest || len(fp.Params) != 1 || fp.Params[0] != 1 {
		t.Errorf("passes: footprint %+v, want its callback parameter (1) as its only hole", fp)
	}
	if fp := fps["unknown"]; !fp.OpaqueRest || !fp.EntryPoll {
		t.Errorf("unknown: footprint %+v, want opaque with an entry poll", fp)
	}
}
