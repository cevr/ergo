package stdlib_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// groupCaller is a program whose view makes two component calls (head
// and card, each through the frame's group), and whose head calls a
// primitive of the frame's own package (ui.Text, a plain call).
const groupCaller = `import ui

type Item { n int, on bool }

func head(f mut ui.Frame[int]) {
	ui.Text(f, "head")
}

func card(f mut ui.Frame[int], it Item) {
	ui.Text(f, "n \(it.n)")
}

func view(f mut ui.Frame[int], it Item) {
	head(f)
	card(f, it)
}

func main() {
	let mut f = ui.NewFrame[int]()
	let _ = ui.Render(&f, view, Item{n: 1, on: true})
}
`

// TestGroupProtocolCopyAgrees is the group protocol's parity (SP9; owner,
// 2026-11-16: std has no privileges over user code): a user library that
// declares a frame, a group of the group shape and a law that reaches it
// (here std ui copied into the user package copy/ui) gets the component
// calls std ui gets, the same Go; the same library without any law that
// reaches its group gets plain calls, since the compiler sends a call
// through a group only on the law the skip rests on (lower/uigroup.go,
// groupFrame). A call of the frame package's own function (ui.Text) is
// never a group.
//
// Only view's Go is compared: the inlined bodies of ui's primitives differ
// between std and a copy by the flat-union lowering (TestStdCopyAgrees
// holds ui's copy the same).
// groupLaws are the laws of std ui that reach its group (lower/uigroup.go,
// groupLawed), in one place: the unlawed copy is the copy without every
// one of them. A law added to ui that reaches the group and is not listed
// here fails the check below with its name.
var groupLaws = []string{
	"GroupByKeepsAfterCheapEqual",
	"GroupSkipsEqualArguments",
	"CommittedCountsSkippedComponentSubtreeNodes",
}

func TestGroupProtocolCopyAgrees(t *testing.T) {
	pair := checkCopy(t, "ui")
	if len(pair.diags) > 0 {
		t.Fatalf("the copy of ui does not check: %v", pair.diags[0])
	}
	// The groups are named as the lowering finds them, by shape and law
	// (lower.GroupFuncsForTest), never by their spellings: the one of
	// Go-comparable arguments (four parameters) and the one of arguments
	// Go's == cannot compare (seven, groupBy). A law that reaches a group
	// through the functions of its package makes it lawed as a direct one
	// does (lower/uigroup.go, groupLawed).
	group := ""
	groupBy := ""
	for _, g := range lower.GroupFuncsForTest(pair.std) {
		switch len(g.Sig.Params) {
		case 4:
			// copyNormalise folds the copy's alias into this alias and
			// copyCanonicalNames numbers the same stem in both builds.
			group = lower.PackageAlias(g.Pkg.Path) + "__" + g.Name + "_#0["
		case 7:
			groupBy = lower.PackageAlias(g.Pkg.Path) + "__" + g.Name + "_#0["
		}
	}
	if group == "" {
		t.Fatal("std ui declares no lawed group")
	}
	if groupBy == "" {
		t.Fatal("std ui declares no group lawed through its package's functions")
	}
	text := copyLower(t, pair, groupCaller, false)
	view := goFunc(t, text, "view")
	if n := strings.Count(view, group); n != 2 {
		t.Fatalf("std ui: view's Go has %d group calls, want 2 (head's and card's):\n%s", n, view)
	}
	if h := goFunc(t, text, "head"); strings.Contains(h, group) {
		t.Errorf("std ui: head's call of ui.Text, a function of the frame's own package, is a group:\n%s", h)
	}
	if copied := goFunc(t, copyLower(t, pair, groupCaller, true), "view"); copied != view {
		x, y := firstDiff(view, copied)
		t.Errorf("a user library with the group protocol gets other Go than std ui for a component call:\nstd:  %s\ncopy: %s", x, y)
	}
	unlawed := checkCopyEdited(t, "ui", func(file, text string) string {
		for _, law := range groupLaws {
			at := strings.Index(text, "law "+law+"(")
			if at < 0 {
				continue
			}
			end := strings.Index(text[at:], "\n}\n")
			if end < 0 {
				t.Fatalf("%s: law %s has no end", file, law)
			}
			text = text[:at] + text[at+end+3:]
		}
		return text
	})
	if len(unlawed.diags) > 0 {
		t.Fatalf("the copy of ui without %s does not check: %v", strings.Join(groupLaws, ", "), unlawed.diags[0])
	}
	for _, g := range lower.GroupFuncsForTest(unlawed.copied) {
		names := groupLawsReaching(unlawed.copied, g)
		if len(names) == 0 {
			names = []string{"?"}
		}
		t.Fatalf("the copy of ui still has a law that reaches the group: law %s reaches %s", strings.Join(names, ", law "), g.Name)
	}
	if v := goFunc(t, copyLower(t, unlawed, groupCaller, true), "view"); strings.Contains(v, group) {
		t.Errorf("a library whose laws do not reach its group gets component calls through it:\n%s", v)
	}
}

// groupLawsReaching names the top-level laws of pkg that reach g, as
// lower's groupLawed finds them: a law whose body names g, or names a
// function of pkg whose body reaches g.
func groupLawsReaching(pkg *check.Package, g *check.Func) []string {
	if pkg.Info == nil || g.Decl == nil {
		return nil
	}
	seen := map[*syntax.FuncDecl]bool{}
	var reaches func(n syntax.Node) bool
	reaches = func(n syntax.Node) bool {
		found := false
		syntax.Inspect(n, func(m syntax.Node) bool {
			if found {
				return false
			}
			id, ok := m.(*syntax.Ident)
			if !ok {
				return true
			}
			f, ok := pkg.Info.Uses[id].(*check.Func)
			if !ok || f.Pkg != pkg || f.Decl == nil {
				return true
			}
			if f.Decl == g.Decl {
				found = true
			} else if !seen[f.Decl] && f.Decl.Body != nil {
				seen[f.Decl] = true
				found = reaches(f.Decl.Body)
			}
			return !found
		})
		return found
	}
	var names []string
	for _, law := range pkg.Laws {
		if law.Owner == nil && law.Machine == nil && law.Decl != nil && law.Decl.Body != nil && reaches(law.Decl.Body) {
			names = append(names, law.Name)
		}
	}
	return names
}

// goFunc is the normalised Go text of the function name in the lowered
// files text.
func goFunc(t *testing.T, text, name string) string {
	t.Helper()
	at := strings.Index(text, "\nfunc "+name+"_#0(") // copyCanonicalNames
	if at < 0 {
		t.Fatalf("no func %s in the lowered Go:\n%s", name, text)
	}
	end := strings.Index(text[at+1:], "\n}\n")
	if end < 0 {
		t.Fatalf("func %s has no end in the lowered Go", name)
	}
	return text[at+1 : at+1+end+2]
}
