# One law syntax

A design, not built. Its meanings are proved on small machines in `models/lawforms`; every number about the tree was counted at `345192ef3c` in the .ergo files of std, modules, examples and compiler.

## The rule

A law is `always` (true for every case) or `sometimes` (true for at least one). Its parameters say what the cases are. `always` is the default and may be left out.

| the law stands | a parameter's type | its cases |
|---|---|---|
| anywhere | a value type: `n int`, `sig Signal` | generated values, all of them when they can be listed |
| in operation type `T`, or anywhere with a parameter `t T` | the operation type | every provider of `T` |
| in machine `M`, or anywhere with a parameter `s M` | the machine | every reachable state of `M`, as a value of its state type |

```ergo
law RoundTrip(n int) { Decode(Encode(n)) == n }                   // every int drawn
law SomeAreEven sometimes(n int) { n % 2 == 0 }                   // one int drawn
law Bounded always(s Router) { InFlight(s) <= MaxInFlight }       // every reachable state
law CanStop sometimes(s Router) { s == Stopped }                  // one reachable state
```

A machine's name is new as a parameter's type; the other two rows are as built. A type names its cases in all three rows, so a law reads the same wherever it stands.

**The binder: two designs.**

```ergo
law Small always(s) { s.N < 10 }          // A: a lone name is a reachable state
law Small always(s Counter) { s.N < 10 }  // B: chosen; Counter is the machine
```

B is chosen. A lone name in a parameter list is already a type (types.md, Laws 4), and in A `(s, sig Signal)` parses today as two parameters of type Signal, so A would give one text two readings; B also names the machine, so the law can stand outside it.

The state's own type keeps its meaning: `law ComputeNeedsAnEngine(m Mode)` (`examples/scoped-engine/engine/panel.ergo:77`) is about every generated `Mode`, reachable or not. Seven machine laws are written so, and none changes.

**More parameters** stand beside the state: the cases are each reachable state with each value (`AMachineParameterIsOneParameterOfMany`). Two machine parameters are two independent states.

```ergo
law DrainingRefusesNew always(s Router, sig Signal) { … }   // 16 states x 6 signals at most
```

**The verdict lines** keep today's words. "proved" needs the whole graph and every value beside it listed.

```text
ok law Router.CanStop (proved by the run from Serving{…} with []Signal{Drain, Halt})
ok law Router.Bounded (proved: 16 states, … edges, longest shortest run …)
ok law Router.DrainingRefusesNew (proved: 16 states, … edges, 6 signals beside each)
FAIL law Router.Bounded (16 states, 6 signals): the run … reaches a state where its body is false
ok law Picker.Settles (no counterexample in 100 runs; not proved)
ok law RoundTrip (100 cases)
```

The counts above show the form of the line; they are not a run's output. The one new part is `N signals beside each`.

## Every form, before and after

| today | where | after | sites |
|---|---|---|---|
| `law L(p) { e }` | everywhere | unchanged; `law L always(p) { e }` is the same law | most laws |
| `law L sometimes(p) { e }` | top level, operation type | also in a machine | 6 |
| `always e`, `sometimes e` in a body | every law over values, also in a machine | also in a law over a machine's states | 279 + 257 |
| `law L always p`, `law L sometimes p` | machine | also at top level and in an operation type | 218 + 236 |
| `law L reaches V` | machine | `law L sometimes(s M) { s is V }` | 6 |
| `law L never reaches V` | machine | `law L always(s M) { !(s is V) }` | 1 |
| `law L path [A, B, C]` | machine | unchanged | 12 |
| `law L leadsto p q`, `never leadsto` | machine | unchanged | 7 + 2 |
| `fair weak V`, `fair strong V` | machine | unchanged | 18 |
| `law L(p) { l } == { r }` | top level, operation type | unchanged | not counted |

Two groups remain. `always` and `sometimes` are about states and values, in every place. `path` and `leadsto` are about the order of states in a run, which only a machine has.

**A named predicate stays**, as the short form of the body that calls it (`APredicateFormIsItsBodyForm`). It is written 454 times here and over 1,000 times in the whole tree.

```ergo
law LeaseNeverLapses always leaseLeft                          // short
law LeaseNeverLapses always(s RenewDesign) { leaseLeft(s) }    // the same law
```

(`models/fleet/renew.ergo`.) It becomes legal in the other places, where the predicate's own parameters are the law's:

```ergo
func small(n int) bool { n % 10 < 10 }

law Small always small                       // new at top level
law Small always(n int) { small(n) }         // the same law, legal today
```

## The fold

`reaches V` is `sometimes` with "the state is V" as its body, and `never reaches V` is `always` with "the state is not V" (`ReachesIsSometimesAtThatState`, `NeverReachesIsAlwaysNotAtThatState`). The body says it with `is`, the test of a variant ([below](#the-word-is)). The seven sites, whole:

```ergo
// examples/keypad/keypad/shift.ergo:58
law LocksCaps reaches Caps,
// after
law LocksCaps sometimes(s Shifter) { s is Caps },

// examples/router-model/route/server.ergo:198
law CanStop reaches Stopped,
// after
law CanStop sometimes(s Router) { s is Stopped },

// examples/dash-gui/panel/feed.ergo:172
law GoesStale reaches Stale,
// after
law GoesStale sometimes(s Feed) { s is Stale },

// examples/permit-wizard/permit/permit.ergo:275
law Confirms reaches Confirmed,
// after
law Confirms sometimes(s Wizard) { s is Confirmed },

// examples/lzpack/lz/frame.ergo:65
law CanEnd reaches Ended,
// after
law CanEnd sometimes(s Framing) { s is Ended },

// examples/stars-gui/catalog/table.ergo:287
law ReachesEditing reaches Editing,
// after
law ReachesEditing sometimes(s Table) { s is Editing },

// examples/quiz/quiz/picker.ergo:107
law Settles never reaches Calculating,
// after
law Settles always(s Picker) { !(s is Calculating) },
```

**A variant with fields: three designs.**

```ergo
law GoesStale sometimes Stale                                          // A: a variant is a predicate
law GoesStale sometimes(s Feed) { match s { case Stale: true … } }     // B: the match, seven lines when formatted
law GoesStale sometimes(s Feed) { s is Stale }                         // C: chosen by the owner, 2026-12-30
```

A makes a type's name stand where a function's stands, a third operand beside the body and the predicate. C says what B says in one line, and it is a test for every boolean in the language, not only for laws.

**The rule of `ergo fix`.** For `law L reaches V` and `law L never reaches V` in `type M machine[S, E]`:

1. The parameter is `s M`. If `V` is named `s`, it is `state M`.
2. The body is `s is V`, or `!(s is V)` for never. If `S` is written `feed.State`, `V` is written `feed.V`.
3. The law's comment and name stay. The rule runs again to no change.

There is one text for every site. `s == Stopped` stays legal where the variant has no fields, but the rule never writes it: whether `==` is allowed depends on the variant's fields and the state's type, and `is` needs neither.

The whole tree has 144 sites (120 `reaches`, 24 `never reaches`); the rule covers the 137 beside these seven too, most of them in `models/`.

**The old words stay accepted for one landing.** That landing teaches both routes the new form, and the seven sites and `models/` move by `ergo fix`. The next landing refuses the old words, on both routes, with the new text for that site:

```text
S108 "reaches Caps" is written law LocksCaps sometimes(s Shifter) { s is Caps }; ergo fix rewrites it (types.md, Laws 13)
S108 "never reaches Calculating" is written law Settles always(s Picker) { !(s is Calculating) }; ergo fix rewrites it (types.md, Laws 13)
```

The parsers go on reading the two words, so that the checker can refuse them by name; they are never read as something else.

## The word `is`

`x is V` is a bool: true when the union value `x` holds the variant `V`. It is an expression of the whole language. The examples use:

```ergo
type State = Live{} | Paused{} | Stale{Since int}
type Quiet = Paused | Stale
```

**Its meaning** is the match an author writes today:

```ergo
s is Stale

// answers as
match s {
case Stale:
	true
case _:
	false
}
```

The model holds it as `IsAnswersAsItsMatch` (`models/lawforms/variant.ergo`): the tag test the compiler will emit and the match agree for every value and every variant of a union with and without fields. The model cannot write the word itself, since no parser reads it yet.

**Grammar.** One alternative of `Binary` (`docs/spec/grammar.md:249`):

```ebnf
Binary = Unary { binary_op Unary | "is" TypeName [ TypeArgs ] } .   // today: Unary { binary_op Unary }
```

It binds as a comparison does: tighter than `&&` and `||`, looser than `+`, and looser than `!`.

```ergo
a is Live && b is Paused        // (a is Live) && (b is Paused)
!(s is Stale)                   // not stale
!s is Stale                     // (!s) is Stale: refused, a State is no bool
next(s) is Stale                // the call, then the test
try load() is Stale             // (try load()) is Stale
if s is Stale { … }             // the brace opens the if's block
```

It does not chain with another comparison, and nothing on its right is an expression:

```text
s is Stale == b      S001 "is" does not chain: write (s is Stale) == b
s is Paused | Stale  S001 "is" tests one variant: write s is Paused || s is Stale
```

**What stands on the right** is a type's name: a variant, qualified or not, with type arguments if the author writes them, or a union of some of the variants. All of these are what `case` takes today.

```ergo
s is Stale
s is feed.Stale
found is option.Some            // also option.Some[int]
s is Quiet                      // Paused or Stale
```

No fields, no binding, no literal, no `_`. `match` keeps those:

```text
s is Stale{Since: 0}  S001 "is" takes a variant's name; to test its fields write match s { case Stale{Since: 0}: true case _: false }
s is Stale as t       S001 "is" binds nothing; write match s { case Stale as t: … }
n is 3                S001 expected a variant's name, found "3"
```

**Types.** The left side is a value of a union, and the right side is in that union. The result is `bool`.

```text
s is Alpha   S108 Alpha is not a variant of State: its variants are Live, Paused and Stale
s is Stael   S104 unknown type Stael; the variants of State are Live, Paused and Stale
n is Stale   S108 int has no variants: "is" tests which variant of a union a value holds
```

The second is better than today's match, where `case Stael:` binds a new name.

**A test with one answer is an error**, not a warning. `match` already refuses both: a name outside the union is S108 `Alpha is not a variant of State`, and when `V` is every variant, `case _` is S108 `this case is already covered by the earlier case`. A law that could only pass or only fail would say nothing.

```text
type One = Lone{N int}
x is Lone    S108 every One is a Lone: the test is always true
```

A machine whose state type has one variant therefore has no such law; `ergo fix` leaves it and says so.

**No narrowing.** The test tells the reader, not the checker. This is refused after the change with the text of today:

```ergo
if s is Stale { s.Since } else { 0 }     // S104 State has no field or method Since

match s {                                // the form that reads the field
case Stale as t:
	t.Since
case _:
	0
}
```

Kotlin and C# narrow after `is`. That is prior art, not a promise.

**Cost.** The left side is evaluated once and nothing is copied. It lowers to the test an arm of `match` has: the tag of a flat union, or the Go type where the union is a Go interface.

**The word is a name everywhere else.** `is` is the test only where it follows an expression on the same line. Two designs were open:

```ergo
// A: reserved, as law and as are. The 378 names that are `is` today change:
let is = p.i            // before
let is1 = p.i           // after ergo fix

// B: chosen. A word only in its place. Nothing changes:
let is = p.i            // legal, before and after
is is Stale             // the value named is, tested
```

B is chosen for three reasons.

1. *It is how Ergo treats its newer words.* `law` and `as` are reserved, and `as` was the last word to be. `own`, `always`, `sometimes`, `reaches`, `pure`, `given`, `skip` and `fail` have their meaning only in their place (the list is `docs/spec/README.md:41`; the rule is `docs/spec/grammar.md:53`, decided by the owner on 2026-11-15).
2. *It is unambiguous.* The name `is` after an expression on the same line is S001 today (`expected end of statement, found "is"`). So no program that compiles today can hold the test, and none changes its meaning. The parser needs no lookahead: after an operand `is` is the test, and where an operand may start it is a name.
3. *It changes no code.* The tree's own parser (`internal/stage0/syntax`) read the 4,650 .ergo files of std, modules, examples, compiler and models at `345192ef3c`, all but one (`examples/toktree/testdata/sample.ergo`, which does not parse). It found 378 identifiers named `is`, in 58 files: 81 declare the name (40 with `let`, 21 parameters, 18 after `as`, 2 functions) and 297 use it. None follows an operand. All of them stay, and `ergo fix` has nothing to do.

How each place reads:

```ergo
is is Stale             // (the value is) is Stale
is(x)                   // a call of the function is, as today
is == b                 // a comparison of the value is, as today
is.At                   // a field, as today
x.is is Stale           // the field is of x, tested
case Stale as is:       // binds the name is, as today
func f(is Feed) bool    // a parameter, as today
x is is                 // tests for a type whose name is `is`: the right side is always a type's name
```

A test stands on one line. A line that ends in `is`, or starts with it, does not join its neighbour, since a newline ends a statement after a name:

```text
is Stale        S001 expected end of statement, found "Stale"        (today's text: is is a name here)
s is            S001 expected a variant's name after "is", found the end of the line
```

`always`, `sometimes`, `fail` and `die` at the start of a statement keep their own rule: with a name after them on the line they begin a statement. A value with such a name is tested in parentheses:

```ergo
fail is                 // fails with the value is, as today
(fail) is Stale         // tests the value named fail
fail is Stale           // S001 expected end of statement, found "Stale", as today
```

**The matches it could replace.** The same parser counted 903 matches of one subject with two arms, one `true` and one `false`, and nothing else in them:

| arms | count | with `is` |
|---|---|---|
| one type, then `_` | 129 | `x is V` or `!(x is V)` |
| one type against all the others by name | 491 | the same, but a new variant no longer stops the check |
| several types in one or both arms | 277 | `x is A \|\| x is B`, or a named union |
| a pattern with fields | 6 | no |

The second row is the reason this design does not say that `ergo fix` rewrites them: a list of every variant is how an author asks to be told of a new one. Whether the first row is rewritten is unit 9 below.

**Prior art for `is`.** Sources and lowerings are in [PRIOR_ART.md](../../../PRIOR_ART.md#law-syntax-and-temporal-forms-2026-12-29). Gleam and ReScript have no such test; one writes a `case` or `switch` with `True` and `False` arms, and it compiles to `instanceof` or a comparison of the tag. Elixir's `match?/2` and Rust's `matches!` are macros for that match. Kotlin and C# have `is`, and narrow after it. Swift's `if case` is a condition and no expression.

Taken: the word and its place from Kotlin and C#; the meaning from Elixir and Rust, where the test is its match and nothing more; the lowering from Gleam and ReScript, a tag test with no value built. Refused: patterns on the right (a second place to write `match`), `!is` (a second way to write `!(x is V)`), and narrowing.

## Machine forms in top-level and member laws

Decided by the owner, 2026-12-30: "Machine parameter only". A machine as a parameter's type will be built. `leadsto[n]` will not. `path`, `fair` and unbounded `leadsto` stay entries of a machine.

| form | outside a machine | why |
|---|---|---|
| a machine as a parameter's type | TO BUILD | its cases are the machine's reachable states, whichever law asks |
| `path [A, B, C]` | stays in the machine | a list parameter already is the sequence, and a `sometimes` law prints it |
| `leadsto p q` | stays in the machine | a finite sequence that has not met q yet refutes nothing |
| `leadsto[n] p q`, `never leadsto[n] p q` | NOT BUILT | "within n operations" has a meaning, and no provider needs it |
| `fair` | stays in the machine | it excludes endless runs, and no law outside a machine has one |

**A machine as a parameter's type.** Two machines of one package, or a function and a machine, in a law that belongs to neither:

```ergo
// top level: the picture of every reachable server names its open requests
law PictureNamesInFlight(s Router) { strings.Contains(Picture(s), strconv.Itoa(InFlight(s))) }
```

(`Picture` is made up; `Router` and `InFlight` are `examples/router-model`'s.) The runner lists the graph as for a law in the machine: proved when the graph and the other values are listed, else tested on 100 generated runs. The refusals are the machine law's: a step or start that needs a capability cannot be run. Proved in the model: `AMachineParameterIsOneParameterOfMany`.

**`path`.** In a machine it saves writing the signals. Outside, the operations are the thing drawn, and the witness is the sequence:

```ergo
// today, with derived calls (patterns.md, Call derives); Store is the example there
law SomeRunFillsIt sometimes(calls []Calls[Store]) { … }
// the witness line prints calls: []Calls[Store]{…Put{k: "a", v: 1}, …}
```

A `path` of operations would say no more than this law, so it gets no form.

**`leadsto` in a member law: what was considered and not built.** A provider is a machine whose signals are its operations. Without a bound, "q comes later" is still open when a drawn sequence ends: at 31 operations, where rewrite laws stop, the answer would be a guess. With a bound it is a claim:

```ergo
type Line {
	Admit(),
	Waiting() int,

	// Drains: once anyone waits, no more than 8 operations later nobody does.
	law Drains leadsto[8] someWait noneWait,
}

func someWait(l Line) bool { l.Waiting() > 0 }
func noneWait(l Line) bool { l.Waiting() == 0 }
```

- The runner plays a drawn prefix of up to 31 operations, asks p, then plays up to n more and asks q after each. A counterexample is the whole sequence, printed as calls.
- The evidence is "tested" for a provider drawn at random. It is "proved" only where a rewrite law's is today: a closed provider whose states can be listed.
- A bound one less than the number of states loses nothing (`ABoundOfTheStatesIsEveryRun`): there the bounded form equals the unbounded one without fairness.
- `never leadsto[n]` holds when some sequence of n operations misses q (`NeverLeadstoIsTheOtherAnswer`).

**The law above is refuted**, and that is the case against building it. A caller may call `Waiting` eight times and never `Admit`. A caller owes a provider no operation, so `leadsto[n]` holds only where every operation makes progress, and none was found among the contracts read for this design (`std/queue`, `std/pace`, `examples/landqueue`, `examples/kvstore`). The nearest law, `AdmitsFewAtATime` (`modules/atlas/refusal/admit.ergo`), counts one operation, `AdmitEnded`, and says it in an ordinary body:

```ergo
for HeldIDs(d).Len() > 0 && events <= n {
	let batch = AdmitEnded(d, AdmitRate{PerEvent: k}, later)
	…
}
few && none && gone == order && events == (n+k-1)/k && early
```

So `leadsto[n]` is not built, and outside a machine the word `leadsto` stays the error it is today.

**`fair`.** `fair weak V` says: do not count an endless run in which V could always happen and never does. A drawn sequence ends. A law over tasks run by `verify explore` has finite runs too: each ends when its tasks end, or is reported as stuck. There is nothing for `fair` to exclude, so it stays an entry of a machine. A design that needs it writes the machine, as `AdmissionLine` does beside `AdmitsFewAtATime`.

## What a machine law gains from a function law

One header gives a machine's law what every other law has.

**Parameters beside the state.** Today a law that is about every state and signal lists the states by hand:

```ergo
// examples/router-model/route/server.ergo, today, with the 12-line func states() above it
law InFlightBounded(sig Signal) {
	for s in states() {
		let n = InFlight(machines.Next(s, Step(s, sig)))
		if n < 0 || n > MaxInFlight {
			return false
		}
	}
	true
},

// after: the runner has the states
law InFlightBounded always(s Router) { InFlight(s) >= 0 && InFlight(s) <= MaxInFlight },

// and where the signal matters
law DrainingRefusesNew always(s Router, sig Signal) {
	match s {
	case Draining as d:
		InFlight(machines.Next(s, Step(s, sig))) <= d.InFlight
	case _:
		true
	}
},
```

The two do not ask quite the same: `states()` holds states no run enters, and `always(s Router)` asks only about reachable ones. An author who wants every value writes `(s Server, sig Signal)`. No tool rewrites this one.

**Statements.** One law can claim a bound and show that its interesting case occurs:

```ergo
law InFlightBounded(s Router) {
	sometimes InFlight(s) == MaxInFlight
	always InFlight(s) >= 0
	InFlight(s) <= MaxInFlight
},
```

`always e` refutes at the state where it is false and prints the run to it. Each `sometimes e` must be true at one reachable state (`StatementsAreTheirHeaders`). Under a `sometimes` header the statement `always e` stays refused, as today.

**`assert`, `try` and a frame.** The body is a law's body: `assert` names the failing expression, and an escaped failure refutes the law at that state. The body needs no capability in a machine, since it runs at every state; a predicate has that rule today.

**Pins** (types.md, Laws 16; for every law still refused today, S108 `a pin clause is not checked yet`). Once they run, `pin { (Draining{InFlight: 1}, End) }` keeps a case once found. A pinned state is run even if no run reaches it any more, and the line then says `pinned, not reachable` and does not refute the law: the law is about reachable states.

**What does not change.** Rewrite laws keep their form and their rules. The evidence labels stay: *proved* is every case, *tested* is drawn cases, and a search that stopped at its budget stays bounded and says `not proved`. Only proved laws change code, and none of the forms here is a rewrite. A law that passes today passes after.

## Prior art

- **Alloy** has one formula language and two commands: `check` looks for a counterexample and `run` for an instance. They are one class with one flag (`Command.java:74`, `check`), the same two readings as `always` and `sometimes`.
- **TLA+** has one operator each for always (`[]P`), eventually (`<>P`) and leads-to (`P ~> Q`), over any formula. Reachability has no operator: one asks TLC to refute `[]~P`. Ergo writes that question as `sometimes`. Fairness is part of the specification, as `fair` is part of the machine.
- **FizzBee** puts `always` and `exists` before an assertion, and combines `always eventually` for liveness; fairness is on the action. Its `exists` is Ergo's `sometimes`: a state that some run reaches.
- **P** writes safety as assertions in `spec` machines and liveness as `hot` states a run may not stay in, so its liveness also belongs to a machine.
- **Quickstrom** tests temporal formulas on finite traces. QuickLTL gives a likely answer from a trace whose least length the formula sets (O'Connor and Wickström, arXiv 2203.11532). This is the reason `leadsto` outside a machine carries a bound, and Ergo has no "likely" label, so it asks for the whole bound.
- **Hedgehog and QuickCheck**: `cover` asks that a share of the cases meet a condition, and QuickCheck's fails the property only under `checkCoverage`. Ergo's `sometimes` statement needs one case and always fails without it. Their state-machine tests draw a command list and check a condition after each command, as an ordinary property.
- **Gleam** has no law or test construct in the compiler; qcheck's `given` takes a generator and a function, one form. **ReScript** has none; fast-check is a binding.
- **Elixir**: StreamData's `check all x <- gen do … end` is one form for "every", with no "some". PropCheck has `forall`, and for a targeted search `exists` and `not_exists`, documented as each other's negation (`lib/targeted.ex:72-87`): two readings, one binder. Its `statem` is a command list under `forall`. No temporal helper was found in its `lib/`.

Taken: one binder with two readings (Alloy, PropCheck), and liveness kept with the machine (TLA+, P). Refused: a "likely" verdict (Quickstrom) and a share of cases (QuickCheck).

## The implementors

In this order. Each unit keeps both routes equal and lands alone.

1. **The two parsers.** `compiler/syntax/parse_decl.ergo:1101` (`parseMachineLaw` takes the word after the name as a graph form, so `always(` never reaches `parseLawDecl`) and `:1527` (`parseLawDecl` takes no predicate name). Tree readers: `compiler/syntax/{view.ergo:85,readers.ergo:576,span.ergo:115,tree.ergo:20,parse.ergo:392}`. Go route: `internal/stage0/syntax/{ast_decided.go:211,decode.go:449}` decode the same tree. The `law L p` tree at top level is the machine's `LawReach` with a predicate, so no new node. Law: a header parses the same in the three places. Red today: `law Q sometimes(s Shifter) { … }` in a machine is S001 `expected a name, found "("`, and `law Q always small` at top level is S001 `expected "(", found "always"`.
2. **The checker.** A machine's name as a law parameter's type is the machine's state type, marked reachable: `internal/stage0/check/laws.go:193` (`checkReachLaw`), `:233` (`planMachineLaw`), `internal/stage0/check/machinelaw.go:41` (`lawPredicate`: at top level it checks the law's own parameters); self route `compiler/check/types/resolve.ergo:281`, `compiler/check/summary/extract.ergo:1532`, `compiler/check/rows/clause.ergo:423`, and `compiler/semhash/walk.ergo:423`. Law: `(s M)` has `M`'s state type and the graph law's refusals. Red today: `law P(s M) { true }` is S108 `law P cannot run: its parameter s has no generator: M is a machine (types.md, Laws 10)`.
3. **The two law runners.** Graph search: `compiler/testexec/machinelaws.ergo:179` (read), `:789` (decide), `:1095` (invariant), `:1244` (the words of the verdict); Go route `internal/stage0/lower/machinelaws.go:246`, `:597`, `:634` and `internal/stage0/eval/machine.go`. Value cases: `compiler/eval/law_runner.ergo:643` (`RunPropertyTarget`), `internal/stage0/lower/tests.go:1483`. The search visits a state and runs the body there once per value beside it. `ergo conform` takes `always` laws with a body as invariants too: `compiler/cmd/ergo/conform_cmd.ergo:462`, `cmd/ergo/conform.go:306`. Law: on generated machines, the predicate form and its body form give one verdict and one shortest run. Red today: no body law has reachable cases.
4. **The word `is`.** Three commits in one landing, in this order. No name in the tree changes.
   - *The parsers.* No new token: `compiler/syntax/parse_expr.ergo:54` (`parseBinary`) asks `isWord(p, "is")` (`compiler/syntax/parse.ergo:768`) after an operand, at the precedence of a comparison. A new node `KIsExpr`, the value and the type's name, since the right side is no expression: `compiler/syntax/{tree.ergo:43,view.ergo:122,view.ergo:240,view.ergo:515,readers.ergo:38,span.ergo:32,span.ergo:153,parse.ergo:246,shape.ergo:70}`. Go route, which decodes the same tree: `internal/stage0/syntax/{ast.go:654,decode.go:553,decode.go:784,walk.go:160}` and the generated `codec_gen.go`. Printers: `compiler/format/pretty.ergo:1543` (`rsExpr`) and `compiler/format/nodes.ergo:1691` (`expr1`). The hash of a declaration: `compiler/semhash/walk.ergo:522`. Law: a source whose names are renamed to `is` parses to the same tree.
   - *The checker.* `compiler/check/expr/typer.ergo:4028` (`exprType`) asks `compiler/check/expr/match_checks.ergo:2615` (`resolveHeadType`), which resolves a case's type today; Go route `internal/stage0/check/expr.go:324` (`expr0`) and `internal/stage0/check/switchunion.go:184` (`caseVariant`). A `try` in the left side: `compiler/check/rows/rows.ergo:1318` (`tryWithReach`).
   - *The three back ends.* Each emits the test a match arm has. Go route: `internal/stage0/lower/expr.go:407` (`exprOf`) and `internal/stage0/lower/ir_expr.go:274`, with `internal/stage0/lower/match.go:295` (`typeTest`). Native: `compiler/nb2/fromcheck/expr.ergo:573` (`exprAsWritten`), with `compiler/nb2/fromcheck/match.ergo:154` (`patTest`). Evaluators: `compiler/eval/compile_expr.ergo:341` (type) and `:590` (code), with `compiler/eval/compile_stmt.ergo:1516` (`CompilePatternNode`) and `compiler/eval/vm.ergo:778` (`OpTestType`); `internal/stage0/eval/expr.go:168`, with `internal/stage0/eval/stmt.go:1026` (`match`).

   Law: on generated unions and values, `x is V` and its match give one answer on both routes and in both evaluators. Fixtures: each refusal text of [The word `is`](#the-word-is). Red today, all S001: in a body `expected end of statement, found "is"`, in parentheses `expected ")", found "is"`, after `if` `expected "{" after the if condition, found "is"`.
5. **`ergo fix`.** A rule beside `compiler/fix/retired.ergo:98`, called from `compiler/cmd/ergo/fix_cmd.ergo:340`; it goes to `ergo check` with the rest of `ergo fix` when that moves. Law: the verdict of a law is the same before and after the rule, and a second run changes nothing. Red today: the rule does not exist.
6. **The formatter.** `compiler/format/pretty.ergo:1112` and `compiler/format/nodes.ergo:1053`: the header in a machine is printed as at top level, and the predicate form at top level as in a machine. (`is` is printed by unit 4.) Law: format, parse, format is one text for each form in each place. Red today: neither text parses.
7. **The spec pages.** `docs/spec/grammar.md:53` (words), `:125-135` (productions), `:183` (rule 6); `docs/spec/types.md` Laws 1, 4, 9 and 13. For `is`: `docs/spec/grammar.md:53` (the word in its place), `:110` (binding strength), `:249` (`Binary`) and a rule under Expressions; `docs/spec/types.md:81` (Unions, the type rule and that nothing narrows); `docs/spec/rows.md`, Totality 1 (the meaning). Each sentence gets the fixture that holds it. Red today: Laws 13 lists `reaches` as the form, and no page has `is`.
8. **The seven sites**, and `models/`, by `ergo fix`; then the refusal in the checker. Law: the seven laws keep their verdicts, and a fixture holds each refusal's text. Red today: seven old texts, none in the `is` form. The refusal lands after the sites.
9. **The matches `is` could replace** (a proposal, not a rule of this design). `ergo fix` rewrites the 129 matches of one type against `_` as `x is V` or `!(x is V)`. It does not touch the 491 that name every variant. Law: both texts give one answer, and a second run changes nothing. Red today: the rule does not exist.

Units 1 to 4 must land before unit 5 writes a site and before unit 8 moves one: both routes read `examples/`. Units 1 and 6 may be one landing, since a form that parses must also format.
