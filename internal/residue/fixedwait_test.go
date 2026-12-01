package residue

import (
	"go/ast"
	"go/token"
	"testing"
)

// TestFixedWaitRule pins the rule on fixed sources.
func TestFixedWaitRule(t *testing.T) {
	for _, c := range []struct {
		body string
		bad  int
		name string
	}{
		{`select { case <-done: case <-time.After(3 * time.Second): t.Fatal() }`, 1, "a 3 s bound"},
		{`time.Sleep(10 * time.Millisecond)`, 1, "an ordering sleep"},
		{`<-time.After(hold)`, 1, "a constant of the package"},
		{`limit := 2 * time.Minute; <-time.After(limit)`, 1, "a name given only a constant"},
		{`limit := 2 * time.Minute; if long { limit = testwait.Left(t) }; <-time.After(limit)`, 0, "a name also given a derived bound"},
		{`ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute); defer cancel()`, 1, "a context of 4 min"},
		{`ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Minute)); defer cancel()`, 1, "a context deadline from now"},
		{`_ = conn.SetDeadline(time.Now().Add(3 * time.Second))`, 1, "a connection deadline"},
		{`deadline := time.Now().Add(10 * time.Second); for time.Now().Before(deadline) { poll() }`, 1, "a poll until a deadline"},
		{`old := time.Now().Add(time.Hour); walk(old)`, 0, "a time as data"},
		{`cmd.WaitDelay = 5 * time.Second`, 1, "a WaitDelay"},
		{`exec.Command("go", "test", "-timeout=3m", ".")`, 1, "a go test flag"},
		{`f.run("-timeout", "20s", "p")`, 1, "a runner flag"},
		{`rows := [][]string{{"-timeout", "2s", "p"}}; use(rows)`, 1, "a runner flag in a slice"},
		{`<-time.After(testwait.Left(t) / 2)`, 0, "a bound from the deadline"},
		{`<-testwait.After(t)`, 0, "the helper"},
		{`time.Sleep(time.Duration(rng.IntN(3000)) * time.Microsecond)`, 0, "a random delay"},
		{`time.Sleep(0)`, 0, "a yield"},
	} {
		src := "package p\n\nconst hold = 300 * time.Millisecond\n\nfunc TestX(t *testing.T) {\n\t" + c.body + "\n}\n"
		if got := fixedWaits(t, "p_test.go", []byte(src), nil); len(got) != c.bad {
			t.Errorf("%s: %s: %d fixed waits flagged (%v), want %d", c.name, c.body, len(got), got, c.bad)
		}
	}
	bench := "package p\n\nfunc BenchmarkX(b *testing.B) {\n\ttime.Sleep(time.Second)\n}\n"
	if got := fixedWaits(t, "p_test.go", []byte(bench), nil); len(got) != 0 {
		t.Errorf("a benchmark: %d fixed waits flagged, want 0", len(got))
	}
	pkg := map[string]ast.Expr{"loadBound": &ast.BinaryExpr{X: &ast.BasicLit{Kind: token.INT, Value: "30"}, Op: token.MUL, Y: &ast.SelectorExpr{X: ast.NewIdent("time"), Sel: ast.NewIdent("Second")}}}
	other := "package p\n\nfunc TestY(t *testing.T) {\n\t<-time.After(loadBound)\n}\n"
	if got := fixedWaits(t, "p_test.go", []byte(other), pkg); len(got) != 1 {
		t.Errorf("a constant of another file of the package: %d fixed waits flagged, want 1", len(got))
	}
}
