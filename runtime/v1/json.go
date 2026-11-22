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
	return &Cursor{s: text}, nil
}

// JSONOpenChecked is JSONOpen in one pass (JSON-VALUE-DECODE): it checks
// only maxBytes, and gives a Cursor whose reads check the grammar of each
// token, separator and skipped value they take, so a decode reads the text
// once. JSONSettle then gives what JSONOpen gives for the text: nil when
// the cursor took the whole text and met no break, else JSONOpen's own
// answer, its offset and reason. A decode that settles, after its value or
// its failure, is the two-phase decode: no value comes from a text that is
// not JSON, and a text that is not JSON fails as JSONOpen fails it.
//
//ergo:wait none
func JSONOpenChecked(text string, maxBytes int, maxDepth int) (*Cursor, error) {
	if maxBytes > 0 && len(text) > maxBytes {
		return nil, JSONMalformed{Offset: maxBytes, Reason: "the text is longer than MaxBytes " + strconv.Itoa(maxBytes)}
	}
	if maxDepth <= 0 {
		maxDepth = JSONDefaultDepth
	}
	return &Cursor{s: text, check: true, max: maxDepth}, nil
}

// JSONSettle is nil when c, a checked Cursor, read its text whole as one
// value and met no break; else JSONOpen's answer for the text (nil when
// the text is JSON: the decode's own failure stands).
//
//ergo:wait none
func JSONSettle(c *Cursor) error {
	if c.check && !c.bad {
		c.ws()
		// A read that fails takes nothing, so a text of white space only
		// is the one a failed root read leaves with c.i at its end.
		if c.root && len(c.frames) == 0 && c.i == len(c.s) && !jsonBlank(c.s) {
			return nil
		}
	}
	if _, err := JSONOpen(c.s, 0, c.max); err != nil {
		return err
	}
	return nil
}

// JSONIsNumber reports that text is one JSON number, with nothing around
// it: the texts JSONOpen accepts whose one value is a number and that have
// no white space.
//
//ergo:wait none
func JSONIsNumber(text string) bool {
	if text == "" {
		return false // num reads the first byte
	}
	v := jsonValidator{s: text}
	return v.num() && v.i == len(text)
}

// jsonBlank reports that s is white space only.
func jsonBlank(s string) bool {
	v := jsonValidator{s: s}
	v.ws()
	return v.i == len(s)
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

// Cursor reads a text JSONOpen validated, for std json's Reader: each read
// takes the next value of the innermost open list or object, or the root.
// A read of the wrong kind gives false and leaves the value, which the
// caller's decode then abandons. Path is the place of the value last read
// or begun, built only when asked (a failure's path).
type Cursor struct {
	s      string
	i      int
	frames []jsonFrame
	root   bool // the root value has been read or begun
	wrong  bool // the last read met a value of another kind
	// check: the text was not validated (JSONOpenChecked), so each read
	// checks what it takes; bad: a read met a break of the grammar (the
	// decode goes on or fails, and JSONSettle finds the break); max: the
	// nesting limit.
	check bool
	bad   bool
	max   int
}

// jsonFrame is an open list or object: for a list, how many elements were
// read or begun; for an object, the key of the member More last reached.
// Has says that the frame has a current element. Ready and pos say that
// a More returned true and left the cursor at pos, at the element it
// reached: an element is read only there (the prelude's Reader), so a
// read anywhere else fails (wrong) and takes nothing, at the place of
// the element it would have read. A wrong read takes nothing either, so
// the element stays ready for the next read or Skip.
type jsonFrame struct {
	list  bool
	n     int
	key   string
	has   bool
	ready bool
	pos   int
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

// at starts a value: its place becomes the frame's current element. It
// is false when no More made the element ready, and the read then takes
// nothing.
func (c *Cursor) at() bool {
	c.ws()
	if n := len(c.frames); n > 0 {
		f := &c.frames[n-1]
		if f.list {
			f.n++
		}
		f.has = true
		return f.ready && f.pos == c.i
	}
	c.root = true
	return true
}

// waiting is true when the innermost frame has no element a More reached
// at the cursor: a probe (Kind, TakeNull) sees no value there.
func (c *Cursor) waiting() bool {
	n := len(c.frames)
	return n > 0 && !(c.frames[n-1].ready && c.frames[n-1].pos == c.i)
}

// reach makes the element at the cursor the one More reached.
func (c *Cursor) reach() {
	if n := len(c.frames); n > 0 {
		c.ws()
		c.frames[n-1].ready, c.frames[n-1].pos = true, c.i
	}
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

// number is the text of the number at the cursor, taken, or false.
func (c *Cursor) number() (string, bool) {
	start := c.i
	if c.check {
		if c.i >= len(c.s) || !(c.s[c.i] == '-' || c.s[c.i] >= '0' && c.s[c.i] <= '9') {
			return "", false
		}
		v := jsonValidator{s: c.s, i: c.i}
		if !v.num() {
			c.bad = true
			return "", false
		}
		c.i = v.i
		return c.s[start:c.i], true
	}
	for c.i < len(c.s) {
		switch ch := c.s[c.i]; {
		case ch >= '0' && ch <= '9', ch == '-', ch == '+', ch == '.', ch == 'e', ch == 'E':
			c.i++
			continue
		}
		break
	}
	return c.s[start:c.i], c.i > start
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
	return c.str(), true
}

// str takes the string at the cursor, its escapes read: the bytes of the
// text as they are, valid UTF-8 or not (a string holds bytes), \udc80 to
// \udcff as the byte JSONAppendString escaped, and any other lone
// surrogate as U+FFFD (encoding/json's rule).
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
		if ch == '\\' {
			break
		}
		if ch < 0x20 && c.check {
			c.bad = true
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
	for c.i < len(c.s) && c.s[c.i] != '"' && c.s[c.i] != '\\' {
		if c.s[c.i] < 0x20 && c.check {
			c.bad = true
		}
		c.i++
	}
	return c.unescape(append(dst, c.s[start:c.i]...))
}

// unescape reads the rest of the string at the cursor, from c.i to its
// closing quote, which it takes, and gives b with its bytes added, its
// escapes read as str reads them.
func (c *Cursor) unescape(b []byte) []byte {
	for c.i < len(c.s) {
		ch := c.s[c.i]
		switch {
		case ch == '"':
			c.i++
			return b
		case ch == '\\':
			c.i++
			if c.i >= len(c.s) {
				c.bad = true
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
			case 'u':
				r := c.hex4()
				if r >= 0xD800 && r < 0xDC00 && len(c.s)-c.i >= 6 && c.s[c.i] == '\\' && c.s[c.i+1] == 'u' {
					save := c.i
					c.i += 2
					if r2 := c.hex4(); r2 >= 0xDC00 && r2 < 0xE000 {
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
			case '"', '\\', '/':
				b = append(b, e)
			default:
				c.bad = true // JSONOpen refuses any other escape
				b = append(b, e)
			}
		default:
			if ch < 0x20 && c.check {
				c.bad = true
			}
			b = append(b, ch)
			c.i++
		}
	}
	c.bad = true // the text ends inside the string
	return b
}

func (c *Cursor) hex4() rune {
	if len(c.s)-c.i < 4 {
		c.bad = true
		c.i = len(c.s)
		return utf8.RuneError
	}
	var r rune
	for k := 0; k < 4; k++ {
		h := jsonUnhex(c.s[c.i+k])
		if h < 0 {
			c.bad = true
		}
		r = r<<4 | rune(h&0xf)
	}
	c.i += 4
	return r
}

func (c *Cursor) begin(open byte, list bool) bool {
	if !c.at() || c.i >= len(c.s) || c.s[c.i] != open {
		return false
	}
	if c.check && len(c.frames) >= c.max {
		// Too deep: refuse the list or object, so that a decode stops here
		// instead of going down a text JSONOpen would refuse.
		c.bad = true
		return false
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
	c.ws()
	if c.waiting() || c.i >= len(c.s) || c.s[c.i] != 'n' {
		return false
	}
	c.at()
	if c.check {
		if !c.word("null") {
			c.bad = true
		}
		return true
	}
	c.i += len("null") // JSONOpen already validated this value.
	return true
}

// Tag is the string value of the member "_tag" of the object just begun,
// wherever it stands among the members, or false. The member stays: a
// record's decode skips it as a key it does not know.
func (c *Cursor) readTag() (string, bool) {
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
			return c.str(), true
		}
		c.skip()
	}
}

// More reports whether the innermost list or object has a value left; in
// an object it takes the member's key, which Key gives.
//
//ergo:wait none
func (c *Cursor) More() bool {
	// Asked again before a read: the same element. Not after a break
	// (bad), which ends every frame: a checked TakeNull of "nul" sets bad
	// and takes nothing, and a decode that goes on (a Value's null case
	// returns Null whatever TakeNull says) would get the same element
	// forever, a list growing without bound (TestJSONStreamAgrees, 892).
	if !c.bad && !c.waiting() && len(c.frames) > 0 {
		return true
	}
	if c.check {
		return c.moreChecked()
	}
	c.ws()
	if c.i < len(c.s) && c.s[c.i] == ',' {
		c.i++
		c.ws()
	}
	if c.i >= len(c.s) || c.s[c.i] == ']' || c.s[c.i] == '}' {
		return false
	}
	if n := len(c.frames); n > 0 && !c.frames[n-1].list {
		f := &c.frames[n-1]
		f.key = c.str()
		f.has = true
		c.ws()
		c.i++ // ':'
	}
	c.reach()
	return true
}

// moreChecked is More on a text not validated: between two elements a
// comma, after the last the frame's own closer (which End takes), and a
// member's key is a string with a colon after it.
// A break sets bad and ends the frame.
func (c *Cursor) moreChecked() bool {
	c.ws()
	n := len(c.frames)
	if n == 0 || c.i >= len(c.s) {
		c.bad = true
		return false
	}
	f := &c.frames[n-1]
	closer := byte('}')
	if f.list {
		closer = ']'
	}
	ch := c.s[c.i]
	if ch == closer {
		return false
	}
	if f.has {
		if ch != ',' {
			c.bad = true
			return false
		}
		c.i++
		c.ws()
		if c.i >= len(c.s) {
			c.bad = true
			return false
		}
		ch = c.s[c.i]
	}
	// A list element that is a comma or a closer (a trailing comma, a
	// closer of the other kind) needs no check here: every read of it
	// fails (Kind is end, Skip's check fails), so the decode fails with
	// the list still open and JSONSettle asks JSONOpen.
	if !f.list {
		if ch != '"' {
			c.bad = true
			return false
		}
		f.key = c.str()
		f.has = true
		c.ws()
		if c.i >= len(c.s) || c.s[c.i] != ':' {
			c.bad = true
			return false
		}
		c.i++
	}
	c.reach()
	return true
}

// skipChecked passes the next value whole, checking it as JSONOpen does,
// at the depth of the frames open around it.
func (c *Cursor) skipChecked() {
	c.ws()
	v := jsonValidator{s: c.s, i: c.i, max: c.max}
	if !v.value(len(c.frames)) {
		c.bad = true
		c.i = len(c.s)
		return
	}
	c.i = v.i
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

// Skip passes the next value whole.
//
//ergo:wait none
func (c *Cursor) Skip() {
	if !c.at() {
		return
	}
	if c.check {
		c.skipChecked()
		return
	}
	c.skip()
}

// SkipText is Skip, giving the text of the value it passed, as the input
// spells it (a substring: no copy); "" at the end of a list or object.
//
//ergo:wait none
func (c *Cursor) SkipText() string {
	if !c.at() { // at passes the white space before the value
		return "" // no More reached it: Skip's rule, it takes nothing
	}
	start := c.i
	if c.check {
		c.skipChecked()
	} else {
		c.skip()
	}
	if c.bad || c.i <= start {
		return ""
	}
	return c.s[start:c.i]
}

func (c *Cursor) skip() {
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
				c.skip()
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

// End closes the innermost list or object, passing what is left of it;
// Path is its place again.
//
//ergo:wait none
func (c *Cursor) End() {
	if c.check {
		c.endChecked()
		return
	}
	for c.More() {
		c.skip()
	}
	if c.i < len(c.s) {
		c.i++
	}
	if n := len(c.frames); n > 0 {
		c.frames = c.frames[:n-1]
	}
}

// endChecked is End on a text not validated: the members left are
// checked as they are passed, and the frame's own closer must follow.
func (c *Cursor) endChecked() {
	if !c.waiting() && len(c.frames) > 0 {
		c.at() // the element a More reached and no read took
		c.skipChecked()
	}
	for c.moreChecked() {
		c.at() // the element begins, as Skip begins it, so a comma follows
		c.skipChecked()
	}
	n := len(c.frames)
	if n == 0 {
		c.bad = true
		return
	}
	closer := byte('}')
	if c.frames[n-1].list {
		closer = ']'
	}
	if !c.bad && c.i < len(c.s) && c.s[c.i] == closer {
		c.i++
	} else {
		c.bad = true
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
	c.wrong = false
	return c.strBytes(into)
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
	if c.waiting() || c.i >= len(c.s) {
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
