package eval

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/runtime/rt"
	v1http "github.com/cevr/ergo/runtime/v1/http"
)

// TestHTTPPolicyAgreesWithRuntime holds std http's checks before the
// network to runtime/v1/http's, on generated input: a network policy's
// origins (schemes in any case, user information, default and
// zero-padded ports, IPv6 with zones, paths, queries, fragments) and
// limits, through std http's Ergo checkNetwork run here over Go's own
// url.Parse and netip.ParseAddr (gohost.go), against the Go body it
// replaced (NP4f-URL; oldCheckNetwork); a URL fetched under a policy that allows no
// origin, so each one is refused or malformed before an exchange (control
// bytes, backslashes, a scheme with one slash, bad ports); and Listen of
// an address no host can bind. Both sides' outcomes are compared value for
// value and failure for failure. A failing seed prints the call and both
// outcomes, and ERGO_EVAL_HTTP_SEED=<seed> replays it.
//
// Mutants only it kills (testdata/mutants.json): oracle-o23-default-port,
// oracle-o23-host-case, oracle-o23-refused-allowed, oracle-o23-limits,
// oracle-o23-listen-text.
func TestHTTPPolicyAgreesWithRuntime(t *testing.T) {
	n := 300
	if testing.Short() {
		n = 100
	}
	first := uint64(0)
	if s := os.Getenv("ERGO_EVAL_HTTP_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	pkg := checked(t, "import http\n\ntest T {\n\tassert http.AnySuccess == http.AnySuccess\n}\n")
	funcs := map[string]*check.Func{}
	for _, p := range imports(pkg) {
		for _, f := range p.Funcs {
			funcs[p.Path+"."+f.Name] = f
		}
	}
	in := &interp{budget: DefaultBudget(), root: pkg, files: map[syntax.Decl]*syntax.File{}, initials: map[*check.TypeName]Value{}, host: &host{}}
	if f := in.initialize(pkg); f != nil {
		t.Fatalf("initializers: %s", f.reason)
	}
	fr := in.newFrame(pkg, pkg.Tests[0].Decl)
	call := func(name string, args ...Value) string {
		in.steps, in.bytes = 0, 0
		return outcome(func() (Value, *abrupt) { return loadedNatives().std[name](in, fr, fr.decl, funcs[name], args) })
	}
	// callErgo runs a std function with an Ergo body.
	callErgo := func(name string, args ...Value) string {
		in.steps, in.bytes = 0, 0
		return outcome(func() (Value, *abrupt) { return in.call(fr, nil, funcs[name], nil, args) })
	}
	fn := funcs["http.checkNetwork"]
	runtime := func(f func() any) string {
		switch e := f().(type) {
		case v1http.HTTPInvalidClient:
			return "fails " + describe(stdRecord(fn, "InvalidClient", map[string]Value{"Origin": e.Origin, "Reason": e.Reason}))
		case v1http.HTTPInvalidLimits:
			return "fails " + describe(stdRecord(fn, "InvalidLimits", map[string]Value{"MaxBodyBytes": int64(e.MaxBodyBytes), "MaxHeaderBytes": int64(e.MaxHeaderBytes), "IdleTimeout": int64(e.IdleTimeout), "ReadHeaderTimeout": int64(e.ReadHeaderTimeout), "ReadBodyTimeout": int64(e.ReadBodyTimeout)}))
		case v1http.HTTPOriginRefused:
			return "fails " + describe(stdRecord(fn, "OriginRefused", map[string]Value{"Origin": e.Origin}))
		case v1http.HTTPSendFailed:
			return "fails " + describe(stdRecord(fn, "SendFailed", map[string]Value{"Kind": int64(e.Kind), "Reason": e.Reason, "Limit": int64(e.Limit)}))
		case v1http.HTTPListenFailed:
			return "fails " + describe(stdRecord(fn, "ListenFailed", map[string]Value{"Addr": e.Addr, "Reason": e.Reason}))
		case []string:
			vs := make([]Value, len(e))
			for i, s := range e {
				vs[i] = s
			}
			return describe(newSlice(vs))
		case error:
			return "unexpected error " + e.Error()
		case nil:
			return "no outcome"
		}
		return "unexpected"
	}
	for seed := first; seed < first+uint64(n); seed++ {
		r := rand.New(rand.NewPCG(seed, 0x4778))
		pick := func(xs ...string) string { return xs[r.IntN(len(xs))] }
		host := func() string {
			return pick("example.com", "EXAMPLE.com", "Ex.Org", "127.0.0.1", "[::1]", "[0:0::1]", "[fe80::1%25eth0]", "[FE80::1%25En1]", "[::ffff:1.2.3.4]", "[zz::1]", "a_b.test", "")
		}
		port := func() string {
			return pick("", "", ":80", ":443", ":8080", ":0080", ":0", ":65535", ":65536", ":x", ":")
		}
		origin := func() string {
			return pick("http", "https", "HTTP", "ftp", "") + pick("://", "://", ":/", "://user@") + host() + port() + pick("", "", "/", "/p", "?q", "#f", "?")
		}
		// checkNetwork: the canonical origins, or the first failure.
		var origins []string
		for range r.IntN(4) {
			origins = append(origins, origin())
		}
		lim := v1http.HTTPLimits{MaxBodyBytes: 1 + r.IntN(9), MaxHeaderBytes: 1 + r.IntN(9), IdleTimeout: time.Second, ReadHeaderTimeout: time.Second, ReadBodyTimeout: time.Second}
		switch r.IntN(8) {
		case 0:
			lim.MaxBodyBytes = -r.IntN(2)
		case 1:
			lim.ReadBodyTimeout = 0
		}
		limits := stdRecord(fn, "Limits", map[string]Value{"MaxBodyBytes": int64(lim.MaxBodyBytes), "MaxHeaderBytes": int64(lim.MaxHeaderBytes), "IdleTimeout": int64(lim.IdleTimeout), "ReadHeaderTimeout": int64(lim.ReadHeaderTimeout), "ReadBodyTimeout": int64(lim.ReadBodyTimeout)})
		texts := make([]Value, len(origins))
		for i, o := range origins {
			texts[i] = o
		}
		got := callErgo("http.checkNetwork", newSlice(texts), limits)
		want := runtime(func() any {
			out, err := oldCheckNetwork(origins, lim)
			if err != nil {
				return err
			}
			return out
		})
		if got != want {
			t.Fatalf("seed %d: checkNetwork(%q, %+v): the evaluator gives %s, runtime/v1 %s\nreplay: ERGO_EVAL_HTTP_SEED=%d go test -run TestHTTPPolicyAgreesWithRuntime ./internal/stage0/eval", seed, origins, lim, got, want, seed)
		}

		// A fetch under a policy that allows no origin.
		raw := pick("", " ", "\t") + pick("http", "HTTPS", "ftp") + pick("://", ":\\\\", ":/", ":") + pick("", "u@") + host() + port() + pick("", "/a", "\\b", "?x", "#y", "/\n/c") + pick("", " ", "\x01")
		method := pick("GET", "POST", "G T", "")
		name := pick("Accept", "X-A", "Bad Name")
		value := pick("v", "a\r\nb")
		var owners []string
		var creds []v1http.HTTPField
		if r.IntN(3) == 0 {
			owners, creds = []string{origin()}, []v1http.HTTPField{{Name: "Authorization", Value: "x"}}
		}
		hops := int64(r.IntN(4) - 1)
		field := func(f v1http.HTTPField) Value {
			return stdRecord(fn, "Field", map[string]Value{"Name": f.Name, "Value": f.Value})
		}
		ownerTexts, credValues := []Value{}, []Value{}
		for i := range owners {
			ownerTexts, credValues = append(ownerTexts, owners[i]), append(credValues, field(creds[i]))
		}
		header := []v1http.HTTPField{{Name: name, Value: value}}
		got = call("http.fetch", newSlice(nil), false, false, limits, hops, method, raw, newSlice([]Value{field(header[0])}), newSlice(ownerTexts), newSlice(credValues), "")
		want = runtime(func() any {
			_, err := v1http.HTTPFetch(rt.Root("eval http policy"), nil, false, v1http.HTTPLimits{MaxBodyBytes: 1, MaxHeaderBytes: 1, IdleTimeout: 1, ReadHeaderTimeout: 1, ReadBodyTimeout: 1}, int(hops), method, raw, header, owners, creds, "")
			return err
		})
		if got != want {
			t.Fatalf("seed %d: fetch(%q %q, header %q, owners %q, hops %d): the evaluator gives %s, runtime/v1 %s\nreplay: ERGO_EVAL_HTTP_SEED=%d go test -run TestHTTPPolicyAgreesWithRuntime ./internal/stage0/eval", seed, method, raw, header, owners, hops, got, want, seed)
		}

		// Listen of an address no host binds: a port out of range or
		// not a number, or no port.
		addr := pick("127.0.0.1", "[::1]", "0.0.0.0") + pick(":99999", ":-1", ":x", "", ":65536", ":1a")
		got = call("http.Listen", addr)
		want = runtime(func() any {
			l, err := v1http.HTTPListen(addr)
			if err == nil {
				l.Close()
				return fmt.Errorf("bound %s", addr)
			}
			return err
		})
		if got != want {
			t.Fatalf("seed %d: Listen(%q): the evaluator gives %s, runtime/v1 %s\nreplay: ERGO_EVAL_HTTP_SEED=%d go test -run TestHTTPPolicyAgreesWithRuntime ./internal/stage0/eval", seed, addr, got, want, seed)
		}
	}
}

// oldCheckNetwork is runtime/v1/http's HTTPCheckNetwork before NP4f-URL
// moved it to std http's Ergo (with HTTPCheckOrigin and networkOrigin):
// the reference the Ergo body is held to.
func oldCheckNetwork(origins []string, limits v1http.HTTPLimits) ([]string, error) {
	if !(limits.MaxBodyBytes > 0 && limits.MaxHeaderBytes > 0 && limits.IdleTimeout > 0 && limits.ReadHeaderTimeout > 0 && limits.ReadBodyTimeout > 0) {
		return nil, v1http.HTTPInvalidLimits(limits)
	}
	out := make([]string, 0, len(origins))
	for _, origin := range origins {
		u, err := url.Parse(origin)
		switch {
		case err != nil:
			return nil, v1http.HTTPInvalidClient{Origin: origin, Reason: err.Error()}
		case u.Scheme != "http" && u.Scheme != "https":
			return nil, v1http.HTTPInvalidClient{Origin: origin, Reason: "the scheme is not http or https"}
		case u.Host == "" || u.User != nil:
			return nil, v1http.HTTPInvalidClient{Origin: origin, Reason: "the authority is not a host and port"}
		case u.Path != "" && u.Path != "/", u.RawQuery != "", u.Fragment != "", u.ForceQuery:
			return nil, v1http.HTTPInvalidClient{Origin: origin, Reason: "an origin has no path, query or fragment"}
		}
		canonical, ok := oldNetworkOrigin(u)
		if !ok {
			return nil, v1http.HTTPInvalidClient{Origin: origin, Reason: "the origin is not valid"}
		}
		out = append(out, canonical)
	}
	return out, nil
}

// oldNetworkOrigin is runtime/v1/http's networkOrigin, false where it fails.
func oldNetworkOrigin(u *url.URL) (string, bool) {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	host, port := u.Hostname(), u.Port()
	if strings.Contains(host, ":") {
		address, zone, zoned := strings.Cut(host, "%")
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is6() {
			return "", false
		}
		host = ip.String()
		if zoned {
			host += "%" + zone
		}
	} else {
		host = strings.ToLower(host)
	}
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return "", false
		}
		port = strconv.FormatUint(n, 10)
	}
	if port == "80" && u.Scheme == "http" || port == "443" && u.Scheme == "https" {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return (&url.URL{Scheme: u.Scheme, Host: host}).String(), true
}
