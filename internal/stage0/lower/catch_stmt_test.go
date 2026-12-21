package lower

import (
	"go/token"
	"strings"
	"testing"
)

// catchStmtSource calls Stop, an operation whose row is the type parameter
// F, as a statement under each statement form of try and catch, in
// functions over Stopper[F]. Quiet's Stop fails nothing, so each function
// has a copy for the empty row (opsabi.go), where the call cannot fail.
const catchStmtSource = `type Boom {}

type Stopper[F] {
	Stop() fails F,
}

type Quiet {} implements Stopper

type Loud {} implements Stopper[Boom]

func Stop(q Quiet) {}

func Stop(l Loud) fails Boom {
	return Boom
}

func halt[F](s Stopper[F]) fails F {
	try s.Stop()
}

func wildcard[F](s Stopper[F]) bool {
	s.Stop() catch {
	case _:
	}
	true
}

func named[F](s Stopper[F]) bool {
	s.Stop() catch {
	case err:
		let _ = err
	}
	true
}

func tried[F](s Stopper[F]) bool fails F {
	try s.Stop()
	true
}

func plain[F](s Stopper[F]) bool {
	halt(s) catch {
	case _:
	}
	true
}

func tail[F](s Stopper[F]) {
	s.Stop() catch {
	case _:
	}
}

func main() {
	let _ = wildcard(Quiet)
	let _ = wildcard(Loud)
	let _ = named(Quiet)
	let _ = named(Loud)
	let _ = tried(Quiet)
	let _ = tried(Loud) catch {
	case _: false
	}
	let _ = plain(Quiet)
	let _ = plain(Loud)
	tail(Quiet)
	tail(Loud)
}
`

// TestCatchStatementKeepsItsCall is the smallest repro of
// STAGE0-CATCH-STMT-DROPPED: in the copy of a generic function for an
// empty row, a call caught or tried as a statement came back from the IR's
// catch (or try) whole, and failStmt dropped it, so the Go of the copy did
// not call it at all (std/actor's a.Stop() under catch: the actor never
// stopped). Each empty-row copy must still make its call. Mutant:
// failstmt-drops-call-value (failStmt keeps only the statements before
// the value).
func TestCatchStatementKeepsItsCall(t *testing.T) {
	u := factsUnit(t, catchStmtSource)
	u.NoFallback = true
	files, report, err := LowerIR(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) != 0 {
		t.Fatalf("want every body on the IR, fallback %v", report.Fallback)
	}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatal(err)
	}
	typecheckGo(t, []*lowered{{name: "catchstmt", src: catchStmtSource, files: printed}})
	var text strings.Builder
	for _, f := range printed {
		text.Write(f.Data)
	}
	for _, c := range []struct{ fn, call string }{
		{"wildcard", "s.Stop(env.task)"},
		{"named", "s.Stop(env.task)"},
		{"tried", "s.Stop(env.task)"},
		{"tail", "s.Stop(env.task)"},
		{"halt", "s.Stop(env.task)"},
		{"plain", "haltMono_"},
	} {
		head := "func " + c.fn + "Mono_"
		body := funcText(text.String(), head)
		if body == "" {
			t.Fatalf("no empty-row copy of %s (%s…)\n%s", c.fn, head, text.String())
		}
		if !strings.Contains(body, c.call) {
			t.Errorf("the empty-row copy of %s does not call %s:\n%s%s", c.fn, c.call, head, body)
		}
	}
}
