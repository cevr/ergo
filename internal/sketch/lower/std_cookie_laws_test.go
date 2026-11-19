package lower

import (
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// stdCookieLawsProbe restates std http's cookie laws and std csrf's
// (STD-SURVEY SM1) as Ergo tests over the packages. The probe stands
// outside them, so their helpers badSignature and refused are restated.
const stdCookieLawsProbe = `import csrf
import http
import rand

func badSignature(key string, c http.Cookie) bool {
	let _ = http.Unsigned(key, c) catch {
	case http.BadSignature:
		return true
	}
	false
}

func refused(key string, session string, token string) bool {
	csrf.Verify(key, session, token) catch {
	case csrf.BadToken:
		return true
	}
	false
}

test HttpSetCookieRoundTrips(c http.Cookie) {
	let text = http.CookieText(c)
	if text == "" {
		return
	}
	let once = http.ParseSetCookie(text) catch {
	case http.BadCookie:
		assert false
		return
	}
	let twice = http.ParseSetCookie(http.CookieText(once)) catch {
	case http.BadCookie:
		assert false
		return
	}
	assert twice == http.Cookie{..once, Unparsed: []string{}}
}

test HttpCookieHeaderRoundTrips(cs []http.Cookie) {
	let text = http.CookieHeader(cs)
	let once = http.ParseCookie(text) catch {
	case http.BadCookie:
		assert text == ""
		return
	}
	let twice = http.ParseCookie(http.CookieHeader(once)) catch {
	case http.BadCookie:
		assert false
		return
	}
	assert twice == once
}

test HttpSignedUnsigns(key string, c http.Cookie) {
	let back = http.Unsigned(key, http.Signed(key, c)) catch {
	case http.BadSignature:
		assert false
		return
	}
	assert back == c
}

test HttpTamperedIsBadSignature(key string, other string, c http.Cookie, at int) {
	let s = http.Signed(key, c)
	let i = ((at % len(s.Value)) + len(s.Value)) % len(s.Value)
	let flip = if s.Value[i] == 'A' { "B" } else { "A" }
	let changed = http.Cookie{..s, Value: s.Value[0:i] + flip + s.Value[i+1:len(s.Value)]}
	let moved = http.Cookie{..s, Name: s.Name + "x"}
	assert badSignature(key, changed) && badSignature(key, moved) && (other == key || badSignature(other, s))
}

test CsrfTokenVerifies(seed uint64, key string, session string) {
	let p = rand.NewSeededSecure(seed)
	let t = with context { rand.Secure: p } { csrf.Token(key, session) }
	let u = with context { rand.Secure: p } { csrf.Token(key, session) }
	csrf.Verify(key, session, t) catch {
	case csrf.BadToken:
		assert false
		return
	}
	assert t != u
}

test CsrfForgedIsBadToken(seed uint64, key string, other string, session string, at int) {
	let t = with context { rand.Secure: rand.NewSeededSecure(seed) } { csrf.Token(key, session) }
	let i = ((at % len(t)) + len(t)) % len(t)
	let changed = t[0:i] + (if t[i] == 'A' { "B" } else { "A" }) + t[i+1:len(t)]
	assert refused(key, session, changed) && (other == session || refused(key, other, t)) && (other == key || refused(other, session, t))
}
`

// stdCookieLawStatements are the cookie and csrf laws' statements, as the
// ledger writes them.
var stdCookieLawStatements = map[string]string{
	"http SetCookieRoundTrips":    `SetCookieRoundTrips(c Cookie) { let text = CookieText(c) if text == "" { return true } let once = ParseSetCookie(text) catch { case BadCookie: return false } let twice = ParseSetCookie(CookieText(once)) catch { case BadCookie: return false } twice == Cookie{..once, Unparsed: []string{}} }`,
	"http CookieHeaderRoundTrips": `CookieHeaderRoundTrips(cs []Cookie) { let text = CookieHeader(cs) let once = ParseCookie(text) catch { case BadCookie: return text == "" } let twice = ParseCookie(CookieHeader(once)) catch { case BadCookie: return false } twice == once }`,
	"http SignedUnsigns":          `SignedUnsigns(key string, c Cookie) { let back = Unsigned(key, Signed(key, c)) catch { case BadSignature: return false } back == c }`,
	"http TamperedIsBadSignature": `TamperedIsBadSignature(key string, other string, c Cookie, at int) { let s = Signed(key, c) let i = ((at % len(s.Value)) + len(s.Value)) % len(s.Value) let flip = if s.Value[i] == 'A' { "B" } else { "A" } let changed = Cookie{..s, Value: s.Value[0:i] + flip + s.Value[i+1:len(s.Value)]} let moved = Cookie{..s, Name: s.Name + "x"} badSignature(key, changed) && badSignature(key, moved) && (other == key || badSignature(other, s)) }`,
	"csrf TokenVerifies":          `TokenVerifies(seed uint64, key string, session string) { let p = rand.NewSeededSecure(seed) let t = with context { rand.Secure: p } { Token(key, session) } let u = with context { rand.Secure: p } { Token(key, session) } Verify(key, session, t) catch { case BadToken: return false } t != u }`,
	"csrf ForgedIsBadToken":       `ForgedIsBadToken(seed uint64, key string, other string, session string, at int) { let t = with context { rand.Secure: rand.NewSeededSecure(seed) } { Token(key, session) } let i = ((at % len(t)) + len(t)) % len(t) let changed = t[0:i] + (if t[i] == 'A' { "B" } else { "A" }) + t[i+1:len(t)] refused(key, session, changed) && (other == session || refused(key, other, t)) && (other == key || refused(other, session, t)) }`,
}

// TestStdCookieLawsRun runs std http's cookie laws and std csrf's
// (STD-SURVEY SM1) as the probe's tests with --seed 1; lawledger.Run
// holds that the probe restates exactly the ledger's laws whose runner is
// this test, each with the row's statement, and that each passed.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func TestStdCookieLawsRun(t *testing.T) {
	needsBuild(t)
	if laws := lawProbe(t, "stdcookie", stdCookieLawsProbe, stdCookieLawStatements); laws != nil {
		lawledger.Run(t, laws)
	}
}
