package lower

import (
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"strings"

	v1 "ergo.local/prototype/runtime/v1"
)

// stdGo14Decls are the comparing program's helpers for NP4f-14's rows: a
// line for Exact's and ExactUint's outcome.
const stdGo14Decls = `func exactText(p string, n int64) string {
	rpc.Exact(p, n) catch {
	case rpc.Unrepresentable as u:
		return u.Path + "=" + u.Value
	}
	"ok"
}

func exactUintText(p string, n uint64) string {
	rpc.ExactUint(p, n) catch {
	case rpc.Unrepresentable as u:
		return u.Path + "=" + u.Value
	}
	"ok"
}`

// stdGo14Cases are NP4f-14's moved rpc functions, each against its old Go
// body (written out here, as runtime/v1/rpc had it): Exact and ExactUint
// at ±(2^53-1), one past and the extremes; TagOf against encoding/json's
// read into a string field (folded keys, the last member, null, a
// non-string, texts that are not JSON or not objects), and on Tagged's
// texts of seeded tags (escaped quotes, backslashes, control bytes,
// non-ASCII).
func stdGo14Cases(r *rand.Rand, n int) []bodyCase {
	with := func(c bodyCase) bodyCase {
		c.decls = stdGo14Decls
		return c
	}
	text := np4fErgoString
	const maxSafe = 1<<53 - 1
	type exact struct {
		p string
		n int64
	}
	oldExact := func(v exact) string {
		if v.n > maxSafe || v.n < -maxSafe {
			return v.p + "=" + strconv.FormatInt(v.n, 10)
		}
		return "ok"
	}
	exacts := []exact{{"a", 0}, {"a.b", maxSafe}, {"a.b", maxSafe + 1}, {"x", -maxSafe}, {"x", -maxSafe - 1}, {"", 1<<63 - 1}, {"m", -1 << 62}}
	genExact := func(r *rand.Rand) exact {
		v := int64(r.Uint64() >> (1 + r.UintN(63))) // not MinInt64, which no Ergo literal writes
		if r.IntN(2) == 0 {
			v = -v
		}
		return exact{"r", v}
	}
	type exactU struct {
		p string
		n uint64
	}
	oldExactU := func(v exactU) string {
		if v.n > maxSafe {
			return v.p + "=" + strconv.FormatUint(v.n, 10)
		}
		return "ok"
	}
	exactUs := []exactU{{"a", 0}, {"a.b", maxSafe}, {"a.b", maxSafe + 1}, {"", 1<<64 - 1}}
	genExactU := func(r *rand.Rand) exactU { return exactU{"r", r.Uint64() >> r.UintN(64)} }
	oldTagOf := func(text string) string {
		var m struct {
			Tag string `json:"_tag"`
		}
		if json.Unmarshal([]byte(text), &m) != nil {
			return ""
		}
		return m.Tag
	}
	tagTexts := []string{"", "{}", "null", "[]", `"s"`, "{bad", `{"_tag":"A"}`, ` { "a" : 1 , "_tag" : "B" , "c" : [1, {"_tag": "x"}] } `,
		`{"_TAG":"C"}`, `{"_Tag":"A","_tag":"B"}`, `{"_tag":1}`, `{"_tag":"A","_tag":null}`, `{"_tag":"\u00e9\n\"q\""}`, `{"_tag":"A"} x`, `{"_tag":"A",}`, `{"_tag":true}`, `{"_tag":"A","_tag":1}`, `{"_tag":1,"_tag":"B"}`}
	objects := []string{"{}", "{\"n\":1}", "{ \"a\": [1,2] }", "{\"k\":\"v\",\"m\":null}"}
	genTagOf := func(r *rand.Rand) string {
		// Tagged's text (RPCTagged) of a seeded valid-UTF-8 tag.
		tag := strings.ToValidUTF8(stdGo2Text(r), "?")
		b := append([]byte(`{"_tag":`), v1.JSONAppendString(nil, tag)...)
		if o := objects[r.IntN(len(objects))]; o != "{}" {
			return string(append(append(b, ','), o[1:]...))
		}
		return string(append(b, '}'))
	}
	return []bodyCase{
		with(bodyRows("rpc.Exact", []string{"rpc"}, "p string, n int64", `exactText(p, n)`,
			exacts, n, r, genExact, func(v exact) string { return text(v.p) + ", " + strconv.FormatInt(v.n, 10) }, oldExact)),
		with(bodyRows("rpc.ExactUint", []string{"rpc"}, "p string, n uint64", `exactUintText(p, n)`,
			exactUs, n, r, genExactU, func(v exactU) string { return text(v.p) + ", " + strconv.FormatUint(v.n, 10) }, oldExactU)),
		with(bodyRows("rpc.TagOf", []string{"rpc", "strconv"}, "text string", `strconv.Quote(rpc.TagOf(text))`,
			tagTexts, n, r, genTagOf, text, func(t string) string { return strconv.Quote(oldTagOf(t)) })),
	}
}
