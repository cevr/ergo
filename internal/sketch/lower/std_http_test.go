package lower

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
	"ergo.local/prototype/internal/sketch/check"
)

// TestHTTPHandlerRows protects the public function-handler seam: dropping
// Serve's open capability row or its runtime callback adapter breaks this
// in-process Go typecheck. Socket lifetime is tested in runtime/v1.
func TestHTTPHandlerRows(t *testing.T) {
	if _, err := check.Std.Import("http"); err != nil {
		t.Fatal(err)
	}
	const src = `import http
import net
import time
func handle(r http.Request) http.Response needs time.Clock {
	let now = time.Clock.Now()
	http.Response{Status: 200, Header: []http.Field{}, Body: now.Format(time.DateOnly)}
}
func serve(l net.Listener) fails http.InvalidLimits needs time.Clock | Scheduler {
	return http.Serve(l, http.Limits{MaxBodyBytes: 1024, MaxHeaderBytes: 4096, IdleTimeout: 5s, ReadHeaderTimeout: 10s, ReadBodyTimeout: 30s}, handle)
}
func direct() http.Response {
	let clock = time.NewManual(0)
	with context { time.Clock: clock } {
		handle(http.Request{Method: "GET", Path: "/", RawPath: "/", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	}
}
`
	o := lowerSource("http_rows", src, false)
	if o.err != nil || len(o.diags) != 0 || len(o.refused) != 0 || o.panicked != nil {
		t.Fatalf("HTTP source: err=%v diagnostics=%v refusals=%v panic=%v", o.err, o.diags, o.refused, o.panicked)
	}
	typecheckGo(t, []*lowered{o})
}

// TestHTTPHasNoTestProviderDependency catches a law-only import retaining
// fstest in a production HTTP program. Functional HTTP tests import fstest
// on purpose and cannot catch this dependency regression.
func TestHTTPHasNoTestProviderDependency(t *testing.T) {
	pkg, err := check.Std.Import("http")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[*check.Package]bool{}
	var visit func(*check.Package)
	visit = func(p *check.Package) {
		if seen[p] || p.Host() || p.Info == nil {
			// A Go package of import go has no Ergo imports, and nor has
			// the predeclared go package (go.Error, go.New), which has no
			// source and so no Info.
			return
		}
		seen[p] = true
		if p.Path == "fstest" {
			t.Error("http imports fstest in a non-test build")
		}
		for _, obj := range p.Info.Uses {
			if dep, ok := obj.(*check.PkgName); ok {
				visit(dep.Pkg)
			}
		}
	}
	visit(pkg)
}

const stdHTTPLawsProbe = `import fs
import fstest
import http
import strings
import time
import slices
import strconv
import sync
import json
import hex
import rand

func sseWritable(events []http.ServerEvent) []http.ServerEvent {
	let mut out = []http.ServerEvent{}
	for e in events {
		let event = strings.ReplaceAll(strings.ReplaceAll(e.Event, "\r", ""), "\n", "")
		let id = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(e.ID, "\r", ""), "\n", ""), "\x00", "")
		out = out.Append(http.ServerEvent{Event: event, Data: strings.ReplaceAll(e.Data, "\r", ""), ID: id})
	}
	out
}

func sseNamed(events []http.ServerEvent) []http.ServerEvent {
	let mut out = []http.ServerEvent{}
	for e in events {
		out = out.Append(http.ServerEvent{..e, Event: if e.Event == "" { "message" } else { e.Event }})
	}
	out
}

func sseFeedIn(text string, sizes []int) (http.EventReader, []http.ServerEvent) {
	let mut r = http.NewEventReader()
	let mut out = []http.ServerEvent{}
	let mut from = 0
	for k in 0..len(text)+1 {
		if from >= len(text) || len(sizes) == 0 {
			break
		}
		let s = sizes[k%len(sizes)]
		let n = if s < 0 { -(s % 10) } else { s % 10 }
		let to = if from+n > len(text) { len(text) } else { from + n }
		let next, events = http.Feed(r, strings.Slice(text, from, to))
		r = next
		for e in events {
			out = out.Append(e)
		}
		from = to
	}
	let last, events = http.Feed(r, strings.Slice(text, from, len(text)))
	for e in events {
		out = out.Append(e)
	}
	(last, out)
}

func sseModel(text string) ([]http.ServerEvent, Option[http.Truncated], Option[int]) {
	let lf = strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(text, "\xEF\xBB\xBF"), "\r\n", "\n"), "\r", "\n")
	let lines = strings.Split(lf, "\n")
	let mut out = []http.ServerEvent{}
	let mut kind = ""
	let mut data = []string{}
	let mut id = ""
	let mut retry Option[int] = None
	let mut open = ""
	let mut fields = false
	for i, ln in lines {
		if i == len(lines)-1 {
			break
		}
		if ln == "" {
			if len(data) > 0 {
				out = out.Append(http.ServerEvent{Event: if kind == "" { "message" } else { kind }, Data: strings.Join(data, "\n"), ID: id})
			}
			kind = ""
			data = []string{}
			open = ""
			fields = false
			continue
		}
		open = open + ln + "\n"
		let (name, value) = match strings.Cut(ln, ":") {
		case Some[strings.Halves] as h:
			(h.Value.Before, strings.TrimPrefix(h.Value.After, " "))
		case None:
			(ln, "")
		}
		if name == "" && strings.HasPrefix(ln, ":") {
			continue
		}
		fields = true
		if name == "event" {
			kind = value
		} else if name == "data" {
			data = data.Append(value)
		} else if name == "id" && !strings.Contains(value, "\x00") {
			id = value
		} else if name == "retry" && value != "" && strings.TrimLeft(value, "0123456789") == "" {
			let ms = strconv.Atoi(value) catch {
			case strconv.Malformed, strconv.OutOfRange:
				-1
			}
			if ms >= 0 {
				retry = Some[int]{Value: ms}
			}
		}
	}
	let partial = lines[len(lines)-1]
	let end = if fields || (partial != "" && !strings.HasPrefix(partial, ":")) { Some[http.Truncated]{Value: http.Truncated{Text: open + partial}} } else { None }
	(out, end, retry)
}

test HttpWriteThenRead(events []http.ServerEvent) {
	let clean = sseWritable(events)
	let text = http.WriteEvents(clean) catch {
	case http.Unwritable:
		assert false
		return
	}
	let back = http.ReadEvents(text) catch {
	case http.Truncated:
		assert false
		return
	}
	assert back == sseNamed(clean)
}

test HttpChunkingDoesNotMatter(events []http.ServerEvent, sizes []int) {
	let clean = sseWritable(events)
	let text = http.WriteEvents(clean) catch {
	case http.Unwritable:
		assert false
		return
	}
	let r, got = sseFeedIn(text, sizes)
	assert got == sseNamed(clean) && r.End() == None
}

test HttpCutIsNotAnEvent(events []http.ServerEvent, k int, sizes []int) {
	let clean = sseWritable(events)
	if len(clean) == 0 {
		return
	}
	let before = http.WriteEvents(clean[0:len(clean)-1]) catch {
	case http.Unwritable:
		assert false
		return
	}
	let whole = http.WriteEvents(clean) catch {
	case http.Unwritable:
		assert false
		return
	}
	let last = len(whole) - len(before)
	let drop = 1 + (if k < 0 { -(k % (last - 1)) } else { k % (last - 1) })
	let body = strings.Slice(whole, 0, len(whole)-drop)
	let r, got = sseFeedIn(body, sizes)
	assert got == sseNamed(clean[0:len(clean)-1]) && r.End() == Some[http.Truncated]{Value: http.Truncated{Text: strings.Slice(body, len(before), len(body))}}
}

test HttpFeedMatchesModel(seed int) {
	let pieces = []string{"data", "data:", "data: ", "event: ", "event", "id: ", "id", "retry: ", "retry:", "12", "x", " ", ":", "\n", "\n", "\r", "\r\n", "\x00", "-1", "\xEF\xBB\xBF", "é"}
	with context { Random: rand.Seeded(uint64(seed)) } {
		let mut text = if Random.IntN(4) == 0 { "\xEF\xBB\xBF" } else { "" }
		for _ in 0..Random.IntN(120) {
			text = text + pieces[Random.IntN(len(pieces))]
		}
		let mut sizes = []int{}
		for _ in 0..1+Random.IntN(8) {
			sizes = sizes.Append(Random.IntN(10))
		}
		let r, got = sseFeedIn(text, sizes)
		let want, end, retry = sseModel(text)
		assert got == want && r.End() == end && http.Retry(r) == retry
	}
}

test HttpFeedEachMatchesModel(seed int) {
	let pieces = []string{"data", "data:", "data: ", "event: ", "event", "id: ", "id", "retry: ", "retry:", "12", "x", " ", ":", "\n", "\n", "\r", "\r\n", "\x00", "-1", "\xEF\xBB\xBF", "é"}
	with context { Random: rand.Seeded(uint64(seed)) } {
		let mut text = if Random.IntN(4) == 0 { "\xEF\xBB\xBF" } else { "" }
		for _ in 0..Random.IntN(120) {
			text = text + pieces[Random.IntN(len(pieces))]
		}
		let mut sizes = []int{}
		for _ in 0..1+Random.IntN(8) {
			sizes = sizes.Append(Random.IntN(10))
		}
		let mut r = http.NewEventReader()
		let mut got = []http.ServerEvent{}
		let mut from = 0
		for k in 0..len(text)+1 {
			if from >= len(text) {
				break
			}
			let s = 1 + sizes[k%len(sizes)]
			let to = if from+s > len(text) { len(text) } else { from + s }
			http.FeedEach(&r, strings.Slice(text, from, to), func(e mut http.EventView) {
				let mut data = []string{}
				for i in 0..http.DataLines(e) {
					data = data.Append(http.DataLine(e, i))
				}
				got = got.Append(http.ServerEvent{Event: http.Event(e), Data: strings.Join(data, "\n"), ID: http.ID(e)})
			})
			from = to
		}
		let want, end, retry = sseModel(text)
		assert got == want && r.End() == end && http.Retry(r) == retry
	}
}

func segment(step int) string {
	let segments = []string{"..", ".", "", "a.txt", "sub", "out", "in", "%2e%2e", "...", "..a", "b.txt"}
	let i = if step < 0 { -(step % len(segments)) } else { step % len(segments) }
	segments[i]
}

test HttpFilesAsksBeneath(steps []int, prefixed bool) {
	let mut rest = ""
	let mut dotdot = false
	for i, s in steps {
		let e = segment(s)
		dotdot = dotdot || e == ".."
		rest = if i == 0 { e } else { rest + "/" + e }
	}
	let path = if prefixed { "/static/" + rest } else { "/" + rest }
	let method = if len(steps) % 2 == 0 { "GET" } else { "HEAD" }
	let root = fstest.NewRecorder(fstest.NewTree([]fstest.Node{
		fstest.File{Path: "a.txt", Text: "A"},
		fstest.File{Path: "sub/b.txt", Text: "B"},
		fstest.Link{Path: "out", Target: "../outside"},
		fstest.Link{Path: "in", Target: "sub"},
	}))
	let response = http.Files(root, "/static/", http.Request{Method: method, Path: path, RawPath: path, Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	let asked = root.Paths()
	assert len(asked) <= 1
	if dotdot || !prefixed { assert len(asked) == 0 }
	for p in asked {
		assert !strings.HasPrefix(p, "/")
		for e in strings.Split(p, "/") {
			assert e != "" && e != "." && e != ".."
		}
	}
	assert response.Status == 200 || response.Status == 403 || response.Status == 404
}

// The reference of Files' rule: the status, the headers and the body
// it gives for a request, read from the tree through the Root itself.
func expected(root fstest.Tree, method string, path string) http.Response {
	let none = []http.Field{}
	if method != "GET" && method != "HEAD" {
		return http.Response{Status: 405, Header: []http.Field{http.Field{Name: "Allow", Value: "GET, HEAD"}}, Body: ""}
	}
	if !strings.HasPrefix(path, "/files/") { return http.Response{Status: 404, Header: none, Body: ""} }
	let mut names = []string{}
	for e in strings.Split(strings.TrimPrefix(path, "/files/"), "/") {
		if e == ".." { return http.Response{Status: 403, Header: none, Body: ""} }
		if e != "" && e != "." { names = names.Append(e) }
	}
	if len(names) == 0 { return http.Response{Status: 404, Header: none, Body: ""} }
	let name = strings.Join(names, "/")
	let text = root.ReadFile(name) catch {
	case fs.NotFound, fs.Failed: return http.Response{Status: 404, Header: none, Body: ""}
	case fs.Denied, fs.Escapes: return http.Response{Status: 403, Header: none, Body: ""}
	}
	if text == "" { return http.Response{Status: 200, Header: none, Body: ""} }
	let lower = strings.ToLower(name)
	let kind = if strings.HasSuffix(lower, ".html") { "text/html; charset=utf-8" } else if strings.HasSuffix(lower, ".txt") { "text/plain; charset=utf-8" } else { "application/octet-stream" }
	http.Response{Status: 200, Header: []http.Field{http.Field{Name: "Content-Type", Value: kind}}, Body: text}
}

test FilesAnswersByTheRule(steps []int, prefixed bool, verb int) {
	let names = []string{"..", ".", "", "a.txt", "PAGE.HTML", "empty.txt", "sub", "b.txt", "out", "in", "loop", "data", "missing"}
	let mut rest = ""
	for i, s in steps {
		let k = if s < 0 { -(s % len(names)) } else { s % len(names) }
		rest = if i == 0 { names[k] } else { rest + "/" + names[k] }
	}
	let path = if prefixed { "/files/" + rest } else { "/f/" + rest }
	let methods = []string{"GET", "HEAD", "GET", "POST", "DELETE"}
	let method = methods[if verb < 0 { -(verb % 5) } else { verb % 5 }]
	let root = fstest.NewTree([]fstest.Node{
		fstest.File{Path: "a.txt", Text: "alpha"},
		fstest.File{Path: "PAGE.HTML", Text: "<p>page</p>"},
		fstest.File{Path: "empty.txt", Text: ""},
		fstest.File{Path: "data", Text: "raw"},
		fstest.File{Path: "sub/b.txt", Text: "beta"},
		fstest.Link{Path: "out", Target: "../outside"},
		fstest.Link{Path: "in", Target: "sub"},
		fstest.Link{Path: "loop", Target: "loop"},
	})
	let got = http.Files(root, "/files/", http.Request{Method: method, Path: path, RawPath: path, Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	assert got == expected(root, method, path)
	// Each name alone, with the case's method, so every file is reached.
	for name in names {
		let one = "/files/" + name
		assert http.Files(root, "/files/", http.Request{Method: method, Path: one, RawPath: one, Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}}) == expected(root, method, one)
	}
}

test HttpFailureUsesTable(pick int, tag string) {
	let status = 400 + ((pick%200)+200)%200
	let entry = http.FailureStatus{Tag: tag, Status: status}
	let other = http.FailureStatus{Tag: tag+"!", Status: if status == 400 { 599 } else { 400 }}
	let table = []http.FailureStatus{other, entry}
	let body = "{\"_tag\":"+json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, tag)+"}"
	let response = http.Failure(table, body) catch {
	case http.Malformed:
		assert false
		http.Response{Status: 0, Header: []http.Field{}, Body: ""}
	}
	let badJson = http.Failure(table, "{") catch {
	case http.Malformed:
		http.Response{Status: 0, Header: []http.Field{}, Body: ""}
	}
	let badObject = http.Failure(table, "1") catch {
	case http.Malformed:
		http.Response{Status: 0, Header: []http.Field{}, Body: ""}
	}
	let badTag = http.Failure(table, "{}") catch {
	case http.Malformed:
		http.Response{Status: 0, Header: []http.Field{}, Body: ""}
	}
	let badStatus = http.Failure([]http.FailureStatus{other}, body) catch {
	case http.Malformed:
		http.Response{Status: 0, Header: []http.Field{}, Body: ""}
	}
	assert response.Status == status && response.Body == body && http.Header(response.Header, "Content-Type") == Some{"application/json"} && badJson.Status == 0 && badObject.Status == 0 && badTag.Status == 0 && badStatus.Status == 0 && http.StatusOf([]http.FailureStatus{other}, tag) == None && http.StatusOf([]http.FailureStatus{entry, entry}, tag) == None && http.StatusOf([]http.FailureStatus{http.FailureStatus{Tag: tag, Status: 200}}, tag) == None && http.StatusOf([]http.FailureStatus{http.FailureStatus{Tag: tag, Status: 600}}, tag) == None
}

test HttpSuccessUsesRoute(pick int, body string) {
	let status = 200 + ((pick%100)+100)%100
	let route = http.Route{Value: "reply", Method: "POST", Path: "/", Status: status}
	let response = http.Success(route, body)
	assert response.Status == status && if status == 204 || status == 205 {
		response.Body == "" && len(response.Header) == 0
	} else {
		response.Body == body && http.Header(response.Header, "Content-Type") == Some{"application/json"}
	}
}

test HttpBuiltPathMatches(a string, b string) {
	if a == "" || b == "" || strings.Contains(a, "/") || strings.Contains(b, "/") { return }
	let route = http.Route{Value: "pair", Method: "GET", Path: "/:a/:b", Status: 201}
	match http.Match([]http.Route[string]{route}, "GET", "/" + a + "/" + b) {
	case http.Found as f:
		assert f.Route == route && f.Params.Get("a") == Some{a} && f.Params.Get("b") == Some{b}
	case http.NotFound, http.MethodNotAllowed:
		assert false
	}
}

test HttpSecondResponseSendsNothing(status int, body string) {
	let late = sync.NewRef[bool](false)
	let (sent, again, streamed) = with context { http.Streaming: http.NewRecorder() } {
		let sent = http.SendBytes(status, []http.Field{}, body.Bytes())
		let again = http.SendBytes(status, []http.Field{}, "more".Bytes())
		let streamed = http.Stream(status, []http.Field{}, func(w http.BodyWriter) fails http.WriteFailed {
			w.Write("part") catch {
			case http.WriteFailed:
				late.Set(true)
			}
		})
		(sent, again, streamed)
	}
	assert sent.Body == body && again.Body == "" && streamed.Body == "" && late.Get()
}

test HttpStreamIsItsWrites(status int, parts []string) {
	let header = []http.Field{http.Field{Name: "Content-Type", Value: "text/plain"}}
	let response = with context { http.Streaming: http.NewRecorder() } {
		http.Stream(status, header, func(w http.BodyWriter) fails http.WriteFailed {
			for p in parts {
				try w.Write(p)
			}
		})
	}
	let mut want = ""
	for p in parts {
		want = want + p
	}
	assert response == http.Response{Status: status, Header: header, Body: want}
}

test HttpInMemorySendIntoIsSend(status int, body string, long bool, explicit bool, listed int, values []int) {
	let text = if long { strings.Repeat(body+"x", 1100) } else { body }
	let set = if listed%2 == 0 { values } else { values.Append(status) }
	let accept http.Accept = if explicit { http.Statuses{Values: set} } else { http.AnySuccess }
	let mut taken = !explicit && status >= 200 && status < 300
	for v in set {
		taken = taken || explicit && v == status
	}
	let h = http.InMemory(func(r http.Request) http.Response needs http.Streaming { http.Response{Status: status, Header: []http.Field{}, Body: text} })
	let got = sync.NewRef[string]("")
	let r = http.Request{Method: "GET", Path: "/", RawPath: "/", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}}
	let response = h.SendInto(r, accept, func(part string) fails http.SinkFailed { got.Update(func(s string) string { s + part }) }) catch {
	case http.StatusRefused as s:
		let want = if len(text) > 1024 { text[0:1024] } else { text }
		assert !taken && s.Status == status && s.Prefix == want && got.Get() == ""
		return
	case http.RequestFailed, http.SinkFailed:
		assert false
		return
	}
	assert taken && got.Get() == text && response.Status == status && response.Body == ""
}

test HttpWriteAfterStreamFails(text string) {
	let kept = sync.NewRef[[]http.BodyWriter]([]http.BodyWriter{})
	let response = with context { http.Streaming: http.NewRecorder() } {
		http.Stream(200, []http.Field{}, func(w http.BodyWriter) fails http.WriteFailed {
			kept.Set([]http.BodyWriter{w})
		})
	}
	assert len(kept.Get()) == 1
	for w in kept.Get() {
		w.Write(text) catch {
		case http.WriteFailed:
			assert response.Body == ""
			return
		}
	}
	assert false
}

test HttpMatchIsSplitMatch(pattern []int, path []int) {
	let parts = []string{"", "a", "b", ":x", ":"}
	let pick = func(xs []int) string {
		let mut text = ""
		for i, p in xs {
			let part = parts[if p < 0 { -(p % len(parts)) } else { p % len(parts) }]
			text = if i == 0 { part } else { text + "/" + part }
		}
		text
	}
	let want = strings.Split(pick(pattern), "/")
	let got = strings.Split(pick(path), "/")
	let mut split = len(want) == len(got)
	for i, part in want {
		if split && strings.HasPrefix(part, ":") && len(part) > 1 {
			split = got[i] != ""
		} else if split {
			split = part == got[i]
		}
	}
	let found = match http.Match([]http.Route[int]{http.Route{Value: 1, Method: "GET", Path: pick(pattern), Status: 200}}, "GET", pick(path)) {
	case http.Found:
		true
	case http.NotFound, http.MethodNotAllowed:
		false
	}
	assert found == split
}

test HttpSuccessJSONIsSuccess(pick int, items []string) {
	let statuses = []int{200, 201, 202, 204, 205, 299}
	let status = statuses[((pick % len(statuses)) + len(statuses)) % len(statuses)]
	let route = http.Route{Value: "reply", Method: "GET", Path: "/", Status: status}
	let c = json.Codec[[]string]{MaxBytes: 0, MaxDepth: 0}
	let sent = with context { http.Streaming: http.NewRecorder() } { http.SuccessJSON(route, c, items) }
	let want = http.Success(route, json.Encode(c, items))
	assert sent.Status == want.Status && sent.Body == want.Body && slices.Equal(sent.Header, want.Header)
}

test HttpAllowIsWhatMatches(picks []int, asked int) {
	let methods = []string{"GET", "HEAD", "POST", "PUT", "DELETE"}
	let pick = func(i int) string { methods[if i < 0 { -(i % len(methods)) } else { i % len(methods) }] }
	let mut routes = []http.Route[int]{}
	for i, p in picks {
		routes = routes.Append(http.Route{Value: i, Method: pick(p), Path: "/r/:id", Status: 200})
	}
	match http.Match(routes, pick(asked), "/r/7") {
	case http.Found, http.NotFound:
	case http.MethodNotAllowed as m:
		for i, a in m.Allow {
			assert !slices.Contains(m.Allow[i+1:], a)
		}
		for name in methods {
			let found = match http.Match(routes, name, "/r/7") {
			case http.Found: true
			case http.NotFound, http.MethodNotAllowed: false
			}
			assert found == slices.Contains(m.Allow, name)
		}
	}
}

test RouterRefusalsAndHead(id string) {
	let path = "/jobs/j" + strings.ReplaceAll(id, "/", "_")
	let routes = []http.Route[string]{http.Route{Value: "get", Method: "GET", Path: "/jobs/:id", Status: 200}, http.Route{Value: "head", Method: "HEAD", Path: "/jobs/:id", Status: 200}}
	match http.Match(routes, "HEAD", path) {
	case http.Found as f: assert f.Route.Value == "head"
	case http.NotFound, http.MethodNotAllowed: assert false
	}
	match http.Match([]http.Route[string]{routes[0]}, "HEAD", path) {
	case http.Found as f: assert f.Route.Value == "get"
	case http.NotFound, http.MethodNotAllowed: assert false
	}
	match http.Match(routes, "POST", path) {
	case http.MethodNotAllowed:
	case http.Found, http.NotFound: assert false
	}
	assert http.Match(routes, "GET", "/other" + path) == http.NotFound
	assert http.Match(routes, "GET", "/jobs/") == http.NotFound
}

func clockHandler(r http.Request) http.Response needs time.Clock {
	http.Response{Status: 200, Header: []http.Field{}, Body: strconv.FormatInt(time.Clock.Now().UnixSeconds(), 10)}
}

test HandlerUnderManual(sec int64, value string) {
	let second = sec % 10000
	let manual = time.NewManual(second)
	let response = with context { time.Clock: manual } {
		clockHandler(http.Request{Method: "GET", Path: "/", RawPath: "/", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	}
	assert response.Body == strconv.FormatInt(second, 10)
	let fields = []http.Field{http.Field{Name: "cOnTeNt-TyPe", Value: value}, http.Field{Name: "empty", Value: ""}}
	assert http.Header(fields, "CONTENT-TYPE") == Some{value}
	assert http.Header(fields, "EMPTY") == Some{""}
	assert http.Header(fields, "missing") == None
	assert http.Query(fields, "EMPTY") == None
}

type queryProbe { Load json.Optional[float64], Name string, Note json.Optional[string], On json.Optional[bool], Page int, Size json.Optional[uint64], Tags []string }

func queryEscape(s string, plain bool, upper bool) string {
	let mut out = ""
	for i in 0..len(s) {
		let c = s[i]
		let unreserved = c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~'
		if plain && unreserved {
			out = out + s[i:i+1]
		} else if plain && c == ' ' {
			out = out + "+"
		} else {
			let h = hex.Encode(s[i : i+1])
			out = out + "%" + if upper { strings.ToUpper(h) } else { h }
		}
	}
	out
}

func queryValues(pairs []http.Field, key string) []string {
	let mut out = []string{}
	for p in pairs {
		if p.Name == key {
			out = out.Append(p.Value)
		}
	}
	out
}

func queryNumber(v string) int {
	strconv.Atoi(v) catch {
	case _:
		-1
	}
}

func queryExpected(pairs []http.Field) (string, queryProbe) {
	let none = queryProbe{Load: json.Absent, Name: "", Note: json.Absent, On: json.Absent, Page: 0, Size: json.Absent, Tags: []string{}}
	for key in []string{"load", "name", "note", "on", "page", "size"} {
		let vs = queryValues(pairs, key)
		if len(vs) > 1 {
			return ("repeated " + key, none)
		}
		if len(vs) == 1 && key != "name" && key != "note" && strings.HasSuffix(vs[0], "x") {
			return ("wrong " + key, none)
		}
	}
	let names = queryValues(pairs, "name")
	let pages = queryValues(pairs, "page")
	let tags = queryValues(pairs, "tags")
	if len(names) == 0 {
		return ("missing name", none)
	}
	if len(pages) == 0 {
		return ("missing page", none)
	}
	if len(tags) == 0 {
		return ("missing tags", none)
	}
	let loads = queryValues(pairs, "load")
	let notes = queryValues(pairs, "note")
	let ons = queryValues(pairs, "on")
	let sizes = queryValues(pairs, "size")
	let load json.Optional[float64] = if len(loads) == 0 { json.Absent } else { json.Present{Value: float64(queryNumber(loads[0]))} }
	let note json.Optional[string] = if len(notes) == 0 { json.Absent } else { json.Present{Value: notes[0]} }
	let on json.Optional[bool] = if len(ons) == 0 { json.Absent } else { json.Present{Value: ons[0] == "true"} }
	let size json.Optional[uint64] = if len(sizes) == 0 { json.Absent } else { json.Present{Value: uint64(queryNumber(sizes[0]))} }
	("ok", queryProbe{Load: load, Name: names[0], Note: note, On: on, Page: queryNumber(pages[0]), Size: size, Tags: tags})
}

type stampedQuery { At time.Time }

// HttpQueryStringBytesReadsString restates the law through DecodeQuery:
// the reader is private, and a Time, an append-form pair, decodes through
// its StringBytes, so the instant read back is the one written.
test HttpQueryStringBytesReadsString(t time.Time) {
	let got = http.DecodeQuery[stampedQuery](http.ParseQuery("at=" + t.Format(time.RFC3339Nano))) catch {
	case _:
		assert false
		return
	}
	assert got.At == t
}

test HttpQueryDecodesByTheRule(counts []int, numbers []int, texts []string) {
	let keys = []string{"load", "name", "note", "on", "other key", "page", "size", "tags"}
	let mut pairs = []http.Field{}
	let mut raw = ""
	let mut i = 0
	for j, key in keys {
		let k = if j < len(counts) { ((counts[j] % 6) + 6) % 6 } else { 5 }
		let times = if k == 0 { 0 } else if k == 1 { 2 } else if k == 2 { 3 } else { 1 }
		for _ in 0..times {
			let n = if len(numbers) == 0 { i } else { numbers[i%len(numbers)] }
			let m = if n < 0 { -(n % 1000) } else { n % 1000 }
			let text = if len(texts) == 0 { "" } else { texts[i%len(texts)] }
			let typed = key == "load" || key == "on" || key == "page" || key == "size"
			let value = if !typed { text } else if m%7 == 6 { text + "x" } else if key == "on" { if m%2 == 0 { "true" } else { "false" } } else { strconv.Itoa(1000 + 13*m) }
			pairs = pairs.Append(http.Field{Name: key, Value: value})
			let part = queryEscape(key, m%2 == 0, m%3 == 0) + "=" + queryEscape(value, m%5 != 0, m%3 == 1)
			raw = if i == 0 { part } else { raw + "&" + part }
			if m%11 == 0 {
				raw = raw + "&bad=%zz"
			}
			i = i + 1
		}
	}
	let (want, record) = queryExpected(pairs)
	let got = http.DecodeQuery[queryProbe](http.ParseQuery(raw)) catch {
	case http.QueryRepeated as q:
		assert want == "repeated "+q.Key
		return
	case WireWrongKind as w:
		assert want == "wrong "+w.Path
		return
	case WireMissingField as f:
		assert want == "missing "+f.Field
		return
	case WireUnknownTag:
		assert false
		return
	}
	assert want == "ok" && got == record
}

func queryVerdict(fields []http.Field) (string, queryProbe) {
	let none = queryProbe{Load: json.Absent, Name: "", Note: json.Absent, On: json.Absent, Page: 0, Size: json.Absent, Tags: []string{}}
	let got = http.DecodeQuery[queryProbe](fields) catch {
	case http.QueryRepeated as q:
		return ("repeated " + q.Key, none)
	case WireWrongKind as w:
		return ("wrong " + w.Path, none)
	case WireMissingField as f:
		return ("missing " + f.Field, none)
	case WireUnknownTag:
		return ("tag", none)
	}
	("ok", got)
}

func formVerdict(body string) (string, queryProbe) {
	let none = queryProbe{Load: json.Absent, Name: "", Note: json.Absent, On: json.Absent, Page: 0, Size: json.Absent, Tags: []string{}}
	let got = http.DecodeForm[queryProbe](body) catch {
	case http.QueryRepeated as q:
		return ("repeated " + q.Key, none)
	case WireWrongKind as w:
		return ("wrong " + w.Path, none)
	case WireMissingField as f:
		return ("missing " + f.Field, none)
	case WireUnknownTag:
		return ("tag", none)
	}
	("ok", got)
}

test HttpFormIsQuery(counts []int, texts []string) {
	let keys = []string{"tags", "page", "other key", "name", "on", "size", "load", "note"}
	let mut fields = []http.Field{}
	for j, key in keys {
		let times = if j < len(counts) { ((counts[j] % 3) + 3) % 3 } else { 1 }
		for t in 0..times {
			let text = if len(texts) == 0 { "" } else { texts[(j+t)%len(texts)] }
			let value = if key == "on" { "true" } else if key == "page" || key == "size" || key == "load" { strconv.Itoa(10*j + t) } else { text }
			fields = fields.Append(http.Field{Name: key, Value: value})
		}
	}
	assert formVerdict(http.EncodeQuery(fields)) == queryVerdict(fields)
}

test HttpRawPathDecodesToPath(segments []string, upper bool) {
	let mut raw = ""
	for i, s in segments {
		let seg = if s == "" { "-" } else { s }
		raw = raw + "/" + queryEscape(seg, i%2 == 0, upper)
	}
	if raw == "" {
		raw = "/"
	}
	let n = http.InMemoryNetwork(http.AnyOrigin, http.Limits{MaxBodyBytes: 1 << 16, MaxHeaderBytes: 1 << 16, IdleTimeout: 30s, ReadHeaderTimeout: 10s, ReadBodyTimeout: 10s}, http.NoRedirects, func(origin string, r http.Request) http.Response needs http.Streaming {
		http.Response{Status: 200, Header: []http.Field{}, Body: r.RawPath + "\n" + r.Path}
	}) catch {
	case http.InvalidClient, http.InvalidLimits:
		assert false
		return
	}
	let got = n.SendURL(http.URLRequest{URL: "http://raw.test" + raw, Method: "GET", Header: []http.Field{}, Credentials: []http.Credential{}, Body: ""}) catch {
	case http.RequestFailed, http.OriginRefused, http.RedirectLimit:
		assert false
		return
	}
	let decoded = http.DecodePath(raw) catch {
	case http.BadEscape:
		assert false
		return
	}
	assert got.Body == raw + "\n" + decoded
}
`

// httpFormStatement is FormIsQuery (STD-SURVEY SM2).
const httpFormStatement = `FormIsQuery(counts []int, texts []string) { let keys = []string{"tags", "page", "other key", "name", "on", "size", "load", "note"} let mut fields = []Field{} for j, key in keys { let times = if j < counts.Len() { ((counts[j] % 3) + 3) % 3 } else { 1 } for t in 0..times { let text = if texts.Len() == 0 { "" } else { texts[(j+t)%texts.Len()] } let value = if key == "on" { "true" } else if key == "page" || key == "size" || key == "load" { strconv.Itoa(10*j + t) } else { text } fields = fields.Append(Field{Name: key, Value: value}) } } formVerdict(EncodeQuery(fields)) == queryVerdict(fields) }`

const httpQueryStatement = `QueryDecodesByTheRule(counts []int, numbers []int, texts []string) { let keys = []string{"load", "name", "note", "on", "other key", "page", "size", "tags"} let mut pairs = []Field{} let mut raw = "" let mut i = 0 for j, key in keys { let k = if j < counts.Len() { ((counts[j] % 6) + 6) % 6 } else { 5 } let times = if k == 0 { 0 } else if k == 1 { 2 } else if k == 2 { 3 } else { 1 } for _ in 0..times { let n = if numbers.Len() == 0 { i } else { numbers[i%numbers.Len()] } let m = if n < 0 { -(n % 1000) } else { n % 1000 } let text = if texts.Len() == 0 { "" } else { texts[i%texts.Len()] } let typed = key == "load" || key == "on" || key == "page" || key == "size" let value = if !typed { text } else if m%7 == 6 { text + "x" } else if key == "on" { if m%2 == 0 { "true" } else { "false" } } else { strconv.Itoa(1000 + 13*m) } pairs = pairs.Append(Field{Name: key, Value: value}) let part = queryEscape(key, m%2 == 0, m%3 == 0) + "=" + queryEscape(value, m%5 != 0, m%3 == 1) raw = if i == 0 { part } else { raw + "&" + part } if m%11 == 0 { raw = raw + "&bad=%zz" } i = i + 1 } } let (want, record) = queryExpected(pairs) let got = DecodeQuery[queryProbe](ParseQuery(raw)) catch { case QueryRepeated as q: return want == "repeated "+q.Key case codec.WireWrongKind as w: return want == "wrong "+w.Path case codec.WireMissingField as f: return want == "missing "+f.Field case codec.WireUnknownTag: return false } want == "ok" && got == record }`

const httpBuiltPathStatement = `BuiltPathMatches(a string, b string) { if a == "" || b == "" || strings.Contains(a, "/") || strings.Contains(b, "/") { return true } let route = Route{Value: "pair", Method: "GET", Path: "/:a/:b", Status: 201} match Match([]Route[string]{route}, "GET", "/"+a+"/"+b) { case Found as f: f.Route == route && f.Params.Get("a") == option.Some{a} && f.Params.Get("b") == option.Some{b} case NotFound, MethodNotAllowed: false } }`

const httpAllowStatement = `AllowIsWhatMatches(picks []int, asked int) { let methods = []string{"GET", "HEAD", "POST", "PUT", "DELETE"} let pick = func(i int) string { methods[if i < 0 { -(i % methods.Len()) } else { i % methods.Len() }] } let mut routes = []Route[int]{} for i, p in picks { routes = routes.Append(Route{Value: i, Method: pick(p), Path: "/r/:id", Status: 200}) } match Match(routes, pick(asked), "/r/7") { case Found, NotFound: true case MethodNotAllowed as m: for i, a in m.Allow { if slices.Contains(m.Allow[i+1:], a) { return false } } for name in methods { let found = match Match(routes, name, "/r/7") { case Found: true case NotFound, MethodNotAllowed: false } if found != slices.Contains(m.Allow, name) { return false } } true } }`

const httpSuccessStatement = `SuccessUsesRoute(pick int, body string) { let status = 200 + ((pick%100)+100)%100 let route = Route{Value: "reply", Method: "POST", Path: "/", Status: status} let response = Success(route, body) response.Status == status && if status == 204 || status == 205 { response.Body == "" && response.Header.Len() == 0 } else { response.Body == body && Header(response.Header, "Content-Type") == option.Some{"application/json"} } }`

const httpFailureStatement = `FailureUsesTable(pick int, tag string) { let status = 400 + ((pick%200)+200)%200 let entry = FailureStatus{Tag: tag, Status: status} let other = FailureStatus{Tag: tag + "!", Status: if status == 400 { 599 } else { 400 }} let table = []FailureStatus{other, entry} let body = "{\"_tag\":" + json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, tag) + "}" let response = Failure(table, body) catch { case Malformed: return false } let badJson = Failure(table, "{") catch { case Malformed: Response{Status: 0, Header: []Field{}, Body: ""} } let badObject = Failure(table, "1") catch { case Malformed: Response{Status: 0, Header: []Field{}, Body: ""} } let badTag = Failure(table, "{}") catch { case Malformed: Response{Status: 0, Header: []Field{}, Body: ""} } let badStatus = Failure([]FailureStatus{other}, body) catch { case Malformed: Response{Status: 0, Header: []Field{}, Body: ""} } response.Status == status && response.Body == body && Header(response.Header, "Content-Type") == option.Some{"application/json"} && badJson.Status == 0 && badObject.Status == 0 && badTag.Status == 0 && badStatus.Status == 0 && StatusOf([]FailureStatus{other}, tag) == option.None && StatusOf([]FailureStatus{entry, entry}, tag) == option.None && StatusOf([]FailureStatus{FailureStatus{Tag: tag, Status: 200}}, tag) == option.None && StatusOf([]FailureStatus{FailureStatus{Tag: tag, Status: 600}}, tag) == option.None }`

// TestStdHTTPLawsRun runs the construction law and public pure handler
// checks. It builds Go because the native property runner executes the
// std router and bound clock; go/types alone cannot observe their values.
// E3 adds e3-success-status and e3-success-empty: old laws never construct
// a response from a route or exercise 205's no-content form.
func TestStdHTTPLawsRun(t *testing.T) {
	needsBuild(t)
	stdout, stderr, code := runExeArgs(t, tableExe(t, "stdhttp"), "--seed", "1")
	if code != 0 {
		t.Fatalf("HTTP laws: exit %d\n%s\n%s", code, stdout, stderr)
	}
	statements := map[string]string{"http FailureUsesTable": httpFailureStatement, "http SuccessUsesRoute": httpSuccessStatement, "http BuiltPathMatches": httpBuiltPathStatement, "http AllowIsWhatMatches": httpAllowStatement, "http FilesAsksBeneath": httpFilesStatement, "http StreamIsItsWrites": httpStreamStatement, "http SecondResponseSendsNothing": httpSecondResponseStatement, "http WriteAfterStreamFails": httpLateWriteStatement, "http InMemorySendIntoIsSend": httpInMemoryIntoStatement, "http QueryDecodesByTheRule": httpQueryStatement, "http FormIsQuery": httpFormStatement, "http QueryStringBytesReadsString": httpQueryBytesStatement, "http MatchIsSplitMatch": httpSegmentsStatement, "http SuccessJSONIsSuccess": httpSuccessJSONStatement, "http RawPathDecodesToPath": httpRawPathStatement, "http WriteThenRead": sseWriteThenReadStatement, "http ChunkingDoesNotMatter": sseChunkingStatement, "http CutIsNotAnEvent": sseCutStatement, "http FeedMatchesModel": sseModelStatement, "http FeedEachMatchesModel": sseEachStatement}
	lawLabel := func(key string) string { return "Http" + strings.TrimPrefix(key, "http ") }
	lawledger.Run(t, lawsPassed(t, statements, lawLabel, stdHTTPLawsProbe, stdout, "RouterRefusalsAndHead", "HandlerUnderManual", "FilesAnswersByTheRule"))
}

// httpRawPathStatement is RawPathDecodesToPath.
const httpRawPathStatement = `RawPathDecodesToPath(segments []string, upper bool) { let mut raw = "" for i, s in segments { let seg = if s == "" { "-" } else { s } raw = raw + "/" + queryEscape(seg, i%2 == 0, upper) } if raw == "" { raw = "/" } let n = InMemoryNetwork(AnyOrigin, Limits{MaxBodyBytes: 1 << 16, MaxHeaderBytes: 1 << 16, IdleTimeout: 30s, ReadHeaderTimeout: 10s, ReadBodyTimeout: 10s}, NoRedirects, func(origin string, r Request) Response needs Streaming { Response{Status: 200, Header: []Field{}, Body: r.RawPath + "\n" + r.Path} }) catch { case InvalidClient, InvalidLimits: return false } let got = n.SendURL(URLRequest{URL: "http://raw.test" + raw, Method: "GET", Header: []Field{}, Credentials: []Credential{}, Body: ""}) catch { case RequestFailed, OriginRefused, RedirectLimit: return false } let decoded = DecodePath(raw) catch { case BadEscape: return false } got.Body == raw+"\n"+decoded }`

// httpQueryBytesStatement is QueryStringBytesReadsString (GX12b).
const httpQueryBytesStatement = `QueryStringBytesReadsString(s string, pre []byte) { let a = queryReaderOf([]Field{Field{Name: "k", Value: s}}) let b = queryReaderOf([]Field{Field{Name: "k", Value: s}}) try a.BeginObject() try b.BeginObject() let _ = a.Key() let _ = b.Key() let got = try a.StringBytes(pre) utf8.String(got) == utf8.String(pre)+try b.String() }`

// httpSegmentsStatement is MatchIsSplitMatch (GX8).
const httpSegmentsStatement = `MatchIsSplitMatch(pattern []int, path []int) { let parts = []string{"", "a", "b", ":x", ":"} let pick = func(xs []int) string { let mut text = "" for i, p in xs { let part = parts[if p < 0 { -(p % parts.Len()) } else { p % parts.Len() }] text = if i == 0 { part } else { text + "/" + part } } text } let want = strings.Split(pick(pattern), "/") let got = strings.Split(pick(path), "/") let mut split = want.Len() == got.Len() for i, part in want { if split && strings.HasPrefix(part, ":") && part.Len() > 1 { split = got[i] != "" } else if split { split = part == got[i] } } let found = match Match([]Route[int]{Route{Value: 1, Method: "GET", Path: pick(pattern), Status: 200}}, "GET", pick(path)) { case Found: true case NotFound, MethodNotAllowed: false } found == split }`

const httpFilesStatement = `FilesAsksBeneath(steps []int, prefixed bool) { let mut rest = "" let mut dotdot = false for i, s in steps { let e = fileSegment(s) dotdot = dotdot || e == ".." rest = if i == 0 { e } else { rest + "/" + e } } let path = if prefixed { "/static/" + rest } else { "/" + rest } let method = if steps.Len()%2 == 0 { "GET" } else { "HEAD" } let root = filesProbe{paths: sync.NewRef[[]string]([]string{})} let response = Files(root, "/static/", Request{Method: method, Path: path, RawPath: path, Query: []Field{}, Header: []Field{}, Body: Buffered{Text: ""}}) let asked = root.paths.Get() if asked.Len() > 1 || (dotdot || !prefixed) && asked.Len() != 0 { return false } for p in asked { if strings.HasPrefix(p, "/") { return false } for e in strings.Split(p, "/") { if e == "" || e == "." || e == ".." { return false } } } response.Status == 200 || response.Status == 403 || response.Status == 404 }`

// httpSuccessJSONStatement is SuccessJSONIsSuccess (GX9).
const httpSuccessJSONStatement = `SuccessJSONIsSuccess(pick int, items []string) { let statuses = []int{200, 201, 202, 204, 205, 299} let status = statuses[((pick%statuses.Len())+statuses.Len())%statuses.Len()] let route = Route{Value: "reply", Method: "GET", Path: "/", Status: status} let c = json.Codec[[]string]{MaxBytes: 0, MaxDepth: 0} let sent = with context { Streaming: NewRecorder() } { SuccessJSON(route, c, items) } let want = Success(route, json.Encode(c, items)) sent.Status == want.Status && sent.Body == want.Body && slices.Equal(sent.Header, want.Header) }`

const httpSecondResponseStatement = `SecondResponseSendsNothing(status int, body string) { let late = sync.NewRef[bool](false) let (sent, again, streamed) = with context { Streaming: NewRecorder() } { let sent = SendBytes(status, []Field{}, body.Bytes()) let again = SendBytes(status, []Field{}, "more".Bytes()) let streamed = Stream(status, []Field{}, func(w BodyWriter) fails WriteFailed { w.Write("part") catch { case WriteFailed: late.Set(true) } }) (sent, again, streamed) } sent.Body == body && again.Body == "" && streamed.Body == "" && late.Get() }`

const httpStreamStatement = `StreamIsItsWrites(status int, parts []string) { let header = []Field{Field{Name: "Content-Type", Value: "text/plain"}} let response = with context { Streaming: NewRecorder() } { Stream(status, header, func(w BodyWriter) fails WriteFailed { for p in parts { try w.Write(p) } }) } let mut want = "" for p in parts { want = want + p } response == Response{Status: status, Header: header, Body: want} }`

const httpLateWriteStatement = `WriteAfterStreamFails(text string) { let kept = sync.NewRef[[]BodyWriter]([]BodyWriter{}) let response = with context { Streaming: NewRecorder() } { Stream(200, []Field{}, func(w BodyWriter) fails WriteFailed { kept.Set([]BodyWriter{w}) }) } for w in kept.Get() { w.Write(text) catch { case WriteFailed: return response.Body == "" } } false }`

const httpInMemoryIntoStatement = `InMemorySendIntoIsSend(status int, body string, long bool, explicit bool, listed int, values []int) { let text = if long { strings.Repeat(body+"x", 1100) } else { body } let set = if listed%2 == 0 { values } else { values.Append(status) } let accept Accept = if explicit { Statuses{Values: set} } else { AnySuccess } let mut taken = !explicit && status >= 200 && status < 300 for v in set { taken = taken || explicit && v == status } let h = InMemory(func(r Request) Response needs Streaming { Response{Status: status, Header: []Field{}, Body: text} }) let got = sync.NewRef[string]("") let r = Request{Method: "GET", Path: "/", RawPath: "/", Query: []Field{}, Header: []Field{}, Body: Buffered{Text: ""}} let response = h.SendInto(r, accept, func(part string) fails SinkFailed { got.Update(func(s string) string { s + part }) }) catch { case StatusRefused as s: let want = if text.Len() > 1024 { text[0:1024] } else { text } return !taken && s.Status == status && s.Prefix == want && got.Get() == "" case RequestFailed, SinkFailed: return false } taken && got.Get() == text && response.Status == status && response.Body == "" }`

// The SSE laws (NG1), restated by HttpWriteThenRead, HttpChunkingDoesNotMatter,
// HttpCutIsNotAnEvent, HttpFeedMatchesModel and HttpFeedEachMatchesModel
// above.
const sseWriteThenReadStatement = `WriteThenRead(events []ServerEvent) { let clean = writable(events) let text = WriteEvents(clean) catch { case Unwritable: return false } let back = ReadEvents(text) catch { case Truncated: return false } back == typed(clean) }`

const sseChunkingStatement = `ChunkingDoesNotMatter(events []ServerEvent, sizes []int) { let clean = writable(events) let text = WriteEvents(clean) catch { case Unwritable: return false } let r, got = feedIn(text, sizes) got == typed(clean) && r.End() == option.None }`

const sseCutStatement = `CutIsNotAnEvent(events []ServerEvent, k int, sizes []int) { let clean = writable(events) if clean.Len() == 0 { return true } let before = WriteEvents(clean[0 : clean.Len()-1]) catch { case Unwritable: return false } let whole = WriteEvents(clean) catch { case Unwritable: return false } let last = whole.Len() - before.Len() let drop = 1 + (if k < 0 { -(k % (last - 1)) } else { k % (last - 1) }) let body = strings.Slice(whole, 0, whole.Len()-drop) let r, got = feedIn(body, sizes) got == typed(clean[0:clean.Len()-1]) && r.End() == option.Some[Truncated]{Value: Truncated{Text: strings.Slice(body, before.Len(), body.Len())}} }`

const sseModelStatement = `FeedMatchesModel(seed int) { with context { rand.Random: rand.Seeded(uint64(seed)) } { let text, sizes = drawnText() let r, got = feedIn(text, sizes) let want, end, retry = modelRead(text) got == want && r.End() == end && Retry(r) == retry } }`

const sseEachStatement = `FeedEachMatchesModel(seed int) { with context { rand.Random: rand.Seeded(uint64(seed)) } { let text, sizes = drawnText() let mut r = NewEventReader() let mut got = []ServerEvent{} let mut from = 0 for k in 0..text.Len()+1 { if from >= text.Len() { break } let s = 1 + sizes[k%sizes.Len()] let to = if from+s > text.Len() { text.Len() } else { from + s } FeedEach(&r, strings.Slice(text, from, to), func(e mut EventView) { let mut data = []string{} for i in 0..DataLines(e) { data = data.Append(DataLine(e, i)) } got = got.Append(ServerEvent{Event: Event(e), Data: strings.Join(data, "\n"), ID: ID(e)}) }) from = to } let want, end, retry = modelRead(text) got == want && r.End() == end && Retry(r) == retry } }`
