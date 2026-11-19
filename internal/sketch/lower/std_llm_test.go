package lower

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// stdLLMLawsProbe restates the laws of std llm and llm/memory (wf10 L1, L2)
// as Ergo property tests: the Model laws over memory.Scripted (drawn by its
// NewScripted generator) and over memory.Sequence, the policy laws of
// llm.Retry, llm.Fallback and llm.Metered over memory.Sequence, the laws
// of llm/recorded (wf10 L3) over its exported API, the Fold, SafetyOf and Valid laws over generated
// values, and memory's CutIsTruncated. The helpers are the package's own,
// restated over its exported API.
const stdLLMLawsProbe = `import config
import http
import json
import llm
import llm/anthropic
import llm/memory
import llm/openai
import llm/recorded
import schedule
import strconv
import strings
import sync
import testing
import utf8

type streamed = gotTurn{Turn llm.Turn, Deltas []llm.Delta} | gotFailure{Failure llm.Failure, Deltas []llm.Delta} | sinkFailed{}

func first(r llm.Request) llm.Request {
	llm.Request{System: r.System, Messages: []llm.Message{}, Tools: r.Tools, Choice: r.Choice, Format: r.Format, MaxTokens: r.MaxTokens}
}

func stream(r llm.Request) streamed needs llm.Model {
	let got = sync.NewRef[[]llm.Delta]([]llm.Delta{})
	let t = llm.Model.Stream(r, func(d llm.Delta) fails llm.SinkFailed { got.Update(func(ds []llm.Delta) []llm.Delta { ds.Append(d) }) }) catch {
	case llm.SinkFailed:
		return sinkFailed
	case f:
		let failure llm.Failure = f
		return gotFailure{Failure: failure, Deltas: got.Get()}
	}
	gotTurn{Turn: t, Deltas: got.Get()}
}

func generate(r llm.Request) streamed needs llm.Model {
	let t = llm.Model.Generate(r) catch {
	case f:
		let failure llm.Failure = f
		return gotFailure{Failure: failure, Deltas: []llm.Delta{}}
	}
	gotTurn{Turn: t, Deltas: []llm.Delta{}}
}

func foldsToGenerate(r llm.Request) bool needs llm.Model {
	match (stream(r), generate(r)) {
	case (gotTurn as s, gotTurn as g):
		s.Turn == g.Turn
	case (gotFailure as s, gotFailure as g):
		s.Failure == g.Failure
	case (_, _):
		false
	}
}

func returnsItsFold(r llm.Request) bool needs llm.Model {
	match stream(r) {
	case gotTurn as s:
		let d = llm.Fold(s.Deltas)
		d.Text == s.Turn.Text && d.Calls == s.Turn.Calls
	case gotFailure:
		true
	case sinkFailed:
		false
	}
}

func notATurn(r llm.Request) bool needs llm.Model {
	match stream(r) {
	case gotTurn as s:
		len(llm.Fold(s.Deltas).Open) == 0
	case gotFailure as s:
		match s.Failure {
		case llm.Truncated as t:
			t.Text == llm.Fold(s.Deltas).Text
		case llm.RateLimited, llm.Overloaded, llm.Unauthorized, llm.Refused, llm.Transport, llm.InvalidRequest, llm.InvalidResponse, llm.UnsupportedSchema:
			true
		}
	case sinkFailed:
		false
	}
}

func distinct(calls []llm.Call) bool {
	for i, a in calls {
		for b in calls[i+1:] {
			if a.Id == b.Id {
				return false
			}
		}
	}
	true
}

func whole(r llm.Request) bool needs llm.Model {
	match stream(r) {
	case gotTurn as s:
		distinct(s.Turn.Calls) && llm.Fold(s.Deltas).Calls == s.Turn.Calls
	case gotFailure:
		true
	case sinkFailed:
		false
	}
}

test LlmModelStreamFoldsToGenerate(head []string, tools []string, cut bool, rest []memory.Reply, r llm.Request) {
	let s = memory.NewScripted(head, tools, cut, rest)
	let q = memory.NewSequence(rest)
	assert with context { llm.Model: s } { foldsToGenerate(r) && foldsToGenerate(first(r)) }
	assert with context { llm.Model: q } { foldsToGenerate(r) && foldsToGenerate(first(r)) }
}

test LlmModelStreamReturnsItsFold(head []string, tools []string, cut bool, rest []memory.Reply, r llm.Request) {
	let s = memory.NewScripted(head, tools, cut, rest)
	let q = memory.NewSequence(rest)
	assert with context { llm.Model: s } { returnsItsFold(r) && returnsItsFold(first(r)) }
	assert with context { llm.Model: q } { returnsItsFold(r) && returnsItsFold(first(r)) }
}

test LlmModelTruncatedIsNotATurn(head []string, tools []string, cut bool, rest []memory.Reply, r llm.Request) {
	let s = memory.NewScripted(head, tools, cut, rest)
	let q = memory.NewSequence(rest)
	assert with context { llm.Model: s } { notATurn(r) && notATurn(first(r)) }
	assert with context { llm.Model: q } { notATurn(r) && notATurn(first(r)) }
}

test LlmModelCallsAreWhole(head []string, tools []string, cut bool, rest []memory.Reply, r llm.Request) {
	let s = memory.NewScripted(head, tools, cut, rest)
	let q = memory.NewSequence(rest)
	assert with context { llm.Model: s } { whole(r) && whole(first(r)) }
	assert with context { llm.Model: q } { whole(r) && whole(first(r)) }
}

func pieces(text string, cuts []int) []string {
	let n = len(text)
	let mut out = []string{}
	let mut at = 0
	for c in cuts {
		let to = ((c % (n + 1)) + n + 1) % (n + 1)
		if to > at {
			out = out.Append(strings.Slice(text, at, to))
			at = to
		}
	}
	out.Append(strings.Slice(text, at, n))
}

func chunked(ps []string) []llm.Delta {
	let mut ds = []llm.Delta{llm.CallStart{Index: 0, Id: "c", Name: "n"}}
	for p in ps {
		ds = ds.Append(llm.Text{Text: p}).Append(llm.Reasoning{Text: p}).Append(llm.CallArgs{Index: 0, Text: p})
	}
	ds.Append(llm.CallEnd{Index: 0})
}

test LlmFoldIsChunkFree(text string, cutsA []int, cutsB []int) {
	let a = pieces(text, cutsA)
	let b = pieces(text, cutsB)
	assert llm.Fold(chunked(a)) == llm.Fold(chunked(b)) && llm.Fold(chunked(a)).Text == text && llm.Fold(chunked(a)).Calls[0].Arguments == text
}

test LlmFoldKeepsCallsApart(a string, b string, cuts []int) {
	let pa = pieces(a, cuts)
	let pb = pieces(b, cuts)
	let mut ds = []llm.Delta{llm.CallStart{Index: 7, Id: "a", Name: "x"}, llm.CallStart{Index: 3, Id: "b", Name: "y"}}
	let n = if len(pa) > len(pb) { len(pa) } else { len(pb) }
	for i in 0..n {
		if i < len(pb) {
			ds = ds.Append(llm.CallArgs{Index: 3, Text: pb[i]})
		}
		if i < len(pa) {
			ds = ds.Append(llm.CallArgs{Index: 7, Text: pa[i]})
		}
	}
	let d = llm.Fold(ds.Append(llm.CallEnd{Index: 3}).Append(llm.CallEnd{Index: 7}))
	assert d.Calls == []llm.Call{llm.Call{Id: "a", Name: "x", Arguments: a}, llm.Call{Id: "b", Name: "y", Arguments: b}} && len(d.Open) == 0
}

test LlmRequestFaultsAreUnsafe(f llm.Failure) {
	match f {
	case llm.Unauthorized, llm.Refused, llm.InvalidRequest, llm.UnsupportedSchema:
		assert llm.SafetyOf(f) == llm.Unsafe
	case llm.RateLimited, llm.Overloaded:
		assert llm.SafetyOf(f) == llm.Safe
	case llm.Transport, llm.Truncated, llm.InvalidResponse:
		assert llm.SafetyOf(f) == llm.Unknown
	}
}

test LlmAnsweredCallsAreValid(text string, names []string) {
	let mut calls = []llm.Call{}
	let mut results = []llm.Message{}
	for i, n in names {
		calls = calls.Append(llm.Call{Id: "call-\(i)", Name: n, Arguments: "{}"})
		results = results.Append(llm.Result{CallId: "call-\(i)", Text: n, Failed: false})
	}
	let asked = []llm.Message{llm.User{Text: text}, llm.Assistant{Text: text, Calls: calls}}
	assert llm.Valid(asked.Concat(results).Append(llm.User{Text: text}))
	if len(names) > 0 {
		let early = []llm.Message{llm.User{Text: text}, results[0], llm.Assistant{Text: text, Calls: calls}}.Concat(results[1:])
		let missing = asked.Concat(results[1:])
		let twice = asked.Concat(results).Append(results[0])
		assert !llm.Valid(early) && !llm.Valid(missing) && !llm.Valid(twice)
	}
}

func cutIsTruncated(first []string, tools []string) bool {
	let s = memory.NewScripted(first, tools, true, []memory.Reply{})
	let r = llm.Request{System: "", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let want = llm.Truncated{Text: strings.Join(first, "")}
	let _ = s.Generate(r) catch {
	case llm.Truncated as t:
		let _ = s.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch {
		case llm.Truncated as u:
			return t == want && u == want
		case _:
			return false
		}
		return false
	case _:
		return false
	}
	false
}

test MemoryCutIsTruncated(first []string, tools []string) { assert cutIsTruncated(first, tools) }

func plain(text string) llm.Request {
	llm.Request{System: "", Messages: []llm.Message{llm.User{Text: text}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
}

func ok(text string, u llm.Usage) memory.Reply { memory.Says{Deltas: []llm.Delta{llm.Text{Text: text}}, Stop: llm.Ended, Usage: u} }

func none() llm.Usage { llm.Usage{Input: 0, Output: 0, CacheRead: 0, CacheWrite: 0} }

func bare(f llm.Failure) llm.Failure {
	match f {
	case llm.Truncated:
		llm.Truncated{Text: ""}
	case llm.RateLimited, llm.Overloaded, llm.Unauthorized, llm.Refused, llm.Transport, llm.InvalidRequest, llm.InvalidResponse, llm.UnsupportedSchema:
		f
	}
}

func askedOnce(seqs []memory.Sequence) bool {
	for s in seqs {
		if memory.Asks(s) != 1 {
			return false
		}
	}
	true
}

func retryFollowsSafety(fs []llm.Failure, n int) bool {
	let budget = (n % 8 + 8) % 8
	let mut replies = []memory.Reply{}
	for f in fs {
		replies = replies.Append(memory.Breaks{Deltas: []llm.Delta{}, Failure: f})
	}
	let s = memory.NewSequence(replies.Append(ok("done", none())))
	let c = testing.NewVirtualClock(0)
	let mut stop = len(fs)
	for i, f in fs {
		if i < stop && (llm.SafetyOf(f) == llm.Unsafe || i == budget) {
			stop = i
		}
	}
	let t = llm.Retry{Inner: s, Schedule: schedule.Recurs(budget), Clock: c, Sleep: c}.Generate(plain("q")) catch {
	case f:
		let got llm.Failure = f
		return stop < len(fs) && got == bare(fs[stop]) && memory.Asks(s) == stop + 1
	}
	stop == len(fs) && t.Text == "done" && memory.Asks(s) == len(fs) + 1
}

test MemoryRetryFollowsSafety(fs []llm.Failure, n int) { assert retryFollowsSafety(fs, n) }

func retryHonoursAfter(ms int) bool {
	let wait = (ms % 100000 + 100000) % 100000
	let c = testing.NewVirtualClock(0)
	let s = memory.NewSequence([]memory.Reply{memory.Fails{Failure: llm.RateLimited{After: Some[int]{Value: wait}}}, ok("done", none())})
	let start = c.Now()
	let t = llm.Retry{Inner: s, Schedule: schedule.Spaced(1ms), Clock: c, Sleep: c}.Generate(plain("q")) catch {
	case _:
		return false
	}
	let waited = c.Now().Sub(start)
	t.Text == "done" && waited >= duration(int64(wait) * 1000000) && (wait > 0 || waited == 1ms)
}

test MemoryRetryHonoursAfter(ms int) { assert retryHonoursAfter(ms) }

func noReplayAfterFirstDelta(text string, f llm.Failure) bool {
	let r = plain("q")
	let failing = []memory.Reply{memory.Breaks{Deltas: []llm.Delta{llm.Text{Text: text}}, Failure: f}, ok("again", none())}
	let s = memory.NewSequence(failing)
	let c = testing.NewVirtualClock(0)
	let _ = llm.Retry{Inner: s, Schedule: schedule.Recurs(4), Clock: c, Sleep: c}.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch {
	case llm.SinkFailed:
		return false
	case _:
		let a = memory.NewSequence(failing)
		let b = memory.NewSequence([]memory.Reply{ok("other", none())})
		let _ = llm.Fallback{Members: []llm.Model{a, b}}.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch {
		case llm.SinkFailed:
			return false
		case _:
			return memory.Asks(s) == 1 && memory.Asks(a) == 1 && memory.Asks(b) == 0
		}
		return false
	}
	false
}

test MemoryNoReplayAfterFirstDelta(text string, f llm.Failure) { assert noReplayAfterFirstDelta(text, f) }

func fallbackIsFirstSuccess(fs []llm.Failure, succeeds bool) bool {
	let mut members = []llm.Model{}
	let mut seqs = []memory.Sequence{}
	for f in fs {
		let s = memory.NewSequence([]memory.Reply{memory.Breaks{Deltas: []llm.Delta{}, Failure: f}})
		seqs = seqs.Append(s)
		members = members.Append(s)
	}
	let last = memory.NewSequence([]memory.Reply{ok("last", none())})
	if succeeds {
		members = members.Append(last)
	}
	let t = llm.Fallback{Members: members}.Generate(plain("q")) catch {
	case f:
		let got llm.Failure = f
		let want llm.Failure = if len(fs) == 0 { llm.InvalidRequest{Reason: "a fallback with no member"} } else { bare(fs[len(fs) - 1]) }
		return !succeeds && got == want && askedOnce(seqs)
	}
	succeeds && t.Text == "last" && askedOnce(seqs) && memory.Asks(last) == 1
}

test MemoryFallbackIsFirstSuccess(fs []llm.Failure, succeeds bool) { assert fallbackIsFirstSuccess(fs, succeeds) }

func metered(m llm.Metered, r llm.Request, stream bool) llm.Turn fails llm.RateLimited | llm.Overloaded | llm.Unauthorized | llm.Refused | llm.Truncated | llm.Transport | llm.InvalidRequest | llm.InvalidResponse | llm.UnsupportedSchema {
	if stream {
		return try m.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch {
		case llm.SinkFailed:
			Unreachable("a sink that drops every delta failed")
		}
	}
	try m.Generate(r)
}

type metering { Transparent bool, Summed bool }

func meter(us []llm.Usage, f llm.Failure, stream bool) metering {
	let mut replies = []memory.Reply{}
	let mut want = none()
	for i, u in us {
		replies = replies.Append(ok("t\(i)", u))
		want = llm.Usage{Input: want.Input + u.Input, Output: want.Output + u.Output, CacheRead: want.CacheRead + u.CacheRead, CacheWrite: want.CacheWrite + u.CacheWrite}
	}
	let m = llm.NewMetered(memory.NewSequence(replies.Append(memory.Breaks{Deltas: []llm.Delta{}, Failure: f})))
	let alone = memory.NewSequence(replies.Append(memory.Breaks{Deltas: []llm.Delta{}, Failure: f}))
	let r = plain("q")
	let mut same = true
	for i, _ in us {
		let t = metered(m, r, stream) catch {
		case _:
			return metering{Transparent: false, Summed: false}
		}
		let b = alone.Generate(r) catch {
		case _:
			return metering{Transparent: false, Summed: false}
		}
		same = same && t == b && t.Text == "t\(i)"
	}
	let _ = metered(m, r, stream) catch {
	case g:
		let got llm.Failure = g
		let _ = alone.Generate(r) catch {
		case h:
			let bare llm.Failure = h
			return metering{Transparent: same && got == bare, Summed: llm.Used(m) == want}
		}
		return metering{Transparent: false, Summed: llm.Used(m) == want}
	}
	metering{Transparent: false, Summed: llm.Used(m) == want}
}

test MemoryUsageAdds(us []llm.Usage, f llm.Failure) { assert meter(us, f, false).Summed && meter(us, f, true).Summed }

test MemoryMeteredIsTransparent(us []llm.Usage, f llm.Failure) { assert meter(us, f, false).Transparent && meter(us, f, true).Transparent }

type seen { Deltas []llm.Delta, End recorded.End }

func asked(m llm.Model, r llm.Request, stream bool) seen {
	if !stream {
		let g = m.Generate(r) catch {
		case f:
			let failure llm.Failure = f
			return seen{Deltas: []llm.Delta{}, End: recorded.Failed{Failure: failure}}
		}
		return seen{Deltas: []llm.Delta{}, End: recorded.Answered{Turn: g}}
	}
	let mut ds = []llm.Delta{}
	let t = m.Stream(r, func(d llm.Delta) fails llm.SinkFailed { ds = ds.Append(d) }) catch {
	case llm.SinkFailed:
		Unreachable("a sink that keeps every delta failed")
	case f:
		let failure llm.Failure = f
		return seen{Deltas: ds, End: recorded.Failed{Failure: failure}}
	}
	seen{Deltas: ds, End: recorded.Answered{Turn: t}}
}

func request(pick int) llm.Request {
	let text = "q\((pick % 3 + 3) % 3)"
	llm.Request{System: "", Messages: []llm.Message{llm.User{Text: text}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
}

func four(picks []int) []int { if len(picks) > 4 { picks[:4] } else { picks } }

func lawReplayIsTheRecording(replies []memory.Reply, drawn []int, recordBy []bool, replayBy []bool) bool {
	let picks = four(drawn)
	let rec = recorded.NewRecord(memory.NewSequence(replies))
	let alone = memory.NewSequence(replies)
	let mut got = []seen{}
	for k, p in picks {
		let want = asked(alone, request(p), true)
		if asked(rec, request(p), !flag(recordBy, k)) != shown(want, !flag(recordBy, k)) {
			return false
		}
		got = got.Append(want)
	}
	let replay = recorded.NewReplay(recorded.Exchanges(rec))
	let mut i = 0
	for want in 0..3 {
		for k, p in picks {
			if (p % 3 + 3) % 3 != want {
				continue
			}
			let stream = !flag(replayBy, i)
			i = i + 1
			if asked(replay, request(p), stream) != shown(got[k], stream) {
				return false
			}
		}
	}
	true
}

func flag(fs []bool, i int) bool { i < len(fs) && fs[i] }

func shown(s seen, stream bool) seen { if stream { s } else { seen{Deltas: []llm.Delta{}, End: s.End} } }

func lawFileIsTheRecording(x recorded.Exchange) bool {
	let y = recorded.Exchange{Digest: "d", Deltas: []llm.Delta{}, End: recorded.Failed{Failure: llm.Overloaded}}
	let back = recorded.Read(recorded.Write([]recorded.Exchange{x, y})) catch {
	case _:
		return false
	}
	back == []recorded.Exchange{x, y}
}

func lawDigestIsTheRequest(a llm.Request, c llm.Request, part int) bool {
	let b = spliced(a, c, part)
	(recorded.Digest(a) == recorded.Digest(b)) == (a == b)
}

func spliced(a llm.Request, c llm.Request, part int) llm.Request {
	let k = (part % 6 + 6) % 6
	llm.Request{System: if k == 0 { c.System } else { a.System }, Messages: if k == 1 { c.Messages } else { a.Messages }, Tools: if k == 2 { c.Tools } else { a.Tools }, Choice: if k == 3 { c.Choice } else { a.Choice }, Format: if k == 4 { c.Format } else { a.Format }, MaxTokens: if k == 5 { c.MaxTokens } else { a.MaxTokens }}
}

func lawUnknownRequestDiverges(replies []memory.Reply, drawn []int) bool {
	let picks = four(drawn)
	let rec = recorded.NewRecord(memory.NewSequence(replies))
	for p in picks {
		let _ = asked(rec, request(p), true)
	}
	let replay = recorded.NewReplay(recorded.Exchanges(rec))
	let never = llm.Request{System: "never", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let mut asks = []llm.Request{never}
	for p in picks {
		asks = asks.Append(request(p))
	}
	if len(picks) > 0 {
		asks = asks.Append(request(picks[0]))
	}
	for k, r in asks {
		let s = asked(replay, r, true)
		let last = k == len(asks) - 1 && len(picks) > 0
		let diverges = s.End == recorded.Failed{Failure: llm.InvalidRequest{Reason: recorded.Diverged(recorded.Digest(r))}}
		if (k == 0 || last) != diverges {
			return false
		}
	}
	true
}

func lawRecordingHoldsNoKey(key string, replies []memory.Reply) bool {
	let secret = "sk-ant-" + key
	let r = llm.Request{System: secret, Messages: []llm.Message{llm.User{Text: secret}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let rec = recorded.NewRecord(memory.NewSequence(replies))
	let _ = asked(rec, r, true)
	let bare = recorded.NewRecord(memory.NewSequence(replies))
	let plain = llm.Request{System: "", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let _ = asked(bare, plain, true)
	strings.Contains(recorded.Lines(bare), secret) || !strings.Contains(recorded.Lines(rec), secret)
}

test RecordedReplayIsTheRecording(replies []memory.Reply, drawn []int, recordBy []bool, replayBy []bool) { assert lawReplayIsTheRecording(replies, drawn, recordBy, replayBy) }

test RecordedFileIsTheRecording(x recorded.Exchange) { assert lawFileIsTheRecording(x) }

test RecordedDigestIsTheRequest(a llm.Request, c llm.Request, part int) { assert lawDigestIsTheRequest(a, c, part) }

test RecordedUnknownRequestDiverges(replies []memory.Reply, drawn []int) { assert lawUnknownRequestDiverges(replies, drawn) }

test RecordedRecordingHoldsNoKey(key string, replies []memory.Reply) { assert lawRecordingHoldsNoKey(key, replies) }

// --- llm/anthropic (restated from its laws by the lane's probe tool) ---

// fake is a client of key over server.
func anthFake(key string, server own func(r http.Request) http.Response) anthropic.Client {
	anthropic.Client{Net: http.InMemory(server), Key: config.NewRedacted(key), Model: "claude-test", MaxTokens: 64}
}

// ask is a request of one user message.
func anthAsk(anthText string) llm.Request {
	llm.Request{System: "", Messages: []llm.Message{llm.User{Text: anthText}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
}

// reasons is the API's stop_reason values, by the stop each means.
let anthReasons = []string{"end_turn", "max_tokens", "tool_use", "refusal", "stop_sequence", "pause_turn"}

// message is the body of a message that says text, calls each tool of
// names (id "toolu_" + name, input {"n": i}), stops for reason and used u.
func anthMessage(anthText string, names []string, reason string, u llm.Usage) string {
	let mut content = []string{}
	if anthText != "" {
		content = content.Append("{\"type\":\"text\",\"text\":" + anthQuote(anthText) + "}")
	}
	for i, n in names {
		content = content.Append("{\"type\":\"tool_use\",\"id\":" + anthQuote("toolu_"+n) + ",\"name\":" + anthQuote(n) + ",\"input\":{\"n\":\(i)}}")
	}
	"{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-test\",\"content\":[" + strings.Join(content, ",") + "],\"stop_reason\":" + anthQuote(reason) + ",\"stop_sequence\":null,\"usage\":{\"input_tokens\":\(u.Input),\"output_tokens\":\(u.Output),\"cache_read_input_tokens\":\(u.CacheRead),\"cache_creation_input_tokens\":\(u.CacheWrite)}}"
}

// events is the event stream of the message message(text, names,
// reason, u) is: the text in one block, each call's input in two
// partial_json parts, a ping, and the usage reported at the start and in
// message_delta, which reports the cache read as null.
func anthEvents(anthText string, names []string, reason string, u llm.Usage) string {
	let mut out = []string{anthEvent("message_start", "{\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-test\",\"stop_reason\":null,\"usage\":{\"input_tokens\":\(u.Input),\"output_tokens\":1,\"cache_read_input_tokens\":\(u.CacheRead),\"cache_creation_input_tokens\":\(u.CacheWrite)}}}"), anthEvent("ping", "{\"type\":\"ping\"}")}
	let mut i = 0
	if anthText != "" {
		out = out.Append(anthEvent("content_block_start", "{\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}"))
		out = out.Append(anthEvent("content_block_delta", "{\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":"+anthQuote(anthText)+"}}"))
		out = out.Append(anthEvent("content_block_stop", "{\"type\":\"content_block_stop\",\"index\":0}"))
		i = 1
	}
	for k, n in names {
		out = out.Append(anthEvent("content_block_start", "{\"type\":\"content_block_start\",\"index\":\(i),\"content_block\":{\"type\":\"tool_use\",\"id\":"+anthQuote("toolu_"+n)+",\"name\":"+anthQuote(n)+",\"input\":{}}}"))
		out = out.Append(anthEvent("content_block_delta", "{\"type\":\"content_block_delta\",\"index\":\(i),\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"n\\\":\"}}"))
		out = out.Append(anthEvent("content_block_delta", "{\"type\":\"content_block_delta\",\"index\":\(i),\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\(k)}\"}}"))
		out = out.Append(anthEvent("content_block_stop", "{\"type\":\"content_block_stop\",\"index\":\(i)}"))
		i = i + 1
	}
	out = out.Append(anthEvent("message_delta", "{\"type\":\"message_delta\",\"delta\":{\"stop_reason\":"+anthQuote(reason)+",\"stop_sequence\":null},\"usage\":{\"output_tokens\":\(u.Output),\"cache_read_input_tokens\":null}}"))
	out = out.Append(anthEvent("message_stop", "{\"type\":\"message_stop\"}"))
	strings.Join(out, "")
}

// event is one event of the stream.
func anthEvent(kind string, data string) string { "event: " + kind + "\ndata: " + data + "\n\n" }

// streams is whether r asks for the event stream.
func anthStreams(r http.Request) bool {
	match r.Body {
	case http.Buffered as b:
		strings.Contains(b.Text, "\"stream\":true")
	case http.BodyTooLarge, http.BodyReadFailed:
		false
	}
}

// answer is the API's 200 answer to r of that message: events when r
// streams, else the message.
func anthAnswer(r http.Request, anthText string, names []string, reason string, u llm.Usage) http.Response {
	if anthStreams(r) {
		return http.Response{Status: 200, Header: []http.Field{http.Field{Name: "content-type", Value: "text/event-stream"}}, Body: anthEvents(anthText, names, reason, u)}
	}
	anthOk(anthMessage(anthText, names, reason, u))
}

// parts is a Net that answers status and body, in the parts the cuts
// make (each cut taken modulo the body's length plus one; a cut at or
// before the last one makes no part).
type anthParts { status int, body string, cuts []int } implements http.Net

func Send(p anthParts, r http.Request) http.Response fails http.RequestFailed { http.Response{Status: p.status, Header: []http.Field{}, Body: p.body} }

func SendInto(p anthParts, r http.Request, accept http.Accept, put func(part string) fails http.SinkFailed) http.Response fails http.RequestFailed | http.StatusRefused | http.SinkFailed {
	let n = len(p.body) + 1
	let mut at = 0
	for c in p.cuts {
		let k = (c%n + n) % n
		if k > at {
			try put(strings.Slice(p.body, at, k))
			at = k
		}
	}
	if at < len(p.body) {
		try put(strings.Slice(p.body, at, len(p.body)))
	}
	http.Response{Status: p.status, Header: []http.Field{}, Body: ""}
}

// over is the client of a Net that answers by p.
func anthOver(p anthParts) anthropic.Client { anthropic.Client{Net: p, Key: config.NewRedacted("k"), Model: "claude-test", MaxTokens: 64} }

// ChunkingDoesNotMatter: the parts the event stream comes in change
// neither the deltas Stream gives nor its turn.
func lawAnthropicChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) bool {
	let body = anthEvents(anthShort(drawnText), anthTwo(drawn), "tool_use", llm.Usage{Input: 3, Output: 5, CacheRead: 0, CacheWrite: 1})
	let mut whole = []llm.Delta{}
	let mut cut = []llm.Delta{}
	let a = anthOver(anthParts{status: 200, body: body, cuts: []int{}}).Stream(anthAsk("q"), func(d llm.Delta) fails llm.SinkFailed { whole = whole.Append(d) }) catch {
	case llm.InvalidResponse:
		return true
	case _:
		return false
	}
	let b = anthOver(anthParts{status: 200, body: body, cuts: cuts}).Stream(anthAsk("q"), func(d llm.Delta) fails llm.SinkFailed { cut = cut.Append(d) }) catch {
	case _:
		return false
	}
	a == b && whole == cut
}

// CutIsTruncated: a stream that ends before message_stop's event ends
// fails Truncated, holding a prefix of the text the message says, and all
// of it once the text's block came.
func lawAnthropicCutIsTruncated(drawnText string, at int) bool {
	let anthText = anthShort(drawnText)
	let body = anthEvents(anthText, []string{"f"}, "tool_use", llm.Usage{Input: 1, Output: 1, CacheRead: 0, CacheWrite: 0})
	let k = (at%len(body) + len(body)) % len(body)
	let head = strings.Slice(body, 0, k)
	let _ = anthOver(anthParts{status: 200, body: head, cuts: []int{}}).Stream(anthAsk("q"), func(d llm.Delta) fails llm.SinkFailed {}) catch {
	case llm.Truncated as t:
		return strings.HasPrefix(anthText, t.Text) && (!strings.Contains(head, "\"index\":1") || t.Text == anthText)
	case _:
		return false
	}
	false
}

// two is the first two of names, each short: the laws decode JSON in the
// check-time evaluator, and more stays within no step budget (two calls
// still show their order and a repeated id).
func anthTwo(names []string) []string {
	let mut out = []string{}
	for n in names {
		if len(out) < 2 {
			out = out.Append(anthShort(n))
		}
	}
	out
}

// short is the first eight bytes of s, or "" when they cut a character.
func anthShort(s string) string {
	let t = strings.Slice(s, 0, if len(s) > 8 { 8 } else { len(s) })
	if utf8.ValidString(t) { t } else { "" }
}

// ok is a 200 response with body.
func anthOk(body string) http.Response { http.Response{Status: 200, Header: []http.Field{http.Field{Name: "content-type", Value: "application/json"}}, Body: body} }

// ReplyIsTheTurn: a message the API sends is the turn Generate gives: its
// text, its calls in order with their inputs as JSON text, the stop its
// stop_reason means and its usage; Stream gives deltas whose Fold is that
// turn. A message that gives two calls one id fails InvalidResponse, by
// both. Each case asks by one operation, the drawn one.
func lawAnthropicReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) bool {
	let anthText = anthShort(drawnText)
	let names = anthTwo(drawn)
	let why = anthReasons[(reason%len(anthReasons)+len(anthReasons))%len(anthReasons)]
	let c = anthFake("k", func(r http.Request) http.Response { anthAnswer(r, anthText, names, why, u) })
	let mut want = []llm.Call{}
	let mut twice = false
	for i, n in names {
		for w in want {
			twice = twice || w.Id == "toolu_"+n
		}
		want = want.Append(llm.Call{Id: "toolu_" + n, Name: n, Arguments: "{\"n\":\(i)}"})
	}
	let stop llm.Stop = if why == "max_tokens" { llm.Length } else { if why == "tool_use" { llm.ToolUse } else { if why == "refusal" { llm.Blocked } else { llm.Ended } } }
	let mut ds = []llm.Delta{}
	let put = func(d llm.Delta) fails llm.SinkFailed { ds = ds.Append(d) }
	let g = if streamed { c.Stream(anthAsk("q"), put) } else { c.Generate(anthAsk("q")) } catch {
	case llm.InvalidResponse:
		return twice
	case _:
		return false
	}
	let folded = llm.Fold(ds)
	!twice && g == llm.Turn{Text: anthText, Calls: want, Stop: stop, Usage: u} && (!streamed || folded.Text == anthText && folded.Calls == want && len(folded.Open) == 0)
}

// RequestCarriesTheKey: the client posts Body to Path with the key in
// x-api-key and the API's version in anthropic-version.
func lawAnthropicRequestCarriesTheKey(key string) bool {
	let r = anthAsk("q")
	let got = sync.NewRef(http.Request{Method: "", Path: "", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	let c = anthFake(key, func(q http.Request) http.Response {
		got.Set(q)
		anthOk(anthMessage("done", []string{}, "end_turn", llm.Usage{Input: 0, Output: 0, CacheRead: 0, CacheWrite: 0}))
	})
	let _ = c.Generate(r) catch {
	case _:
		return false
	}
	let q = got.Get()
	let body = anthropic.Body(r, "claude-test", 64) catch {
	case _:
		return false
	}
	q.Body == http.Buffered{Text: body} && q.Path == anthropic.Path && q.Method == "POST" && http.Header(q.Header, "x-api-key") == Some[string]{Value: key} && http.Header(q.Header, "anthropic-version") == Some[string]{Value: anthropic.Version}
}

// listed is the statuses Anthropic's error list names, and others of
// their classes.
let anthListed = []int{429, 503, 529, 500, 502, 408, 400, 401, 403, 404, 413, 422, 201, 302}

// drawnStatus is one of listed for half the codes, else any status from
// 100 to 599 but 200.
func anthDrawnStatus(code int) int {
	let c = (code%10000 + 10000) % 10000
	if c%2 == 0 {
		return anthListed[(c/2)%len(anthListed)]
	}
	let s = (c/2)%500 + 100
	if s == 200 { 201 } else { s }
}

// StatusIsClassed: a refused request fails by its status's class: 429
// RateLimited (Safe) with its retry-after in milliseconds, 503 and 529
// Overloaded (Safe), 408 and another 5xx Unknown, another 4xx Unsafe, and any
// other status a reply the client cannot read (Unknown); Retry asks again
// only after the first two kinds and the Unknown ones. Stream's failures
// are Generate's: its sink takes every status, so a 429 keeps its
// retry-after (gent gap 12).
func lawAnthropicStatusIsClassed(code int, after int, streamed bool) bool {
	let status = anthDrawnStatus(code)
	let wait = (after%1000 + 1000) % 1000
	if status == 200 {
		return true
	}
	let c = anthFake("k", func(r http.Request) http.Response {
		http.Response{Status: status, Header: []http.Field{http.Field{Name: "retry-after", Value: "\(wait)"}}, Body: "{\"type\":\"error\",\"error\":{\"type\":\"some_error\",\"message\":\"no\"}}"}
	})
	let _ = if streamed { c.Stream(anthAsk("q"), func(d llm.Delta) fails llm.SinkFailed {}) } else { c.Generate(anthAsk("q")) } catch {
	case llm.SinkFailed:
		return false
	case f:
		let got llm.Failure = f
		let class = llm.SafetyOf(got)
		if status == 429 {
			return got == llm.RateLimited{After: Some[int]{Value: wait * 1000}}
		}
		if status == 503 || status == 529 {
			return got == llm.Overloaded
		}
		if status >= 500 || status == 408 {
			return class == llm.Unknown
		}
		if status >= 400 {
			return class == llm.Unsafe
		}
		return class == llm.Unknown
	}
	false
}

// broken is a Net whose every request fails with reason.
type anthBroken { reason string } implements http.Net

func Send(b anthBroken, r http.Request) http.Response fails http.RequestFailed { http.RequestFailed{Cause: http.Transport{Reason: b.reason}} }

func SendInto(b anthBroken, r http.Request, accept http.Accept, put func(part string) fails http.SinkFailed) http.Response fails http.RequestFailed | http.StatusRefused | http.SinkFailed {
	http.RequestFailed{Cause: http.Transport{Reason: b.reason}}
}

// said is every text a failure holds.
func anthSaid(f llm.Failure) string {
	match f {
	case llm.RateLimited, llm.Overloaded, llm.Unauthorized:
		""
	case llm.Refused as x:
		x.Reason
	case llm.Truncated as x:
		x.Text
	case llm.Transport as x:
		x.Reason
	case llm.InvalidRequest as x:
		x.Reason
	case llm.InvalidResponse as x:
		x.Reason
	case llm.UnsupportedSchema as x:
		x.Reason
	}
}

// FailuresHideTheKey: no failure holds the key, though the server's error
// message or the transport's reason quotes it.
func lawAnthropicFailuresHideTheKey(key string, code int) bool {
	let secret = "sk-ant-" + key
	let status = (code%200+200)%200 + 400
	let echo = anthFake(secret, func(r http.Request) http.Response {
		http.Response{Status: status, Header: []http.Field{}, Body: "{\"type\":\"error\",\"error\":{\"type\":\"authentication_error\",\"message\":" + anthQuote("bad key "+secret) + "}}"}
	})
	let failing = anthropic.Client{Net: anthBroken{reason: "dial: x-api-key " + secret}, Key: config.NewRedacted(secret), Model: "claude-test", MaxTokens: 64}
	let mut hidden = true
	for c in []anthropic.Client{echo, failing} {
		let _ = c.Generate(anthAsk("q")) catch {
		case f:
			let failure llm.Failure = f
			hidden = hidden && !strings.Contains(anthSaid(failure), secret)
			continue
		}
	}
	hidden
}

// RequestCarriesTheTranscript: the body the client sends holds the
// transcript in order, the roles alternating: the user's text, the
// model's text and calls (each call's id, name and arguments), the
// results as the user's tool_result blocks naming their calls' ids, then
// the user's next text.
func lawAnthropicRequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string, key string) bool {
	let first = anthShort(drawnFirst)
	let anthSaid = anthShort(drawnSaid)
	let next = anthShort(drawnNext)
	let names = anthTwo(drawn)
	let mut calls = []llm.Call{}
	let mut results = []llm.Message{}
	for i, n in names {
		calls = calls.Append(llm.Call{Id: "c\(i)", Name: n, Arguments: "{\"i\":\(i)}"})
		results = results.Append(llm.Result{CallId: "c\(i)", Text: n, Failed: i%2 == 1})
	}
	let transcript = []llm.Message{llm.User{Text: first}, llm.Assistant{Text: anthSaid, Calls: calls}}.Concat(results).Append(llm.User{Text: next})
	let r = llm.Request{System: "be brief", Messages: transcript, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let body = anthropic.Body(r, "claude-test", 64) catch {
	case _:
		return false
	}
	let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, body) catch {
	case _:
		return false
	}
	let ms = anthItems(anthMember(v, "messages"))
	if len(ms) != 3 || anthText(anthMember(ms[0], "role")) != "user" || anthText(anthMember(ms[1], "role")) != "assistant" || anthText(anthMember(ms[2], "role")) != "user" {
		return false
	}
	let said0 = anthItems(anthMember(ms[1], "content"))
	let back = anthItems(anthMember(ms[2], "content"))
	let lead = if anthSaid == "" { 0 } else { 1 }
	if len(said0) != lead+len(names) || len(back) != len(names)+1 || anthText(anthMember(anthItems(anthMember(ms[0], "content"))[0], "text")) != first {
		return false
	}
	if anthSaid != "" && anthText(anthMember(said0[0], "text")) != anthSaid {
		return false
	}
	for i, n in names {
		let use = said0[lead+i]
		let result = back[i]
		if anthText(anthMember(use, "type")) != "tool_use" || anthText(anthMember(use, "id")) != "c\(i)" || anthText(anthMember(use, "name")) != n || anthCount(anthMember(anthMember(use, "input"), "i")) != i {
			return false
		}
		if anthText(anthMember(result, "type")) != "tool_result" || anthText(anthMember(result, "tool_use_id")) != "c\(i)" || anthText(anthMember(result, "content")) != n || anthMember(result, "is_error") != (json.Boolean{Value: i%2 == 1}) {
			return false
		}
	}
	anthText(anthMember(back[len(names)], "text")) == next && anthText(anthMember(v, "system")) == "be brief"
}

// RequestIsPure: Body is a value of the request alone, and its text is
// one JSON object.
func lawAnthropicRequestIsPure(r llm.Request) bool {
	let a = anthropic.Body(r, "m", 8) catch {
	case _:
		return true
	}
	let b = anthropic.Body(r, "m", 8) catch {
	case _:
		return false
	}
	let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, a) catch {
	case _:
		return false
	}
	a == b && anthText(anthMember(v, "model")) == "m" && anthCount(anthMember(v, "max_tokens")) == 8
}

func anthQuote(s string) string { json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, s) }

func anthMember(v json.Value, key string) json.Value {
	match v {
	case json.Object as o:
		for m in o.Members {
			if m.Key == key {
				return m.Value
			}
		}
		json.Null
	case json.Null, json.Boolean, json.Num, json.Str, json.Array:
		json.Null
	}
}

func anthItems(v json.Value) []json.Value {
	match v {
	case json.Array as a:
		a.Items
	case json.Null, json.Boolean, json.Num, json.Str, json.Object:
		[]json.Value{}
	}
}

func anthText(v json.Value) string {
	match v {
	case json.Str as s:
		s.Value
	case json.Null, json.Boolean, json.Num, json.Array, json.Object:
		""
	}
}

func anthCount(v json.Value) int {
	match v {
	case json.Num as n:
		strconv.Atoi(json.Wire(n)) catch {
		case _:
			0
		}
	case json.Null, json.Boolean, json.Str, json.Array, json.Object:
		0
	}
}

test AnthropicChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) { assert lawAnthropicChunkingDoesNotMatter(drawnText, drawn, cuts) }

test AnthropicCutIsTruncated(drawnText string, at int) { assert lawAnthropicCutIsTruncated(drawnText, at) }

test AnthropicReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) { assert lawAnthropicReplyIsTheTurn(drawnText, drawn, reason, u, streamed) }

test AnthropicRequestCarriesTheKey(key string) { assert lawAnthropicRequestCarriesTheKey(key) }

test AnthropicStatusIsClassed(code int, after int, streamed bool) { assert lawAnthropicStatusIsClassed(code, after, streamed) }

test AnthropicFailuresHideTheKey(key string, code int) { assert lawAnthropicFailuresHideTheKey(key, code) }

test AnthropicRequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string, key string) { assert lawAnthropicRequestCarriesTheTranscript(drawnFirst, drawnSaid, drawn, drawnNext, key) }

test AnthropicRequestIsPure(r llm.Request) { assert lawAnthropicRequestIsPure(r) }
// --- end llm/anthropic ---

// --- llm/openai (restated from its laws by the lane's probe tool) ---

// fake is a client of key over server.
func oaiFake(key string, server own func(r http.Request) http.Response) openai.Client {
	openai.Client{Net: http.InMemory(server), Key: config.NewRedacted(key), Model: "gpt-test", MaxTokens: 64}
}

// ask is a request of one user message.
func oaiAsk(oaiText string) llm.Request {
	llm.Request{System: "", Messages: []llm.Message{llm.User{Text: oaiText}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
}

// reasons is finish_reason values, by the stop each means.
let oaiReasons = []string{"stop", "length", "tool_calls", "content_filter", "function_call", "other"}

// usageOf is the API's usage object that reports u: the prompt's tokens
// count the cached ones.
func oaiUsageOf(u llm.Usage) string {
	"{\"prompt_tokens\":\(u.Input + u.CacheRead),\"completion_tokens\":\(u.Output),\"total_tokens\":\(u.Input + u.CacheRead + u.Output),\"prompt_tokens_details\":{\"cached_tokens\":\(u.CacheRead)}}"
}

// completion is the body of a completion that says text, calls each tool
// of names (id "call_" + name, arguments {"n": i}), finishes for reason
// and used u.
func oaiCompletion(oaiText string, names []string, reason string, u llm.Usage) string {
	let mut calls = []string{}
	for i, n in names {
		calls = calls.Append("{\"id\":" + oaiQuote("call_"+n) + ",\"type\":\"function\",\"function\":{\"name\":" + oaiQuote(n) + ",\"arguments\":" + oaiQuote("{\"n\":\(i)}") + "}}")
	}
	let content = if oaiText == "" { "null" } else { oaiQuote(oaiText) }
	let tools = if len(names) == 0 { "" } else { ",\"tool_calls\":[" + strings.Join(calls, ",") + "]" }
	"{\"id\":\"chatcmpl-1\",\"object\":\"chat.completion\",\"model\":\"gpt-test\",\"choices\":[{\"index\":0,\"message\":{\"role\":\"assistant\",\"content\":" + content + ",\"refusal\":null" + tools + "},\"finish_reason\":" + oaiQuote(reason) + "}],\"usage\":" + oaiUsageOf(u) + "}"
}

// chunk is one event of a stream: a chunk whose first choice's delta is
// delta and whose finish_reason is reason (null when "").
func oaiChunk(delta string, reason string) string {
	oaiData("{\"id\":\"chatcmpl-1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-test\",\"choices\":[{\"index\":0,\"delta\":" + delta + ",\"finish_reason\":" + (if reason == "" { "null" } else { oaiQuote(reason) }) + "}]}")
}

// data is one data-only event.
func oaiData(d string) string { "data: " + d + "\n\n" }

// events is the event stream of the completion completion(text, names,
// reason, u) is: the role, the text, each call's start, then the calls'
// arguments interleaved by index (the last call's first part first), the
// finish, the usage chunk with no choice, and [DONE].
func oaiEvents(oaiText string, names []string, reason string, u llm.Usage) string {
	let mut out = []string{oaiChunk("{\"role\":\"assistant\",\"content\":\"\"}", "")}
	if oaiText != "" {
		out = out.Append(oaiChunk("{\"content\":"+oaiQuote(oaiText)+"}", ""))
	}
	for i, n in names {
		out = out.Append(oaiChunk("{\"tool_calls\":[{\"index\":\(i),\"id\":"+oaiQuote("call_"+n)+",\"type\":\"function\",\"function\":{\"name\":"+oaiQuote(n)+",\"arguments\":\"\"}}]}", ""))
	}
	let mut k = len(names) - 1
	for _ in names {
		out = out.Append(oaiChunk("{\"tool_calls\":[{\"index\":\(k),\"function\":{\"arguments\":\"{\\\"n\\\":\"}}]}", ""))
		k = k - 1
	}
	for i, _ in names {
		out = out.Append(oaiChunk("{\"tool_calls\":[{\"index\":\(i),\"function\":{\"arguments\":\"\(i)}\"}}]}", ""))
	}
	out = out.Append(oaiChunk("{}", reason))
	out = out.Append(oaiData("{\"id\":\"chatcmpl-1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-test\",\"choices\":[],\"usage\":" + oaiUsageOf(u) + "}"))
	out = out.Append(oaiData(openai.Terminal))
	strings.Join(out, "")
}

// streams is whether r asks for the event stream.
func oaiStreams(r http.Request) bool {
	match r.Body {
	case http.Buffered as b:
		strings.Contains(b.Text, "\"stream\":true")
	case http.BodyTooLarge, http.BodyReadFailed:
		false
	}
}

// answer is the API's 200 answer to r of that completion: events when r
// streams, else the completion.
func oaiAnswer(r http.Request, oaiText string, names []string, reason string, u llm.Usage) http.Response {
	if oaiStreams(r) {
		return http.Response{Status: 200, Header: []http.Field{http.Field{Name: "content-type", Value: "text/event-stream"}}, Body: oaiEvents(oaiText, names, reason, u)}
	}
	oaiOk(oaiCompletion(oaiText, names, reason, u))
}

// parts is a Net that answers status and body, in the parts the cuts
// make (each cut taken modulo the body's length plus one; a cut at or
// before the last one makes no part).
type oaiParts { status int, body string, cuts []int } implements http.Net

func Send(p oaiParts, r http.Request) http.Response fails http.RequestFailed { http.Response{Status: p.status, Header: []http.Field{}, Body: p.body} }

func SendInto(p oaiParts, r http.Request, accept http.Accept, put func(part string) fails http.SinkFailed) http.Response fails http.RequestFailed | http.StatusRefused | http.SinkFailed {
	let n = len(p.body) + 1
	let mut at = 0
	for c in p.cuts {
		let k = (c%n + n) % n
		if k > at {
			try put(p.body[at:k])
			at = k
		}
	}
	if at < len(p.body) {
		try put(p.body[at:len(p.body)])
	}
	http.Response{Status: p.status, Header: []http.Field{}, Body: ""}
}

// over is the client of a Net that answers by p.
func oaiOver(p oaiParts) openai.Client { openai.Client{Net: p, Key: config.NewRedacted("k"), Model: "gpt-test", MaxTokens: 64} }

// ChunkingDoesNotMatter: the parts the event stream comes in change
// neither the deltas Stream gives nor its turn.
func lawOpenaiChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) bool {
	let body = oaiEvents(oaiShort(drawnText), oaiTwo(drawn), "tool_calls", llm.Usage{Input: 3, Output: 5, CacheRead: 1, CacheWrite: 0})
	let mut whole = []llm.Delta{}
	let mut cut = []llm.Delta{}
	let a = oaiOver(oaiParts{status: 200, body: body, cuts: []int{}}).Stream(oaiAsk("q"), func(d llm.Delta) fails llm.SinkFailed { whole = whole.Append(d) }) catch {
	case llm.InvalidResponse:
		return true
	case _:
		return false
	}
	let b = oaiOver(oaiParts{status: 200, body: body, cuts: cuts}).Stream(oaiAsk("q"), func(d llm.Delta) fails llm.SinkFailed { cut = cut.Append(d) }) catch {
	case _:
		return false
	}
	a == b && whole == cut
}

// CutIsTruncated: a stream that ends before the [DONE] event ends fails
// Truncated, holding a prefix of the text the completion says, and all of
// it once the call's chunk came.
func lawOpenaiCutIsTruncated(drawnText string, at int) bool {
	let oaiText = oaiShort(drawnText)
	let body = oaiEvents(oaiText, []string{"f"}, "tool_calls", llm.Usage{Input: 1, Output: 1, CacheRead: 0, CacheWrite: 0})
	let k = (at%len(body) + len(body)) % len(body)
	let head = body[0:k]
	let _ = oaiOver(oaiParts{status: 200, body: head, cuts: []int{}}).Stream(oaiAsk("q"), func(d llm.Delta) fails llm.SinkFailed {}) catch {
	case llm.Truncated as t:
		return strings.HasPrefix(oaiText, t.Text) && (!strings.Contains(head, "\"tool_calls\"") || t.Text == oaiText)
	case _:
		return false
	}
	false
}

// two is the first two of names, each short: the laws decode JSON in the
// check-time evaluator, and more stays within no step budget (two calls
// still show their order, their interleaving and a repeated id).
func oaiTwo(names []string) []string {
	let mut out = []string{}
	for n in names {
		if len(out) < 2 {
			out = out.Append(oaiShort(n))
		}
	}
	out
}

// short is the first eight bytes of s, or "" when they cut a character.
func oaiShort(s string) string {
	let t = s[0:if len(s) > 8 { 8 } else { len(s) }]
	if utf8.ValidString(t) { t } else { "" }
}

// ok is a 200 response with body.
func oaiOk(body string) http.Response { http.Response{Status: 200, Header: []http.Field{http.Field{Name: "content-type", Value: "application/json"}}, Body: body} }

// ReplyIsTheTurn: a completion the API sends is the turn Generate gives:
// its text, its calls in index order with their arguments, the stop its
// finish_reason means and its usage (the cached tokens apart from the
// prompt's); Stream gives deltas whose Fold is that turn, though the
// calls' argument chunks interleave and [DONE] ends the stream. A
// completion that gives two calls one id fails InvalidResponse, by both.
// Each case asks by one operation, the drawn one.
func lawOpenaiReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) bool {
	let oaiText = oaiShort(drawnText)
	let names = oaiTwo(drawn)
	let why = oaiReasons[(reason%len(oaiReasons)+len(oaiReasons))%len(oaiReasons)]
	let c = oaiFake("k", func(r http.Request) http.Response { oaiAnswer(r, oaiText, names, why, u) })
	let mut want = []llm.Call{}
	let mut twice = false
	for i, n in names {
		for w in want {
			twice = twice || w.Id == "call_"+n
		}
		want = want.Append(llm.Call{Id: "call_" + n, Name: n, Arguments: "{\"n\":\(i)}"})
	}
	let stop llm.Stop = if why == "length" { llm.Length } else { if why == "tool_calls" || why == "function_call" { llm.ToolUse } else { if why == "content_filter" { llm.Blocked } else { llm.Ended } } }
	let mut ds = []llm.Delta{}
	let put = func(d llm.Delta) fails llm.SinkFailed { ds = ds.Append(d) }
	let g = if streamed { c.Stream(oaiAsk("q"), put) } else { c.Generate(oaiAsk("q")) } catch {
	case llm.InvalidResponse:
		return twice
	case _:
		return false
	}
	let folded = llm.Fold(ds)
	!twice && g == llm.Turn{Text: oaiText, Calls: want, Stop: stop, Usage: llm.Usage{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: 0}} && (!streamed || folded.Text == oaiText && folded.Calls == want && len(folded.Open) == 0)
}

// RequestCarriesTheKey: the client posts Body to Path with the key as the
// bearer token.
func lawOpenaiRequestCarriesTheKey(key string) bool {
	let r = oaiAsk("q")
	let got = sync.NewRef(http.Request{Method: "", Path: "", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}})
	let c = oaiFake(key, func(q http.Request) http.Response {
		got.Set(q)
		oaiOk(oaiCompletion("done", []string{}, "stop", llm.Usage{Input: 0, Output: 0, CacheRead: 0, CacheWrite: 0}))
	})
	let _ = c.Generate(r) catch {
	case _:
		return false
	}
	let q = got.Get()
	let body = openai.Body(r, "gpt-test", 64) catch {
	case _:
		return false
	}
	q.Body == http.Buffered{Text: body} && q.Path == openai.Path && q.Method == "POST" && http.Header(q.Header, "authorization") == Some[string]{Value: "Bearer " + key}
}

// listed is the statuses OpenAI's error codes name, and others of their
// classes.
let oaiListed = []int{429, 503, 500, 502, 408, 400, 401, 403, 404, 409, 422, 201, 302}

// drawnStatus is 429 for a quarter of the codes (its headers and codes
// vary most), one of listed for another quarter, else any status from 100
// to 599 but 200.
func oaiDrawnStatus(code int) int {
	let c = (code%10000 + 10000) % 10000
	if c%4 == 0 {
		return 429
	}
	if c%2 == 0 {
		return oaiListed[(c/2)%len(oaiListed)]
	}
	let s = (c/2)%500 + 100
	if s == 200 { 201 } else { s }
}

// StatusIsClassed: a refused request fails by its status's class: 429
// RateLimited (Safe) with its wait in milliseconds (retry-after-ms, or
// retry-after's seconds), unless its code is insufficient_quota
// (Unauthorized); 503 Overloaded (Safe); 408 and another 5xx Unknown;
// another 4xx Unsafe; and any other status a reply the client cannot
// read (Unknown). Stream's failures are Generate's: its sink takes every
// status, so a 429 keeps its headers (gent gap 12).
func lawOpenaiStatusIsClassed(code int, after int, streamed bool, quota bool) bool {
	let status = oaiDrawnStatus(code)
	let wait = (after%1000 + 1000) % 1000
	let inMs = wait%2 == 0
	let header = if inMs { http.Field{Name: "retry-after-ms", Value: "\(wait)"} } else { http.Field{Name: "retry-after", Value: "\(wait)"} }
	let kind = if quota { "insufficient_quota" } else { "rate_limit_exceeded" }
	let c = oaiFake("k", func(r http.Request) http.Response {
		http.Response{Status: status, Header: []http.Field{header}, Body: "{\"error\":{\"message\":\"no\",\"type\":\"some_error\",\"param\":null,\"code\":" + oaiQuote(kind) + "}}"}
	})
	let _ = if streamed { c.Stream(oaiAsk("q"), func(d llm.Delta) fails llm.SinkFailed {}) } else { c.Generate(oaiAsk("q")) } catch {
	case llm.SinkFailed:
		return false
	case f:
		let got llm.Failure = f
		let class = llm.SafetyOf(got)
		if status == 429 {
			return got == if quota { llm.Unauthorized } else { llm.RateLimited{After: Some[int]{Value: if inMs { wait } else { wait * 1000 }}} }
		}
		if status == 503 {
			return got == llm.Overloaded
		}
		if status >= 500 || status == 408 {
			return class == llm.Unknown
		}
		if status >= 400 {
			return class == llm.Unsafe
		}
		return class == llm.Unknown
	}
	false
}

// broken is a Net whose every request fails with reason.
type oaiBroken { reason string } implements http.Net

func Send(b oaiBroken, r http.Request) http.Response fails http.RequestFailed { http.RequestFailed{Cause: http.Transport{Reason: b.reason}} }

func SendInto(b oaiBroken, r http.Request, accept http.Accept, put func(part string) fails http.SinkFailed) http.Response fails http.RequestFailed | http.StatusRefused | http.SinkFailed {
	http.RequestFailed{Cause: http.Transport{Reason: b.reason}}
}

// said is every text a failure holds.
func oaiSaid(f llm.Failure) string {
	match f {
	case llm.RateLimited, llm.Overloaded, llm.Unauthorized:
		""
	case llm.Refused as x:
		x.Reason
	case llm.Truncated as x:
		x.Text
	case llm.Transport as x:
		x.Reason
	case llm.InvalidRequest as x:
		x.Reason
	case llm.InvalidResponse as x:
		x.Reason
	case llm.UnsupportedSchema as x:
		x.Reason
	}
}

// FailuresHideTheKey: no failure holds the key, though the server's error
// message or the transport's reason quotes it.
func lawOpenaiFailuresHideTheKey(key string, code int) bool {
	let secret = "sk-" + key
	let status = (code%200+200)%200 + 400
	let echo = oaiFake(secret, func(r http.Request) http.Response {
		http.Response{Status: status, Header: []http.Field{}, Body: "{\"error\":{\"message\":" + oaiQuote("Incorrect API key provided: "+secret) + ",\"type\":\"invalid_request_error\",\"param\":null,\"code\":\"invalid_api_key\"}}"}
	})
	let failing = openai.Client{Net: oaiBroken{reason: "dial: authorization Bearer " + secret}, Key: config.NewRedacted(secret), Model: "gpt-test", MaxTokens: 64}
	let mut hidden = true
	for c in []openai.Client{echo, failing} {
		let _ = c.Generate(oaiAsk("q")) catch {
		case f:
			let failure llm.Failure = f
			hidden = hidden && !strings.Contains(oaiSaid(failure), secret)
			continue
		}
	}
	hidden
}

// RequestCarriesTheTranscript: the body the client sends holds the system
// text, then the transcript in order: the user's text, the model's text
// (null when it said none) and calls (each call's id, name, and its
// arguments as a JSON string), each result as a tool message naming its
// call's id, then the user's next text.
func lawOpenaiRequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string) bool {
	let first = oaiShort(drawnFirst)
	let oaiSaid = oaiShort(drawnSaid)
	let next = oaiShort(drawnNext)
	let names = oaiTwo(drawn)
	let mut calls = []llm.Call{}
	let mut results = []llm.Message{}
	for i, n in names {
		calls = calls.Append(llm.Call{Id: "c\(i)", Name: n, Arguments: "{\"i\":\(i)}"})
		results = results.Append(llm.Result{CallId: "c\(i)", Text: n, Failed: i%2 == 1})
	}
	let transcript = []llm.Message{llm.User{Text: first}, llm.Assistant{Text: oaiSaid, Calls: calls}}.Concat(results).Append(llm.User{Text: next})
	let r = llm.Request{System: "be brief", Messages: transcript, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0}
	let body = openai.Body(r, "gpt-test", 64) catch {
	case _:
		return false
	}
	let c = json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}
	let v = json.Decode(c, body) catch {
	case _:
		return false
	}
	let ms = oaiItems(oaiMember(v, "messages"))
	if len(ms) != 4+len(names) || oaiText(oaiMember(ms[0], "role")) != "system" || oaiText(oaiMember(ms[0], "content")) != "be brief" || oaiText(oaiMember(ms[1], "role")) != "user" || oaiText(oaiMember(ms[1], "content")) != first || oaiText(oaiMember(ms[2], "role")) != "assistant" {
		return false
	}
	if oaiMember(ms[2], "content") != (if oaiSaid == "" { json.Null } else { json.Str{Value: oaiSaid} }) {
		return false
	}
	let uses = oaiItems(oaiMember(ms[2], "tool_calls"))
	if len(uses) != len(names) {
		return false
	}
	for i, n in names {
		let f = oaiMember(uses[i], "function")
		let args = json.Decode(c, oaiText(oaiMember(f, "arguments"))) catch {
		case _:
			return false
		}
		if oaiText(oaiMember(uses[i], "id")) != "c\(i)" || oaiText(oaiMember(f, "name")) != n || oaiCount(oaiMember(args, "i")) != i {
			return false
		}
		let back = ms[3+i]
		if oaiText(oaiMember(back, "role")) != "tool" || oaiText(oaiMember(back, "tool_call_id")) != "c\(i)" || oaiText(oaiMember(back, "content")) != n {
			return false
		}
	}
	let last = ms[3+len(names)]
	oaiText(oaiMember(last, "role")) == "user" && oaiText(oaiMember(last, "content")) == next
}

// RequestIsPure: Body is a value of the request alone, and its text is
// one JSON object naming the model and the bound.
func lawOpenaiRequestIsPure(r llm.Request) bool {
	let a = openai.Body(r, "m", 8) catch {
	case _:
		return true
	}
	let b = openai.Body(r, "m", 8) catch {
	case _:
		return false
	}
	let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, a) catch {
	case _:
		return false
	}
	a == b && oaiText(oaiMember(v, "model")) == "m" && oaiCount(oaiMember(v, "max_completion_tokens")) == 8
}

// FormatCarriesTheSchema: a JSON reply format sends its schema as a
// strict json_schema response_format; prose sends none.
func lawOpenaiFormatCarriesTheSchema(fields []string, asJSON bool) bool {
	let mut props = []string{}
	for f in oaiTwo(fields) {
		props = props.Append(oaiQuote(f) + ":{\"type\":\"string\"}")
	}
	let schema = "{\"type\":\"object\",\"properties\":{" + strings.Join(props, ",") + "}}"
	let format llm.ResponseFormat = if asJSON { llm.JSON{Schema: schema} } else { llm.Prose }
	let r = llm.Request{System: "", Messages: []llm.Message{llm.User{Text: "q"}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: format, MaxTokens: 0}
	let c = json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}
	let body = openai.Body(r, "m", 8) catch {
	case _:
		return false
	}
	let v = json.Decode(c, body) catch {
	case _:
		return false
	}
	let rf = oaiMember(v, "response_format")
	if !asJSON {
		return rf == json.Null
	}
	let want = json.Decode(c, schema) catch {
	case _:
		return true
	}
	let js = oaiMember(rf, "json_schema")
	oaiText(oaiMember(rf, "type")) == "json_schema" && oaiMember(js, "schema") == want && oaiMember(js, "strict") == (json.Boolean{Value: true})
}

func oaiQuote(s string) string { json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, s) }

func oaiMember(v json.Value, key string) json.Value {
	match v {
	case json.Object as o:
		for m in o.Members {
			if m.Key == key {
				return m.Value
			}
		}
		json.Null
	case json.Null, json.Boolean, json.Num, json.Str, json.Array:
		json.Null
	}
}

func oaiItems(v json.Value) []json.Value {
	match v {
	case json.Array as a:
		a.Items
	case json.Null, json.Boolean, json.Num, json.Str, json.Object:
		[]json.Value{}
	}
}

func oaiText(v json.Value) string {
	match v {
	case json.Str as s:
		s.Value
	case json.Null, json.Boolean, json.Num, json.Array, json.Object:
		""
	}
}

func oaiCount(v json.Value) int {
	match v {
	case json.Num as n:
		strconv.Atoi(json.Wire(n)) catch {
		case _:
			0
		}
	case json.Null, json.Boolean, json.Str, json.Array, json.Object:
		0
	}
}

test OpenaiChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) { assert lawOpenaiChunkingDoesNotMatter(drawnText, drawn, cuts) }

test OpenaiCutIsTruncated(drawnText string, at int) { assert lawOpenaiCutIsTruncated(drawnText, at) }

test OpenaiReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) { assert lawOpenaiReplyIsTheTurn(drawnText, drawn, reason, u, streamed) }

test OpenaiRequestCarriesTheKey(key string) { assert lawOpenaiRequestCarriesTheKey(key) }

test OpenaiStatusIsClassed(code int, after int, streamed bool, quota bool) { assert lawOpenaiStatusIsClassed(code, after, streamed, quota) }

test OpenaiFailuresHideTheKey(key string, code int) { assert lawOpenaiFailuresHideTheKey(key, code) }

test OpenaiRequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string) { assert lawOpenaiRequestCarriesTheTranscript(drawnFirst, drawnSaid, drawn, drawnNext) }

test OpenaiRequestIsPure(r llm.Request) { assert lawOpenaiRequestIsPure(r) }

test OpenaiFormatCarriesTheSchema(fields []string, asJSON bool) { assert lawOpenaiFormatCarriesTheSchema(fields, asJSON) }
// --- end llm/openai ---
`

// stdLLMLawStatements is the statement of each llm law, as the ledger
// writes it.
var stdLLMLawStatements = map[string]string{
	"llm Model.StreamFoldsToGenerate":           `StreamFoldsToGenerate(r Request) { foldsToGenerate(r) && foldsToGenerate(first(r)) }`,
	"llm Model.StreamReturnsItsFold":            `StreamReturnsItsFold(r Request) { returnsItsFold(r) && returnsItsFold(first(r)) }`,
	"llm Model.TruncatedIsNotATurn":             `TruncatedIsNotATurn(r Request) { notATurn(r) && notATurn(first(r)) }`,
	"llm Model.CallsAreWhole":                   `CallsAreWhole(r Request) { whole(r) && whole(first(r)) }`,
	"llm FoldIsChunkFree":                       `FoldIsChunkFree(text string, cutsA []int, cutsB []int) { let a = pieces(text, cutsA) let b = pieces(text, cutsB) Fold(chunked(a)) == Fold(chunked(b)) && Fold(chunked(a)).Text == text && Fold(chunked(a)).Calls[0].Arguments == text }`,
	"llm FoldKeepsCallsApart":                   `FoldKeepsCallsApart(a string, b string, cuts []int) { let pa = pieces(a, cuts) let pb = pieces(b, cuts) let mut ds = []Delta{CallStart{Index: 7, Id: "a", Name: "x"}, CallStart{Index: 3, Id: "b", Name: "y"}} let n = if len(pa) > len(pb) { len(pa) } else { len(pb) } for i in 0..n { if i < len(pb) { ds = ds.Append(CallArgs{Index: 3, Text: pb[i]}) } if i < len(pa) { ds = ds.Append(CallArgs{Index: 7, Text: pa[i]}) } } let d = Fold(ds.Append(CallEnd{Index: 3}).Append(CallEnd{Index: 7})) d.Calls == []Call{Call{Id: "a", Name: "x", Arguments: a}, Call{Id: "b", Name: "y", Arguments: b}} && len(d.Open) == 0 }`,
	"llm RequestFaultsAreUnsafe":                `RequestFaultsAreUnsafe(f Failure) { match f { case Unauthorized, Refused, InvalidRequest, UnsupportedSchema: SafetyOf(f) == Unsafe case RateLimited, Overloaded: SafetyOf(f) == Safe case Transport, Truncated, InvalidResponse: SafetyOf(f) == Unknown } }`,
	"llm AnsweredCallsAreValid":                 `AnsweredCallsAreValid(text string, names []string) { let mut calls = []Call{} let mut results = []Message{} for i, n in names { calls = calls.Append(Call{Id: "call-\(i)", Name: n, Arguments: "{}"}) results = results.Append(Result{CallId: "call-\(i)", Text: n, Failed: false}) } let asked = []Message{User{Text: text}, Assistant{Text: text, Calls: calls}} if !Valid(asked.Concat(results).Append(User{Text: text})) { return false } if len(names) == 0 { return true } let early = []Message{User{Text: text}, results[0], Assistant{Text: text, Calls: calls}}.Concat(results[1:]) let missing = asked.Concat(results[1:]) let twice = asked.Concat(results).Append(results[0]) !Valid(early) && !Valid(missing) && !Valid(twice) }`,
	"llm/memory CutIsTruncated":                 `CutIsTruncated(first []string, tools []string) { let s = NewScripted(first, tools, true, []Reply{}) let r = llm.Request{System: "", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let want = llm.Truncated{Text: strings.Join(first, "")} let _ = s.Generate(r) catch { case llm.Truncated as t: let _ = s.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch { case llm.Truncated as u: return t == want && u == want case _: return false } return false case _: return false } false }`,
	"llm/memory RetryFollowsSafety":             `RetryFollowsSafety(fs []llm.Failure, n int) { let budget = (n%8 + 8) % 8 let mut replies = []Reply{} for f in fs { replies = replies.Append(Breaks{Deltas: []llm.Delta{}, Failure: f}) } let s = NewSequence(replies.Append(ok("done", none()))) let c = testing.NewVirtualClock(0) let mut stop = len(fs) for i, f in fs { if i < stop && (llm.SafetyOf(f) == llm.Unsafe || i == budget) { stop = i } } let t = llm.Retry{Inner: s, Schedule: schedule.Recurs(budget), Clock: c, Sleep: c}.Generate(plain("q")) catch { case f: let got llm.Failure = f return stop < len(fs) && got == bare(fs[stop]) && Asks(s) == stop+1 } stop == len(fs) && t.Text == "done" && Asks(s) == len(fs)+1 }`,
	"llm/memory RetryHonoursAfter":              `RetryHonoursAfter(ms int) { let wait = (ms%100000 + 100000) % 100000 let c = testing.NewVirtualClock(0) let s = NewSequence([]Reply{Fails{Failure: llm.RateLimited{After: Some[int]{Value: wait}}}, ok("done", none())}) let start = c.Now() let t = llm.Retry{Inner: s, Schedule: schedule.Spaced(1ms), Clock: c, Sleep: c}.Generate(plain("q")) catch { case _: return false } let waited = c.Now().Sub(start) t.Text == "done" && waited >= duration(int64(wait)*1000000) && (wait > 0 || waited == 1ms) }`,
	"llm/memory NoReplayAfterFirstDelta":        `NoReplayAfterFirstDelta(text string, f llm.Failure) { let r = plain("q") let failing = []Reply{Breaks{Deltas: []llm.Delta{llm.Text{Text: text}}, Failure: f}, ok("again", none())} let s = NewSequence(failing) let c = testing.NewVirtualClock(0) let _ = llm.Retry{Inner: s, Schedule: schedule.Recurs(4), Clock: c, Sleep: c}.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch { case llm.SinkFailed: return false case _: let a = NewSequence(failing) let b = NewSequence([]Reply{ok("other", none())}) let _ = llm.Fallback{Members: []llm.Model{a, b}}.Stream(r, func(d llm.Delta) fails llm.SinkFailed {}) catch { case llm.SinkFailed: return false case _: return Asks(s) == 1 && Asks(a) == 1 && Asks(b) == 0 } return false } false }`,
	"llm/memory FallbackIsFirstSuccess":         `FallbackIsFirstSuccess(fs []llm.Failure, succeeds bool) { let mut members = []llm.Model{} let mut seqs = []Sequence{} for f in fs { let s = NewSequence([]Reply{Breaks{Deltas: []llm.Delta{}, Failure: f}}) seqs = seqs.Append(s) members = members.Append(s) } let last = NewSequence([]Reply{ok("last", none())}) if succeeds { members = members.Append(last) } let t = llm.Fallback{Members: members}.Generate(plain("q")) catch { case f: let got llm.Failure = f let want llm.Failure = if len(fs) == 0 { llm.InvalidRequest{Reason: "a fallback with no member"} } else { bare(fs[len(fs)-1]) } return !succeeds && got == want && askedOnce(seqs) } succeeds && t.Text == "last" && askedOnce(seqs) && Asks(last) == 1 }`,
	"llm/memory UsageAdds":                      `UsageAdds(us []llm.Usage, f llm.Failure) { meter(us, f, false).Summed && meter(us, f, true).Summed }`,
	"llm/memory MeteredIsTransparent":           `MeteredIsTransparent(us []llm.Usage, f llm.Failure) { meter(us, f, false).Transparent && meter(us, f, true).Transparent }`,
	"llm/recorded ReplayIsTheRecording":         `ReplayIsTheRecording(replies []memory.Reply, drawn []int, recordBy []bool, replayBy []bool) { let picks = four(drawn) let rec = NewRecord(memory.NewSequence(replies)) let alone = memory.NewSequence(replies) let mut got = []seen{} for k, p in picks { let want = asked(alone, request(p), true) if asked(rec, request(p), !flag(recordBy, k)) != shown(want, !flag(recordBy, k)) { return false } got = got.Append(want) } let replay = NewReplay(Exchanges(rec)) let mut i = 0 for want in 0..3 { for k, p in picks { if (p%3+3)%3 != want { continue } let stream = !flag(replayBy, i) i = i + 1 if asked(replay, request(p), stream) != shown(got[k], stream) { return false } } } true }`,
	"llm/recorded FileIsTheRecording":           `FileIsTheRecording(x Exchange) { let y = Exchange{Digest: "d", Deltas: []llm.Delta{}, End: Failed{Failure: llm.Overloaded}} let back = Read(Write([]Exchange{x, y})) catch { case _: return false } back == []Exchange{x, y} }`,
	"llm/recorded DigestIsTheRequest":           `DigestIsTheRequest(a llm.Request, c llm.Request, part int) { let b = spliced(a, c, part) (Digest(a) == Digest(b)) == (a == b) }`,
	"llm/recorded UnknownRequestDiverges":       `UnknownRequestDiverges(replies []memory.Reply, drawn []int) { let picks = four(drawn) let rec = NewRecord(memory.NewSequence(replies)) for p in picks { let _ = asked(rec, request(p), true) } let replay = NewReplay(Exchanges(rec)) let never = llm.Request{System: "never", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let mut asks = []llm.Request{never} for p in picks { asks = asks.Append(request(p)) } if len(picks) > 0 { asks = asks.Append(request(picks[0])) } for k, r in asks { let s = asked(replay, r, true) let last = k == len(asks)-1 && len(picks) > 0 let diverges = s.End == Failed{Failure: llm.InvalidRequest{Reason: Diverged(Digest(r))}} if (k == 0 || last) != diverges { return false } } true }`,
	"llm/recorded RecordingHoldsNoKey":          `RecordingHoldsNoKey(key string, replies []memory.Reply) { let secret = "sk-ant-" + key let r = llm.Request{System: secret, Messages: []llm.Message{llm.User{Text: secret}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let rec = NewRecord(memory.NewSequence(replies)) let _ = asked(rec, r, true) let bare = NewRecord(memory.NewSequence(replies)) let plain = llm.Request{System: "", Messages: []llm.Message{}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let _ = asked(bare, plain, true) strings.Contains(Lines(bare), secret) || !strings.Contains(Lines(rec), secret) }`,
	"llm/anthropic ChunkingDoesNotMatter":       `ChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) { let body = events(short(drawnText), two(drawn), "tool_use", llm.Usage{Input: 3, Output: 5, CacheRead: 0, CacheWrite: 1}) let mut whole = []llm.Delta{} let mut cut = []llm.Delta{} let a = over(parts{status: 200, body: body, cuts: []int{}}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed { whole = whole.Append(d) }) catch { case llm.InvalidResponse: return true case _: return false } let b = over(parts{status: 200, body: body, cuts: cuts}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed { cut = cut.Append(d) }) catch { case _: return false } a == b && whole == cut }`,
	"llm/anthropic CutIsTruncated":              `CutIsTruncated(drawnText string, at int) { let text = short(drawnText) let body = events(text, []string{"f"}, "tool_use", llm.Usage{Input: 1, Output: 1, CacheRead: 0, CacheWrite: 0}) let k = (at%len(body) + len(body)) % len(body) let head = strings.Slice(body, 0, k) let _ = over(parts{status: 200, body: head, cuts: []int{}}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed {}) catch { case llm.Truncated as t: return strings.HasPrefix(text, t.Text) && (!strings.Contains(head, "\"index\":1") || t.Text == text) case _: return false } false }`,
	"llm/anthropic ReplyIsTheTurn":              `ReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) { let text = short(drawnText) let names = two(drawn) let why = reasons[(reason%len(reasons)+len(reasons))%len(reasons)] let c = fake("k", func(r http.Request) http.Response { answer(r, text, names, why, u) }) let mut want = []llm.Call{} let mut twice = false for i, n in names { for w in want { twice = twice || w.Id == "toolu_"+n } want = want.Append(llm.Call{Id: "toolu_" + n, Name: n, Arguments: "{\"n\":\(i)}"}) } let stop llm.Stop = if why == "max_tokens" { llm.Length } else { if why == "tool_use" { llm.ToolUse } else { if why == "refusal" { llm.Blocked } else { llm.Ended } } } let mut ds = []llm.Delta{} let put = func(d llm.Delta) fails llm.SinkFailed { ds = ds.Append(d) } let g = if streamed { c.Stream(ask("q"), put) } else { c.Generate(ask("q")) } catch { case llm.InvalidResponse: return twice case _: return false } let folded = llm.Fold(ds) !twice && g == llm.Turn{Text: text, Calls: want, Stop: stop, Usage: u} && (!streamed || folded.Text == text && folded.Calls == want && len(folded.Open) == 0) }`,
	"llm/anthropic RequestCarriesTheKey":        `RequestCarriesTheKey(key string) { let r = ask("q") let got = sync.NewRef(http.Request{Method: "", Path: "", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}}) let c = fake(key, func(q http.Request) http.Response { got.Set(q) ok(message("done", []string{}, "end_turn", llm.Usage{Input: 0, Output: 0, CacheRead: 0, CacheWrite: 0})) }) let _ = c.Generate(r) catch { case _: return false } let q = got.Get() let body = Body(r, "claude-test", 64) catch { case _: return false } q.Body == http.Buffered{Text: body} && q.Path == Path && q.Method == "POST" && http.Header(q.Header, "x-api-key") == Some[string]{Value: key} && http.Header(q.Header, "anthropic-version") == Some[string]{Value: Version} }`,
	"llm/anthropic StatusIsClassed":             `StatusIsClassed(code int, after int, streamed bool) { let status = drawnStatus(code) let wait = (after%1000 + 1000) % 1000 if status == 200 { return true } let c = fake("k", func(r http.Request) http.Response { http.Response{Status: status, Header: []http.Field{http.Field{Name: "retry-after", Value: "\(wait)"}}, Body: "{\"type\":\"error\",\"error\":{\"type\":\"some_error\",\"message\":\"no\"}}"} }) let _ = if streamed { c.Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed {}) } else { c.Generate(ask("q")) } catch { case llm.SinkFailed: return false case f: let got llm.Failure = f let class = llm.SafetyOf(got) if status == 429 { return got == llm.RateLimited{After: Some[int]{Value: wait * 1000}} } if status == 503 || status == 529 { return got == llm.Overloaded } if status >= 500 || status == 408 { return class == llm.Unknown } if status >= 400 { return class == llm.Unsafe } return class == llm.Unknown } false }`,
	"llm/anthropic FailuresHideTheKey":          `FailuresHideTheKey(key string, code int) { let secret = "sk-ant-" + key let status = (code%200+200)%200 + 400 let echo = fake(secret, func(r http.Request) http.Response { http.Response{Status: status, Header: []http.Field{}, Body: "{\"type\":\"error\",\"error\":{\"type\":\"authentication_error\",\"message\":" + quote("bad key "+secret) + "}}"} }) let failing = Client{Net: broken{reason: "dial: x-api-key " + secret}, Key: config.NewRedacted(secret), Model: "claude-test", MaxTokens: 64} let mut hidden = true for c in []Client{echo, failing} { let _ = c.Generate(ask("q")) catch { case f: let failure llm.Failure = f hidden = hidden && !strings.Contains(said(failure), secret) continue } } hidden }`,
	"llm/anthropic RequestCarriesTheTranscript": `RequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string, key string) { let first = short(drawnFirst) let said = short(drawnSaid) let next = short(drawnNext) let names = two(drawn) let mut calls = []llm.Call{} let mut results = []llm.Message{} for i, n in names { calls = calls.Append(llm.Call{Id: "c\(i)", Name: n, Arguments: "{\"i\":\(i)}"}) results = results.Append(llm.Result{CallId: "c\(i)", Text: n, Failed: i%2 == 1}) } let transcript = []llm.Message{llm.User{Text: first}, llm.Assistant{Text: said, Calls: calls}}.Concat(results).Append(llm.User{Text: next}) let r = llm.Request{System: "be brief", Messages: transcript, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let body = Body(r, "claude-test", 64) catch { case _: return false } let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, body) catch { case _: return false } let ms = items(member(v, "messages")) if len(ms) != 3 || text(member(ms[0], "role")) != "user" || text(member(ms[1], "role")) != "assistant" || text(member(ms[2], "role")) != "user" { return false } let said0 = items(member(ms[1], "content")) let back = items(member(ms[2], "content")) let lead = if said == "" { 0 } else { 1 } if len(said0) != lead+len(names) || len(back) != len(names)+1 || text(member(items(member(ms[0], "content"))[0], "text")) != first { return false } if said != "" && text(member(said0[0], "text")) != said { return false } for i, n in names { let use = said0[lead+i] let result = back[i] if text(member(use, "type")) != "tool_use" || text(member(use, "id")) != "c\(i)" || text(member(use, "name")) != n || count(member(member(use, "input"), "i")) != i { return false } if text(member(result, "type")) != "tool_result" || text(member(result, "tool_use_id")) != "c\(i)" || text(member(result, "content")) != n || member(result, "is_error") != (json.Boolean{Value: i%2 == 1}) { return false } } text(member(back[len(names)], "text")) == next && text(member(v, "system")) == "be brief" }`,
	"llm/anthropic RequestIsPure":               `RequestIsPure(r llm.Request) { let a = Body(r, "m", 8) catch { case _: return true } let b = Body(r, "m", 8) catch { case _: return false } let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, a) catch { case _: return false } a == b && text(member(v, "model")) == "m" && count(member(v, "max_tokens")) == 8 }`,
	"llm/openai ChunkingDoesNotMatter":          `ChunkingDoesNotMatter(drawnText string, drawn []string, cuts []int) { let body = events(short(drawnText), two(drawn), "tool_calls", llm.Usage{Input: 3, Output: 5, CacheRead: 1, CacheWrite: 0}) let mut whole = []llm.Delta{} let mut cut = []llm.Delta{} let a = over(parts{status: 200, body: body, cuts: []int{}}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed { whole = whole.Append(d) }) catch { case llm.InvalidResponse: return true case _: return false } let b = over(parts{status: 200, body: body, cuts: cuts}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed { cut = cut.Append(d) }) catch { case _: return false } a == b && whole == cut }`,
	"llm/openai CutIsTruncated":                 `CutIsTruncated(drawnText string, at int) { let text = short(drawnText) let body = events(text, []string{"f"}, "tool_calls", llm.Usage{Input: 1, Output: 1, CacheRead: 0, CacheWrite: 0}) let k = (at%len(body) + len(body)) % len(body) let head = body[0:k] let _ = over(parts{status: 200, body: head, cuts: []int{}}).Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed {}) catch { case llm.Truncated as t: return strings.HasPrefix(text, t.Text) && (!strings.Contains(head, "\"tool_calls\"") || t.Text == text) case _: return false } false }`,
	"llm/openai ReplyIsTheTurn":                 `ReplyIsTheTurn(drawnText string, drawn []string, reason int, u llm.Usage, streamed bool) { let text = short(drawnText) let names = two(drawn) let why = reasons[(reason%len(reasons)+len(reasons))%len(reasons)] let c = fake("k", func(r http.Request) http.Response { answer(r, text, names, why, u) }) let mut want = []llm.Call{} let mut twice = false for i, n in names { for w in want { twice = twice || w.Id == "call_"+n } want = want.Append(llm.Call{Id: "call_" + n, Name: n, Arguments: "{\"n\":\(i)}"}) } let stop llm.Stop = if why == "length" { llm.Length } else { if why == "tool_calls" || why == "function_call" { llm.ToolUse } else { if why == "content_filter" { llm.Blocked } else { llm.Ended } } } let mut ds = []llm.Delta{} let put = func(d llm.Delta) fails llm.SinkFailed { ds = ds.Append(d) } let g = if streamed { c.Stream(ask("q"), put) } else { c.Generate(ask("q")) } catch { case llm.InvalidResponse: return twice case _: return false } let folded = llm.Fold(ds) !twice && g == llm.Turn{Text: text, Calls: want, Stop: stop, Usage: llm.Usage{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: 0}} && (!streamed || folded.Text == text && folded.Calls == want && len(folded.Open) == 0) }`,
	"llm/openai RequestCarriesTheKey":           `RequestCarriesTheKey(key string) { let r = ask("q") let got = sync.NewRef(http.Request{Method: "", Path: "", Query: []http.Field{}, Header: []http.Field{}, Body: http.Buffered{Text: ""}}) let c = fake(key, func(q http.Request) http.Response { got.Set(q) ok(completion("done", []string{}, "stop", llm.Usage{Input: 0, Output: 0, CacheRead: 0, CacheWrite: 0})) }) let _ = c.Generate(r) catch { case _: return false } let q = got.Get() let body = Body(r, "gpt-test", 64) catch { case _: return false } q.Body == http.Buffered{Text: body} && q.Path == Path && q.Method == "POST" && http.Header(q.Header, "authorization") == Some[string]{Value: "Bearer " + key} }`,
	"llm/openai StatusIsClassed":                `StatusIsClassed(code int, after int, streamed bool, quota bool) { let status = drawnStatus(code) let wait = (after%1000 + 1000) % 1000 let inMs = wait%2 == 0 let header = if inMs { http.Field{Name: "retry-after-ms", Value: "\(wait)"} } else { http.Field{Name: "retry-after", Value: "\(wait)"} } let kind = if quota { "insufficient_quota" } else { "rate_limit_exceeded" } let c = fake("k", func(r http.Request) http.Response { http.Response{Status: status, Header: []http.Field{header}, Body: "{\"error\":{\"message\":\"no\",\"type\":\"some_error\",\"param\":null,\"code\":" + quote(kind) + "}}"} }) let _ = if streamed { c.Stream(ask("q"), func(d llm.Delta) fails llm.SinkFailed {}) } else { c.Generate(ask("q")) } catch { case llm.SinkFailed: return false case f: let got llm.Failure = f let class = llm.SafetyOf(got) if status == 429 { return got == if quota { llm.Unauthorized } else { llm.RateLimited{After: Some[int]{Value: if inMs { wait } else { wait * 1000 }}} } } if status == 503 { return got == llm.Overloaded } if status >= 500 || status == 408 { return class == llm.Unknown } if status >= 400 { return class == llm.Unsafe } return class == llm.Unknown } false }`,
	"llm/openai FailuresHideTheKey":             `FailuresHideTheKey(key string, code int) { let secret = "sk-" + key let status = (code%200+200)%200 + 400 let echo = fake(secret, func(r http.Request) http.Response { http.Response{Status: status, Header: []http.Field{}, Body: "{\"error\":{\"message\":" + quote("Incorrect API key provided: "+secret) + ",\"type\":\"invalid_request_error\",\"param\":null,\"code\":\"invalid_api_key\"}}"} }) let failing = Client{Net: broken{reason: "dial: authorization Bearer " + secret}, Key: config.NewRedacted(secret), Model: "gpt-test", MaxTokens: 64} let mut hidden = true for c in []Client{echo, failing} { let _ = c.Generate(ask("q")) catch { case f: let failure llm.Failure = f hidden = hidden && !strings.Contains(said(failure), secret) continue } } hidden }`,
	"llm/openai RequestCarriesTheTranscript":    `RequestCarriesTheTranscript(drawnFirst string, drawnSaid string, drawn []string, drawnNext string) { let first = short(drawnFirst) let said = short(drawnSaid) let next = short(drawnNext) let names = two(drawn) let mut calls = []llm.Call{} let mut results = []llm.Message{} for i, n in names { calls = calls.Append(llm.Call{Id: "c\(i)", Name: n, Arguments: "{\"i\":\(i)}"}) results = results.Append(llm.Result{CallId: "c\(i)", Text: n, Failed: i%2 == 1}) } let transcript = []llm.Message{llm.User{Text: first}, llm.Assistant{Text: said, Calls: calls}}.Concat(results).Append(llm.User{Text: next}) let r = llm.Request{System: "be brief", Messages: transcript, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: llm.Prose, MaxTokens: 0} let body = Body(r, "gpt-test", 64) catch { case _: return false } let c = json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0} let v = json.Decode(c, body) catch { case _: return false } let ms = items(member(v, "messages")) if len(ms) != 4+len(names) || text(member(ms[0], "role")) != "system" || text(member(ms[0], "content")) != "be brief" || text(member(ms[1], "role")) != "user" || text(member(ms[1], "content")) != first || text(member(ms[2], "role")) != "assistant" { return false } if member(ms[2], "content") != (if said == "" { json.Null } else { json.Str{Value: said} }) { return false } let uses = items(member(ms[2], "tool_calls")) if len(uses) != len(names) { return false } for i, n in names { let f = member(uses[i], "function") let args = json.Decode(c, text(member(f, "arguments"))) catch { case _: return false } if text(member(uses[i], "id")) != "c\(i)" || text(member(f, "name")) != n || count(member(args, "i")) != i { return false } let back = ms[3+i] if text(member(back, "role")) != "tool" || text(member(back, "tool_call_id")) != "c\(i)" || text(member(back, "content")) != n { return false } } let last = ms[3+len(names)] text(member(last, "role")) == "user" && text(member(last, "content")) == next }`,
	"llm/openai RequestIsPure":                  `RequestIsPure(r llm.Request) { let a = Body(r, "m", 8) catch { case _: return true } let b = Body(r, "m", 8) catch { case _: return false } let v = json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, a) catch { case _: return false } a == b && text(member(v, "model")) == "m" && count(member(v, "max_completion_tokens")) == 8 }`,
	"llm/openai FormatCarriesTheSchema":         `FormatCarriesTheSchema(fields []string, asJSON bool) { let mut props = []string{} for f in two(fields) { props = props.Append(quote(f) + ":{\"type\":\"string\"}") } let schema = "{\"type\":\"object\",\"properties\":{" + strings.Join(props, ",") + "}}" let format llm.ResponseFormat = if asJSON { llm.JSON{Schema: schema} } else { llm.Prose } let r = llm.Request{System: "", Messages: []llm.Message{llm.User{Text: "q"}}, Tools: []llm.ToolSpec{}, Choice: llm.Auto, Format: format, MaxTokens: 0} let c = json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0} let body = Body(r, "m", 8) catch { case _: return false } let v = json.Decode(c, body) catch { case _: return false } let rf = member(v, "response_format") if !asJSON { return rf == json.Null } let want = json.Decode(c, schema) catch { case _: return true } let js = member(rf, "json_schema") text(member(rf, "type")) == "json_schema" && member(js, "schema") == want && member(js, "strict") == (json.Boolean{Value: true}) }`,
}

// stdLLMLawTestName is the probe's test of a ledger key: the last element
// of the package path, capitalized, then the law ("llm/memory
// CutIsTruncated" is MemoryCutIsTruncated).
func stdLLMLawTestName(key string) string {
	pkg, law, _ := strings.Cut(key, " ")
	return stdLawsTestName(pkg[strings.LastIndex(pkg, "/")+1:], law)
}

// TestStdLLMLawsRun runs the probe's tests with --seed 1; lawledger.Run
// holds that the probe restates exactly the ledger's llm laws, each with
// the row's statement, and that each passed. The llm-* mutants of the std
// mutant ledger name it.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs on the lowered runtime.
func TestStdLLMLawsRun(t *testing.T) {
	needsBuild(t)
	stdout, stderr, code := runExeArgs(t, tableExe(t, "stdllm"), "--seed", "1")
	if code != 0 {
		t.Errorf("the llm law tests failed: exit %d\n%s\n%s", code, stdout, firstLines(stderr, 20))
	}
	lawledger.Run(t, lawsPassed(t, stdLLMLawStatements, stdLLMLawTestName, stdLLMLawsProbe, stdout))
}
