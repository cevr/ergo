package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/lower"
)

// ownParamBodies are the generic bodies of testdata/ownparam.ergo that
// move a value of an own type parameter out of a variant: task.Exit
// (take, takeOn), Option (optTake, optTakeOn, optDie, optStop) and a user
// union (gotTake, gotTakeOn; mixTake and mixDie, whose variant also
// holds a concrete resource). Each "On" twin starts a task, so its frame
// owns a value and takes the list form where its twin owns nothing.
var ownParamBodies = []string{"take", "takeOn", "optTake", "optTakeOn", "gotTake", "gotTakeOn", "mixTake", "optDie", "mixDie", "optStop"}

// ownParamMoved is what testdata/ownparam.ergo prints for the moves that
// return the value (case (a)): the caller owns it and releases it once
// (done, then close), at T = Res and at T = int, and a variant's
// concrete part is released once by the generic body's frame (close 70,
// close 71) before the value reaches its caller.
var ownParamMoved = []string{
	"take Res: done 1, close 1",
	"take int: done 1",
	"takeOn Res: done 2, close 2",
	"takeOn int: done 2",
	"optTake Res: done 3, close 3",
	"optTake int: done 3",
	"optTakeOn Res: done 4, close 4",
	"optTakeOn int: done 4",
	"gotTake Res: done 5, close 5",
	"gotTake int: done 5",
	"gotTakeOn Res: done 6, close 6",
	"gotTakeOn int: done 6",
	"mixTake Res: lend 70, close 70, done 7, close 7",
	"mixTake int: lend 71, close 71, done 7",
}

// ownParamRefused is a generic body over each variant carrier that drops
// a bound value of an own T on an arm (case (b)) or holds it across a
// failure edge (case (c), a try): the checker refuses both, S108 Gap 42
// (check/ownership.go releases), so no lowering has a T to release there.
func ownParamRefused() map[string]string {
	carriers := map[string][3]string{
		// the parameter, the arm that binds v, the other arms
		"exit":   {"t own task.Task[T, noFail]", "match task.ExitOf(t) {\n\tcase task.Done[T]{Value: v}:", "\tcase task.Failed[noFail]:\n\t\tdie \"f\"\n\tcase task.Defected:\n\t\tdie \"d\"\n\tcase task.Stopped:\n\t\tdie \"s\"\n\t}"},
		"option": {"o own Option[T]", "match o {\n\tcase Some[T]{Value: v}:", "\tcase None:\n\t\tdie \"none\"\n\t}"},
		"union":  {"o own Got[T]", "match o {\n\tcase gotV[T]{V: v}:", "\tcase gotNone:\n\t\tdie \"none\"\n\t}"},
	}
	out := map[string]string{}
	for name, c := range carriers {
		head := "type noFail {}\n\ntype gotV[T own] { V T }\n\ntype gotNone {}\n\ntype Got[T own] = gotV[T] | gotNone\n\nfunc may(b bool) int fails noFail {\n\tif b {\n\t\tfail noFail\n\t}\n\t1\n}\n\n"
		if name == "exit" {
			head = "import task\n\n" + head
		}
		out[name+" drop"] = head + "func f[T own](" + c[0] + ", w T) T defects {\n\t" + c[1] + "\n\t\tw\n" + c[2] + "\n}\n"
		out[name+" try"] = head + "func f[T own](" + c[0] + ") T fails noFail defects {\n\t" + c[1] + "\n\t\tlet n = try may(true)\n\t\tif n == 2 {\n\t\t\treturn v\n\t\t}\n\t\treturn v\n" + c[2] + "\n}\n"
	}
	return out
}

// TestIRMovesAnOwnTypeParameterOutOfAVariant holds that a generic body
// that moves a value of an own type parameter out of a variant (task.Exit,
// Option, a user union) lowers on the IR path with the fallback off, in a
// frame that owns nothing else and in one that starts a task, and that
// the built program releases what the source path releases, when it does.
// The checker registers no release for a part whose only resource is a
// value of an own T (check/ownership.go owned), so the IR hands off and
// registers only what it registered (lower/ir_own.go patternRegistered).
//
// The cases: (a) the value is returned: the caller releases it once;
// (b) an arm drops it and (c) a failure edge leaves while it is held: the
// checker refuses both (S108 Gap 42). (c) a defect (optDie, mixDie) or a
// stop (optStop) between the bind and the return: the program is admitted
// and the two paths must print the same; both leak the value at T = Res
// today, against resources R5, until a generic body can release a T (the
// follow-up GENERIC-BODY-RELEASES-AN-OWN-T-ON-A-DEFECT-OR-STOP), and a
// variant's concrete part is released once on that path too.
//
// A Go test, not an Ergo one: its subject is which lowering builds the
// body (the IR report under NoFallback) and that the two lowerings agree,
// which no Ergo test can observe. It builds Go because the release
// order is what the built program does when it runs.
//
// Mutants only it kills (lower mutants.json): ir-own-type-param-source-kept,
// ir-own-type-param-binding-kept, ir-own-type-param-none-registered and
// ir-own-type-param-skip-widened.
func TestIRMovesAnOwnTypeParameterOutOfAVariant(t *testing.T) {
	for name, src := range ownParamRefused() {
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Load(file)
		if err == nil || !strings.Contains(err.Error(), "Gap 42") {
			t.Errorf("%s: the checker must refuse it with S108 Gap 42, got %v\n%s", name, err, src)
		}
	}
	text, err := os.ReadFile(filepath.Join("testdata", "ownparam.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	u := loadText(t, t.TempDir(), string(text))
	u.NoFallback = true
	_, rep, err := lower.LowerIR(u)
	if err != nil {
		t.Fatalf("LowerIR(NoFallback=true): %v", err)
	}
	for _, fn := range ownParamBodies {
		if !slices.Contains(rep.IR, fn) {
			t.Errorf("%s has no IR body (fallbacks %v)", fn, rep.Fallback)
		}
	}
	if t.Failed() {
		return
	}
	src, ir := needsBuild(t)
	_, got := compareBoth(t, src, ir, string(text), func() string {
		return "replay: go test -run '^TestIRMovesAnOwnTypeParameterOutOfAVariant$' ./internal/experimental/irspike"
	})
	lines := strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n")
	for _, want := range ownParamMoved {
		if !slices.Contains(lines, want) {
			t.Errorf("both paths: no line %q in\n%s", want, got.stdout)
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "mixDie Res:") && strings.Count(l, "close 100") != 1 {
			t.Errorf("mixDie: the concrete part must be released once on the defect: %q", l)
		}
	}
}
