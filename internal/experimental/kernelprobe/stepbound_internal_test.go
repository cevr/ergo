package kernelprobe

import (
	"context"
	"encoding/json"
	"testing"
)

// stepWire stands in for the native Luau worker: it dispatches one instantly
// open call through the real evalBridge, then reports the cell's held wait
// steps and whether the bridge handed the call off.
type stepWire struct {
	bridge *evalBridge

	sawMaxSteps  int
	sawCallSteps int
}

func (w *stepWire) EvalJSON(reqJSON string) (string, error) {
	var payload struct {
		MaxCallWaitSteps int `json:"max_call_wait_steps"`
		CallWaitSteps    int `json:"call_wait_steps"`
	}
	if err := json.Unmarshal([]byte(reqJSON), &payload); err != nil {
		return "", err
	}
	w.sawMaxSteps = payload.MaxCallWaitSteps
	w.sawCallSteps = payload.CallWaitSteps
	if rc, _ := w.bridge.handleTool("slow", "{}", false); rc != 1 {
		return "", ErrEngineClosed
	}
	held := w.bridge.session.HeldSteps()
	status := "cut"
	if w.bridge.session.Handed() {
		status = "handed"
	}
	resp, err := json.Marshal(map[string]any{
		"status":     status,
		"held_steps": held,
		"cut":        map[string]any{"reason": "waiting"},
	})
	if err != nil {
		return "", err
	}
	return string(resp), nil
}

func (w *stepWire) RestoreJSON(string) (string, error) { return `{"ok":true}`, nil }
func (w *stepWire) SnapshotJSON() (string, error)      { return `{"format":2}`, nil }
func (w *stepWire) CutJSON(string) (string, error)     { return `{"ok":true}`, nil }
func (w *stepWire) Kill()                              {}
func (w *stepWire) Close()                             {}

// TestLuauStepBoundYieldsHandle proves the Phase-1 Luau bridge hands an open
// call off at the request's wait-step bound rather than a wall-clock deadline: a
// call that needs more steps than the bound is journaled pending and handed off
// with the bound's held steps, and one at the bound is not handed off. It alone
// kills atlas-luau-step-bound-ignores-request-bound, which lets the global
// maximum override the request's tighter bound.
func TestLuauStepBoundYieldsHandle(t *testing.T) {
	const bound = 2
	for _, tc := range []struct {
		name    string
		steps   int
		pending bool
	}{
		{name: "at_the_bound", steps: bound, pending: false},
		{name: "past_the_bound", steps: bound + 1, pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools := NewToolRegistry(nil)
			err := tools.Bind("slow", ToolSpec{Name: "slow", Mode: ToolSync}, func(context.Context, ToolCall) (ToolOutcome, error) {
				return ToolOutcome{Unfinished: true}, nil
			})
			if err != nil {
				t.Fatalf("bind slow: %v", err)
			}
			eng := &nativeEngine{name: "luau", tools: tools, bindings: make(map[string]any)}
			eng.bridge = &evalBridge{engine: eng, maps: make(map[string]*mapTracker)}
			wire := &stepWire{bridge: eng.bridge}
			eng.wire = wire

			res, err := eng.Eval(context.Background(), EvalRequest{
				CellID:           "cell-bound",
				SessionID:        "sess-bound",
				OwnerID:          "owner-bound",
				Role:             RoleWorker,
				Code:             "slow()",
				MaxCallWaitSteps: bound,
				CallWaitSteps:    tc.steps,
			})
			if err != nil {
				t.Fatalf("eval: %v", err)
			}
			if wire.sawMaxSteps != bound || wire.sawCallSteps != tc.steps {
				t.Fatalf("wire saw max=%d call=%d, want max=%d call=%d", wire.sawMaxSteps, wire.sawCallSteps, bound, tc.steps)
			}
			if res.Status != EvalCut {
				t.Fatalf("status = %q, want %q", res.Status, EvalCut)
			}
			if res.HeldSteps != bound {
				t.Fatalf("HeldSteps = %d, want %d", res.HeldSteps, bound)
			}
			if res.Cut == nil {
				t.Fatal("no cut info")
			}
			pending, started := false, false
			for _, c := range res.Cut.Calls {
				if c.HandleID == "" {
					t.Fatal("cut call has no handle")
				}
				switch c.Status {
				case CallPending:
					pending = true
				case CallStarted:
					started = true
				}
			}
			if pending != tc.pending {
				t.Fatalf("pending=%v started=%v, want pending=%v", pending, started, tc.pending)
			}
		})
	}
}
