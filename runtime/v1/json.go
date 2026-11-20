package v1

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The bodies of std json (docs/spec/stdlib.md, json; S-json). Std json's
// Text is the Ergo record text, which writes into a byte buffer; this file
// holds only its value appenders (a buffer in, the buffer with the value's
// JSON text added out) and Cursor, which reads a text
// JSONOpen has validated whole (phase 1), so its reads never meet a syntax
// error.

// JSONMalformed is std json's Malformed: a text that is not one JSON value,
// or breaks a limit. Offset is the byte offset of the first byte that
// breaks it.
type JSONMalformed struct {
	Offset int
	Reason string
}

// JSONDefaultDepth is the nesting limit of a MaxDepth that is not
// positive: encoding/json v2's.
const JSONDefaultDepth = 10000

// JSONOpen validates text whole, as one JSON value with white space around
// it, no longer than maxBytes bytes (no limit when maxBytes <= 0) and
// nested no deeper than maxDepth lists and objects (JSONDefaultDepth when
// maxDepth <= 0), and gives a Cursor at its start. It is phase 1 of
// decode: no value is built from a text that fails here.
//
//ergo:wait none
func JSONOpen(text string, maxBytes int, maxDepth int) (*Cursor, error) {
	if maxBytes > 0 && len(text) > maxBytes {
		return nil, JSONMalformed{Offset: maxBytes, Reason: "the text is longer than MaxBytes " + strconv.Itoa(maxBytes)}
	}
	if maxDepth <= 0 {
		maxDepth = JSONDefaultDepth
	}
	v := jsonValidator{s: text, max: maxDepth}
	v.ws()
	if !v.value(0) {
		return nil, JSONMalformed{Offset: v.i, Reason: v.why}
	}
	v.ws()
	if v.i < len(text) {
		return nil, JSONMalformed{Offset: v.i, Reason: "text after the value"}
	}
	return &Cursor{s: text, max: maxDepth}, nil
}

// JSONStart is JSONOpen with the grammar left to the reads: it checks only
// MaxBytes and gives a Cursor at the text's start whose reads check each
// byte they pass by JSONOpen's rules (JL-FLOOR: Decode reads the text
// once). The first break makes the Cursor read on as if the value ended
// there, so no read meets an index past the text; JSONSettle then tells
// it. Only Decode starts a Cursor so, and it settles before it gives a
// value or a failure, so its result is phase 1's.
//
//ergo:wait none
func JSONStart(text string, maxBytes int, maxDepth int) (*Cursor, error) {
	if maxBytes > 0 && len(text) > maxBytes {
		return nil, JSONMalformed{Offset: maxBytes, Reason: "the text is longer than MaxBytes " + strconv.Itoa(maxBytes)}
	}
	if maxDepth <= 0 {
		maxDepth = JSONDefaultDepth
	}
	return &Cursor{s: text, max: maxDepth}, nil
}

// JSONSettle is the break JSONOpen reports for the Cursor's text, or nil.
// When the reads met no break, read the root value whole and left only
// white space, every byte was checked as it passed, so the text is one
// JSON value and the answer is nil with no second pass. Otherwise (a
// break, or a decode that stopped early, as a failed one does) it runs
// JSONOpen's check over the whole text, so the offset and the reason are
// phase 1's and Malformed comes before the decode's own failure.
//
//ergo:wait none
func JSONSettle(c *Cursor) error {
	if !c.bad && c.root && c.i > c.rootAt && len(c.frames) == 0 {
		c.ws()
		if c.i == len(c.s) {
			return nil
		}
	}
	v := jsonValidator{s: c.s, max: c.max}
	v.ws()
	if !v.value(0) {
		return JSONMalformed{Offset: v.i, Reason: v.why}
	}
	v.ws()
	if v.i < len(c.s) {
		return JSONMalformed{Offset: v.i, Reason: "text after the value"}
	}
	return nil
}

func (e JSONMalformed) Error() string {
	return "json: " + e.Reason + " at offset " + strconv.Itoa(e.Offset)
}

// jsonValidator is a recursive-descent check of RFC 8259 text.
type jsonValidator struct {
	s   string
	i   int
	max int
	why string
}

func (v *jsonValidator) fail(why string) bool {
	if v.why == "" {
		v.why = why
	}
	return false
}

func (v *jsonValidator) ws() {
	for v.i < len(v.s) {
		switch v.s[v.i] {
		case ' ', '\t', '\n', '\r':
			v.i++
		default:
			return
		}
	}
}

func (v *jsonValidator) lit(word string) bool {
	if len(v.s)-v.i < len(word) || v.s[v.i:v.i+len(word)] != word {
		return v.fail("an invalid literal")
	}
	v.i += len(word)
	return true
}

func (v *jsonValidator) value(depth int) bool {
	if v.i >= len(v.s) {
		return v.fail("the text ends before a value")
	}
	switch c := v.s[v.i]; {
	case c == '{' || c == '[':
		if depth >= v.max {
			return v.fail("nesting deeper than MaxDepth " + strconv.Itoa(v.max))
		}
		return v.container(depth)
	case c == '"':
		return v.str()
	case c == 't':
		return v.lit("true")
	case c == 'f':
		return v.lit("false")
	case c == 'n':
		return v.lit("null")
	case c == '-' || (c >= '0' && c <= '9'):
		return v.num()
	}
	_, size := utf8.DecodeRuneInString(v.s[v.i:])
	return v.fail("an unexpected " + strconv.Quote(v.s[v.i:v.i+size]) + " where a value belongs")
}

func (v *jsonValidator) container(depth int) bool {
	open := v.s[v.i]
	closer := byte(']')
	if open == '{' {
		closer = '}'
	}
	v.i++
	v.ws()
	if v.i < len(v.s) && v.s[v.i] == closer {
		v.i++
		return true
	}
	for {
		if open == '{' {
			if v.i >= len(v.s) || v.s[v.i] != '"' {
				return v.fail("an object key that is not a string")
			}
			if !v.str() {
				return false
			}
			v.ws()
			if v.i >= len(v.s) || v.s[v.i] != ':' {
				return v.fail("no colon after an object key")
			}
			v.i++
			v.ws()
		}
		if !v.value(depth + 1) {
			return false
		}
		v.ws()
		if v.i >= len(v.s) {
			return v.fail("the text ends inside a list or object")
		}
		switch v.s[v.i] {
		case ',':
			v.i++
			v.ws()
		case closer:
			v.i++
			return true
		default:
			return v.fail("no comma or closing bracket")
		}
	}
}

func (v *jsonValidator) str() bool {
	v.i++
	for v.i < len(v.s) {
		c := v.s[v.i]
		switch {
		case c == '"':
			v.i++
			return true
		case c == '\\':
			v.i++
			if v.i >= len(v.s) {
				return v.fail("the text ends inside a string")
			}
			switch v.s[v.i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				v.i++
			case 'u':
				if len(v.s)-v.i < 5 {
					return v.fail("a short \\u escape")
				}
				for k := 1; k <= 4; k++ {
					if jsonUnhex(v.s[v.i+k]) < 0 {
						v.i += k
						return v.fail("a \\u escape that is not hexadecimal")
					}
				}
				v.i += 5
			default:
				return v.fail("an invalid escape")
			}
		case c < 0x20:
			return v.fail("a control byte inside a string")
		default:
			v.i++
		}
	}
	return v.fail("the text ends inside a string")
}

func (v *jsonValidator) digits() int {
	n := 0
	for v.i < len(v.s) && v.s[v.i] >= '0' && v.s[v.i] <= '9' {
		v.i++
		n++
	}
	return n
}

func (v *jsonValidator) num() bool {
	if v.s[v.i] == '-' {
		v.i++
	}
	if v.i < len(v.s) && v.s[v.i] == '0' {
		v.i++
	} else if v.digits() == 0 {
		return v.fail("a number with no digits")
	}
	if v.i < len(v.s) && v.s[v.i] == '.' {
		v.i++
		if v.digits() == 0 {
			return v.fail("no digits after a decimal point")
		}
	}
	if v.i < len(v.s) && (v.s[v.i] == 'e' || v.s[v.i] == 'E') {
		v.i++
		if v.i < len(v.s) && (v.s[v.i] == '+' || v.s[v.i] == '-') {
			v.i++
		}
		if v.digits() == 0 {
			return v.fail("no digits in an exponent")
		}
	}
	return true
}

func jsonUnhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// Cursor reads a JSON text for std json's Reader: each read takes the next
// value of the innermost open list or object, or the root. A read of the
// wrong kind gives false and leaves the value, which the caller's decode
// then abandons. Path is the place of the value last read or begun, built
// only when asked (a failure's path). Each read checks the bytes it passes
// by JSONOpen's rules, so a JSONStart text is read once: the first break
// sets bad, and from then on every read gives false and More ends, as if
// the value ended there (a JSONOpen text never breaks).
type Cursor struct {
	s      string
	i      int
	max    int // the nesting limit
	frames []jsonFrame
	root   bool // the root value has been read or begun
	rootAt int  // where it begins: a Cursor past it has taken it
	wrong  bool // the last read met a value of another kind
	bad    bool // a read met a break of the grammar or of the limit
}

// broke marks a break; a read that meets one gives false.
func (c *Cursor) broke() bool {
	c.bad = true
	return false
}

// jsonFrame is an open list or object: for a list, how many elements were
// read or begun; for an object, the key of the member More last reached.
// Has says that the frame has a current element.
type jsonFrame struct {
	list bool
	n    int
	key  string
	has  bool
	due  bool // More reached a value that is not yet read
}

func (c *Cursor) ws() {
	for c.i < len(c.s) {
		switch c.s[c.i] {
		case ' ', '\t', '\n', '\r':
			c.i++
		default:
			return
		}
	}
}

// at starts a value: its place becomes the frame's current element. It is
// false after a break, when no value is read.
func (c *Cursor) at() bool {
	if c.bad {
		return false
	}
	c.ws()
	if n := len(c.frames); n > 0 {
		f := &c.frames[n-1]
		if f.list {
			f.n++
		}
		f.has = true
		f.due = false
	} else {
		if c.root && c.i > c.rootAt {
			return c.broke() // a second value at the root
		}
		c.root, c.rootAt = true, c.i
	}
	return true
}

// Path is the place of the value last read or begun: member names joined
// by dots, list indexes in brackets ("hosts[2].port"), "" for the root.
//
//ergo:wait none
func (c *Cursor) Path() string {
	var b []byte
	for _, f := range c.frames {
		if !f.has {
			break
		}
		if f.list {
			b = append(b, '[')
			b = strconv.AppendInt(b, int64(f.n-1), 10)
			b = append(b, ']')
			continue
		}
		if len(b) > 0 {
			b = append(b, '.')
		}
		b = append(b, f.key...)
	}
	return string(b)
}

func (c *Cursor) word(w string) bool {
	if len(c.s)-c.i >= len(w) && c.s[c.i:c.i+len(w)] == w {
		c.i += len(w)
		return true
	}
	return false
}

func (c *Cursor) readBool() (bool, bool) {
	if !c.at() {
		return false, false
	}
	if c.word("true") {
		return true, true
	}
	if c.word("false") {
		return false, true
	}
	return false, false
}

func (c *Cursor) digits() int {
	start := c.i
	for c.i < len(c.s) && c.s[c.i] >= '0' && c.s[c.i] <= '9' {
		c.i++
	}
	return c.i - start
}

// number is the text of the number at the cursor, taken by JSON's
// grammar, or false: with the value left when it is not a number, and a
// break when it begins as one and breaks the grammar.
func (c *Cursor) number() (string, bool) {
	start := c.i
	if c.i < len(c.s) && c.s[c.i] == '-' {
		c.i++
	}
	if c.i < len(c.s) && c.s[c.i] == '0' {
		c.i++
	} else if c.digits() == 0 {
		if c.i == start {
			return "", false
		}
		return "", c.broke()
	}
	if c.i < len(c.s) && c.s[c.i] == '.' {
		c.i++
		if c.digits() == 0 {
			return "", c.broke()
		}
	}
	if c.i < len(c.s) && (c.s[c.i] == 'e' || c.s[c.i] == 'E') {
		c.i++
		if c.i < len(c.s) && (c.s[c.i] == '+' || c.s[c.i] == '-') {
			c.i++
		}
		if c.digits() == 0 {
			return "", c.broke()
		}
	}
	return c.s[start:c.i], true
}

func (c *Cursor) readInt() (int64, bool) {
	if !c.at() {
		return 0, false
	}
	text, ok := c.number()
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(text, 10, 64)
	return n, err == nil
}

func (c *Cursor) readUint() (uint64, bool) {
	if !c.at() {
		return 0, false
	}
	text, ok := c.number()
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(text, 10, 64)
	return n, err == nil
}

// Float reads a number, or the strings "NaN", "Infinity" and "-Infinity"
// that JSONAppendFloat writes.
func (c *Cursor) readFloat() (float64, bool) {
	if !c.at() {
		return 0, false
	}
	if c.i < len(c.s) && c.s[c.i] == '"' {
		switch {
		case c.word(`"NaN"`):
			return math.NaN(), true
		case c.word(`"Infinity"`):
			return math.Inf(1), true
		case c.word(`"-Infinity"`):
			return math.Inf(-1), true
		}
		return 0, false
	}
	text, ok := c.number()
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(text, 64)
	return f, err == nil
}

func (c *Cursor) readString() (string, bool) {
	if !c.at() {
		return "", false
	}
	if c.i >= len(c.s) || c.s[c.i] != '"' {
		return "", false
	}
	s := c.str()
	return s, !c.bad
}

// str takes the string at the cursor, its escapes read: the bytes of the
// text as they are, valid UTF-8 or not (a string holds bytes), \udc80 to
// \udcff as the byte JSONAppendString escaped, and any other lone
// surrogate as U+FFFD (encoding/json's rule). A control byte, a bad
// escape or the text's end before the closing quote is a break.
func (c *Cursor) str() string {
	c.i++
	start := c.i
	for c.i < len(c.s) {
		ch := c.s[c.i]
		if ch == '"' {
			s := strings.Clone(c.s[start:c.i]) // a decoded string does not pin the text
			c.i++
			return s
		}
		if ch == '\\' || ch < 0x20 {
			break
		}
		c.i++
	}
	return string(c.unescape([]byte(c.s[start:c.i])))
}

// strBytes is str's bytes added to dst, with no string made (the Reader's
// StringBytes, GX12): the run before the first escape is copied as it is,
// and unescape adds the rest.
func (c *Cursor) strBytes(dst []byte) []byte {
	c.i++
	start := c.i
	for c.i < len(c.s) && c.s[c.i] != '"' && c.s[c.i] != '\\' && c.s[c.i] >= 0x20 {
		c.i++
	}
	return c.unescape(append(dst, c.s[start:c.i]...))
}

// unescape reads the rest of the string at the cursor, from c.i to its
// closing quote, which it takes, and gives b with its bytes added, its
// escapes read as str reads them; it stops at a break.
func (c *Cursor) unescape(b []byte) []byte {
	for c.i < len(c.s) {
		ch := c.s[c.i]
		switch {
		case ch == '"':
			c.i++
			return b
		case ch < 0x20:
			c.broke()
			return b
		case ch == '\\':
			c.i++
			if c.i >= len(c.s) {
				c.broke()
				return b
			}
			e := c.s[c.i]
			c.i++
			switch e {
			case 'b':
				b = append(b, '\b')
			case 'f':
				b = append(b, '\f')
			case 'n':
				b = append(b, '\n')
			case 'r':
				b = append(b, '\r')
			case 't':
				b = append(b, '\t')
			case '"', '\\', '/':
				b = append(b, e)
			case 'u':
				r, ok := c.hex4()
				if !ok {
					c.broke()
					return b
				}
				if r >= 0xD800 && r < 0xDC00 && len(c.s)-c.i >= 6 && c.s[c.i] == '\\' && c.s[c.i+1] == 'u' {
					save := c.i
					c.i += 2
					if r2, ok := c.hex4(); ok && r2 >= 0xDC00 && r2 < 0xE000 {
						r = (r-0xD800)<<10 + (r2 - 0xDC00) + 0x10000
					} else {
						c.i = save
					}
				}
				switch {
				case r >= 0xDC80 && r <= 0xDCFF:
					b = append(b, byte(r-0xDC00)) // surrogateescape: the byte JSONAppendString escaped
				case r >= 0xD800 && r < 0xE000:
					b = utf8.AppendRune(b, utf8.RuneError)
				default:
					b = utf8.AppendRune(b, r)
				}
			default:
				c.broke()
				return b
			}
		default:
			b = append(b, ch)
			c.i++
		}
	}
	c.broke() // the text ends inside the string
	return b
}

// hex4 reads the four hexadecimal digits of a \u escape, or false.
func (c *Cursor) hex4() (rune, bool) {
	if len(c.s)-c.i < 4 {
		return 0, false
	}
	var r rune
	for k := 0; k < 4; k++ {
		d := jsonUnhex(c.s[c.i+k])
		if d < 0 {
			return 0, false
		}
		r = r<<4 | rune(d)
	}
	c.i += 4
	return r, true
}

func (c *Cursor) begin(open byte, list bool) bool {
	if !c.at() {
		return false
	}
	if c.i >= len(c.s) || c.s[c.i] != open {
		return false
	}
	if len(c.frames) >= c.max {
		return c.broke()
	}
	c.i++
	c.frames = append(c.frames, jsonFrame{list: list})
	return true
}

//ergo:wait none
func (c *Cursor) BeginList() bool { return c.begin('[', true) }

//ergo:wait none
func (c *Cursor) BeginObject() bool { return c.begin('{', false) }

// TakeNull consumes null only. A false probe changes no path or list index.
//
//ergo:wait none
func (c *Cursor) TakeNull() bool {
	if c.bad {
		return false
	}
	c.ws()
	if c.i >= len(c.s) || c.s[c.i] != 'n' {
		return false
	}
	c.at()
	if !c.word("null") {
		return c.broke()
	}
	return true
}

// Tag is the string value of the member "_tag" of the object just begun,
// wherever it stands among the members, or false. The member stays: a
// record's decode skips it as a key it does not know. It looks ahead and
// comes back, so it checks nothing: the reads that pass the members do.
func (c *Cursor) readTag() (string, bool) {
	if c.bad {
		return "", false
	}
	save := c.i
	defer func() { c.i = save }()
	for {
		c.ws()
		if c.i < len(c.s) && c.s[c.i] == ',' {
			c.i++
			c.ws()
		}
		if c.i >= len(c.s) || c.s[c.i] != '"' {
			return "", false
		}
		k := c.str()
		c.ws()
		c.i++ // ':'
		c.ws()
		if k == "_tag" && c.i < len(c.s) && c.s[c.i] == '"' {
			v := c.str()
			return v, !c.bad
		}
		c.pass()
	}
}

// More reports whether the innermost list or object has a value left; in
// an object it takes the member's key, which Key gives. It checks the
// punctuation between the values: a comma after each one but the last,
// none before the first or after the last, a string key and its colon,
// and the frame's own closing bracket.
//
//ergo:wait none
func (c *Cursor) More() bool {
	if c.bad {
		return false
	}
	c.ws()
	n := len(c.frames)
	if n == 0 {
		// The root has no commas: More there passes nothing.
		return c.i < len(c.s) && c.s[c.i] != ']' && c.s[c.i] != '}' && c.s[c.i] != ','
	}
	f := &c.frames[n-1]
	if f.due {
		return true // More again before the value it reached is read
	}
	closer := byte('}')
	if f.list {
		closer = ']'
	}
	if c.i >= len(c.s) {
		return c.broke()
	}
	if c.s[c.i] == closer {
		return false
	}
	if f.has {
		if c.s[c.i] != ',' {
			return c.broke()
		}
		c.i++
		c.ws()
		if c.i >= len(c.s) {
			return c.broke()
		}
	}
	if ch := c.s[c.i]; ch == ']' || ch == '}' {
		return c.broke() // a comma before the closing bracket, or the other bracket
	}
	if !f.list {
		if c.s[c.i] != '"' {
			return c.broke()
		}
		k := c.str()
		if c.bad {
			return false
		}
		f.key = k
		f.has = true
		c.ws()
		if c.i >= len(c.s) || c.s[c.i] != ':' {
			return c.broke()
		}
		c.i++
	}
	f.due = true
	return true
}

// Key is the key of the member More reached.
//
//ergo:wait none
func (c *Cursor) Key() string {
	if n := len(c.frames); n > 0 {
		return c.frames[n-1].key
	}
	return ""
}

// Skip passes the next value whole, checking it by JSONOpen's rules at
// the frame's depth.
//
//ergo:wait none
func (c *Cursor) Skip() {
	if !c.at() {
		return
	}
	v := jsonValidator{s: c.s, i: c.i, max: c.max}
	if !v.value(len(c.frames)) {
		c.bad = true
	}
	c.i = v.i
}

// pass moves past the next value unchecked: Tag's look-ahead, which comes
// back to where it began.
func (c *Cursor) pass() {
	c.ws()
	if c.i >= len(c.s) {
		return
	}
	switch c.s[c.i] {
	case '"':
		c.i++
		for c.i < len(c.s) {
			switch c.s[c.i] {
			case '\\':
				c.i += 2
				continue
			case '"':
				c.i++
				return
			}
			c.i++
		}
	case '{', '[':
		depth := 0
		for c.i < len(c.s) {
			switch c.s[c.i] {
			case '"':
				c.pass()
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					c.i++
					return
				}
			}
			c.i++
		}
	default:
		for c.i < len(c.s) {
			switch c.s[c.i] {
			case ',', ']', '}', ' ', '\t', '\n', '\r':
				return
			}
			c.i++
		}
	}
}

// End closes the innermost list or object, passing (and checking) what is
// left of it; Path is its place again.
//
//ergo:wait none
func (c *Cursor) End() {
	n := len(c.frames)
	for c.More() {
		c.Skip()
	}
	if n == 0 {
		if c.i < len(c.s) {
			c.i++
		}
		return
	}
	if !c.bad {
		c.i++ // the closing bracket More stopped at
	}
	c.frames = c.frames[:n-1]
}

// The reads of std json's Cursor give the value and set Wrong, which says
// that the read met a value of another kind (or, for Tag, an object with
// no "_tag"), so the Reader's Ergo code builds its failure with no Option
// box per read.

// Wrong reports that the last value read was not of the kind asked for.
//
//ergo:wait none
func (c *Cursor) Wrong() bool { return c.wrong }

//ergo:wait none
func (c *Cursor) Bool() bool {
	v, ok := c.readBool()
	c.wrong = !ok
	return v
}

//ergo:wait none
func (c *Cursor) Int() int64 {
	v, ok := c.readInt()
	c.wrong = !ok
	return v
}

//ergo:wait none
func (c *Cursor) Uint() uint64 {
	v, ok := c.readUint()
	c.wrong = !ok
	return v
}

//ergo:wait none
func (c *Cursor) Float() float64 {
	v, ok := c.readFloat()
	c.wrong = !ok
	return v
}

//ergo:wait none
func (c *Cursor) String() string {
	v, ok := c.readString()
	c.wrong = !ok
	return v
}

// StringBytes is into with the next string's bytes added, as String reads
// them; into is given back unchanged when the next value is no string.
//
//ergo:wait none
func (c *Cursor) StringBytes(into []byte) []byte {
	if !c.at() || c.i >= len(c.s) || c.s[c.i] != '"' {
		c.wrong = true
		return into
	}
	out := c.strBytes(into)
	c.wrong = c.bad
	return out
}

// The kinds Kind reports, in the order of the prelude's WireKind.
const (
	JSONKindNull = iota
	JSONKindBool
	JSONKindNumber
	JSONKindString
	JSONKindList
	JSONKindObject
	JSONKindEnd
)

// Kind is the kind of the next value, which it leaves: the text is
// validated, so its first byte decides.
//
//ergo:wait none
func (c *Cursor) Kind() int {
	c.ws()
	if c.bad || c.i >= len(c.s) {
		return JSONKindEnd
	}
	switch c.s[c.i] {
	case 'n':
		return JSONKindNull
	case 't', 'f':
		return JSONKindBool
	case '"':
		return JSONKindString
	case '[':
		return JSONKindList
	case '{':
		return JSONKindObject
	case ']', '}', ',':
		return JSONKindEnd
	}
	return JSONKindNumber
}

// Number is the spelling of the next number, unparsed.
//
//ergo:wait none
func (c *Cursor) Number() string {
	if !c.at() {
		c.wrong = true
		return ""
	}
	v, ok := c.number()
	c.wrong = !ok
	return v
}

//ergo:wait none
func (c *Cursor) Tag() string {
	v, ok := c.readTag()
	c.wrong = !ok
	return v
}
