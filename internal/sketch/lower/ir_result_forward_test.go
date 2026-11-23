package lower

import "testing"

// TestIRResultForwardKeepsObservableSlots exercises the smallest IR where
// a slot's value or identity can be observed after moving the assignment.
// Mutants: inline-result-forward-unpins-dest, inline-result-forward-unpins-src,
// inline-result-forward-crosses-control, inline-result-forward-stale-pins.
func TestIRResultForwardKeepsObservableSlots(t *testing.T) {
	local := func(i int) *irExpr { return &irExpr{K: "local", I: i} }
	field := func(i int) *irExpr { return &irExpr{K: "field", X: local(i), Name: "Array"} }
	for _, kind := range []string{"private", "dest address", "dest capture", "dest array view", "coalesced address", "source address", "conditional exit"} {
		t.Run(kind, func(t *testing.T) {
			copy := &irStmt{K: "set", Local: 0, X: local(1)}
			branch := []*irStmt{{K: "def", Local: 1, X: &irExpr{K: "call", Name: "next", Args: []*irExpr{local(0)}}}}
			var before []*irStmt
			switch kind {
			case "dest address":
				before = []*irStmt{{K: "def", Local: 2, X: &irExpr{K: "addr", X: field(0)}}}
			case "dest capture":
				before = []*irStmt{{K: "def", Local: 2, X: &irExpr{K: "func", Body: []*irStmt{{K: "set", Local: 0, X: &irExpr{K: "zero", T: "Cell"}}}}}}
			case "dest array view":
				before = []*irStmt{{K: "def", Local: 2, X: &irExpr{K: "slice", X: field(0), Args: []*irExpr{nil, nil}}}}
			case "coalesced address":
				before = []*irStmt{
					{K: "def", Local: 3, X: &irExpr{K: "zero", T: "Cell"}},
					{K: "def", Local: 2, X: &irExpr{K: "addr", X: field(3)}},
					{K: "def", Local: 0, X: local(3)},
				}
			case "source address":
				branch = append(branch, &irStmt{K: "expr", X: &irExpr{K: "call", Name: "retain", Args: []*irExpr{{K: "addr", X: field(1)}}}})
			case "conditional exit":
				branch = append(branch, &irStmt{K: "if", X: &irExpr{K: "global", Name: "stop"}, Then: []*irStmt{{K: "goto", Label: "done"}}})
			}
			branch = append(branch, copy)
			body := append(before, &irStmt{K: "block", Body: branch}, &irStmt{K: "block", Label: "done"})
			in := &irInliner{
				st:         &irState{},
				fn:         &irFunc{Locals: []irLocal{{Type: "Cell"}, {Type: "Cell"}, {Type: "any"}, {Type: "Cell"}}},
				resultSets: map[*irStmt]bool{copy: true},
			}
			in.coalesce(body)
			if got, want := in.st.report.ResultForwards == 1, kind == "private"; got != want {
				t.Errorf("forwarded = %v, want %v", got, want)
			}
		})
	}
}
