package v1

import (
	"testing"
	"testing/fstest"
)

// TestCallbacksOnly: Body.CallbacksOnly is read from a body's Go source
// (callbacksOnly). RefModify, sync.Modify's body, has it: its only unknown
// code is its callback, so the checker's footprint takes its call as the
// callback's frame (check.callbackCall; FORK POLL-LEAF). Each refused body
// below adds one thing a caller's entry poll must cover: a goroutine, a
// call of a function value it did not take, an interface method, another
// package's function, a callback of a helper rather than its own, or a
// hidden task. Mutants: f7p-cbonly-go (a go statement allowed) and
// f7p-cbonly-field (any Lock accepted) fail here.
func TestCallbacksOnly(t *testing.T) {
	if b, err := BodyIn(Path, "RefModify"); err != nil || !b.CallbacksOnly {
		t.Errorf("RefModify: CallbacksOnly %v (%v), want true", b.CallbacksOnly, err)
	}
	src := `package p

import (
	"strings"
	"sync"
	"os"
	rt "ergo.local/prototype/runtime/rt"
)

type Box struct {
	mu   sync.Mutex
	lk   interface{ Lock(); Unlock() }
	v    int
	hook func()
}

func (b *Box) check() { if b.v < 0 { panic("bad") } }

func helper(f func() int) int { return f() }

func Good(b *Box, f func(v int) int) int {
	rt.PointRunning(nil)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.check()
	b.v = f(len(strings.TrimSpace("x")))
	return b.v
}
func Spawns(b *Box, f func(v int) int) int { go f(1); return 0 }
func Hooks(b *Box, f func(v int) int) int { b.hook(); return f(1) }
func Iface(b *Box, f func(v int) int) int { b.lk.Lock(); defer b.lk.Unlock(); return f(1) }
func Host(b *Box, f func(v int) int) int { os.Exit(f(1)); return 0 }
func Passes(b *Box, f func() int) int { return helper(f) }
func NoFunc(b *Box) int { b.check(); return b.v }
`
	decls, err := parseDeclsIn(fstest.MapFS{"p.go": {Data: []byte(src)}}, false, "example.com/p")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"Good": true, "Spawns": false, "Hooks": false, "Iface": false, "Host": false, "Passes": false, "NoFunc": false}
	for name, w := range want {
		g, ok := decls[name]
		if !ok {
			t.Fatalf("no decl %s", name)
		}
		b, err := goShape(g.fn.Type, g.q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := callbacksOnly(g, b); got != w {
			t.Errorf("%s: callbacksOnly %v, want %v", name, got, w)
		}
	}
}
