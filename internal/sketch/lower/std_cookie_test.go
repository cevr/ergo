package lower

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// cookieProgram reads one operation per line, its texts hex-encoded after
// an "x" (so a text may hold any byte, and "x" alone is ""), and prints
// one line per operation, every text in it quoted as Go's strconv.Quote
// does.
//
//	C t      http.ParseCookie: "ok" and each cookie's name, value and
//	         Quoted, or "err" and Go's error text
//	S t      http.ParseSetCookie: "ok" and every field, or "err" and text
//	W n v p d q e m s h ss pt   CookieText of the cookie of those fields:
//	         texts n v p d, then Quoted (0 or 1), Expires (Unix seconds or
//	         "-"), MaxAge, Secure, HttpOnly, SameSite (Go's 0 to 4) and
//	         Partitioned
const cookieProgram = `import hex
import http
import io
import strconv
import strings
import time

func text(s string) string { hex.Decode(s[1:len(s)]) catch { case hex.Malformed: "?" } }

func q(s string) string { strconv.Quote(s) }

func num(s string) int { strconv.Atoi(s) catch { case strconv.Malformed, strconv.OutOfRange: 0 } }

func sameSite(n int) http.SameSite {
	match n {
	case 1:
		http.SameSiteDefault
	case 2:
		http.SameSiteLax
	case 3:
		http.SameSiteStrict
	case 4:
		http.SameSiteNone
	case _:
		http.NoSameSite
	}
}

func sameSiteNum(s http.SameSite) int {
	match s {
	case http.NoSameSite:
		0
	case http.SameSiteDefault:
		1
	case http.SameSiteLax:
		2
	case http.SameSiteStrict:
		3
	case http.SameSiteNone:
		4
	}
}

func fields(c http.Cookie) string {
	let expires = match c.Expires {
	case Some[time.Time] as t:
		strconv.Itoa(int(time.UnixSeconds(t.Value)))
	case None:
		"-"
	}
	let mut out = q(c.Name) + " " + q(c.Value) + " \(c.Quoted) " + q(c.Path) + " " + q(c.Domain) + " " + expires + " \(c.MaxAge) \(c.Secure) \(c.HttpOnly) \(sameSiteNum(c.SameSite)) \(c.Partitioned)"
	for u in c.Unparsed {
		out = out + " " + q(u)
	}
	out
}

func step(line string) string {
	let f = strings.Fields(line)
	let op = f[0]
	if op == "C" {
		let cs = http.ParseCookie(text(f[1])) catch {
		case http.BadCookie as b:
			return "err " + q(b.Reason)
		}
		let mut out = "ok"
		for c in cs {
			out = out + " " + q(c.Name) + "=" + q(c.Value) + " \(c.Quoted)"
		}
		return out
	}
	if op == "S" {
		let c = http.ParseSetCookie(text(f[1])) catch {
		case http.BadCookie as b:
			return "err " + q(b.Reason)
		}
		return "ok " + fields(c)
	}
	let c = http.Cookie{
		..http.NewCookie(text(f[1]), text(f[2])),
		Path:        text(f[3]),
		Domain:      text(f[4]),
		Quoted:      f[5] == "1",
		Expires:     if f[6] == "-" { None } else { Some{time.Unix(int64(num(f[6])), 0)} },
		MaxAge:      num(f[7]),
		Secure:      f[8] == "1",
		HttpOnly:    f[9] == "1",
		SameSite:    sameSite(num(f[10])),
		Partitioned: f[11] == "1",
	}
	q(http.CookieText(c))
}

func main() fails io.ReadFailed needs Console | Ambient {
	let all = with context { io.Stdin: io.NewStdin() } { try io.Stdin.ReadAll() }
	for line in strings.Lines(all) {
		Console.Println(step(strings.TrimSuffix(line, "\n")))
	}
}
`

// cookieRecorded are Cookie and Set-Cookie headers recorded from Go's own
// tests of net/http (cookie_test.go: readSetCookiesTests,
// readCookiesTests, the ParseCookie and ParseSetCookie tables) and from
// what browsers and servers send.
var cookieRecorded = []string{
	"Cookie-1=v$1", "NID=99=YsDT5i3E-CXax-; expires=Wed, 23-Nov-2011 01:05:03 GMT; path=/; domain=.google.ch; HttpOnly",
	".ASPXAUTH=7E3AA; expires=Wed, 07-Mar-2012 14:25:06 GMT; path=/; HttpOnly", "ASP.NET_SessionId=foo; path=/; HttpOnly",
	"samesitedefault=foo; SameSite", "samesiteinvalidisdefault=foo; SameSite=invalid", "samesitelax=foo; SameSite=Lax",
	"samesitestrict=foo; SameSite=Strict", "samesitenone=foo; SameSite=None", "special-1=a z", "special-2=\" z\"",
	"special-3=\"a \"", "special-4=\" \"", "special-5=a,z", "special-6=\",z\"", "special-7=a,", "special-8=\",\"",
	"empty-value=", "", "     ", "\t", "a=b; Partitioned", "a=b; Max-Age=0", "a=b; Max-Age=-1", "a=b; Max-Age=01",
	"a=b; Max-Age=x", "a=b; max-age=3600", "a=b; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "a=b; Expires=bad",
	"Cookie-1=v$1; c2=v2", "Cookie-1=v$1;c2=v2", "Cookie-1=v$1; ", "Cookie-1=\"v$1\"; c2=\"v2\"", "Cookie-1=v$1; c2=v2; c2=v3",
	"a b=c", "a=\"b", "a=b\"", "a=b\\c", "a=b; ; c=d", "noequal", "=v", "a=b; Path=/x\"y", "a=b; Domain=example.com",
	"a=b; domain=..x", "a=b; \u00e9=1", "a=b; Secure; HttpOnly; SameSite=lax; Path=/; Partitioned; Unknown=z",
}

// cookiePieces are the pieces generated headers are made of: names,
// values, and attributes, each well formed or not.
var cookiePieces = [3][]string{
	{"a", "Name", "x-y.z", "a b", "", "é", "a\"", "tok!#$%&'*+-.^_`|~", "a;", "a=", " a"},
	{"", "v", "\"v\"", "\"\"", "\"", "a b", "a,b", "\"a b\"", "a\"b", "a\\b", "a;b", "=", "x=y", " v", "v ", "\x7f", "é", "%41"},
	{"", "Path=/", "path=/a b", "Path=", "Domain=example.com", "domain=.a.b", "Domain=1.2.3.4", "Domain=bad_", "Secure", "secure=1",
		"HttpOnly", "SameSite=Lax", "samesite=STRICT", "SameSite=none", "SameSite=x", "SameSite", "SameSite=é", "Partitioned",
		"Max-Age=60", "max-age=0", "Max-Age=-5", "Max-Age=007", "Max-Age=+3", "Max-Age=9223372036854775808",
		"Expires=Wed, 21 Oct 2015 07:28:00 GMT", "expires=Sun, 06-Nov-1994 08:49:37 GMT", "Expires=Mon, 01 Jan 1600 00:00:00 GMT",
		"Expires=junk", "Other=thing", "flag", "é=1", "Path=a\"b", "=x"},
}

// cookieAlphabet are the bytes a mutation writes into a generated header.
const cookieAlphabet = ";= ,\"\\\t\r\n\x00\x7f\x80aZ09-._é"

// cookieHeader is one generated header: a pair, attributes or more pairs,
// then up to two byte mutations.
func cookieHeader(r *rand.Rand) string {
	if r.IntN(5) == 0 {
		return cookieRecorded[r.IntN(len(cookieRecorded))]
	}
	var b strings.Builder
	b.WriteString(cookiePieces[0][r.IntN(len(cookiePieces[0]))] + "=" + cookiePieces[1][r.IntN(len(cookiePieces[1]))])
	for n := r.IntN(4); n > 0; n-- {
		b.WriteString([]string{"; ", ";", " ; "}[r.IntN(3)])
		if r.IntN(2) == 0 {
			b.WriteString(cookiePieces[2][r.IntN(len(cookiePieces[2]))])
		} else {
			b.WriteString(cookiePieces[0][r.IntN(len(cookiePieces[0]))] + "=" + cookiePieces[1][r.IntN(len(cookiePieces[1]))])
		}
	}
	s := []byte(b.String())
	for n := r.IntN(3); n > 0 && len(s) > 0; n-- {
		i := r.IntN(len(s))
		switch r.IntN(3) {
		case 0:
			s[i] = cookieAlphabet[r.IntN(len(cookieAlphabet))]
		case 1:
			s = append(s[:i], s[i+1:]...)
		default:
			s = append(s[:i], append([]byte{cookieAlphabet[r.IntN(len(cookieAlphabet))]}, s[i:]...)...)
		}
	}
	return string(s)
}

// cookieHex is s as the program reads a text.
func cookieHex(s string) string { return "x" + hex.EncodeToString([]byte(s)) }

// cookieModelC is the model of the program's C line: Go's ParseCookie.
func cookieModelC(line string) string {
	cs, err := http.ParseCookie(line)
	if err != nil {
		return "err " + strconv.Quote(err.Error())
	}
	out := "ok"
	for _, c := range cs {
		out += fmt.Sprintf(" %s=%s %v", strconv.Quote(c.Name), strconv.Quote(c.Value), c.Quoted)
	}
	return out
}

// cookieFields is the program's field line of c.
func cookieFields(c *http.Cookie) string {
	expires := "-"
	if !c.Expires.IsZero() {
		expires = strconv.FormatInt(c.Expires.Unix(), 10)
	}
	q := strconv.Quote
	out := fmt.Sprintf("%s %s %v %s %s %s %d %v %v %d %v", q(c.Name), q(c.Value), c.Quoted, q(c.Path), q(c.Domain), expires, c.MaxAge,
		c.Secure, c.HttpOnly, int(c.SameSite), c.Partitioned)
	for _, u := range c.Unparsed {
		out += " " + q(u)
	}
	return out
}

// cookieModelS is the model of the program's S line: Go's ParseSetCookie.
func cookieModelS(line string) string {
	c, err := http.ParseSetCookie(line)
	if err != nil {
		return "err " + strconv.Quote(err.Error())
	}
	return "ok " + cookieFields(c)
}

// cookieWrite is one generated W case and the model's line: Go's
// Cookie.String of the cookie of those fields.
func cookieWrite(r *rand.Rand) (string, string) {
	pick := func(i int) string { return cookiePieces[i][r.IntN(len(cookiePieces[i]))] }
	paths := []string{"", "/", "/a b", "/x\"y", "/a;b", " /p ", "/\x00", "/é"}
	domains := []string{"", "example.com", ".example.com", "1.2.3.4", "01.2.3.4", "a..b", "-a.b", "a-.b", "::1", "x_y", "é.com", "a.b.c", strings.Repeat("a", 64) + ".com"}
	c := &http.Cookie{Name: pick(0), Value: pick(1), Path: paths[r.IntN(len(paths))], Domain: domains[r.IntN(len(domains))], Quoted: r.IntN(3) == 0,
		MaxAge: []int{0, 0, 60, -1, -30}[r.IntN(5)], Secure: r.IntN(2) == 0, HttpOnly: r.IntN(2) == 0, SameSite: http.SameSite(r.IntN(5)), Partitioned: r.IntN(4) == 0}
	expires := "-"
	if r.IntN(2) == 0 {
		sec := []int64{0, 1445412480, -11644473600, -11644473601, 253402300799}[r.IntN(5)]
		c.Expires = time.Unix(sec, 0).UTC()
		expires = strconv.FormatInt(sec, 10)
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	line := fmt.Sprintf("W %s %s %s %s %s %s %d %s %s %d %s", cookieHex(c.Name), cookieHex(c.Value), cookieHex(c.Path), cookieHex(c.Domain), b(c.Quoted), expires,
		c.MaxAge, b(c.Secure), b(c.HttpOnly), int(c.SameSite), b(c.Partitioned))
	return line, strconv.Quote(c.String())
}

// cookieModelCases are n seeded operations and the model's line for each.
func cookieModelCases(r *rand.Rand, n int) (cases, want []string) {
	add := func(c, w string) { cases, want = append(cases, c), append(want, w) }
	for _, s := range cookieRecorded {
		add("C "+cookieHex(s), cookieModelC(s))
		add("S "+cookieHex(s), cookieModelS(s))
	}
	// Go refuses a Cookie header of more than 3000 pairs and reads one of 3000.
	for _, n := range []int{3000, 3001} {
		s := strings.Repeat("a=1; ", n-1) + "b=2"
		add("C "+cookieHex(s), cookieModelC(s))
	}
	for range n {
		switch r.IntN(3) {
		case 0:
			s := cookieHeader(r)
			add("C "+cookieHex(s), cookieModelC(s))
		case 1:
			s := cookieHeader(r)
			add("S "+cookieHex(s), cookieModelS(s))
		default:
			add(cookieWrite(r))
		}
	}
	return cases, want
}

// TestStdCookieMatchesGo (STD-SURVEY SM1; stdlib.md, http Cookies): std
// http's ParseCookie, ParseSetCookie and CookieText against Go's
// net/http, on the headers recorded in cookieRecorded and 20,000 seeded
// ones built from cookiePieces and mutated a byte at a time, and on
// generated cookies written: every field, every refusal's words, every
// written text. The seed is 1, or ERGO_SEED; a failing line prints the
// seed, the operation, Ergo's line and Go's.
//
// It builds Go because it compares the runs of a built program with Go's
// own package, and the cookie code is Ergo source that no in-process
// interpreter runs (test-speed T8); one build serves every case.
func TestStdCookieMatchesGo(t *testing.T) {
	needsBuild(t)
	seed := uint64(1)
	if s := os.Getenv("ERGO_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("ERGO_SEED=%q: %v", s, err)
		}
		seed = v
	}
	cases, want := cookieModelCases(rand.New(rand.NewPCG(seed, 11)), 20000)
	exes := tableExes(t, "cookie")
	if exes == nil {
		t.Fatal("the lowered program does not build")
	}
	stdout, stderr, code := runExeInput(t, exes["cookie"], strings.Join(cases, "\n")+"\n")
	if code != 0 {
		t.Fatalf("seed %d: exit %d\n%s", seed, code, firstLines(stderr, 20))
	}
	got := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(got) != len(cases) {
		t.Fatalf("seed %d: %d lines for %d cases", seed, len(got), len(cases))
	}
	bad := 0
	for i := range cases {
		if got[i] != want[i] {
			t.Errorf("seed %d: %s\n  Ergo %s\n  Go   %s", seed, cookieCaseText(cases[i]), got[i], want[i])
			if bad++; bad == 10 {
				t.FailNow()
			}
		}
	}
}

// cookieCaseText is a case line with its texts decoded and quoted.
func cookieCaseText(line string) string {
	f := strings.Fields(line)
	for i := 1; i < len(f); i++ {
		if strings.HasPrefix(f[i], "x") {
			b, _ := hex.DecodeString(f[i][1:])
			f[i] = strconv.Quote(string(b))
		}
	}
	return strings.Join(f, " ")
}
