package stdlib_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestStdHmacLaws is the ledger's runner for std hmac's laws (SSR WEB3):
// the reference interpreter evaluates the package's own laws, in process,
// as ergo check does, and each must pass on its seeded cases. Rfc4231's
// cases are RFC 4231's seven test cases, two with a key longer than the
// block.
func TestStdHmacLaws(t *testing.T) {
	pkg, err := check.Std.Import("hmac")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := eval.Run(pkg, eval.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	passed := func(name string) func(t *testing.T) {
		return func(t *testing.T) {
			for _, r := range rep.Results {
				if r.Name == "law "+name {
					if r.Status != eval.Passed {
						t.Fatalf("law %s: %v %s", name, r.Status, r.Reason)
					}
					return
				}
			}
			t.Fatalf("law %s did not run: %+v", name, rep.Results)
		}
	}
	lawledger.Run(t, map[string]lawledger.Law{
		"hmac Rfc4231":          {Statement: `Rfc4231(pick int) { rfc4231(pick) }`, Check: passed("Rfc4231")},
		"hmac EqualIsSameBytes": {Statement: `EqualIsSameBytes(s string, at int, by int) { equalIsSameBytes(s, at, by) }`, Check: passed("EqualIsSameBytes")},
		"hmac KeyedMacIsSum":    {Statement: `KeyedMacIsSum(key string, message string, long bool) { let k = if long { strings.Repeat(key+"k", 70) } else { key } Keyed(k).Mac(message) == Sum(k, message) }`, Check: passed("KeyedMacIsSum")},
	})
}

// TestStdHmacMatchesGo holds hmac.Sum to Go's crypto/hmac with
// crypto/sha256, in process: a seeded generator draws keys and messages
// of every byte value, with lengths across the block's edges (a key of
// 63, 64 and 65 bytes, which a key one byte past the block hashes), the
// reference interpreter runs a program that prints each mac in hex, and
// the test computes Go's. A failure prints the seed, the inputs and both
// macs; ERGO_HMAC_SEED=N replays a seed. Mutant (stdlib ledger
// hmac-block-key-hashed): a key of exactly BlockSize bytes hashed, which
// RFC 4231's cases (keys of 4 to 25 and 131 bytes) do not reach.
func TestStdHmacMatchesGo(t *testing.T) {
	seeds := []uint64{1, 2, 3}
	if s := os.Getenv("ERGO_HMAC_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = []uint64{v}
	}
	for _, seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 0x4d4143))
		type pair struct{ key, msg []byte }
		var cases []pair
		for range 12 {
			kl := []int{0, 1, r.IntN(64), 63, 64, 65, 128, 129 + r.IntN(70)}[r.IntN(8)]
			ml := []int{0, r.IntN(64), 55, 56, 64, 119, 120, r.IntN(300)}[r.IntN(8)]
			cases = append(cases, pair{randBytes(r, kl), randBytes(r, ml)})
		}
		var src strings.Builder
		src.WriteString("import hex\nimport hmac\nimport strings\n\nfunc main() needs Console {\n")
		for _, c := range cases {
			fmt.Fprintf(&src, "\tConsole.Println(hex.Encode(hmac.Sum(%s, %s)))\n", bytesLit(c.key), bytesLit(c.msg))
		}
		src.WriteString("}\n")
		out := runMain(t, src.String())
		got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(got) != len(cases) {
			t.Fatalf("seed %d: %d lines for %d cases:\n%s", seed, len(got), len(cases), out)
		}
		for i, c := range cases {
			m := hmac.New(sha256.New, c.key)
			m.Write(c.msg)
			if want := hex.EncodeToString(m.Sum(nil)); got[i] != want {
				t.Errorf("seed %d case %d (key %d bytes %x, message %d bytes %x):\nergo %s\ngo   %s\nreplay: ERGO_HMAC_SEED=%d go test -run 'TestStdHmacMatchesGo' ./internal/sketch/stdlib",
					seed, i, len(c.key), c.key, len(c.msg), c.msg, got[i], want, seed)
			}
		}
	}
}

// TestStdHmacEqualIsConstantWork holds hmac.Equal to constant work by
// counting it, never by timing it: the reference interpreter's step count
// of a program that compares a mac with a text that differs from it at
// its first byte, at a middle byte and at its last byte is the same for
// each. Mutant (stdlib ledger hmac-equal-early-exit): a compare that
// returns at the first difference does fewer steps for an early one.
func TestStdHmacEqualIsConstantWork(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 0x4d4143))
	a := randBytes(r, 32)
	var steps []int64
	for _, at := range []int{0, 16, 31} {
		b := append([]byte(nil), a...)
		b[at] ^= 0x80
		src := fmt.Sprintf("import hmac\nimport strings\n\nfunc main() needs Console {\n\tConsole.Println(\"\\(hmac.Equal(%s, %s))\")\n}\n", bytesLit(a), bytesLit(b))
		exit := runMainExit(t, src)
		if exit.Stdout != "false\n" {
			t.Fatalf("Equal with a difference at %d printed %q", at, exit.Stdout)
		}
		steps = append(steps, exit.Steps)
	}
	for i := 1; i < len(steps); i++ {
		if steps[i] != steps[0] {
			t.Fatalf("Equal's work depends on where the texts differ: steps %v for a difference at byte 0, 16, 31", steps)
		}
	}
}

func randBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.IntN(256))
	}
	return b
}

// bytesLit is an Ergo expression for the bytes of b: an Ergo string
// literal holds no raw byte.
func bytesLit(b []byte) string {
	var s strings.Builder
	s.WriteString("strings.FromBytes([]byte{")
	for i, c := range b {
		if i > 0 {
			s.WriteString(", ")
		}
		s.WriteString(strconv.Itoa(int(c)))
	}
	s.WriteString("})")
	return s.String()
}

func runMainExit(t *testing.T, src string) eval.Exit {
	t.Helper()
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, ds := check.Check("main", []*syntax.File{f}, nil)
	if len(ds) > 0 {
		t.Fatalf("check: %v\n%s", ds, src)
	}
	exit, err := eval.RunMain(pkg, eval.DefaultBudget(), eval.Process{})
	if err != nil {
		t.Fatal(err)
	}
	if exit.Skipped != "" || exit.Incomplete != "" || exit.Status != 0 {
		t.Fatalf("main: skipped %q, incomplete %q, status %d, stderr %s\n%s", exit.Skipped, exit.Incomplete, exit.Status, exit.Stderr, src)
	}
	return exit
}

func runMain(t *testing.T, src string) string {
	t.Helper()
	return runMainExit(t, src).Stdout
}
