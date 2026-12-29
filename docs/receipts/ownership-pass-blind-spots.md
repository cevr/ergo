# Receipt: what the ownership pass does not see

The self-hosted checker's ownership pass (compiler/check/diag/flow.ergo) refuses a use of a resource after its hand-off and a resource nobody releases. Where it cannot read a value or does not walk a form, it says nothing. This receipt counts those places by form over std and compiler, and tries one ownership error behind each form.

Of the 29 forms, 19 admit an error, 7 refuse it, and 3 have no site in std or compiler. 11 of the 19 fail for one cause: a call of an operation that a capability includes from another (`type wide { ..Net, more() }`, then `wide.Dial(1)`) has no type in the self-hosted checker, so the resource it gives has no owner. That cause was found by the fixtures; how many of the counted sites it explains was not counted.

A count is of places where the pass is silent. It is not a count of errors: no error was looked for at the sites themselves.

## How it was counted

Measured 2026-12-28 on hel (Linux/amd64) at `2021d003f8` with the `-gaps` flag this receipt's change adds, over 146 package folders of std and 155 of compiler, tests included, testdata and std/gostd left out.

command: bin/checkdump -std std -threads 6 -gaps -corpus MANIFEST

The header of compiler/cmd/checkdump/main.ergo gives the manifest's form; each package is one line of it. `-gaps` prints one line `@gap FORM FILE OFFSET` for each site. The rest of the output was the same bytes with and without the flag, for both corpora.

- `untyped-KIND` is an expression that stands for a value and has no entry in the typer's types. Left out, because they are no values: a type, a pattern, a package's name, a name after a dot, a record's field name, a declared name, a callee's name, a for-in's range, the text parts of an interpolated string, a derive's arguments, and an `if` or `match` that is a statement.
- `unknown-callee-KIND` is a call with no entry in the typer's calls. Left out: a conversion, a `with`, and a call whose takes the pass reads from an operation's or a function value's type.
- `not-walked-NAME` is a form the pass's comment says it does not walk, counted only where the value holds a resource. Three forms are added to the comment's list: `for-in-of-no-name`, `record-let-pattern` and `as-pattern-in-a-field`.

One site can count in more than one form: an untyped call's result makes its name untyped too.

The untyped calls were compared with the `U` lines of `exprdump -corpus` on the same manifests, by package, file and offset. In compiler the two agree on all 185. In std exprdump has 527 and this count 515; the 12 more are the arguments of derives in std/testing (faulty, model and script), which are not run as calls.

## The forms

form not-walked-as-pattern-in-a-field: std 0, compiler 0, ZERO
form not-walked-field-pattern: std 116, compiler 2, REFUSED
form not-walked-for-in-of-no-name: std 1, compiler 0, ADMITTED
form not-walked-kept-lend: std 41, compiler 1, ADMITTED
form not-walked-lent-subject-pattern: std 11, compiler 0, ADMITTED
form not-walked-let-pattern: std 227, compiler 4, ADMITTED
form not-walked-provider-through-callee-needs: std 0, compiler 0, ZERO
form not-walked-queue-for-in: std 1, compiler 0, ADMITTED
form not-walked-record-let-pattern: std 0, compiler 0, ZERO
form unknown-callee-capability-operation: std 1, compiler 0, REFUSED
form unknown-callee-index: std 41, compiler 1, REFUSED
form unknown-callee-name: std 46, compiler 12, REFUSED
form unknown-callee-package-member: std 222, compiler 0, REFUSED
form unknown-callee-typed-receiver: std 11, compiler 0, REFUSED
form unknown-callee-untyped-receiver: std 12, compiler 0, ADMITTED
form untyped-binary: std 209, compiler 170, ADMITTED
form untyped-call: std 515, compiler 185, ADMITTED
form untyped-catch: std 17, compiler 0, ADMITTED
form untyped-context-literal: std 2, compiler 2, ADMITTED
form untyped-if: std 3, compiler 2, ADMITTED
form untyped-index: std 4, compiler 0, ADMITTED
form untyped-literal: std 2626, compiler 21007, REFUSED
form untyped-match: std 2, compiler 2, ADMITTED
form untyped-name: std 402, compiler 298, ADMITTED
form untyped-paren: std 38, compiler 0, ADMITTED
form untyped-selector: std 117, compiler 7, ADMITTED
form untyped-try: std 18, compiler 0, ADMITTED
form untyped-tuple: std 30, compiler 39, ADMITTED
form untyped-unary: std 4, compiler 3, ADMITTED

## The fixtures

Each was checked with `bin/ergo check` (stage 0) and `bin/ergo-self check`, and `-gaps` shows a site of its form in it. Resource numbers are cut from the messages. Each fixture marked PRELUDE starts with these lines, which its line numbers count:

```
type Res { id int } implements Closer

func Close(r Res) {}

func open(n int) Res { Res{id: n} }

func lend(r Res) {}

func keep(r own Res) {}
```

### fixture not-walked-as-pattern-in-a-field

No site in either corpus.

```
PRELUDE

type Gone {}

type Opt = Res | Gone

type Cell { v Opt }

type None {}

type Slot = Cell | None

func F(s own Slot) {
	match s {
	case Cell{v: Res as r}:
		keep(r)
		lend(r)
	case Cell | None:
	}
}
```

- stage 0 refuses it, line 25: S108 "r was handed off at 24:8 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row not-walked-as-pattern-in-a-field: CHECK-SELF-HOSTED-TYPES-AN-AS-PATTERN-INSIDE-A-FIELD-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture not-walked-field-pattern

flow.ergo's comment (lines 42 to 48) is stale here: the pass gives the name its owner where the subject is owned.

```
PRELUDE

type Held { r Res }

type Gone {}

type Opt = Held | Gone

func F(o own Opt) {
	match o {
	case Held{r: v}:
		keep(v)
		lend(v)
	case Gone:
	}
}
```

- stage 0 refuses it, line 21: S108 "v was handed off at 20:8 (keep takes r) and cannot be used after that"
- ergo-self refuses it, line 21: S108 "v was handed off at 20:8 (keep takes r) and cannot be used after that"

### fixture not-walked-for-in-of-no-name

The container is a slice, an array or a map, and is not a plain name.

```
PRELUDE

type Box { rs []Res }

func F(b Box) {
	for r in b.rs {
		keep(r)
		lend(r)
	}
}
```

- stage 0 refuses it, line 15: S108 "r is lent from b.rs, so it cannot be handed off (keep takes r)"
- ergo-self admits it (exit 0)

row not-walked-for-in-of-no-name: CHECK-SELF-HOSTED-TRACKS-THE-RESOURCE-A-FOR-IN-BINDS-WHERE-ITS-CONTAINER-IS-A-QUEUE-OR-NO-NAME-AS-STAGE-0

### fixture not-walked-kept-lend

The lend a function literal keeps. The pass walks the literal's body, but not the lend of the value that holds it.

```
PRELUDE

func F() {
	let r = open(1)
	let f = func() { lend(r) }
	keep(r)
	f()
}
```

- stage 0 refuses it, line 14: S108 "r is lent to a task or closure that may still run"
- ergo-self admits it (exit 0)

row not-walked-kept-lend: CHECK-SELF-HOSTED-REFUSES-A-HAND-OFF-OF-A-RESOURCE-A-LIVE-FUNCTION-VALUE-USES-AS-STAGE-0

### fixture not-walked-lent-subject-pattern

The match's subject is lent to this function.

```
PRELUDE

type Gone {}

type Opt = Res | Gone

func F(o Opt) {
	match o {
	case Res as v:
		keep(v)
		lend(v)
	case Gone:
	}
}
```

- stage 0 refuses it, line 18: S108 "v is lent from o, so it cannot be handed off (keep takes r)"
- ergo-self admits it (exit 0)

row not-walked-lent-subject-pattern: CHECK-SELF-HOSTED-REFUSES-A-HAND-OFF-OF-A-NAME-A-MATCH-LENDS-FROM-ITS-SUBJECT-AS-STAGE-0

### fixture not-walked-let-pattern

flow.ergo's comment is stale in part: a tuple pattern's named parts have owners, and a use after a hand-off of one is refused. A part named `_` is what the pass misses.

```
PRELUDE

func pair() (Res, int) { (open(1), 2) }

func F() {
	let (_, n) = pair()
	let _ = n
}
```

- stage 0 refuses it, line 14: S108 "this pattern leaves Res without an owner; bind every resource part to exactly one name"
- ergo-self admits it (exit 0)

row not-walked-let-pattern: CHECK-SELF-HOSTED-REFUSES-A-LET-PATTERN-THAT-LEAVES-A-RESOURCE-WITHOUT-AN-OWNER-AS-STAGE-0

### fixture not-walked-provider-through-callee-needs

No site in either corpus.

```
type Store { Put(n int) }

type disk { id int } implements Closer, Store

func Close(d disk) {}

func Put(d disk, n int) {}

func open(n int) disk { disk{id: n} }

func keep(d own disk) {}

func save(n int) needs Store { Store.Put(n) }

func F() {
	let d = open(1)
	with context { Store: d } {
		save(1)
		keep(d)
		save(2)
	}
}
```

- stage 0 refuses it, line 19: S108 "d is lent to the with at 17:2 until its block ends, so it cannot be handed off, closed or replaced inside the block"
- ergo-self admits it (exit 0)

row not-walked-provider-through-callee-needs: CHECK-SELF-HOSTED-LENDS-A-PROVIDER-ITS-WITHS-BLOCK-REACHES-ONLY-THROUGH-A-CALLEES-NEEDS-AS-STAGE-0

### fixture not-walked-queue-for-in

The container is neither a slice, an array nor a map.

```
import queue

PRELUDE

func F(q queue.Queue[Res]) {
	for r in q.Values() {
		keep(r)
		lend(r)
	}
}
```

- stage 0 refuses it, line 16: S108 "r was handed off at 15:8 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row not-walked-queue-for-in: CHECK-SELF-HOSTED-TRACKS-THE-RESOURCE-A-FOR-IN-BINDS-WHERE-ITS-CONTAINER-IS-A-QUEUE-OR-NO-NAME-AS-STAGE-0

### fixture not-walked-record-let-pattern

No site in either corpus: neither binds a resource in a record pattern of a `let`.

```
PRELUDE

type Kept { r Res }

func mk() Kept { Kept{r: open(1)} }

func F() {
	let Kept{r} = mk()
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row not-walked-record-let-pattern: CHECK-SELF-HOSTED-TYPES-THE-NAMES-OF-A-LETS-RECORD-PATTERN-SO-EACH-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture unknown-callee-capability-operation

One call, `TestAmbient.folder()` in std/os. Only std may write it, and the call is unresolved only in the aliased declaration itself, so the fixture is that declaration changed in a copy of std/os/os.ergo. The last call is there to return the folder. Lines 35 to 55 of the copy hold it.

```
PRELUDE

func at(d TestDirectory) Res { open(1) }

// TestFolderHandle returns the enclosing case's folder and acquisition owner.
//
// ergo:alias TestFolderHandle
func TestFolderHandle() TestDirectory needs TestAmbient {
	let r = at(TestAmbient.folder())
	keep(r)
	lend(r)
	TestAmbient.folder()
}
```

- stage 0 admits it (exit 0); inferred: it does not walk the body of an aliased declaration
- ergo-self refuses it, line 53: S108 "r was handed off at 52:7 (keep takes r) and cannot be used after that"

### fixture unknown-callee-index

`embedded[…](…)` in 41 of the 42 calls.

```
PRELUDE

let text = embedded[string]("a.txt")

func F() {
	let r = open(text.Len())
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 16: S108 "r was handed off at 15:7 (keep takes r) and cannot be used after that"
- ergo-self refuses it, line 16: S108 "r was handed off at 15:7 (keep takes r) and cannot be used after that"

### fixture unknown-callee-name

A prelude function by its name: `len` 39, `hash` 7 and `Unreachable` 6 of the 58 calls.

```
PRELUDE

func F() {
	let r = open(1)
	keep(r)
	let _ = hash(r.id)
}
```

- stage 0 refuses it, line 14: S108 "r was handed off at 13:7 (keep takes r) and cannot be used after that"
- ergo-self refuses it, line 14: S108 "r was handed off at 13:7 (keep takes r) and cannot be used after that"

### fixture unknown-callee-package-member

A Go package's function (`math.Sqrt`), and `log.Annotate`. ergo-self also gives S109 for `import go`.

```
import go math

PRELUDE

func F(x float64) {
	let r = open(int(math.Floor(x)))
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 16: S108 "r was handed off at 15:7 (keep takes r) and cannot be used after that"
- ergo-self refuses it, line 16: S108 "r was handed off at 15:7 (keep takes r) and cannot be used after that"

### fixture unknown-callee-typed-receiver

A law of a generic operation type calls an operation at `Self[U]`. Here ergo-self refuses and stage 0 admits. Stage 0 also admits the same error in such a law without that call (tried).

```
PRELUDE

type Box[T] {
	Map[U](f func(v T) U) Self[U],
	law Same[U comparable](x Self, f func(v T) U) {
		let r = open(1)
		keep(r)
		x.Map(f) == x.Map(func(v T) U {
			lend(r)
			f(v)
		})
	},
}
```

- stage 0 admits it (exit 0)
- ergo-self refuses it, line 17: S108 "r was handed off at 15:8 (keep takes r) and cannot be used after that"

### fixture unknown-callee-untyped-receiver

The receiver came from an untyped call.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F() needs wide {
	let r = wide.Dial(1)
	r.keep()
	r.lend()
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:2 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row unknown-callee-untyped-receiver: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-binary

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F() needs wide {
	let r = wide.Dial(1)
	keep(r)
	let _ = r.id + 1
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-binary: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-call

The largest group is `with` itself (242 of the 700), then `Close` on a receiver that has a type: a use after that `Close` is refused (tried). The fixture is a call of an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F() needs wide {
	let r = wide.Dial(1)
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-call: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-catch

The resource comes from an operation the capability includes.

```
PRELUDE

type Denied { Addr string }

type Net { Dial(n int) Res fails Denied }

type wide { ..Net, more() }

func F() needs wide {
	let r = wide.Dial(1) catch {
	case Denied:
		return
	}
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 23: S108 "r was handed off at 22:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-catch: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-context-literal

A `context` literal used as a value.

```
type Res { id int } implements Closer, Store

func Close(r Res) {}

func open(n int) Res { Res{id: n} }

func lend(r Res) {}

func keep(r own Res) {}

type Store { Put(n int) }

func Put(r Res, n int) {}

func F() Context[Store] {
	let r = open(1)
	context { Store: r }
}
```

- stage 0 refuses it, line 17: S109 "a Context value cannot hold a provider with a Close: no with owns its release; bind this context with with"
- ergo-self admits it (exit 0)

row untyped-context-literal: CHECK-SELF-HOSTED-REFUSES-A-CONTEXT-VALUE-THAT-HOLDS-A-PROVIDER-WITH-A-CLOSE-AS-STAGE-0

### fixture untyped-if

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F(b bool) needs wide {
	let r = if b { wide.Dial(1) } else { wide.Dial(2) }
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-if: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-index

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) []Res }

type wide { ..Net, more() }

func keepAll(rs own []Res) {}

func F() needs wide {
	let rs = wide.Dial(1)
	keepAll(rs)
	lend(rs[0])
}
```

- stage 0 refuses it, line 20: S108 "rs was handed off at 19:10 (keepAll takes rs) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-index: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-literal

Of the 23,633, 22,773 are the number after a minus sign. A literal holds no resource.

```
PRELUDE

func F() {
	let r = open(-1)
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 14: S108 "r was handed off at 13:7 (keep takes r) and cannot be used after that"
- ergo-self refuses it, line 14: S108 "r was handed off at 13:7 (keep takes r) and cannot be used after that"

### fixture untyped-match

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

type A {}

type B {}

type AB = A | B

func F(b AB) needs wide {
	let r = match b {
	case A:
		wide.Dial(1)
	case B:
		wide.Dial(2)
	}
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 29: S108 "r was handed off at 28:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-match: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-name

Among the sites are the context a `with` names and the names in a parameter's `where`. The fixture is a name bound by a record pattern of a `let`.

```
PRELUDE

type Kept { r Res }

func mk() Kept { Kept{r: open(1)} }

func F() {
	let Kept{r} = mk()
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-name: CHECK-SELF-HOSTED-TYPES-THE-NAMES-OF-A-LETS-RECORD-PATTERN-SO-EACH-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-paren

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F() needs wide {
	let r = (wide.Dial(1))
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-paren: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-selector

The resource comes from an operation the capability includes.

```
PRELUDE

type Held { r Res, n int }

type Net { Dial(n int) Held }

type wide { ..Net, more() }

func F() needs wide {
	let h = wide.Dial(1)
	keep(h.r)
	lend(h.r)
}
```

- stage 0 refuses it, line 19: S108 "h.r cannot be handed off: it is a field of h; a field cannot be moved out of its record"
- ergo-self admits it (exit 0)

row untyped-selector: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-try

The resource comes from an operation the capability includes.

```
PRELUDE

type Denied { Addr string }

type Net { Dial(n int) Res fails Denied }

type wide { ..Net, more() }

func F() fails Denied needs wide {
	let r = try wide.Dial(1)
	keep(r)
	lend(r)
}
```

- stage 0 refuses it, line 20: S108 "r was handed off at 19:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-try: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0

### fixture untyped-tuple

The subject of a `match (a, b)`, whose parts are owned locals.

```
PRELUDE

type Gone {}

type Opt = Res | Gone

func F(a own Opt, b own Opt) {
	match (a, b) {
	case (Res as r, Gone):
		keep(r)
		lend(r)
	case _:
	}
}
```

- stage 0 refuses it, line 19: S108 "r was handed off at 18:8 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-tuple: CHECK-SELF-HOSTED-TRACKS-A-RESOURCE-A-MATCH-ON-A-TUPLE-OF-OWNED-LOCALS-BINDS-AS-STAGE-0

### fixture untyped-unary

The resource comes from an operation the capability includes.

```
PRELUDE

type Net { Dial(n int) Res }

type wide { ..Net, more() }

func F() needs wide {
	let r = wide.Dial(1)
	keep(r)
	let _ = -r.id
}
```

- stage 0 refuses it, line 18: S108 "r was handed off at 17:7 (keep takes r) and cannot be used after that"
- ergo-self admits it (exit 0)

row untyped-unary: CHECK-SELF-HOSTED-TYPES-A-CALL-OF-AN-OPERATION-A-CAPABILITY-INCLUDES-SO-ITS-RESOURCE-HAS-AN-OWNER-AS-STAGE-0
