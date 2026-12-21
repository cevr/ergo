package main

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/testplan"
)

// TestStdTargetIsTestOnly: `ergo test std:PKG` names a std package, not a
// file, so test takes it with no .ergo extension; any other command still
// wants a source file or a folder. Mutant: cmd-std-target-refused.
func TestStdTargetIsTestOnly(t *testing.T) {
	if opts, err := fileOptionsOf("test", []string{"std:rand", "--law", "IntNInRange"}); err != nil || opts.file != "std:rand" {
		t.Errorf("ergo test std:rand: %+v %v, want the std target", opts, err)
	}
	if _, err := fileOptionsOf("check", []string{"std:rand"}); err == nil {
		t.Errorf("ergo check std:rand parsed; want the .ergo extension refusal")
	}
}

// TestManyStdTargetsRunAndPropagateFailure: `ergo test std:cmp std:bits`
// runs both std packages in the order given and exits non-zero when one
// fails, and a std target still mixes with no file or folder target in test
// or check. Mutant: cmd-many-std-targets-ignores-failure.
func TestManyStdTargetsRunAndPropagateFailure(t *testing.T) {
	opts, err := fileOptionsOf("test", []string{"std:cmp", "std:bits"})
	if err != nil || opts.file != "std:cmp" || len(opts.more) != 1 || opts.more[0] != "std:bits" {
		t.Fatalf("ergo test std:cmp std:bits: %+v %v, want both std targets", opts, err)
	}
	if _, err := fileOptionsOf("test", []string{"std:cmp", "cmd"}); err == nil {
		t.Error("ergo test std:cmp cmd parsed; want a mixed std and folder refusal")
	}
	if _, err := fileOptionsOf("check", []string{"std:cmp", "std:bits"}); err == nil {
		t.Error("ergo check std:cmp std:bits parsed; want the .ergo extension refusal")
	}
	failed := exitStatusError{code: 1, message: "std:bits failed"}
	var ran []string
	err = stdTestTargets(opts, func(one fileOptions) error {
		ran = append(ran, one.file)
		if one.file == "std:bits" {
			return failed
		}
		return nil
	})
	if len(ran) != 2 || ran[0] != "std:cmp" || ran[1] != "std:bits" {
		t.Fatalf("ran %v, want both targets in the order given", ran)
	}
	if err != failed {
		t.Fatalf("stdTestTargets returned %v, want the second target's failure", err)
	}
	first := exitStatusError{code: 1, message: "std:cmp failed"}
	if err := stdTestTargets(opts, func(one fileOptions) error {
		if one.file == "std:cmp" {
			return first
		}
		return failed
	}); err != first {
		t.Fatalf("stdTestTargets returned %v, want the first target's failure", err)
	}
}

// TestStdPreludeSelectorUsesShippedSource catches std-selector-reads-checkout:
// a checkout copy of a prelude law can change without changing the checked
// input to the native build selected by std:prelude.
func TestStdPreludeSelectorUsesShippedSource(t *testing.T) {
	const dir = "std"
	const law = "StructuralStringKeysHashEqual"
	const subject = "func Key(s string) bool { len(s) > 0 }\n"
	root := t.TempDir()
	smokeWrite(t, root, dir+"/ergo.mod", "module sample/std\n")
	smokeWrite(t, root, dir+"/prelude.ergo", subject+"law "+law+"(s string) { Key(s) }\n")
	t.Chdir(root)
	before, err := loadStd("std:prelude", "go")
	if err != nil || !before.result.Checked {
		t.Fatalf("load shipped prelude: %v, checked=%v", err, before.result.Checked)
	}
	edit := "law " + law + "(s string) { !Key(s) }\n"
	smokeWrite(t, root, dir+"/prelude.ergo", subject+edit)
	disk, err := load(dir, "go")
	if err != nil || !disk.result.Checked || !strings.Contains(disk.analysis.Files()["prelude.ergo"], edit) {
		t.Fatalf("control: loading the checkout as a user package must read the edit; err=%v, checked=%v", err, disk.result.Checked)
	}
	after, err := loadStd("std:prelude", "go")
	if err != nil || !after.result.Checked {
		t.Fatalf("load shipped prelude with edited checkout: %v, checked=%v", err, after.result.Checked)
	}
	shipped := after.analysis.Files()["prelude/prelude.ergo"]
	if before.result.Revision != after.result.Revision || !strings.Contains(shipped, "law "+law+"(") || strings.Contains(shipped, edit) {
		t.Fatal("std:prelude did not keep the shipped law after the checkout edit")
	}
}

// TestStdNativeSkipNeedsItsRecordedReason catches
// std-native-skip-reason-ignored: a new failure mode of a listed law is
// not covered by the shipped red-list entry for its previous reason.
func TestStdNativeSkipNeedsItsRecordedReason(t *testing.T) {
	const recorded = "skip law Contract.Law: the provider has no generator"
	const different = "skip law Contract.Law: the provider is now missing"
	rows := map[string]stdlib.TestRed{
		"prelude Contract.Law": {Class: stdlib.NativeSkipClass, Why: recorded},
	}
	got := unlistedStdSkips([]byte(recorded+"\n"+different), testplan.NativeRoot{Path: stdlib.PreludePath, Required: true}, rows)
	if len(got) != 1 || got[0] != different {
		t.Fatalf("want only the changed reason to fail, got %q", got)
	}
}

// TestNativeRootSkipsFollowPlan catches required-native-skips-by-path:
// the completeness of the run, not its package's name, decides whether
// an unmatched provider is an unlisted skip.
func TestNativeRootSkipsFollowPlan(t *testing.T) {
	const note = "law Contract.Law runs where Contract has a provider: none is in this package or its imports"
	for _, root := range []testplan.NativeRoot{
		{Path: "fixture/contracts", Required: true},
		{Path: stdlib.PreludePath},
	} {
		err := stdSkipsExit([]byte(note), root)
		if (err != nil) != root.Required {
			t.Errorf("%+v: %v, want unlisted skip only for the required root", root, err)
		}
	}
}

func TestStdCoveredHostRowSkipIsAllowed(t *testing.T) {
	const hostSkip = "skip law System.StatusInvariants for Host: building Host as System reads the host and requires Ambient, which a law case does not hold (HOST-ROW)"
	const covered = hostSkip + "\nok law System.StatusInvariants under staticSample (100 cases)\n"
	if got := unlistedStdSkips([]byte(covered), testplan.NativeRoot{Path: "os/host"}, nil); len(got) != 0 {
		t.Fatalf("covered HOST-ROW skip returned unexpected skips: %q", got)
	}
	if got := unlistedStdSkips([]byte(hostSkip+"\n"), testplan.NativeRoot{Path: "os/host"}, nil); len(got) != 1 || got[0] != hostSkip {
		t.Fatalf("uncovered HOST-ROW skip must still fail: got %q", got)
	}
}
