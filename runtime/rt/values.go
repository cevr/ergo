package rt

// values is an immutable list of context values (G1). A task shares its list
// with every child it starts, so a child sees the values in force when it was
// started and no later change.
type values struct {
	key, value any
	next       *values
}

// Context is an open context-value region of one task, the runtime side of
// `with(trace.Span(…), log.Annotate(…)) { … }` (G1).
type Context struct {
	t    *Task
	prev *values
}

// WithValue binds key to value for t and every task t starts until End. An
// inner binding of the same key shadows the outer one. Call it and End from
// the task's own goroutine, on every path.
func (t *Task) WithValue(key, value any) Context {
	prev := t.values
	t.values = &values{key: key, value: value, next: prev}
	return Context{t: t, prev: prev}
}

// Slot is the storage of one value binding that its owner keeps, so
// Bind allocates nothing: a runtime/v1 actor keeps one in the Actor to
// bind itself to its runner's task.
type Slot struct{ v values }

// Bind is WithValue with the binding's storage in b, which must stay
// unchanged until End.
func (t *Task) Bind(b *Slot, key, value any) Context {
	prev := t.values
	b.v = values{key: key, value: value, next: prev}
	t.values = &b.v
	return Context{t: t, prev: prev}
}

// End restores the values in force before WithValue. Tasks already started
// keep the values they inherited.
func (c Context) End() { c.t.values = c.prev }

// Values calls f for each value bound for t now, innermost first, shadowed
// ones included. Call it from t's own goroutine. A task's values come down
// its ancestry: each task starts with its parent's values in force at the
// fork. A defect's report prints those in force where it happened (G2), and
// their keys are not known to the reader in advance, so Value cannot find
// them.
func (t *Task) Values(f func(key, value any)) {
	for v := t.values; v != nil; v = v.next {
		f(v.key, v.value)
	}
}

// Value returns the innermost value bound to key, or nil.
func (t *Task) Value(key any) any {
	for v := t.values; v != nil; v = v.next {
		if v.key == key {
			return v.value
		}
	}
	return nil
}

// SliceCut is a two-index cut s[low:high] of a slice with Ergo's bound:
// high is checked against len(s), never against spare capacity
// (docs/spec/types.md, Bindings: Slice bounds). Go's own cut checks the
// high bound against cap(s), which would let a cut reach into capacity
// past the value's length. A high bound past len(s) takes Go's own
// full-slice form with len(s) as the max, so it shears at the same Go
// bounds defect; a valid cut keeps Go's capacity, so reslicing a buffer
// (b = b[0:n-1]) and the owned storeback paths still append in place.
//
// The lowering calls this at an unproved two-index cut of a slice with a
// written high bound (expr.go, sliceExpr; ir_slice.go, sliceOf). The body
// is small enough for gc to inline, so a valid cut costs no call.
func SliceCut[S ~[]E, E any](s S, low, high int) S {
	if high <= len(s) {
		return s[low:high]
	}
	return s[low:high:len(s)]
}
