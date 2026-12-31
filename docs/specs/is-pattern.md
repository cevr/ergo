# A pattern right of `is`

A design, not built. It widens the word `is` of [one law syntax](laws/one-law-syntax.md#the-word-is): there the right side is a variant's name, here it is a pattern, as `case` takes it. Its meaning, its scope and its alternatives are proved in `models/ispattern`. Every number about the tree was counted at `2076cab0d2` by the tree's own parser.

```ergo
type State = Live{} | Paused{} | Stale{Since int}

if s is Stale{Since: n} && n > 10 { … }    // n is bound right of && and in the block
if found is option.Some{v} { use(v) }      // v is bound in the block
if s is Stale as t { t.Since }             // t is the whole value, a Stale, in the block
if s is Paused | Stale { … }               // binds nothing
```

The owner ruled three points on 2026-12-30: the right side is what `case` takes, a name lives where the test is known true, and outside a condition a pattern binds nothing. They are marked **Ruled**. The other choices are this document's, each shown beside the design it rejects.

A bare `x is V`, its place in a line, its place among names called `is`, and its strength stay as one law syntax has them. Three of its refusals go, because their source becomes legal:

```text
s is Paused | Stale   was S001 "is" tests one variant: write s is Paused || s is Stale
s is Stale{Since: 0}  was S001 "is" takes a variant's name; to test its fields write match …
s is Stale as t       was S001 "is" binds nothing; write match s { case Stale as t: … }
```

## The grammar

**Ruled: the right side is what `case` takes.**

```ebnf
Binary     = Unary { binary_op Unary | "is" AltPattern } .
AltPattern = Pattern { "|" Pattern } .                       // as today
```

`Pattern` and `FieldPattern` do not change ([grammar.md](../spec/grammar.md#expressions)). So each of these is legal:

```ergo
s is Stale                            // a variant
s is feed.Stale                       // qualified
found is option.Some[int]             // with type arguments
s is Stale{Since: 0}                  // a field against a literal
found is option.Some{Stale{Since: n}} // nested
s is Stale as t                       // the whole value
s is Paused | Stale                   // alternatives
s is (Paused | Stale) as t            // t is either
n is 3 | 5 | 7                        // literals
(s, e) is (Stale{Since: n}, Tick)     // a tuple against a tuple pattern
```

A case also separates patterns with a comma. `is` does not, since a comma ends an argument: `f(s is Paused, b)` passes two values.

**Strength.** `is` binds as a comparison does, on its left. On its right stands a pattern, so the operators there are the pattern's own:

```ergo
a is P | Q || c             // (a is (P | Q)) || c
a is P | Q && c             // (a is (P | Q)) && c
a + b is 3                  // (a + b) is 3
a | b is 3                  // (a | b) is 3
n is 1 | 2                  // n is 1, or n is 2: not n == 1|2
!(s is Stale{Since: 0})     // not that
```

`a is P | Q` answers as `a is P || a is Q`. The model holds it as `AlternativesAnswerAsTheOrOfTheirTests` (`models/ispattern/alternatives.ergo`).

**Choice: what `|` means.** The rejected design keeps the refusal of one law syntax:

```ergo
if s is Small{n} | Big{n} { use(n) }        // chosen
if s is Small{n} || s is Big{n} { use(n) }  // rejected: n has no scope across ||
```

With `||` only, a name bound by either side has nowhere to live, and the author must go back to `match`. And `case` already gives `|` this meaning, so a second one for the same pattern would be a trap.

Every rule of a case's alternatives holds. Each binds the same names, a name bound at several types has their join, and at most 64 patterns come of one test:

```text
s is Paused | Stale as t           S108 t is bound by this alternative and not by the first; every alternative of an "is" pattern binds the same names
s is Paused | Paused               S108 an alternative of `Paused | Paused` is already covered by an earlier alternative of it
t is (A|B, A|B, A|B, A|B, A|B, A|B, A|B)
                                   S001 this "is" pattern expands to 128 patterns, more than 64: match on the value instead
```

**What is no pattern** is refused, as in a case:

```text
n is 3 + 1             S001 "is" takes a pattern, not an expression: write n == 3 + 1
n is f(x)              S001 "is" takes a pattern, not an expression: write n == f(x)
n is limit             S108 limit is a value, and a name in a pattern binds: write n == limit
x is 0.5               S108 a float pattern compares for equality, a trap for floats and durations; test with if (today's text)
s is Stale == b        S001 "is" does not chain: write (s is Stale) == b
s is                   S001 expected a pattern after "is", found the end of the line
s is Stael             S104 unknown type Stael; the variants of State are Live, Paused and Stale
```

The third line is one a case refuses only for a package's value or function today. For a local the shadowing rule refuses it with a text about scopes; here the text says what the author meant.

## Where a bound name lives

**Ruled: a name lives where its test is known to be true.** That is the right side of `&&` and the block:

```ergo
if s is Stale{Since: n} && n > 10 {
	use(n)
}
```

The rule has three lines. Call the names a condition gives when it is true its *names*:

- the names of `x is P` are the names P binds; of `(e)`, those of `e`; of `a && b`, those of both;
- every other condition has none: `!e`, `a || b`, a call, a comparison;
- the right side of `a && b` sees the names of `a`; the block of an `if` and the body of a `for` see the names of the condition.

| place | is `n` bound? | source |
|---|---|---|
| right of `&&` | yes | `s is Stale{Since: n} && n > 10` |
| left of `&&` | no | `n > 10 && s is Stale{Since: n}` |
| the if's block | yes | `if s is Stale{Since: n} { n }` |
| the `else` | no | `… else { n }` |
| an `else if`: its condition, its block | no | `… else if n > 3 { n }` |
| after the `if` | no | |
| the body of a `for` with a condition | yes, anew each turn | `for q.Pop() is option.Some{v} { use(v) }` |
| after the `for` | no | |
| outside a `!` | no | `!(s is Stale{Since: n}) \|\| n > 10` |
| right of `\|\|` | no | `s is Stale{Since: n} \|\| n > 10` |
| the block of a condition joined by `\|\|` | no | `if s is Stale{Since: n} \|\| b { n }` |
| right of `&&` inside an operand of `\|\|` or `!` | yes, there only | `s is Stale{Since: n} && n > 10 \|\| b` |
| a `match` guard | there is no such place | a case has no guard |

The model holds the table as `ABoundNameIsNeverReadUnbound` (`models/ispattern/scope.ergo`): over every condition of three operands, with `&&`, `||` and `!` in each place, no name the checker admits is read before its test has passed. Where only `&&` joins the operands, the checker also refuses nothing that would be right.

**An `else if` chain.** Each condition has its own names, for its own block. So two conditions of a chain may bind the same name:

```ergo
if s is Stale{Since: n} {
	old(n)
} else if t is Stale{Since: n} && n > 3 {   // another n
	older(n)
} else {
	0                                       // no n
}
```

**A `for`.** The condition runs before each turn, so each turn binds anew. A name is as immutable as a case's, and assigning the subject in the body does not change it:

```ergo
let mut at = head
for at is Node{Value: v, Next: next} {
	use(v)
	at = next
}
```

**Two tests, both bound:**

```ergo
if a is part.Heading as x && b is part.Heading as y { x.Level == y.Level } else { false }
```

**A name bound twice, or one that hides a local, is refused.** Ergo has no shadowing in a function, and a case's name keeps that rule today. The texts are today's:

```text
if a is Stale{Since: n} && b is Stale{Since: n} { … }
                             ^ S108 n is already a local of an enclosing scope in this function; choose another name (no shadowing)
let n = 1
if s is Stale{Since: n} { … }
                     ^ S108 n is already a local of an enclosing scope in this function; choose another name (no shadowing)
```

This is why the `else` cannot read an outer `n` by mistake: there is none. Java and C# refuse the same for the same reason. A name may be used again where the first is not in scope: `a is P{n} && n > 1 || b is Q{n} && n > 2`.

**A name read outside its region** is the S104 of an unknown name, at the read, with the pattern that binds it:

```text
if s is Stale{Since: n} { 1 } else { n }
                                     ^ S104 unknown name n: Stale{Since: n} binds it where its test is true, right of && and in the if's block
if s is Stale{Since: n} || n > 10 { … }
                           ^ S104 unknown name n: Stale{Since: n} binds it where its test is true, right of && and in the if's block
```

**A name that has no region** is an error at the name, and it is the one error reported:

```text
if !(s is Stale{Since: n}) { … }      S108 n is bound under !, where no code can read it: write Stale
if s is Stale{Since: n} || b { … }    S108 n is bound beside ||, where no code can read it: write Stale
```

A name that has a region and is never read stays S110, as in a case.

**Not taken: names that outlive the `if`.** Java and C# bind a name after an early return. Ergo does not: the ruling says never under `!`.

```ergo
if !(s is Stale{Since: n}) { return 0 }     // refused: n is bound under !
use(n)

match s {                                   // the form that reads it
case Stale{Since: n}:
	use(n)
case _:
	0
}
```

## The brace in a header

No composite literal stands in a header without parentheses (grammar.md, Expressions 4), so there `{` opens the block. A pattern needs its brace, so after `is` one rule decides:

> In a header, the brace after a pattern's type holds fields when its closing brace is followed on the same line by `{`, `&&`, `||`, `|` or `as`. Otherwise it opens the block.

After a block none of those five can stand, so no program has two readings.

```ergo
if s is Stale { n }                    // the block { n }
if s is Stale{Since: n} { n }          // fields, then the block
if s is Stale{Since: n} && n > 10 { }  // fields
if s is Stale{Since: 0} | Live { }     // fields
if s is Stale { a() } else { b() }     // the block: else follows
if found is option.Some{v} { use(v) }  // fields, then the block
if (s is Stale{Since: 0}) { }          // fields: no block opens inside parentheses
for q.Pop() is option.Some{v} { }      // the same rule in a for, a match and a with
```

The space before the brace means nothing. `ergo fmt` writes fields without a space and a block with one, so the reader sees what the parser read.

The parser finds the closing brace by reading only tokens a pattern can hold: names, literals, `.`, `:`, `,`, `|`, `-`, `as` and brackets. The first other token, or the end of a statement, says it is a block. So a block is never read twice to its end.

**Refused:**

```text
if s is Stale{Since: n}
	use(n)
                          S001 the fields of a pattern need the if's block after them: write if s is Stale{Since: n} { … }
if s is Stale{} { … }     S108 Stale{} tests no field: write s is Stale
if s is Stale { n }       S104 unknown name n: to bind Stale's field write if s is Stale{n} { … }
if s is Stale{n} && b     S001 expected "{" after the if condition, found the end of the line
if p == Point{1, 2} { }   S001 a composite literal in a header needs parentheses: write (Point{…}), or bind it with let first
```

The last is today's and stays: the rule is for a pattern after `is` only.

**Choice.** Three other rules were possible:

```ergo
if (s is Stale{Since: n}) && n > 10 { … }  // rejected: parentheses, as for a literal
if s is Stale{n} { … }                     // rejected: fields if no space stands before the brace,
if s is Stale {n} { … }                    //           so this one would be a block and an error
if s is Stale{Since: n} { … }              // rejected: only keyed fields in a header, so Some{v} is refused
```

The first refuses the form the owner approved. The second would make a space change a program, which it does nowhere else in Ergo, and the third would make a header take less than `case` does.

## Outside a condition

**Ruled: the pattern may test fields and literals, but it binds nothing.** A condition is what follows `if`, `else if` or `for`, through `&&`, `||`, `!` and parentheses. Everywhere else `is` is a `bool` and no more:

```ergo
law StartsFresh(m Feed) always(s Feed) { !(s is Stale{Since: 0}) }
let b = s is Stale{Since: 0}
send(s is Paused | Stale)
return n is 3 | 5
assert found is option.Some{3}
xs.Filter(func(s State) bool { s is Stale{Since: 0} })
if ready(s is Stale{Since: 0}) { … }       // an argument inside a condition is an argument
```

A name or an `as` there is an error at the name:

```text
let b = s is Stale{Since: n}             S108 n is bound outside a condition, where "is" only tests: write if s is Stale{Since: n} { … }, or match s
let b = s is Stale{Since: n} && n > 10   S108 (the same text)
law L(s State) { s is Stale as t }       S108 t is bound outside a condition, where "is" only tests: write if s is Stale as t { … }, or match s
send(s is Stale{Since: n})               S108 (the same text, for n)
```

The second line is refused although `n` would be known on the right of `&&`. The ruling draws the line at the condition, and the `if` says it in one more word:

```ergo
let b = if s is Stale{Since: n} { n > 10 } else { false }
```

`_` binds nothing and stays legal: `found is option.Some{_}`.

## Totality

**A test with one answer stays an error**, with a pattern as with a name.

A pattern that cannot fail:

```text
x is _                    S108 _ matches every value: the test is always true
x is other                S108 other would bind every value of x, so the test is always true: write let other = x
p is Point{X: a}          S108 every Point matches Point{X: a}: the test is always true; write let Point{X: a} = p
s is Live | Paused | Stale
                          S108 every State matches this pattern: the test is always true
```

A pattern that no value of the subject's type matches:

```text
s is Alpha                S108 Alpha is not a variant of State: its variants are Live, Paused and Stale
s is Alpha{N: 1}          S108 (the same text)
s is 3                    S108 a State is no number: the test is always false
s is Stale{Until: 0}      S104 Stale has no field Until
(s, e) is Stale           S108 the subject is a pair: write a tuple pattern of 2 elements
```

The checker asks its match solver one question: is `case _` after `case P` reachable? If it is not, the test is always true. The answer costs what that match costs and has its budget (rows.md, Totality 5).

**Choice: an error, for one test alone.** The rejected designs are a warning, and a check across the whole condition:

```ergo
if p is Point{X: a} { use(a) }           // chosen: refused, let says it
if s is Live && s is Stale { … }         // chosen: admitted, each test alone can go both ways
```

A test that cannot fail hides its `else`, which no input can reach, so it is refused as `case _` is there. The second would need the checker to carry what it knows of `s` from one test to the next, which is the narrowing the next section refuses.

## Narrowing

**`as` is the only narrowing, and the subject keeps its type.** So `t` is a `Stale` and `s` is still a `State`:

```ergo
if s is Stale as t { t.Since } else { 0 }         // the whole value
if s is Stale{Since: n} { n } else { 0 }          // the field
if s is (Paused | Stale) as q { hold(q) }         // q has the type both join to
```

```text
if s is Stale { s.Since } else { 0 }
                ^ S104 State has no field or method Since: write s is Stale as t, and read t.Since
```

**Choice.** The rejected design is Kotlin's: after `s is Stale` the name `s` is a `Stale` in the block.

```ergo
let mut s = next()
if s is Stale {
	s = next()
	s.Since          // rejected: is s still a Stale? Kotlin has a page of rules for this
}
```

It would give one name two types, and need rules for a `let mut`, a field and a borrow that may change between the test and the read. `as t` binds a value that cannot change, in five characters, and is what `case` already does.

## Its meaning as a match

```ergo
if x is P && c { A } else { B }

// answers as
match x {
case P:
	if c { A } else { B }
case _:
	B
}
```

The model holds it as `IsWithAPatternAnswersAsItsMatch` (`models/ispattern/pattern.ergo`), for every value of a union with no field, one field and two, eleven patterns over it (names, literals, `as`, alternatives), and every condition `c` over the names. The right side of the law is real `match` source. The left side is what a compiler emits, since no parser reads the form yet.

What follows from it:

- `x` is evaluated once, before any test, and `c` only when P matched. A `try` in either acts as it does there.
- `B` is written twice in the match and once in the `if`. A compiler emits it once.
- A name is a case's name: its value is read when the test passes, it cannot be assigned, and a resource it takes out of `x` moves or is lent as a case's binding is (resources.md).
- A `for` is the loop around the same match:

```ergo
for x is P && c { A }

// answers as
for {
	match x {
	case P:
		if c { A } else { break }
	case _:
		break
	}
}
```

- Outside a condition, `x is P` is `match x { case P: true case _: false }`, which is one law syntax's meaning with P for V.
- `&&`, `||` and `!` keep today's meaning: left to right, and they stop at the first answer.

**Cost.** The emitted code is the match's: a tag test, a read of each field the pattern names, no closure and no value built. The unit that builds it must show equal instruction counts for the `if` and its match; nothing is measured yet.

The scope of this page is the test. Nothing here changes `match`, and a match with three arms, or one whose second arm names its variants, stays the form to write.

## What ergo fix rewrites

At `2076cab0d2` the tree's parser reads 4,656 files with 24,491 matches. 18,445 have two arms: in 15,496 the second arm names its patterns, and in 2,949 it is `case _`. The root's scan with a regular expression saw 823 of the 2,949.

| the 2,949 matches with `case _` second | count |
|---|---|
| the first arm binds a name | 1,954 |
| it names a type or types and binds nothing, and the arms are more than true and false | 412 |
| the two arms are true and false, and nothing is bound | 353 |
| the subject is a tuple | 70 |
| the first arm is one literal | 104 |
| the first arm is several literals, or tests a field and binds nothing | 56 |

**The fix rewrites 2,845 of them** and leaves the 104 with one literal. It would also leave a match with a comment between its arms, which has no place in an `if`; the tree has none today.

| what it finds | what it writes |
|---|---|
| `case P: A` and `case _: B` | `if x is P { A } else { B }` |
| an empty `_` arm (908) | no `else` |
| an empty first arm (122), nothing bound | `if !(x is P) { B }` |
| true and false, nothing bound | `x is P`; false and true: `!(x is P)` |
| the first arm is one `if c { A } else { B }` with the same `B` (155) | `x is P && c`, with `c` in parentheses when it holds `\|\|` |
| the first arm is one such match on another value, with the same `_` arm (66) | `x is P && y is Q` |
| the `_` arm is one `if` (14) | `else if` |
| `case P, Q:` | `P \| Q`, and `(P \| Q) as t` where a name stands on both |

**It leaves:**

```ergo
match s {                 // every variant is named: a new variant must stop here
case Stale as t:
	t.Since
case Live | Paused:
	0
}

match n {                 // one literal: that is n == 3, another rule's work
case 3:
	true
case _:
	false
}

match s {                 // a comment between the arms has no place in an if
case Stale:
	drop()
// Live and Paused keep their rows.
case _:
}
```

A match that names both arms is left because it is the stronger form: a third variant is an error there and silence after `is`. The fix never turns a named arm into an `else`.

It prints as `ergo fmt` does, and a second run changes nothing. A generated file is not touched: its generator prints the new form (536 of the 2,949 stand in files a tool wrote).

**Choice.** The rejected design rewrites only the matches that bind nothing, as one law syntax proposed for its 129. It would leave the 1,954 that the owner's sentence is about.

**Three sites of this tree.**

`modules/atlas/pool/endpoint.ergo:46`, a tuple, a name and an inner `if`:

```ergo
// before
match (e.upstream, adapter.WirePath(e.driver)) {
case (option.None, option.Some as p):
	if r.Path == p.Value {
		return e.ServeWire(r)
	}
case _:
}

// after
if (e.upstream, adapter.WirePath(e.driver)) is (option.None, option.Some as p) && r.Path == p.Value {
	return e.ServeWire(r)
}
```

`modules/fluid/gui/draw.ergo:455`, a match in a match:

```ergo
// before
match n.Value {
case ui.SemanticNode as s:
	match s.Access.Role {
	case ui.Button:
		out = out.Append(k)
	case _:
	}
case _:
}

// after
if n.Value is ui.SemanticNode as s && s.Access.Role is ui.Button {
	out = out.Append(k)
}
```

`modules/atlas/api/backend.ergo:1399`, a value, with an `if` in the second arm:

```ergo
// before
let status = match steps[steps.Len()-1] {
case memory.PlanEnded as e:
	PlanRunEnded{Landed: e.Landed, Stuck: e.Stuck, Waiting: e.Waiting}
case _:
	if held.Held { PlanRunHeld{…} } else { PlanRunWorking{…} }
}

// after
let status = if steps[steps.Len()-1] is memory.PlanEnded as e {
	PlanRunEnded{Landed: e.Landed, Stuck: e.Stuck, Waiting: e.Waiting}
} else if held.Held {
	PlanRunHeld{…}
} else {
	PlanRunWorking{…}
}
```

## Prior art

Read at the source on 2026-12-30; the pins are in [PRIOR_ART.md](../../PRIOR_ART.md#pattern-tests-in-conditions-2026-12-30).

**Java**, `instanceof` patterns. JEP 394: "A pattern variable is in scope where it has definitely matched".

```java
if (obj instanceof String s && s.length() > 5) { … }   // s in the right side and the block
if (!(obj instanceof String s)) { return; }  s.length();  // s after the if: Ergo has no such region
```

The Language Specification, 6.3.1, gives the rule Ergo's three lines come from: `a && b` gives when true what either gives, and a name both give is a compile error. It also gives names when *false*, through `!` and `||`, which the ruling leaves out. 6.4.1 refuses a name that hides a local. javac lowers it to a cast in the condition: `(let T N$temp = E; N$temp instanceof T && (let name = (T) N$temp; true) && …)`.

**C#**, `is` patterns. The name is declared for the whole statement and is *definitely assigned when true*; a read elsewhere is a definite-assignment error.

```csharp
if (o is Point { X: var x } && x > 10) { … }
if (o is int n) { … } else { n }     // n is in scope and not assigned: an error
```

Ergo has one state fewer: a name is in scope or it is not. Under `or` and `not`, C#'s proposal says "The simplest way to address this is to forbid declaring pattern variables in these contexts"; Ergo admits a name under `|` when every alternative binds it, as its `case` does. Roslyn lowers the pattern to the decision graph of a `switch`, with a true and a false label.

**Rust**, `if let` and let chains. The Reference: "The bindings of each pattern are put into scope to be available for the next condition operand and the consequent block."

```rust
if let Some(inner) = outer && let Some(n) = inner && n == 1 { … }
```

The region is Ergo's. Rust refuses `||` beside a `let` altogether; Ergo admits it and gives no name. The Reference states the chain as nested `if let`, and those as a `match`, which is the law of this document. Rust admits a pattern that cannot fail; Ergo refuses it.

**Swift**, `if case`. A condition list with commas, no expression:

```swift
if case .stale(let n) = s, n > 10 { … }
guard case .stale(let n) = s else { return }   // n after the guard
```

The names live in the conditions after it and in the block. The pattern stands before the value, and a test that binds nothing needs the same form. Ergo keeps one word for both.

**Dart**, `if (x case P when g)`. Its specification: "If it matches, the then branch is executed with any variables the pattern defines in scope. Otherwise, the else branch is executed if there is one."

```dart
if (json case [int x, int y] when x == y) { … } else { … }
```

The region is the same, with a word of its own, `when`, for the right of `&&`. It allows one pattern an `if`; Ergo's `&&` takes any number.

**Kotlin**, smart casts. `is` tests a type and the *subject* changes its type:

```kotlin
if (s is Stale && s.since > 10) { … }
if (s !is Stale) return;  s.since
```

It holds only where the compiler can show that the subject did not change between the test and the read. That is the design refused under [Narrowing](#narrowing).

**The languages that compile to a host:**

| language | what one writes | where the name lives | what it becomes |
|---|---|---|---|
| Gleam | `case s { Stale(n) if n > 10 -> … _ -> … }`; it has no `if` | the guard and the arm | on JavaScript an `if` chain: the test, `let n = …`, then `if (n > 10)`, and the rest in the `else` |
| ReScript | `switch s { \| Stale({since}) if since > 10 => … \| _ => … }` | the guard and the arm | a comparison of the tag, then the guard as an `if` |
| Elixir | `match?({:stale, n} when n > 10, s)` | the guard only: nothing leaves `match?` | a `case` with `true` and `_ -> false` |

All three give a name to the guard and the arm, which is Ergo's right of `&&` and block. All three keep one construct for it; Ergo adds a second because a `_` arm that only says "otherwise" is 2,949 matches of this tree. Elixir's `match?` is Ergo's test outside a condition, but it lets a guard read the name there.

## The implementors

All stack on unit 4 of [one law syntax](laws/one-law-syntax.md#the-implementors), the bare `x is V`. Its node `KIsExpr` holds a value and a type's name; here the name becomes a pattern. Lines are those of `2076cab0d2`. Each Done runs from the repository root after `sh scripts/build-ergo.sh`, and is red today because the law or the folder it names does not exist.

1. **The parsers, the printers and the hash.** After it, every form of [The grammar](#the-grammar) and [The brace in a header](#the-brace-in-a-header) parses and formats, and the checker still refuses all but a bare name.
   - `compiler/syntax/parse_expr.ergo`: `parseBinary` `:54` calls `parseAlternatives` `:1682`, which reads `parsePattern` `:1560`, `parsePatternCore` `:1575` and `parseRecordPattern` `:1629`. The brace rule stands beside `headerLiteral` `:317`, for the callers of `parseHeader` `:712`: `parseIf` `:728` and the `for` condition `:1526`. The bound of 64 is `parseCaseList`'s `:803`.
   - The Go route decodes the same tree: `internal/stage0/syntax/ast.go:654`, `decode.go:553`, `decode.go:784`, `walk.go:160`, `ast_decided.go:351`, `orpattern.go`.
   - Printers: `compiler/format/pretty.ergo:1392`, `:1543`, `:1605`; `compiler/format/nodes.ergo:1480`, `:1691`, `:1773`. Hash: `compiler/semhash/walk.ergo:522`, `:585`.
   - Laws: `x is P` in a header and `(x is P)` hold the pattern that `case P:` holds, for generated patterns and blocks; format, parse, format is one text.
   - Done: `(cd compiler && ../bin/ergo-self test --fresh ./syntax) | grep -q '^ok law .*AnIsPatternParsesAsItsCase '`
2. **A pattern that binds nothing**, everywhere `is` stands: checked, lowered and evaluated.
   - Checker: `compiler/check/expr/match_checks.ergo:235`, `:2615`, `:2860`, `:3105`, `:3363` (a case's pattern, what covers what), called from `compiler/check/expr/typer.ergo:4028`; `compiler/check/diag/alternatives.ergo:81`; rows: `compiler/check/rows/rows.ergo:1318`. Go route: `internal/stage0/check/match.go:122`, `:343`, `:391`, `:506`, `:682`, `:973`, from `expr.go:324`.
   - Go route's lowering: `internal/stage0/lower/match.go:84`, `:295`, `matchtree.go:193`, from `expr.go:407` and `ir_expr.go:274`. Native: `compiler/nb2/fromcheck/match.ergo:154`, `:299`, from `expr.ergo:573`. Evaluators: `compiler/eval/compile_expr.ergo:341`, `:590`, `compiler/eval/compile_stmt.ergo:1516`; `internal/stage0/eval/expr.go:168`, `stmt.go:1026`.
   - Law: on generated unions, values and patterns, `x is P` and `match x { case P: true case _: false }` give one answer. Fixtures: each refusal of [The grammar](#the-grammar), [Outside a condition](#outside-a-condition) and [Totality](#totality).
   - Done, both routes: `bin/ergo test ./examples/ispattern && bin/ergo-self test --fresh ./examples/ispattern | grep -q '^ok law .*ATestAnswersAsItsMatch '`
3. **Names in a condition.** The scopes, then the names in the block.
   - Scopes: `compiler/check/bind/bodies.ergo:1353` (a pattern's names), `:1386` (alternatives), `:1511`, `:1800`, with `walk` at the `if`, the `for` and `&&`; unused names `compiler/check/diag/unused.ergo:188`; what a lent or moved name may do `compiler/check/diag/authority.ergo:807`. Types: `compiler/check/expr/typer.ergo:1063`, `:2692`, `:2865`, `:4613`. Go route: `internal/stage0/check/stmt.go:112` (`if`), `:861` (`for`), `operators.go:252` (`&&`), `bindings.go:135` (no shadowing), `aspattern.go:100`, `refs.go:1287` (the unknown name).
   - Lowering: `internal/stage0/lower/body.go:410`, `:997`, `ir_expr.go:98`, `:563`, `match.go:198`, `:237`. Native: `compiler/nb2/fromcheck/control.ergo:278`, `:311`, `match.ergo:359`, `:411`, `:453`. Evaluators: `compiler/eval/compile_stmt.ergo:183`, `:195`, `:662`, `compiler/eval/witness.ergo:392`; `internal/stage0/eval/compile.go:703`, `interp.go:792`.
   - The `else` is emitted once and reached by a jump, as the native match does today; on the Go route by a flag or a label.
   - Laws: the `if` and its match answer alike and evaluate the subject once; each line of the table of [Where a bound name lives](#where-a-bound-name-lives) is a fixture. Instruction counts of an `if` and its match are equal, quoted in the request.
   - Done, both routes: `bin/ergo test ./examples/ispattern && bin/ergo-self test --fresh ./examples/ispattern | grep -q '^ok law .*AnIfAnswersAsItsMatch '`
4. **The spec pages**, in the landing of unit 3. `docs/spec/grammar.md:53` (the word), `:110` (strength), `:249` (`Binary`) and Expressions 4 and 6 (the brace, patterns); `docs/spec/types.md:81` (nothing narrows); `docs/spec/rows.md`, Totality 1 (one answer is an error). The refusals of one law syntax that go are deleted there.
   - Done: `bin/ergo-self verify hygiene --root . && grep -q '"is" AltPattern' docs/spec/grammar.md`
5. **`ergo fix`.** A rule beside `compiler/fix/retired.ergo:98`, called from `compiler/cmd/ergo/fix_cmd.ergo:340`. It replaces unit 9 of one law syntax, whose 129 matches are among these.
   - Laws: both texts give one answer; a second run changes nothing; a match with two named arms is not touched.
   - Done: `(cd compiler && ../bin/ergo-self test --fresh ./fix) | grep -q '^ok law .*AMatchAndItsIfAnswerAlike '`
6. **The sites**, by `ergo fix`, one landing for each of `std`, `modules`, `examples` and `compiler`, and the generators whose output has the form. The compiler's own source moves only when the compiler that builds it reads the form.
   - Done, for each folder: `bin/ergo-self fix <folder> && git diff --exit-code -- <folder>`

Units 1 to 3 go in that order, and 3 and 4 land together. Unit 5 needs 3; unit 6 needs 5.
