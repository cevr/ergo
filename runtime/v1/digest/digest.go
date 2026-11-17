package digest

// The Go bodies of the std packages hex, base64, sha256 and crc32 (docs/
// spec/stdlib.md, encodings and digests; G3 std-digest). Ergo's string
// holds bytes (types.md, Strings 1), so each body takes and returns
// strings: Go's own function runs on the bytes, valid UTF-8 or not. Each is
// marked pure: encoding/hex, encoding/base64, crypto/sha256 and hash/crc32
// are in PureImports, and none reads host state.
//
// Prior art: Gleam's gleam/crypto.hash and bit_array.base16_encode work on
// BitArrays; Elixir's :crypto.hash/2 and Base.encode16/1 on binaries, which
// are Elixir's strings, as Ergo's strings are bytes; Effect's Encoding
// module works on Uint8Array or string.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash/crc32"
	"strconv"
)

// HexMalformed is hex.Malformed: the failure of a text that is not
// hexadecimal, at Offset. The lowering binds hex.Malformed to this Go type
// (docs/spec/stdlib.md, Types 4).
type HexMalformed struct{ Offset int }

// Error is the failure's text: its Ergo name and fields.
func (m HexMalformed) Error() string {
	return "hex.Malformed{Offset:" + strconv.Itoa(m.Offset) + "}"
}

// Base64Malformed is base64.Malformed: the failure of a text that is not
// base64, at Offset (Go's CorruptInputError).
type Base64Malformed struct{ Offset int }

// Error is the failure's text: its Ergo name and fields.
func (m Base64Malformed) Error() string {
	return "base64.Malformed{Offset:" + strconv.Itoa(m.Offset) + "}"
}

// HexEncode is hex.EncodeToString of the bytes of s.
//
//ergo:pure
//ergo:wait none
func HexEncode(s string) string { return hex.EncodeToString([]byte(s)) }

// HexDecode is the bytes hex.DecodeString reads from s, or HexMalformed at
// the first byte that is not a hex digit, else at len(s) for an odd
// length. Go's InvalidByteError names the byte, not its index, and Go
// checks the bytes in order before the length, so the first non-digit is
// the byte it reports.
//
//ergo:pure
//ergo:wait none
func HexDecode(s string) (string, error) {
	b, err := hex.DecodeString(s)
	if err == nil {
		return string(b), nil
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return "", HexMalformed{Offset: i}
		}
	}
	return "", HexMalformed{Offset: len(s)}
}

// Base64StdEncode is base64.StdEncoding.EncodeToString of the bytes of s.
//
//ergo:pure
//ergo:wait none
func Base64StdEncode(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// Base64URLEncode is base64.URLEncoding.EncodeToString of the bytes of s.
//
//ergo:pure
//ergo:wait none
func Base64URLEncode(s string) string { return base64.URLEncoding.EncodeToString([]byte(s)) }

// Base64StdDecode is the bytes base64.StdEncoding.DecodeString reads from
// s, or Base64Malformed at Go's CorruptInputError offset.
//
//ergo:pure
//ergo:wait none
func Base64StdDecode(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		off, _ := err.(base64.CorruptInputError)
		return "", Base64Malformed{Offset: int(off)}
	}
	return string(b), nil
}

// Base64URLDecode is the bytes base64.URLEncoding.DecodeString reads from
// s, or Base64Malformed at Go's CorruptInputError offset.
//
//ergo:pure
//ergo:wait none
func Base64URLDecode(s string) (string, error) {
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		off, _ := err.(base64.CorruptInputError)
		return "", Base64Malformed{Offset: int(off)}
	}
	return string(b), nil
}

// Sha256Sum is the 32 bytes of sha256.Sum256 of the bytes of s.
//
//ergo:pure
//ergo:wait none
func Sha256Sum(s string) string {
	d := sha256.Sum256([]byte(s))
	return string(d[:])
}

// sha256Digest is what Go's sha256.New returns beyond hash.Hash: its
// state saved as bytes and restored from them (encoding.BinaryAppender
// and BinaryUnmarshaler, named here as a local interface, since a pure
// body's file imports neither hash nor encoding).
type sha256Digest interface {
	Write(p []byte) (int, error)
	Sum(b []byte) []byte
	AppendBinary(b []byte) ([]byte, error)
	UnmarshalBinary(b []byte) error
}

// Sha256Start is the saved state of an empty SHA-256 digest: the 108
// bytes Go's crypto/sha256 marshals itself to (a magic, the 8 chaining
// words, the partial block and the length), std sha256.New's State.
//
//ergo:pure
//ergo:wait none
func Sha256Start() string {
	b, _ := sha256.New().(sha256Digest).AppendBinary(make([]byte, 0, 108))
	return string(b)
}

// Sha256Write is the saved state after the bytes of data follow those
// of state.
//
//ergo:pure
//ergo:wait none
func Sha256Write(state, data string) string {
	// Restore: a new digest in the saved state, then data. The state and
	// data share one buffer, whose room the saved state reuses; a pure body calls no
	// helper of its package, so Sha256Write and Sha256Finish each spell it.
	// The state is one std sha256.State made by these bodies, so a restore
	// never fails; one that does is a defect.
	buf := make([]byte, len(state)+len(data), max(len(state)+len(data), len(state)+sha256.Size))
	copy(buf, state)
	copy(buf[len(state):], data)
	d := sha256.New().(sha256Digest)
	if err := d.UnmarshalBinary(buf[:len(state)]); err != nil {
		panic("sha256.State: " + err.Error())
	}
	d.Write(buf[len(state):])
	b, _ := d.AppendBinary(buf[:0])
	return string(b)
}

// Sha256Finish is the digest, 32 raw bytes, of the bytes of state
// followed by data: Write then Sum with one restore.
//
//ergo:pure
//ergo:wait none
func Sha256Finish(state, data string) string {
	// Restore: a new digest in the saved state, then data. The state and
	// data share one buffer, whose room the sum reuses; a pure body calls no
	// helper of its package, so Sha256Write and Sha256Finish each spell it.
	// The state is one std sha256.State made by these bodies, so a restore
	// never fails; one that does is a defect.
	buf := make([]byte, len(state)+len(data), max(len(state)+len(data), len(state)+sha256.Size))
	copy(buf, state)
	copy(buf[len(state):], data)
	d := sha256.New().(sha256Digest)
	if err := d.UnmarshalBinary(buf[:len(state)]); err != nil {
		panic("sha256.State: " + err.Error())
	}
	d.Write(buf[len(state):])
	return string(d.Sum(buf[:0]))
}

// Crc32Checksum is crc32.ChecksumIEEE of the bytes of s.
//
//ergo:pure
//ergo:wait none
func Crc32Checksum(s string) uint32 { return crc32.ChecksumIEEE([]byte(s)) }

// Crc32Update is crc32.Update(crc, crc32.IEEETable, the bytes of s).
//
// It reads s through a buffer of 512 bytes, so a long s is not copied to
// a new slice first (FD1-g3: a bench that sums its answers allocated each
// answer once more). The buffer escapes (crc32.Update reaches the arch
// code through a function value), so it is one small allocation; a pool
// would need sync, which a pure function's file may not import. A string
// no longer than the buffer is converted as it is: that allocates only
// its own bytes.
//
//ergo:pure
//ergo:wait none
func Crc32Update(crc uint32, s string) uint32 {
	if len(s) <= 512 {
		return crc32.Update(crc, crc32.IEEETable, []byte(s))
	}
	var buf [512]byte
	for len(s) > 0 {
		n := copy(buf[:], s)
		crc = crc32.Update(crc, crc32.IEEETable, buf[:n])
		s = s[n:]
	}
	return crc
}
