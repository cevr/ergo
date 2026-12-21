package eval

import "testing"

// TestReservedRoomIsANumber is a growth guard over counted work (coll.go,
// backing.room): slices.WithCapacity of std dense's largest room, 4294967295
// rows, spends the steps and value bytes WithCapacity(1) spends, and
// dense's room reads that capacity back, before and after an append that
// fits. Room held as slots would exhaust the budget at dense's limit,
// where dense.Put reserves it. Mutants only it kills
// (testdata/mutants.json): eval-withcapacity-allocates-slots.
func TestReservedRoomIsANumber(t *testing.T) {
	pkg := checked(t, "import slices\n\ntest T {\n\tassert slices.WithCapacity[int](1).Len() == 0\n}\n")
	in := &interp{budget: DefaultBudget()}
	fr := in.newFrame(pkg, pkg.Tests[0].Decl)
	reserve := func(n int64) (Value, int64, int64) {
		in.steps, in.bytes = 0, 0
		v, ab := loadedNatives().std["slices.WithCapacity"](in, fr, fr.decl, nil, []Value{n})
		if ab != nil {
			t.Fatalf("WithCapacity(%d): %s", n, ab.msg)
		}
		return v, in.steps, in.bytes
	}
	_, s1, b1 := reserve(1)
	big, s2, b2 := reserve(4294967295)
	if s1 != s2 || b1 != b2 {
		t.Errorf("WithCapacity spends %d steps and %d bytes for room 1, %d and %d for room 4294967295", s1, b1, s2, b2)
	}
	room := func(v Value) int64 {
		r, ab := loadedNatives().std["dense.room"](in, fr, fr.decl, nil, []Value{v})
		if ab != nil {
			t.Fatalf("room: %s", ab.msg)
		}
		return r.(int64)
	}
	if r := room(big); r != 4294967295 {
		t.Errorf("room of WithCapacity(4294967295) is %d", r)
	}
	grown, ab := in.appendTo(fr, fr.decl, big.(sliceV), int64(7), nil)
	if ab != nil {
		t.Fatal(ab.msg)
	}
	if r := room(grown); r != 4294967295 {
		t.Errorf("room after an append that fits is %d", r)
	}
}
