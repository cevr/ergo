package check

import "sync"

// LanguageTie describes one predeclared language tie (NO-PRELUDE): the name
// the prelude originally exported (or keeps internal during bootstrap), its
// destination std package and exported name, the package currently declaring
// it canonically, its kind ("type", "typeset", "func"), its type-parameter
// kinds (1=type, 2=errors, 4=uses), and compiler flags.
type LanguageTie struct {
	Name        string
	DestPkg     string
	DestName    string
	DeclPkg     string
	Kind        string
	ParamKinds  []int
	BuiltHeld   bool
	InUserScope bool
	Internal    bool
}

var languageTies = []LanguageTie{
	// option (already canonical in option, re-exported in prelude during window)
	{Name: "None", DestPkg: "option", DestName: "None", DeclPkg: "option", Kind: "type"},
	{Name: "Option", DestPkg: "option", DestName: "Option", DeclPkg: "option", Kind: "type", ParamKinds: []int{1}},
	{Name: "Some", DestPkg: "option", DestName: "Some", DeclPkg: "option", Kind: "type", ParamKinds: []int{1}},

	// collections / core Seq
	{Name: "Seq", DestPkg: "core", DestName: "Seq", DeclPkg: "collections", Kind: "type", ParamKinds: []int{1}},

	// cmp
	{Name: "number", DestPkg: "cmp", DestName: "Number", DeclPkg: "prelude", Kind: "typeset"},
	{Name: "ordered", DestPkg: "cmp", DestName: "Ordered", DeclPkg: "prelude", Kind: "typeset"},

	// maps / slices
	{Name: "Hashing", DestPkg: "maps", DestName: "Hashing", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "MakeMap", DestPkg: "maps", DestName: "Using", DeclPkg: "prelude", Kind: "func"},
	{Name: "MakeSlice", DestPkg: "slices", DestName: "WithCapacity", DeclPkg: "prelude", Kind: "func"},
	{Name: "Structural", DestPkg: "maps", DestName: "Structural", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "hashTable", DestPkg: "maps", DestName: "hashTable", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1, 1}, Internal: true},

	// task
	{Name: "Task", DestPkg: "task", DestName: "Task", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 2}},

	// rand
	{Name: "Random", DestPkg: "rand", DestName: "Random", DeclPkg: "prelude", Kind: "type"},

	// time
	{Name: "AlarmClock", DestPkg: "time", DestName: "AlarmClock", DeclPkg: "prelude", Kind: "type"},
	{Name: "LiveScheduler", DestPkg: "time", DestName: "LiveScheduler", DeclPkg: "prelude", Kind: "type"},
	{Name: "NewLiveScheduler", DestPkg: "time", DestName: "NewLiveScheduler", DeclPkg: "prelude", Kind: "func"},
	{Name: "Scheduler", DestPkg: "time", DestName: "Scheduler", DeclPkg: "prelude", Kind: "type"},

	// os
	{Name: "Ambient", DestPkg: "os", DestName: "Ambient", DeclPkg: "prelude", Kind: "type", BuiltHeld: true},

	// fstest
	{Name: "TestAmbient", DestPkg: "fstest", DestName: "TestAmbient", DeclPkg: "prelude", Kind: "type"},
	{Name: "TestDirectory", DestPkg: "fstest", DestName: "TestDirectory", DeclPkg: "prelude", Kind: "type"},
	{Name: "TestFolder", DestPkg: "fstest", DestName: "TestFolder", DeclPkg: "prelude", Kind: "func"},
	{Name: "TestFolderHandle", DestPkg: "fstest", DestName: "TestFolderHandle", DeclPkg: "prelude", Kind: "func"},
	{Name: "TestLoopback", DestPkg: "fstest", DestName: "TestLoopback", DeclPkg: "prelude", Kind: "type"},

	// codec
	{Name: "Reader", DestPkg: "codec", DestName: "Reader", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireBare", DestPkg: "codec", DestName: "WireBare", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireBool", DestPkg: "codec", DestName: "WireBool", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireEnd", DestPkg: "codec", DestName: "WireEnd", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireKind", DestPkg: "codec", DestName: "WireKind", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireList", DestPkg: "codec", DestName: "WireList", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireMembers", DestPkg: "codec", DestName: "WireMembers", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireMissingField", DestPkg: "codec", DestName: "WireMissingField", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireNull", DestPkg: "codec", DestName: "WireNull", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireNullable", DestPkg: "codec", DestName: "WireNullable", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireNumber", DestPkg: "codec", DestName: "WireNumber", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireNumberText", DestPkg: "codec", DestName: "WireNumberText", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireObject", DestPkg: "codec", DestName: "WireObject", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireOmittable", DestPkg: "codec", DestName: "WireOmittable", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireString", DestPkg: "codec", DestName: "WireString", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireUnknownTag", DestPkg: "codec", DestName: "WireUnknownTag", DeclPkg: "prelude", Kind: "type"},
	{Name: "WireWrongKind", DestPkg: "codec", DestName: "WireWrongKind", DeclPkg: "prelude", Kind: "type"},
	{Name: "Writer", DestPkg: "codec", DestName: "Writer", DeclPkg: "prelude", Kind: "type"},

	// io
	{Name: "Console", DestPkg: "io", DestName: "Console", DeclPkg: "prelude", Kind: "type"},

	// scope / proof
	{Name: "AsWritten", DestPkg: "proof", DestName: "AsWritten", DeclPkg: "prelude", Kind: "func"},
	{Name: "InForce", DestPkg: "scope", DestName: "InForce", DeclPkg: "prelude", Kind: "func"},

	// core
	{Name: "Absurd", DestPkg: "core", DestName: "Absurd", DeclPkg: "prelude", Kind: "func"},
	{Name: "CallSite", DestPkg: "core", DestName: "CallSite", DeclPkg: "prelude", Kind: "type"},
	{Name: "Closer", DestPkg: "core", DestName: "Closer", DeclPkg: "prelude", Kind: "type"},
	{Name: "Context", DestPkg: "core", DestName: "Context", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{4}},
	{Name: "Keeping", DestPkg: "core", DestName: "Keeping", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "Never", DestPkg: "core", DestName: "Never", DeclPkg: "prelude", Kind: "type"},
	{Name: "NoMatch", DestPkg: "core", DestName: "NoMatch", DeclPkg: "prelude", Kind: "type"},
	{Name: "Range", DestPkg: "core", DestName: "Range", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "Unsatisfied", DestPkg: "core", DestName: "Unsatisfied", DeclPkg: "prelude", Kind: "type"},

	// machines
	{Name: "Decision", DestPkg: "machines", DestName: "Decision", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1}},
	{Name: "Done", DestPkg: "machines", DestName: "Done", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "Emit", DestPkg: "machines", DestName: "Emit", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1}},
	{Name: "Enter", DestPkg: "machines", DestName: "Enter", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "Ignore", DestPkg: "machines", DestName: "Ignore", DeclPkg: "prelude", Kind: "type"},
	{Name: "InputMachine", DestPkg: "machines", DestName: "InputMachine", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1, 1, 1, 2, 4, 4}},
	{Name: "Machine", DestPkg: "machines", DestName: "Machine", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1, 1, 2, 4, 4}},
	{Name: "Reject", DestPkg: "machines", DestName: "Reject", DeclPkg: "prelude", Kind: "type"},
	{Name: "Stay", DestPkg: "machines", DestName: "Stay", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},
	{Name: "Tell", DestPkg: "machines", DestName: "Tell", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1, 1}},
	{Name: "Timeout", DestPkg: "machines", DestName: "Timeout", DeclPkg: "prelude", Kind: "type", ParamKinds: []int{1}},

	// Temporary exception until NOU-RETIRE-REST retires Unreachable.
	{Name: "Unreachable", DestPkg: "", DestName: "", DeclPkg: "prelude", Kind: "func", InUserScope: true},
}

var tieByName = sync.OnceValue(func() map[string]LanguageTie {
	m := make(map[string]LanguageTie, len(languageTies))
	for _, t := range languageTies {
		m[t.Name] = t
	}
	return m
})

type destKey struct{ pkg, name string }

var tieByDest = sync.OnceValue(func() map[destKey]LanguageTie {
	m := make(map[destKey]LanguageTie, len(languageTies))
	for _, t := range languageTies {
		if t.DestPkg != "" && t.DestName != "" {
			m[destKey{t.DestPkg, t.DestName}] = t
		}
	}
	return m
})

// LanguageTies returns a copy of the single canonical language-tie table.
func LanguageTies() []LanguageTie {
	out := make([]LanguageTie, len(languageTies))
	for i, t := range languageTies {
		if len(t.ParamKinds) > 0 {
			pk := make([]int, len(t.ParamKinds))
			copy(pk, t.ParamKinds)
			t.ParamKinds = pk
		}
		out[i] = t
	}
	return out
}

// LookupLanguageTie returns the tie entry for canonical name, if any.
func LookupLanguageTie(name string) (LanguageTie, bool) {
	t, ok := tieByName()[name]
	return t, ok
}

// LookupLanguageTieByDest returns the tie entry exported at destPkg.destName, if any.
func LookupLanguageTieByDest(destPkg, destName string) (LanguageTie, bool) {
	t, ok := tieByDest()[destKey{destPkg, destName}]
	return t, ok
}

func (c *checker) tieObject(name string) Object {
	t, ok := tieByName()[name]
	if !ok {
		return nil
	}
	var p *Package
	if c != nil && c.imp != nil {
		if imp, isStd := c.imp.(*stdImporter); isStd {
			p = imp.tiePkg(t.DeclPkg)
		} else if c.imp != nil {
			p, _ = c.imp.Import(t.DeclPkg)
		}
	}
	if p == nil {
		if imp, isStd := Std.(*stdImporter); isStd {
			p = imp.tiePkg(t.DeclPkg)
		}
	}
	if p == nil {
		return nil
	}
	return p.Scope.names[t.Name]
}
