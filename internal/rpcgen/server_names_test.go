package rpcgen

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// TestServerNamesUncheckedRequests catches rpcgen-wildcard-request-arm,
// which the other rpcgen tests cannot: they run the generated server or
// check that it compiles, and an empty case _: arm behaves the same for a
// valid request. It sees that handle's request match names the operation
// with no wide int by name instead of ending in case _:, so a stale server
// fails to check when its contract gains an operation. The Go generator
// writes Go string templates that no Ergo law can inspect; the pure-Ergo
// twin's law covers the Ergo generator.
func TestServerNamesUncheckedRequests(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module mod\n")
	writeFile(t, filepath.Join(dir, "svc", "svc.ergo"), "type Svc {\n\tAdd(n int) int,\n\tPing() int,\n}\n")
	a, err := stage0front.CheckDir(filepath.Join(dir, "svc"))
	if err != nil || a.Root().Package == nil {
		t.Fatalf("the contract does not check: %v %v", err, a.Diagnostics)
	}
	hub, err := GenerateAPI(a.Root().Package, "mod/svc", "Svc")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(a.Root().Package, "mod/svc", "Svc", "mod/svc/"+hub.Dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := out.Files["server.ergo"]
	reqSt := strings.Index(srv, "match req {")
	ansSt := strings.Index(srv, "match answer(req)")
	if reqSt < 0 || ansSt <= reqSt {
		t.Fatalf("the generated server has no request match before its answer: %s", srv)
	}
	reqMatch := srv[reqSt:ansSt]
	if !strings.Contains(reqMatch, "case AddRequest as r:") {
		t.Fatalf("the range-checked request is missing its arm: %s", reqMatch)
	}
	if !strings.Contains(reqMatch, "case PingRequest:") {
		t.Fatalf("the unchecked request is not named in handle's request match: %s", reqMatch)
	}
	if strings.Contains(reqMatch, "case _:") {
		t.Fatalf("handle's request match has a wildcard arm: %s", reqMatch)
	}
}
