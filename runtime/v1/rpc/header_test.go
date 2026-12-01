package rpc

import (
	"fmt"
	"math/rand/v2"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/cevr/ergo/runtime/rt"
	ergohttp "github.com/cevr/ergo/runtime/v1/http"
)

// transportHeaders are the fields Go's client and the protocol set on every
// request whatever the caller gives: the property compares the rest.
var transportHeaders = map[string]bool{"Content-Type": true, "Host": true, "User-Agent": true, "Content-Length": true, "Accept-Encoding": true}

// givenFields is the seeded header of one case: zero to four fields, some
// sharing a name, with values of printable ASCII and inner spaces.
func givenFields(r *rand.Rand) []ergohttp.HTTPField {
	names := []string{"X-Board-Profile", "X-Trace", "Authorization", "X-Session"}
	n := r.IntN(5)
	out := make([]ergohttp.HTTPField, 0, n)
	for range n {
		var v strings.Builder
		for range 1 + r.IntN(12) {
			v.WriteByte(byte('!' + r.IntN('~'-'!'+1)))
			if r.IntN(6) == 0 {
				v.WriteString(" x")
			}
		}
		out = append(out, ergohttp.HTTPField{Name: names[r.IntN(len(names))], Value: v.String()})
	}
	return out
}

// byName is fields grouped by canonical name, each name's values in order,
// without the transport's own fields.
func byName(fields []ergohttp.HTTPField) map[string][]string {
	out := map[string][]string{}
	for _, f := range fields {
		name := textproto.CanonicalMIMEHeaderKey(f.Name)
		if !transportHeaders[name] {
			out[name] = append(out[name], f.Value)
		}
	}
	return out
}

// TestRPCCallSendsExactlyTheGivenHeader is the property of DialWith's
// header (std rpc): over seeded headers, the server of a Call sees each
// given field, with its value, each name's values in the order given, and
// no other field than the transport's own; with no header it sees none.
// It catches rpc-header-dropped (the loop that adds the fields removed)
// and rpc-header-last-only (Set in place of Add, so a repeated name keeps
// only its last value). A failing seed prints itself and both headers.
func TestRPCCallSendsExactlyTheGivenHeader(t *testing.T) {
	var mu sync.Mutex
	var seen []ergohttp.HTTPField
	l := startHTTP(t, func(ct *rt.Task, _ *ergohttp.Exchange, _, _, _ string, _, header []ergohttp.HTTPField, body string, _ bool, _ string) ergohttp.HTTPResponse {
		mu.Lock()
		seen = slices.Clone(header)
		mu.Unlock()
		envs, err := RPCParse(body, false)
		if err != nil {
			return ergohttp.HTTPResponse{Status: 400, Body: err.Error()}
		}
		echo := func(*rt.Task, string, string) (string, error) { return "null", nil }
		return ergohttp.HTTPResponse{Status: 200, Header: []ergohttp.HTTPField{{Name: "Content-Type", Value: rpcJSON}}, Body: RPCExits("rpc header test", ct, envs, echo)}
	})
	url := "http://" + l.Addr() + "/rpc"
	task := rt.Root("rpc header client")
	for seed := uint64(1); seed <= 64; seed++ {
		given := givenFields(rand.New(rand.NewPCG(seed, 0)))
		if _, err := RPCCall(task, url, given, "Unit", `{}`); err != nil {
			t.Fatalf("seed %d: Call = %v", seed, err)
		}
		mu.Lock()
		got := byName(seen)
		mu.Unlock()
		want := byName(given)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("seed %d (replay: go test ./runtime/v1/rpc -run TestRPCCallSendsExactlyTheGivenHeader): the server saw %v, want %v (given %v)", seed, got, want, given)
		}
	}
}
