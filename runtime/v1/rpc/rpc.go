package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
	ergohttp "github.com/cevr/ergo/runtime/v1/http"
)

// The bodies of std rpc (docs/spec/rpc.md; R1): Effect RPC 4.1.2's HTTP
// protocol with its json and ndjson serializations (effect/src/rpc/
// RpcMessage.ts, RpcSerialization.ts). Std rpc's Answer serves it as an
// ordinary std http handler (Rm): the Ergo side routes the request and
// streams an ndjson answer through http.Stream, and writes and reads the
// payloads, values and failures with std json's derived codecs; this file
// parses the envelopes, runs the calls and writes the Exits. Call posts
// over net/http.
//
// Wire facts, each the shape RpcMessage.ts gives (the wire is the spec):
//   - a client posts to its URL with a trailing slash; Answer answers the
//     mount path and the mount path with a slash;
//   - a json body is one envelope or an array of them, and the answer is
//     an array; an ndjson body is one envelope per line, and the answer is
//     one line per Exit, written and flushed as each call ends;
//   - an Exit echoes the Request's id token as it was written (a number
//     stays a number, a string a string);
//   - Success always carries value (null for no value);
//   - a typed failure is a Fail cause whose error is the failure's tagged
//     object, a defect a Die cause with {name, message}, an interruption
//     an Interrupt cause.

// RPCFailed is rpc.Failed: a typed failure as its JSON text, a
// {"_tag": ...} object.
type RPCFailed struct {
	Text string
}

// Error is the failure's text.
func (e RPCFailed) Error() string { return "rpc.Failed{Text:" + e.Text + "}" }

// RPCUnrepresentable is rpc.Unrepresentable: an integer at Path whose
// Value a JavaScript number does not hold exactly.
type RPCUnrepresentable struct {
	Path  string
	Value string
}

// Error is the failure's text.
func (e RPCUnrepresentable) Error() string {
	return "rpc.Unrepresentable{Path:" + e.Path + " Value:" + e.Value + "}"
}

// RPCTransport is rpc.Transport: a call the wire did not carry, with why.
type RPCTransport struct {
	Reason string
}

// Error is the failure's text.
func (e RPCTransport) Error() string { return "rpc.Transport{Reason:" + e.Reason + "}" }

// rpcDefect is the defect of a call that the peer ended with a Die cause:
// Name and Message are the Die's. A refused int (Name "Unrepresentable")
// also carries its Path and Value, so a checking client reads it back as
// the typed Unrepresentable.
type rpcDefect struct {
	Name    string
	Message string
	Wide    *RPCUnrepresentable
}

// Error is the defect's text, as a JavaScript Error prints.
func (e rpcDefect) Error() string { return e.Name + ": " + e.Message }

// RPCDie raises the defect {name, message}: a server answers it as a Die
// cause with that name and message.
//
//ergo:wait none
func RPCDie[T any](name string, message string) T { panic(rpcDefect{Name: name, Message: message}) }

// rpcWideName is the Die name of an int the wire cannot carry.
const rpcWideName = "Unrepresentable"

// RPCRefuse raises the defect of u: a Die named Unrepresentable whose
// defect also carries u's path and value.
//
//ergo:wait none
func RPCRefuse[T any](u RPCUnrepresentable) T {
	panic(rpcDefect{Name: rpcWideName, Message: "the int " + u.Value + " at " + u.Path + " is beyond +-(2^53-1), which a JavaScript number holds exactly", Wide: &u})
}

// rpcRefused are the Die names a server's rpc layer gives a call it could
// not read (the generated Handle's request decode): a checking client
// reads such a Die as Transport, not as the server's defect.
const rpcRefused = "RpcError"

// rpcMaxSafe is 2^53-1, JavaScript's Number.MAX_SAFE_INTEGER: the largest
// integer an Effect Schema.Int holds exactly.
const rpcMaxSafe = 1<<53 - 1

// RPCExact fails Unrepresentable when n is outside +-(2^53-1).
//
//ergo:wait none
func RPCExact(path string, n int64) error {
	if n > rpcMaxSafe || n < -rpcMaxSafe {
		return RPCUnrepresentable{Path: path, Value: strconv.FormatInt(n, 10)}
	}
	return nil
}

// RPCExactUint fails Unrepresentable when n is above 2^53-1.
//
//ergo:wait none
func RPCExactUint(path string, n uint64) error {
	if n > rpcMaxSafe {
		return RPCUnrepresentable{Path: path, Value: strconv.FormatUint(n, 10)}
	}
	return nil
}

// RPCTagged is object, a JSON object's text, with "_tag": tag as its first
// member: the encoded form of a Schema.TaggedError and of a union variant.
//
//ergo:wait none
func RPCTagged(tag string, object string) string {
	b := make([]byte, 0, len(object)+len(tag)+12)
	b = append(b, `{"_tag":`...)
	b = v1.JSONAppendString(b, tag)
	rest := strings.TrimSpace(object)
	if len(rest) < 2 || rest[0] != '{' {
		panic(rpcDefect{Name: "RpcError", Message: "rpc.Tagged: not an object: " + object})
	}
	if inner := strings.TrimSpace(rest[1:]); inner != "}" {
		b = append(b, ',')
		b = append(b, inner...)
	} else {
		b = append(b, '}')
	}
	return string(b)
}

// RPCTagOf is the "_tag" member of the object text, "" when it has none.
//
//ergo:wait none
func RPCTagOf(text string) string {
	var m struct {
		Tag string `json:"_tag"`
	}
	if json.Unmarshal([]byte(text), &m) != nil {
		return ""
	}
	return m.Tag
}

// RPCMalformed is rpc.Malformed: a request body that is not Effect RPC's.
// Name is the defect's name: SyntaxError for a text that is not JSON (the
// name of the error JavaScript's JSON.parse throws, which Effect's server
// answers), Malformed for JSON that is not an envelope.
type RPCMalformed struct {
	Name   string
	Reason string
}

// Error is the failure's text.
func (e RPCMalformed) Error() string { return "rpc.Malformed{Reason:" + e.Reason + "}" }

// RPCEnvelope is rpc.Envelope: one message of a request body. ID keeps
// the id's JSON token as sent.
type RPCEnvelope struct {
	Tag     string
	ID      string
	RPC     string
	Payload string
}

// rpcCall is one Request on a task of its own and its Exit.
type rpcCall struct {
	id, tag, payload string
	// A success keeps its value's text (ok) and any other outcome its
	// Exit's "exit" member (exit), set before the call's task sends the
	// call on ended. The value is written once, into the answer
	// (rpcWriteExitLine), never wrapped into an exit text first.
	ok    bool
	value string
	exit  string
	h     *rt.Handle[struct{}]
}

// rpcRun is the calls of one request body below the request's task t.
// Only the goroutine that runs t calls its methods: it owns the handles
// and consumes each with Wait; ended carries each finished call back.
type rpcRun struct {
	span   v1.Site
	t      *rt.Task
	handle func(*rt.Task, string, string) (string, error)
	ended  chan *rpcCall
	live   map[*rpcCall]bool
}

// start runs the call c on a task of its own below t.
func (s *rpcRun) start(c *rpcCall) {
	holder := rt.NewScope(s.t)
	ready := make(chan struct{})
	c.h = rt.Go(&holder, string(s.span), func(ct *rt.Task) (struct{}, error) {
		v, err := v1.Guarded(ct, func(ct *rt.Task) (string, error) { return s.handle(ct, c.tag, c.payload) })
		if err == nil {
			c.ok, c.value = true, v
		} else {
			c.exit = rpcExit(v, err)
		}
		<-ready // c.h is set
		// The request's task may be parked on ended in a clock's domain
		// (rpcCalls): it is unparked before the call becomes visible.
		rt.Wake(s.t, s, func() { s.ended <- c })
		return struct{}{}, nil
	})
	close(ready)
	s.live[c] = true
}

// end consumes the finished call c.
func (s *rpcRun) end(c *rpcCall) {
	delete(s.live, c)
	_, _ = c.h.Wait()
}

// stopAll stops every call left and consumes each, its releases run.
func (s *rpcRun) stopAll() {
	for c := range s.live {
		c.h.Task().Interrupt()
	}
	// The wait for their ends parks, uninterruptibly (no stop: t is
	// stopped already), as the Stop of a task does: a call ends when it
	// runs on, so under a clock or the explored scheduler the request must
	// let it (wf10 RPC-STOP).
	for len(s.live) > 0 {
		var p rt.Parked
		if s.t.InDomain() {
			p = rt.Park(s.t, s, nil, func() bool { return len(s.ended) > 0 })
		}
		rt.Block(s.t)
		c := <-s.ended
		rt.Unblock(s.t)
		p.Unpark()
		s.end(c)
	}
}

// rpcCalls runs each Request of envs on a task of its own below t and
// gives each Exit line to each as its call ends, on t's goroutine. A stop
// of t, a defect or a stop raised by each, and an error of each stop the
// calls left and wait for them before rpcCalls ends: no call outlives it.
// Its wait for the next call to end is one a clock sees (runtime.md,
// Machines and actors 9.6; rt idle.go): in a VirtualClock's domain t
// parks on the run while its calls run, so a call that sleeps on the
// clock, or a long poll held on timeout.After, moves the time, and a
// Manual's Advance settles past it.
func rpcCalls(span v1.Site, t *rt.Task, envs []RPCEnvelope, handle func(*rt.Task, string, string) (string, error), each func(c *rpcCall) error) error {
	t.Check()
	s := &rpcRun{span: span, t: t, handle: handle, ended: make(chan *rpcCall, len(envs)), live: map[*rpcCall]bool{}}
	// A stop or a defect unwinds through here: the calls left stop and are
	// consumed while the panic goes on, so no recover takes it from its
	// owner. A failed each returns with calls left, which stop the same way;
	// on a whole run live is already empty.
	defer s.stopAll()
	for _, e := range envs {
		if e.Tag != "Request" {
			continue // Ack, Ping and Eof mean nothing over HTTP
		}
		c := &rpcCall{id: e.ID, tag: e.RPC, payload: e.Payload}
		if c.payload == "" {
			c.payload = "{}"
		}
		if c.id == "" {
			c.id = "null"
		}
		s.start(c)
	}
	stop := t.Done()
	for len(s.live) > 0 {
		var p rt.Parked
		if t.InDomain() {
			p = rt.Park(t, s, stop, func() bool { return len(s.ended) > 0 })
		}
		rt.Block(t)
		select {
		case c := <-s.ended:
			rt.Unblock(t)
			p.Unpark()
			s.end(c)
			// A stop wins over an end: a stop can end the calls, so their
			// ends and the stop may be ready at once, and select takes
			// either. An answer then would tell a stopped caller that its
			// calls ran (TestRPCStopWinsOverAnEnd, wf10 RPC-STOP).
			select {
			case <-stop:
				panic(rt.Interrupted)
			default:
			}
			if err := each(c); err != nil {
				return err // the deferred stopAll stops the calls left
			}
		case <-stop:
			rt.Unblock(t)
			p.Unpark()
			panic(rt.Interrupted)
		}
	}
	return nil
}

// RPCExits runs each Request of envs on a task of its own below t and is
// the json answer: the array of their Exits, in the order the calls end,
// each with its request's id. A stop of t stops the calls, waits for
// their releases and ends RPCExits with the stop.
//
// Each Exit is written once, into the answer: a Builder's String is its
// bytes, so a value's text is copied only from the call's result into the
// answer (FD1-g3).
//
//ergo:wait child
func RPCExits(span v1.Site, t *rt.Task, envs []RPCEnvelope, handle func(*rt.Task, string, string) (string, error)) string {
	var out strings.Builder
	_ = rpcCalls(span, t, envs, handle, func(c *rpcCall) error {
		if out.Len() == 0 {
			out.Grow(rpcExitLineLen(c) + 2)
			out.WriteByte('[')
		} else {
			out.WriteByte(',')
		}
		rpcWriteExitLine(&out, c)
		return nil
	})
	if out.Len() == 0 {
		return "[]"
	}
	out.WriteByte(']')
	return out.String()
}

// RPCExitLines runs each Request of envs as RPCExits does and emits each
// Exit as an ndjson line as soon as its call ends: emit's failure stops
// the calls left and is RPCExitLines' failure.
//
//ergo:wait child
func RPCExitLines(span v1.Site, t *rt.Task, envs []RPCEnvelope, handle func(*rt.Task, string, string) (string, error), emit func(*rt.Task, string) error) error {
	return rpcCalls(span, t, envs, handle, func(c *rpcCall) error {
		var line strings.Builder
		line.Grow(rpcExitLineLen(c) + 1)
		rpcWriteExitLine(&line, c)
		line.WriteByte('\n')
		return emit(t, line.String())
	})
}

// RPCNextID is the id of this process's next Request, from 0, as
// Effect's default id generator counts.
//
//ergo:wait none
func RPCNextID() string { return strconv.FormatUint(rpcIDs.Add(1)-1, 10) }

// RPCRequest is the body of one Request id for tag with payload.
//
//ergo:wait none
func RPCRequest(id, tag, payload string) string {
	b := make([]byte, 0, len(payload)+len(tag)+64)
	b = append(b, `{"_tag":"Request","id":`...)
	b = append(b, id...)
	b = append(b, `,"tag":`...)
	b = v1.JSONAppendString(b, tag)
	b = append(b, `,"payload":`...)
	b = append(b, payload...)
	b = append(b, `,"headers":[]}`...)
	return string(b)
}

// RPCReadExit finds the Exit of request id in an answer of status and
// content type and returns its outcome as RPCCall does; a status other
// than 200 is Transport.
//
//ergo:wait none
func RPCReadExit(id string, status int, contentType string, body string) (string, error) {
	if status != http.StatusOK {
		return "", RPCTransport{Reason: fmt.Sprintf("status %d: %s", status, strings.TrimSpace(body))}
	}
	return rpcReadExit([]byte(body), strings.HasPrefix(contentType, rpcNDJSON), id)
}

// rpcResult is a response's body and content type, or why there is none.
type rpcResult struct {
	body []byte
	ct   string
	err  error
}

// rpcPost sends req with hc and reads the whole response.
func rpcPost(hc *http.Client, req *http.Request) rpcResult {
	resp, err := hc.Do(req)
	if err != nil {
		return rpcResult{err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("status %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return rpcResult{body: body, ct: resp.Header.Get("Content-Type"), err: err}
}

// rpcExit is the Exit's "exit" member for a call's outcome.
func rpcExit(v string, err error) string {
	if err == nil {
		return `{"_tag":"Success","value":` + v + `}`
	}
	if f, ok := rt.Failure(err); ok {
		if e, ok := f.(RPCFailed); ok {
			return `{"_tag":"Failure","cause":[{"_tag":"Fail","error":` + e.Text + `}]}`
		}
		return rpcDieExit("Error", f.Error())
	}
	if rt.OnlyInterruption(err) {
		return `{"_tag":"Failure","cause":[{"_tag":"Interrupt","fiberId":null}]}`
	}
	name, message := "Error", err.Error()
	if c, ok := err.(*rt.Cause); ok {
		for _, r := range c.Reasons {
			if r.Kind != rt.KindDefect {
				continue
			}
			p := r.Value
			if pv, ok := p.(*v1.Panic); ok {
				p = pv.Value
			}
			if d, ok := p.(rpcDefect); ok {
				if d.Wide != nil {
					return rpcWideExit(d)
				}
				name, message = d.Name, d.Message
			} else {
				message = fmt.Sprint(p)
			}
			break
		}
	}
	return rpcDieExit(name, message)
}

func rpcDieExit(name, message string) string {
	b := []byte(`{"_tag":"Failure","cause":[{"_tag":"Die","defect":{"name":`)
	b = v1.JSONAppendString(b, name)
	b = append(b, `,"message":`...)
	b = v1.JSONAppendString(b, message)
	b = append(b, `}}]}`...)
	return string(b)
}

// rpcWideExit is the Die of a refused int: {name, message} as Effect's
// Schema.Defect reads it, then the int's path and value.
func rpcWideExit(d rpcDefect) string {
	b := []byte(`{"_tag":"Failure","cause":[{"_tag":"Die","defect":{"name":`)
	b = v1.JSONAppendString(b, d.Name)
	b = append(b, `,"message":`...)
	b = v1.JSONAppendString(b, d.Message)
	b = append(b, `,"path":`...)
	b = v1.JSONAppendString(b, d.Wide.Path)
	b = append(b, `,"value":`...)
	b = v1.JSONAppendString(b, d.Wide.Value)
	b = append(b, `}}]}`...)
	return string(b)
}

const (
	rpcJSON   = "application/json"
	rpcNDJSON = "application/x-ndjson"
)

const (
	rpcLineOpen    = `{"_tag":"Exit","requestId":`
	rpcLineExit    = `,"exit":`
	rpcSuccessOpen = `{"_tag":"Success","value":`
)

// rpcExitLineLen is the length of c's Exit message.
func rpcExitLineLen(c *rpcCall) int {
	n := len(rpcLineOpen) + len(c.id) + len(rpcLineExit) + 1
	if c.ok {
		return n + len(rpcSuccessOpen) + len(c.value) + 1
	}
	return n + len(c.exit)
}

// rpcWriteExitLine writes c's Exit message: {"_tag":"Exit","requestId",
// "exit"}, a success's value written straight into it.
func rpcWriteExitLine(w *strings.Builder, c *rpcCall) {
	w.WriteString(rpcLineOpen)
	w.WriteString(c.id)
	w.WriteString(rpcLineExit)
	if c.ok {
		w.WriteString(rpcSuccessOpen)
		w.WriteString(c.value)
		w.WriteByte('}')
	} else {
		w.WriteString(c.exit)
	}
	w.WriteByte('}')
}

// rpcEnvelope is one message of a body as JSON writes it. ID keeps the
// id's JSON token.
type rpcEnvelope struct {
	Tag     string          `json:"_tag"`
	ID      json.RawMessage `json:"id"`
	RPC     string          `json:"tag"`
	Payload json.RawMessage `json:"payload"`
}

// RPCParse reads a body's envelopes: one JSON value per line (framed,
// ndjson), or one envelope or an array of them (json). A body that is
// not one fails Malformed, before any call starts.
//
//ergo:wait none
func RPCParse(text string, framed bool) ([]RPCEnvelope, error) {
	var raw []rpcEnvelope
	var err error
	if framed {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			var e rpcEnvelope
			if err = json.Unmarshal([]byte(line), &e); err != nil {
				break
			}
			raw = append(raw, e)
		}
	} else if t := strings.TrimSpace(text); len(t) > 0 && t[0] == '[' {
		err = json.Unmarshal([]byte(t), &raw)
	} else {
		var e rpcEnvelope
		err = json.Unmarshal([]byte(t), &e)
		raw = append(raw, e)
	}
	if err != nil {
		name := "Malformed"
		if _, ok := err.(*json.SyntaxError); ok {
			name = "SyntaxError"
		}
		return nil, RPCMalformed{Name: name, Reason: err.Error()}
	}
	envs := make([]RPCEnvelope, len(raw))
	for i, e := range raw {
		envs[i] = RPCEnvelope{Tag: e.Tag, ID: string(e.ID), RPC: e.RPC, Payload: string(e.Payload)}
	}
	return envs, nil
}

// rpcIDs numbers the Requests of this process's clients, from 0, as
// Effect's default id generator does.
var rpcIDs atomic.Uint64

// rpcClient is the HTTP client of every Call: no timeout of its own, since
// a stop of the calling task ends a call.
var rpcClient = &http.Client{}

// RPCCall posts one Request for the operation tag with payload, a JSON
// object's text, to url, with each field of header added, in order, after
// the protocol's Content-Type, and returns the Success value's text, as
// rpcReadExit reads it. A URL the request cannot be made of and a lost
// or refused connection are Transport. A stop of t aborts the request and
// ends the call with the stop.
//
//ergo:host
//ergo:wait caller
func RPCCall(t *rt.Task, url string, header []ergohttp.HTTPField, tag string, payload string) (string, error) {
	t.Check()
	id := RPCNextID()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(url, "/")+"/", strings.NewReader(RPCRequest(id, tag, payload)))
	if err != nil {
		return "", RPCTransport{Reason: err.Error()}
	}
	req.Header.Set("Content-Type", rpcJSON)
	for _, f := range header {
		req.Header.Add(f.Name, f.Value)
	}
	got := make(chan rpcResult, 1)
	go func() { got <- rpcPost(rpcClient, req) }()
	var res rpcResult
	select {
	case res = <-got:
	case <-t.Done():
		cancel()
		<-got
		panic(rt.Interrupted)
	}
	if res.err != nil {
		return "", RPCTransport{Reason: res.err.Error()}
	}
	return rpcReadExit(res.body, strings.HasPrefix(res.ct, rpcNDJSON), id)
}

// rpcReply is one message from a server.
type rpcReply struct {
	Tag       string          `json:"_tag"`
	RequestID json.RawMessage `json:"requestId"`
	Exit      *struct {
		Tag   string          `json:"_tag"`
		Value json.RawMessage `json:"value"`
		Cause []struct {
			Tag    string          `json:"_tag"`
			Error  json.RawMessage `json:"error"`
			Defect json.RawMessage `json:"defect"`
		} `json:"cause"`
	} `json:"exit"`
	Defect json.RawMessage `json:"defect"`
}

// rpcReadExit finds the Exit of request id in a response body and returns
// its outcome: a Success's value text; a Fail's error as Failed; a Die
// named Unrepresentable as Unrepresentable (its path and value); a Die the
// server's rpc layer raised for a call it could not read (RpcError), an
// Interrupt, a server-wide Defect, a refusal and a body that is not Effect
// RPC's as Transport; any other Die is raised again as the server's
// defect, which no client row names.
func rpcReadExit(body []byte, framed bool, id string) (string, error) {
	var replies []rpcReply
	if framed {
		for _, line := range bytes.Split(body, []byte{'\n'}) {
			if line = bytes.TrimSpace(line); len(line) == 0 {
				continue
			}
			var r rpcReply
			if err := json.Unmarshal(line, &r); err != nil {
				return "", RPCTransport{Reason: "malformed response: " + err.Error()}
			}
			replies = append(replies, r)
		}
	} else {
		t := bytes.TrimSpace(body)
		var err error
		if len(t) > 0 && t[0] == '[' {
			err = json.Unmarshal(t, &replies)
		} else {
			var r rpcReply
			err = json.Unmarshal(t, &r)
			replies = append(replies, r)
		}
		if err != nil {
			return "", RPCTransport{Reason: "malformed response: " + err.Error()}
		}
	}
	for _, r := range replies {
		switch r.Tag {
		case "Defect":
			d := rpcDefectOf(r.Defect)
			return "", RPCTransport{Reason: "the server failed: " + d.Error()}
		case "ClientProtocolError":
			return "", RPCTransport{Reason: "the server refused the request"}
		case "Exit":
		default:
			continue
		}
		if rid := strings.Trim(string(r.RequestID), `"`); rid != id || r.Exit == nil {
			continue
		}
		switch r.Exit.Tag {
		case "Success":
			if len(r.Exit.Value) == 0 {
				return "null", nil
			}
			return string(r.Exit.Value), nil
		case "Failure":
			for _, c := range r.Exit.Cause {
				if c.Tag == "Fail" {
					return "", RPCFailed{Text: string(c.Error)}
				}
			}
			for _, c := range r.Exit.Cause {
				if c.Tag != "Die" {
					continue
				}
				d := rpcDefectOf(c.Defect)
				switch {
				case d.Name == rpcWideName:
					u := RPCUnrepresentable{}
					if d.Wide != nil {
						u = *d.Wide
					}
					return "", u
				case d.Name == rpcRefused:
					return "", RPCTransport{Reason: "the server refused the call: " + d.Message}
				}
				panic(d)
			}
			return "", RPCTransport{Reason: "the server interrupted the call"}
		}
	}
	return "", RPCTransport{Reason: "no Exit for request " + id}
}

// rpcDefectOf reads a Die's defect: {name, message} (with the path and
// value of a refused int), or any other value as its text.
func rpcDefectOf(raw json.RawMessage) rpcDefect {
	var d struct {
		Name    *string `json:"name"`
		Message *string `json:"message"`
		Path    *string `json:"path"`
		Value   *string `json:"value"`
	}
	if json.Unmarshal(raw, &d) == nil && d.Message != nil {
		name := "Error"
		if d.Name != nil {
			name = *d.Name
		}
		out := rpcDefect{Name: name, Message: *d.Message}
		if name == rpcWideName && d.Path != nil && d.Value != nil {
			out.Wide = &RPCUnrepresentable{Path: *d.Path, Value: *d.Value}
		}
		return out
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return rpcDefect{Name: "Error", Message: s}
	}
	return rpcDefect{Name: "Error", Message: string(raw)}
}
