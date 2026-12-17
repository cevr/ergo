# Derived types and patterns

Status: **implemented**: `std/regex` implements typed byte regular expressions (`regex.Pattern`) as a zero-privilege pure Ergo content mapper emitting `ParseT` and linear one-pass `FindT` over the unified `content.ContentInput -> content.MappedErgo` contract; compiler-hardcoded `TypePlan` constructors (`Record`, `Union`, `Optional`, `List`, `Refine`), `internal/stage0/regexpplan`, `internal/stage0/derive`, and `lower/pattern.go` are retired.

A declaration `type T derive E` evaluates `E`, a content-mapper plan (`content.Plan`, [content-mappers.md](content-mappers.md)), at check time and derives a bundle of ordinary declarations that `T` owns: the type `T`, the types it needs, a parse function, its failure, and laws. A plan is built by a mapper's constructor, such as `regex.Pattern`, and by ordinary functions of any package, the user's included. One plan is `std/regex`'s byte pattern with named captures: an optional capture gives an `Option`, a repeated capture gives a slice of every occurrence, and an alternation of named captures gives a union that `match` covers exhaustively. The compiler checks the pattern at check time and lowers it to a matcher that it builds and checks at compile time; no pattern is parsed or compiled when the program runs. The owner put pattern declarations, this one derivation rule and its byte grammar in v1 ([decisions](../decisions.md#owner-direction-2026-11-11)).

General external-asset and inline domain mappers unify under [content-mappers.md](content-mappers.md): `std/regex` uses the same public pure `ContentInput` contract as userland mappers, retiring compiler-specific pattern plans (`internal/stage0/regexpplan`, `derive.Native`) and unused structural `TypePlan` constructors (`Record`, `Union`, `Optional`, `List`, `Refine`), while `Provider(...)` capability derives and the typed byte-pattern contract remain as specified here.

Each rule below names the test that holds it; the [status ledger](status.json) lists those that exist. The examples are fenced as `ergo`, not `go`, because each shows several packages in one block, and every `go` fence of the specification must parse as one file.

```ergo
// package formats: a plan function, ordinary code of a user package
import content
import regex

func DateShape() content.Plan {
	regex.Pattern(`(?<Year>[0-9]{4})-(?<Month>[0-9]{2})(-(?<Day>[0-9]{2}))?`)
}

// package app
import app/formats
import regex

type Date derive formats.DateShape()
// derives:
//   type Date { Year string, Month string, Day Option[string] }
//   func ParseDate(s string) Date fails NoMatch
//   func FindDate(s string, from int) Option[(Date, int, int)]

type Token derive regex.Pattern(`(?<Word>[A-Za-z]+)|(?<Number>[0-9]+)`)
// derives: type Token = Word { Value string } | Number { Value string }

func describe(text string) string fails NoMatch {
	match try ParseToken(text) {
	case Word as w: "word \(w.Value)"
	case Number as n: "number \(n.Value)"
	}
}
```

## Derivation

1. **Syntax.** `type T derive E` is a type declaration whose body is the expression `E`. `derive` is a contextual word, not a keyword: it has its meaning only after the name of a type declaration and before a token that starts an expression on the same line. Everywhere else `derive` is an identifier, so a type, a package or a local named `derive` keeps its meaning, and `type T derive` at the end of a line declares `T` over a type named `derive`. A derived type has no type parameters unless its plan is a direct call of `Provider` ([Provider plans](#provider-plans)) or of `Calls` ([Call derives](#call-derives)), and `derive` does not combine with `where` or with a body; each is S001 at `derive`. Test: the parser's grammar property (`internal/stage0/syntax`); the text of each refusal is a row of `TestFixtures` (`internal/stage0/check`).
2. **The plan.** `E` must have the type `content.Plan` ([Plans](#plans)) and be a plan expression: a call of a mapper's constructor or of a plan function ([Plan functions](#plan-functions)) whose arguments are constants or plan expressions. The checker evaluates `E` once, at check time, under the budgets of [content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity). Any other expression is S108 at `E`. Test: `TestDeriveModel` (`internal/stage0/check`).
3. **The bundle.** The value of `E` determines the declarations that `T` owns: the type `T` itself, the types its shape needs ([Capture shapes](#capture-shapes) 5), and the functions and laws of its node ([The pattern bundle](#the-pattern-bundle), [Coherence](#coherence-with-codecs)). The parser places the derived declarations after `T` and marks them derived, as it does for a refinement; the formatter prints `type T derive E` as written and does not print what it derives. A derived declaration is an ordinary declaration of `T`'s package: a call, a `match`, a codec, the checker and `ergo inspect` find it by name as they find a written one. Test: `TestDeriveModel`; the formatter's idempotence property (`internal/stage0/format`).
4. **Names.** A derived name follows the visibility rule of every name: an upper-case `T` gives `ParseT` and `FindT`, a lower-case `t` gives `parseT` and `findT` ([Refinements](types.md#refinements) 4). Capture and field names are used as written, never capitalised or renamed. A derived name that another declaration of the package already has, written or derived, is S108 at the derive, naming both: "DateEntry is already declared in this package: the derive of Date generates it". Test: `TestDeriveModel`; the text is a row of `TestFixtures`.
5. **Order and cycles.** The checker evaluates each derive after the plan functions it calls are checked, and before any declaration that uses a derived name. A cycle through derives, plan functions and mappers is S108 at the first derive of the cycle, naming each step ([content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity) 5). Test: `TestDeriveModel`.
6. **No other door.** Only a `type … derive` declaration turns a plan into types. A call of a plan function anywhere else returns a `content.Plan` value and never a type: no result type of any function depends on an argument's value. The derivation keys on the plan's value, never on the name of the function or package that built it: a std function and a user function that build equal plans derive equal bundles. Test: `TestDeriveModel` (its generated programs build each plan both directly and through wrapper functions in two packages, and compare the bundles).
7. **Inspection.** `ergo inspect` shows, for each derived type, the plan it evaluated, the declarations it derived, and for a pattern its grammar profile (bytes), its matching (whole text for a parse, leftmost for a find), the selected engine, the reason a faster engine was not selected, and the counts of [Budgets](#budgets) 4. Test: the inspect text is a row of `TestInspectAPIRoute` (`cmd/ergo`).

## Plans

1. **A plan is a content-mapper plan.** A derive's plan is a value of `std/content`'s record `content.Plan`: the mapper function, the media kind, the bytes it maps and their companions ([content-mappers.md](content-mappers.md#core-contract)). `regex.Pattern(text)` builds the plan of a byte pattern; any package may declare another mapper and its constructor. The derivation keys on the plan's value, never on the package that built it ([content-mappers.md](content-mappers.md#zero-std-privilege-and-separation-from-provider-derives) 1). Test: `TestDeriveModel`.
2. **The retired algebra.** The predeclared, closed `TypePlan` algebra (its constructors `Refine`, `Record`, `Union`, `Optional`, `List` and `Pattern`, and `Field` with its type `FieldPlan`) is retired (content-mappers.md, Zero std privilege 2; RSI-SURFACE-DIET, 2026-11-27). A span refinement is written with `where`, `type Port int where 1 <= it && it <= 65535` ([Refinements](types.md#refinements)); a record, union, option or slice is written as a declaration, and gets the codecs of the [codec rule](types.md#codecs). `Of[X]()` stays only as an argument of a [Provider plan](#provider-plans) or a [Calls plan](#call-derives), which the parser reads as syntax. The failure `NoMatch` ([The pattern bundle](#the-pattern-bundle) 2) stays predeclared. Test: `TestDeriveModel`.

## Provider plans

A derived provider is a test provider of a capability that the checker derives from the capability's declared operations, as it derives a codec: no name list and no reflection (STD-NOPRIV NP3e). `testing.Script[S]` is one ([stdlib.md](stdlib.md#testing), Testing 7 to 12), declared `type Script[S] derive Provider(Of[S](), Of[Op](), Of[NoArgs]())`, and any package may declare another; no rule reads the name of the package or the type. Capability `Provider` derives inspect the operations of a capability type inside the checker and remain distinct from byte-asset [content mappers](content-mappers.md#zero-std-privilege-and-separation-from-provider-derives).

1. **The plan.** `type T[S] derive Provider(Of[S](), Of[F](), Of[N]())`: the derive is a direct call of `Provider`, `T` has exactly one type parameter, and the first `Of` names it. Each argument is syntax, so the parser reads the plan and gives `T` its body, a record with no fields of its own; no derive evaluation runs, and every package that parses `T` has the same declaration. Each other shape of a direct call is S001 at `derive`. A `Provider` plan reached any other way, as a plan function's result, is S108 at the derive: a plan function has no type parameters to name the capability with ([Plan functions](#plan-functions) 1). Test: `TestProviderDerive` (`internal/stage0/check`).
2. **The instance.** `T[X]` is a record with one field per operation `m` of `X`, named as `m`, of type `F[A, G]`. `A` is `m`'s arguments: its one parameter's type, a tuple of several, or `N` for none. `G` is `m`'s signature as a function type. `T[X]` implements `X`: each operation records its arguments and calls the answer of its field. A type argument that is not a capability, or is sealed, or whose operation returns a `Task` or takes a function, a borrow or a resource, is S108 at the instance (stdlib.md, Testing 7). This reads the operations at check time, which a plan over constants cannot: the checker builds the record when it instantiates `T[X]`. Test: `TestProviderDerive`; `TestScriptDiagnostics`.
3. **The field type.** `F` is a type of two type parameters, of one of two forms. `N` is a record with no fields. Otherwise the derive is S108, naming the missing part.
   - **A runtime field type** names a runtime Go type `V` (`extern go …/runtime/v1.V`) with the bodies `NewV` and `V.Call`. The lowering makes each field with `NewV` and answers a call with `V.Call`. Naming `V` takes a trusted module, as every runtime Go type does ([interop.md](interop.md)). `testing.Op` is one, and it is open to every module.
   - **An Ergo field type** is an exported type declared in Ergo whose package declares `func NewF[A, G]() F[A, G]`, which makes one field (the builder shape of [runtime.md](runtime.md#tests), Tests, Capabilities), and `func Call[A, G](r F[A, G], a A) Option[G]`, which records the arguments of one call and returns the answer, if the test set one. Neither has a row, since the provider answers on the caller's task with no capability of its own. A module so writes its whole recorder in Ergo (`examples/particles/record`), and std's `testing.Op` is one field type among others (STD-NOPRIV NP3e-2).

   Test: `TestProviderDerive`; `TestProviderRuntimeField`.
4. **Lowering.** An instance is a Go struct with one field per operation, of the field type at the operation's arguments and signature. Its literal makes each field: `NewV`, or the Ergo `NewF` at those type arguments. Its conversion to `X` is an adapter whose methods record the call and call the answer. For a runtime field type the methods lock, append and call, as mockgen's fakes do. For an Ergo field type they call `Call` on the caller's task and narrow the `Option` it returns, in either Go form of `Option`. An operation with no answer is the same defect in both. Test: `TestProviderErgoFieldTypechecks`, `TestProviderErgoFieldAnswers` (`internal/stage0/lower`).

*Prior art:* Elixir's Mox (`defmock(M, for: Behaviour)`) reads a behaviour's callbacks at compile time and generates a module that implements them, the closest analogue. TypeScript's mapped types (`{ [K in keyof S]: … }`) map a type over another type's members. Scala 3 derives through a compile-time `Mirror` of a type's shape. OCaml's ppx derivers and Rust's derive macros see only syntax, so they cannot read another type's checked members. Go's mockgen writes the same struct as generated code outside the compiler.

## Call derives

A call derive gives a capability's calls as data, the dual of a [Provider plan](#provider-plans): a derived provider answers calls made to it, and a call derive makes calls to a provider. A model-based test draws calls, plays each on the provider under test and on a model or a second provider, and compares the answers ([stdlib.md](stdlib.md#testing), Testing 19). The act union that a model writes by hand today (`catAct` in `examples/catalog`, `gateModelAct` in `examples/admit`) is derived instead. As for `Provider`, the checker reads the capability's declared operations: no name list and no reflection. The construct is the orchestrator's, under the owner's order of 2026-12-16 ([decisions](../decisions.md#ruled-by-the-orchestrator-2026-12-16)).

1. **The plan.** `type T[S] derive Calls(Of[S]())`: the derive is a direct call of `Calls`, `T` has exactly one type parameter, and the `Of` names it. The argument is syntax, as in [Provider plans](#provider-plans) 1: the parser reads the plan and gives `T` its body, a union with no variants of its own, and no derive evaluation runs. Each other shape of a direct call is S001 at `derive`: "a Calls plan is Calls(Of[S]()) over the derived type's one parameter". A `Calls` plan reached any other way, as a plan function's result, is S108 at the derive, as for `Provider`. Test: the fixtures that land with the checker part.
2. **Names.** The derive declares `T` and three companions in `T`'s package: `Returns`, `ApplyCall` and `DrawCall` (`returns`, `applyCall` and `drawCall` for a lower-case `T`). The companion names are fixed, not built from `T`, so a law reads the same in every package; a package has one call derive. A second one, or a written declaration with a companion's name, is S108 at the derive by [Derivation](#derivation) 4: "Returns is already declared in this package: the derive of Calls generates it".
3. **The instance.** For a capability `X`, `T[X]` is a union with one variant per operation `m` of `X`, in declaration order. The variant is named `m`, and is a record whose fields are `m`'s parameters in order, named and typed as written; an operation with no parameters gives a bare variant. A variant of an instance is not a package name: a literal and a `case` write it `T[X].m` (`Calls[Store].Put{k: "a", v: 1}`, `case Calls[Store].Get as c`). A field is readable wherever `m` is: it takes the operation's visibility, not its name's, since parameter names are lower case. An instance is made where it is first written, as `Provider`'s is (Provider plans 2), and it is written in the package that declares `T`: `T[X]` written in another package is refused (item 7).
4. **Returns.** `Returns[X]` is a union with one variant per operation `m`, named `m`, holding its answer: `m{Value R}` for a result `R` and no failure; a bare `m` for neither; `m{Value Option[R], Failed Option[E]}` for a result and the declared failure `E` (exactly one is `Some`); `m{Failed Option[E]}` for a failure and no result. Several results make `R` their tuple, and several failures make `E` their union. `Returns[X]` is comparable when each `R` and `E` is, so `ApplyCall(a, c) == ApplyCall(b, c)` compares two providers; otherwise `==` is refused as for any type that is not comparable.
5. **ApplyCall.** `func ApplyCall[S](p S, c T[S]) Returns[S]` matches `c`, calls `p.m` with its fields in order, catches `m`'s declared failures into `Failed`, and returns `m`'s variant of `Returns[S]`. Its row at `X` is the union of the `needs` rows of `X`'s operations; no failure escapes it, and a defect escapes as a defect. `p` is a value of `X`, so any provider of `X` converts to it.
6. **DrawCall.** `func DrawCall[S]() T[S] needs gen.Draws` draws the operation `m` as `gen.Below(n)` over the `n` operations, then each parameter of `m` in order with its type's generator, and returns `m`'s variant. The generator of a parameter type is the one of [runtime.md, Tests](runtime.md#tests) 6 (integers, floats, strings, constructors `New<T>`, fields generated inside the type's package, collection bounds from `gen.Size()`), with every draw taken from `gen.Draws` rather than the test runner's stream, so `gen`'s shrinker shortens a failing run of calls ([stdlib.md](stdlib.md#testing), Testing 19). Ties, near variants and licence classes are rules of a law's parameter list and do not apply. A tape of zeros draws the first operation with each parameter's smallest value, so a shrunk run tends to the first operation.
7. **Refused shapes.** As in [Provider plans](#provider-plans) 2, each is S108 at the instance, the first place `T[X]` (or `DrawCall[X]`) is written:
   - `X` is not an operation type: "Calls[X] cannot be derived: X is not an operation type (patterns.md, Call derives 7)".
   - `X` is sealed: "Calls[X] cannot be derived: X is sealed by its unexported operation m (patterns.md, Call derives 7)".
   - `m` returns a `Task`: "Calls[X] cannot be derived: X.m returns a Task: a call record is played to its answer (patterns.md, Call derives 7)".
   - `m` takes a function: "Calls[X] cannot be derived: X.m takes a function (f): a call record holds values only (patterns.md, Call derives 7)".
   - `m` takes a borrow: "Calls[X] cannot be derived: X.m takes a borrow (b): a call record owns its values (patterns.md, Call derives 7)".
   - `m` takes a resource: "Calls[X] cannot be derived: X.m takes a resource (r): a call record is played on more than one provider (patterns.md, Call derives 7)".
   - `T[X]` is written in another package than `T`'s: "Calls[X] cannot be derived here: an instance is written in the package that declares Calls (patterns.md, Call derives 7)".
   - A parameter type has no generator by rule 6 (an operation-type value, a channel, a type with unexported fields of another package and no constructor): "DrawCall[X] cannot be derived: parameter k of X.m has type P, which has no generator (runtime.md, Tests 6)". This refuses only `DrawCall[X]`; `T[X]`, `Returns[X]` and `ApplyCall` stay usable with calls the test writes.

   In each text `X`, `m`, the parameter name (`f`, `b`, `r`, `k`) and `P` are the instance's own. Test: a refused fixture, landing with the checker part, whose `want` line is the function row.
8. **Lowering.** At each instance the checker synthesizes ordinary declarations in `T`'s package: a union, a union, a function with one `match`, and a function of `gen` calls. Their names are ordinary identifiers that carry the instance (`Calls__Store__Put`); a source declaration of the same name in `T`'s package is refused as a redeclaration, and a source should not write them. A package that writes an instance is checked twice: the first pass types it with generic stand-ins for the companions and reads, from its checked facts, each written instance's `X` as the checker resolved it and `X`'s operations; the second binds and checks the package with the synthesized declarations. The first pass also gives a table of the written sites (each `T[X]`, `Returns[X]`, `DrawCall[X]` and call of `ApplyCall`, with its instance), through which bind and the type resolver map each site to its instance's declarations in the second pass. From there every stage reads them as written code: the evaluator, nb2 and the Go lowering have no rule of their own for a call derive, and `ergo inspect` shows the synthesized declarations, as [Derivation](#derivation) 7 shows a derived bundle. For the `Store` of the fixture, written as source with the instance spelled out:

   ```ergo
   type Calls[Store] = Calls[Store].Put{k string, v int} | Calls[Store].Get{k string}

   type Returns[Store] = Returns[Store].Put | Returns[Store].Get{Value Option[int], Failed Option[Missing]}

   func ApplyCall(p Store, c Calls[Store]) Returns[Store] {
   	match c {
   	case Calls[Store].Put as x:
   		p.Put(x.k, x.v)
   		Returns[Store].Put
   	case Calls[Store].Get as x:
   		let v = p.Get(x.k) catch {
   		case Missing as e:
   			return Returns[Store].Get{Value: option.None, Failed: option.Some[Missing]{Value: e}}
   		}
   		Returns[Store].Get{Value: option.Some[int]{Value: v}, Failed: option.None}
   	}
   }

   func DrawCall() Calls[Store] needs gen.Draws {
   	match gen.Below(uint64(2)) {
   	case uint64(0): Calls[Store].Put{k: drawString(), v: drawInt()}
   	case _: Calls[Store].Get{k: drawString()}
   	}
   }
   ```

   `drawString` and `drawInt` stand for the generators of rule 6, synthesized once per type in the same way. Test: an ok fixture, landing with the checker part, checks and its law `StoresAgree` holds.

*Prior art:* PropEr's and QuickCheck's `statem` (and Elixir's PropCheck over it) have the user write `command/1`, returning symbolic calls `{call, M, F, Args}` over the module's own functions: the closest form, written by hand. Haskell's quickcheck-state-machine has the user write the command GADT with its generator and semantics; a call derive derives that GADT. Hypothesis's `RuleBasedStateMachine` turns methods marked `@rule` into commands, with a strategy per argument, at run time. Gleam's qcheck has no stateful layer, and Gleam has no derive; ReScript's ppx derivers see one declaration's syntax and cannot read another type's checked operations. None derives the calls from a typed interface at check time; Ergo's checker already reads a capability's operations for `derive Provider`.

## Plan functions

1. **What a plan function is.** A plan function is a function whose result type is `content.Plan`. It has no `fails` and no `needs` row, no `extern` and no type parameters, and each argument of a call from a derive is a constant or a plan expression. It is pure and capability-free, as a mapper is ([content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity)): an `import go` name, a capability or a task in it is S108 at that use. Test: `TestDeriveModel`.
2. **Ordinary and exported.** A plan function is an ordinary function of its package, exported by an upper-case name. A user package may declare plan functions for its grammars, parameterised fixed-width identifiers or queries, and another package derives from them. A package extends derivation only with a content mapper: it cannot register syntax, a solver or a hook in the checker that computes types. Test: `TestDeriveModel`.
3. **Evaluated at check time.** A derive evaluates its plan, and the mapper the plan names, at check time; what the program runs is the derived declarations, never the evaluation. Test: `TestDeriveModel`.
4. **Across packages.** The summary of a package holds the checked body of each exported plan function. A change of that body changes the summary, so each package that derives from it is checked again. Test: `TestDeriveModel` (its two-package programs change a plan function and observe the dependent bundle change).

## Budgets

1. **Plan evaluation.** The evaluation of one derive stops, as S108 at the derive, when it exceeds any of: 100,000 evaluation steps (one step per expression node evaluated), a call depth of 64, 65,536 bytes of strings built, or 4,096 plan nodes. The message names the limit, the count reached and the plan function that was running: "the derive of Log stopped at 100000 evaluation steps in formats.Repeat; a plan is built in bounded steps". Evaluation never calls Go, does no I/O, reads no clock and uses no reflection. Test: `TestDeriveModel` (it reaches each limit and one below each).
2. **Pattern construction.** A pattern is refused, as S108 at the pattern's byte where the limit was crossed, when it expands to more than 4,096 nodes or 65,536 NFA instructions, or nests deeper than 256. A bounded repeat counts its expansion before it is built, so `a{1000}{1000}` is refused without building a million nodes. Test: rows of `TestFixtures`; `TestBudgetsAndIdentity` (`internal/stage0/regexpplan`).
3. **Matcher selection.** Building a deterministic matcher is attempted within 4,096 states and 1,000,000 counted steps of closure, edge and tag work. Direct Go is used when its emitted source is at most 8,192 bytes; else a table of at most 65,536 encoded bytes; else the canonical NFA. A limit reached here selects the next engine and is never an error, since the NFA is always built ([Lowering](#lowering) 1). Test: `TestBudgetsAndIdentity`.
4. **Visible.** `ergo inspect` shows each limit, the count each derive reached and the selection reason. A limit may change between compiler versions; the language of a pattern and the value a parse returns never depend on a limit, only the engine and the build cost do. Test: the inspect text is a row of `TestInspectAPIRoute` (`cmd/ergo`).

## Pattern grammar

1. **Bytes.** A pattern is matched against the bytes of a `string`, one byte at a time. The pattern text is printable ASCII; any other byte in the text is S108 at that byte: "a pattern is ASCII; write the byte as \xC3". Test: `TestPatternGrammar` (`internal/stage0/derive`).
2. **Atoms.** A literal byte; `.`, any byte but `\n`; an escaped metacharacter (`\.`, `\\`, `\(`, `\[`, `\{`, `\|`, `\*`, `\+`, `\?`, `\^`, `\$`, `\-`, `\]`, `\}`, `\)`); `\n`, `\r`, `\t`, `\f`, `\v`; `\xHH`, one byte; the classes `\d` (`[0-9]`), `\w` (`[0-9A-Za-z_]`), `\s` (`[\t\n\f\r ]`) and their complements `\D`, `\W`, `\S` over all 256 bytes; a bracket class `[…]` of bytes, ranges `a-z` and these escapes, complemented over all 256 bytes by a leading `^`. A range whose low end is above its high end, an empty class, or a class that holds no byte after complement is S108 at the class. These meanings equal Go's `regexp` on ASCII input. Test: `TestPatternGrammar`.
3. **Operators.** Concatenation; alternation `|`, whose left branch has priority; the greedy repeats `*`, `+`, `?`, `{n}`, `{n,}` and `{n,m}`, with `n` and `m` at most 1000 and `n <= m`; a group `( … )`, which captures nothing; and a named capture `(?<Name> … )`, `Name` an identifier. Test: `TestPatternGrammar`.
4. **Refused, with the form to write.** Each is S108 at its first byte, and the message names the replacement: a lazy or possessive repeat (`*?`, `+?`, `*+`); a backreference (`\1`, `\k<…>`); a lookaround (`(?=`, `(?!`, `(?<=`, `(?<!`); a flag group (`(?i)`) or a non-capturing group spelled `(?:` ("write ( … ): a group captures only with a name"); `(?P<`; an anchor (`^`, `$`, `\A`, `\z`, `\b`, `\B`: "a parse matches the whole text and a find the leftmost match; drop ^"); a Unicode class (`\p{…}`); a POSIX class (`[[:alpha:]]`); any other escape. Test: `TestPatternGrammar`; the texts are rows of `TestFixtures`.
5. **Languages the engine refuses.** A pattern whose language is empty (`[^\x00-\xff]`) and a repeat whose body matches the empty text (`(a?)*`, `(?<X>)+`) are S108 at the repeat: "the body of this repeat can match no bytes; each repetition must consume a byte". Test: `TestPatternGrammar`; `TestBudgetsAndIdentity`.
6. **Matching.** A parse matches the whole input. A find returns the match that starts first; among the matches at that start, the one that branch priority and greedy repeats select, the same one Go's `regexp` selects on ASCII input with the pattern anchored at its start. The match is the same for every engine ([Lowering](#lowering) 1). Test: `TestTaggedConstructionAgrees` (`internal/stage0/regexpplan`).

## Capture shapes

1. **The scope of a capture.** The scope of a named capture is the nearest named capture that encloses it, or the whole pattern. Each capture name is used once in a pattern; a second use is S108 at the second, naming the first. Test: `TestPatternShapes` (`internal/stage0/derive`).
2. **Field type by participation.** In each successful match of its scope, a capture takes part some number of times. A capture that takes part exactly once in every match of its scope gives the field type `S`; at most once, and not in every match, gives `Option[S]`; possibly more than once (under a repeat whose maximum is above one, inside its scope) gives `[]S`, which holds every occurrence in input order. `S` is `string` for a capture with no named capture inside it, and the record of rule 5 otherwise. Thus `(?<X>a+)` gives `X string` and `(?<X>a)+` gives `X []string`. Test: `TestPatternShapes`: its generated patterns compare the derived shape with a reference that counts participation on the pattern's tree, and every generated match with the reference matcher's capture tree.
3. **Absent is not empty.** A capture that does not take part is `None`, and one that takes part over no bytes is `Some("")`; a repeated capture that never takes part is the empty slice, a slice with no elements. A repeated capture's elements are its occurrences, each with its own text; the last occurrence alone is not a field, and `slices.Last(v.X)` names it. Test: `TestPatternShapes`.
4. **Repeated groups keep their records.** A repeat that can run more than once (`*`, `+`, or a count whose maximum is above one) and whose body holds two or more named captures that are not inside another named capture of that body is S108 at the repeat. `?` and a count whose maximum is one are not such repeats, so `((?<K>a)(?<V>b))?` is admitted: `((?<K>a)=(?<V>b);)*` is refused, and `(?<Pair>(?<K>a)=(?<V>b);)*` is admitted, since its body holds one capture, `Pair`. The message: "name the repeated group, (?<Entry>…)*, so each occurrence is one record". So a repeat yields one slice of records and never parallel slices that lose which key went with which value. Test: `TestPatternShapes`; the text is a row of `TestFixtures`.
5. **Nested records.** A named capture `X` with named captures inside it gives a record type named `<Owner>X`, `Owner` the type whose field it is, with one field per inner capture of its scope, in pattern order. The capture's own text is not a field. Its participation in its scope gives `<Owner>X`, `Option[<Owner>X]` or `[]<Owner>X`, as rule 2 gives for a string. Test: `TestPatternShapes`.
6. **The record form.** A pattern whose top level is not the union form of rule 7 gives a record `T` with one field per capture of the whole-pattern scope, in pattern order. A pattern with no named capture gives `T {}` and its parse only accepts or refuses. Test: `TestPatternShapes`.
7. **The union form.** A pattern whose top level is an alternation in which every branch is exactly one named capture gives a union `T` with one variant per branch, named by the capture, in branch order. A variant whose capture has no named capture inside it is `Name { Value string }`; otherwise its fields are rule 5's. A top-level alternation in which some branch is one named capture and another is not is S108 at the first unnamed branch: "every branch of Token is a named capture, or none is: name this branch, or group the alternation as ( … ) for a record". Grouping the alternation, `((?<A>x)|(?<B>y))`, gives the record `{ A Option[string], B Option[string] }`. Test: `TestPatternShapes`.
8. **Equality.** Two values of a derived type are equal when their fields are equal, slice elements included, by the type's `==` where it is comparable and by the structural equality that laws use otherwise. Test: `TestPatternShapes`.

## The pattern bundle

1. **Parse.** `type T derive regex.Pattern(p)` derives `func ParseT(s string) T fails NoMatch`. It succeeds when `s` as a whole is in the language of `p`, with the value that [Pattern grammar](#pattern-grammar) 6 selects and [Capture shapes](#capture-shapes) projects. Test: `TestPatternShapes`; `TestPatternLoweringAgrees` (`internal/stage0/lower`).
2. **The failure.** The prelude's `NoMatch { Type string, At int }` is the one failure. `Type` is the derived type's name; `At` is the length of the longest prefix of `s` that is also a prefix of some word of the language: the byte at which no match can continue, or `len(s)` when the text ends too early. For `[0-9]{4}`, `"12x4"` fails at 2, `"123"` at 3 and `"12345"` at 4. `At` is the same for every engine. Test: `TestPatternShapes`.
3. **Find.** `func FindT(s string, from int) Option[(T, int, int)]` returns the match of [Pattern grammar](#pattern-grammar) 6 that starts at or after `from`, with its start and end as byte positions of `s`. A `from` below 0 or above `len(s)` gives `None`. A find keeps no state between calls: a caller iterates by calling it again from the end of the last match, or from one byte later after an empty match. Test: `TestPatternShapes`.
4. **Substrings.** A captured `string` is a substring of `s` and shares its bytes, as Go's slicing does; holding a capture keeps all of `s` alive. Test: `TestPatternLoweringAgrees`.
5. **Laws.** The derivation adds two laws, which `ergo test` runs with the package's other laws:
   - `TMatches(s string)`: `ParseT(s)` and `FindT(s, 0)` agree with the reference matcher ([Lowering](#lowering) 6): the same success or failure, the same `At`, the same spans, and equal values by [Capture shapes](#capture-shapes) 8. Half its cases draw `s` from the witness generator of rule 6 and half draw arbitrary bytes.
   - `TAccepts(w string)`: each witness `w` of rule 6 parses.

   Both are reported as tested, by the one rule of [Laws](types.md#laws) 10: the input domain is all strings, so they are never proved. Test: `TestPatternLoweringAgrees`.
6. **Witnesses.** The witness generator walks the pattern's tree: it picks a branch of an alternation, a byte of a class, and a count of a repeat, within a size that grows with the case's size, so each word of the language is reached at a large enough size. A generated word need not be matched by the branch that generated it: the reference decides the value. The generator reaches an absent and a present optional capture, and a repeat of zero, one and several occurrences. A failing case prints the seed, the pattern, the text, both values and the command that replays it. Test: `TestPatternShapes` (each shape branch reached, counted by the generator).

## Evidence

1. **The compiler's checks decide the matcher.** Evaluating the plan, deriving the shape, and building and checking the matcher ([Lowering](#lowering) 1 and 2) are checks of the compiler. They alone decide which engine is emitted. Test: `TestConstructionRejectsCorruption` (`internal/stage0/regexpplan`).
2. **The laws decide nothing.** `TMatches` and `TAccepts` are tested regression evidence. A law that passed never selects an engine, never removes a check, never stands as the evidence of a fact, and never admits a rewrite; a refuted law fails `ergo test` as any law does. No input of the compiler's matcher construction is a law result. Test: `TestConstructionRejectsCorruption`: a corrupt candidate is refused even when a law is forced to report that it passed.
3. **No proof claim beyond its domain.** A finite list of every case proves a statement only about that list. The construction argument ([Lowering](#lowering) 2) is the compiler's elaboration contract, as the lowering of `match` is: it is checked in full for each pattern, and it is not a machine proof about the Go compiler. Test: `TestTaggedConstructionAgrees`.

## Diagnostics

1. **Inside the literal.** An error in a pattern (a bad escape, range, class, repeat bound or capture name, a duplicate name, a refused form or a crossed limit) is S108 at the byte of the pattern that causes it, with that byte's line and column in the source file. The checker maps the decoded byte back through the escapes of an interpreted string and through the lines of a raw string. Test: rows of `TestFixtures`, one for each form; `TestPatternDiagnostics` (`internal/stage0/check`): generated patterns with one error at a chosen byte, spelled as raw, interpreted and concatenated strings, give the error at that byte's source position.
2. **Built text.** A pattern text built from pieces (a concatenation, an interpolation, a parameter of a plan function, a constant of another package) keeps, for each byte, the position of the literal that spelled it. The error is at that position. When it is in another package, or in a plan function's body, the diagnostic adds the derive as related information ("derived at app/date.ergo:4:6"). Test: `TestPatternDiagnostics`.
3. **One mistake, one diagnostic.** A refused derive declares `T` as a refused type: a use of `T`, `ParseT` or `FindT` adds no diagnostic ([diagnostics](diagnostics.md)). The checker never replaces a refused pattern by `any`, a map of captures, a wider type or a run-time panic. Test: `TestPatternDiagnostics`.

## Lowering

1. **Built at compile time.** The compiler turns a pattern into one canonical ordered tagged NFA, the reference. It then tries a deterministic matcher that follows the same transitions; when the construction check (rule 2) holds within [Budgets](#budgets) 3, it emits direct Go control flow or a table of the same edges, and otherwise the canonical NFA. A capture is recorded as ordered open and close events, so every occurrence of a repeated capture and the nesting of its records are kept. No pattern is parsed or compiled at run time, and no matcher has a mutable package variable or scratch shared between calls. Test: `TestTaggedConstructionAgrees`, `TestEmittedDriversAgree` (`internal/stage0/regexpplan`).
2. **The construction check.** Each tree form (empty, bytes, concatenation, alternation, capture, repeat) builds NFA paths that keep the language, the branch priority and the whole event tree. A deterministic candidate is used only when a check over each reachable state, all 256 bytes and the end of input shows that each edge follows exactly one NFA path with the same ordered events; the check runs on the emitted Go's own edges or table literals. A candidate with more than one possible event history, or one whose check ran out of budget, is refused, and the NFA is used. Test: `TestConstructionRejectsCorruption`.
3. **Typed results.** The emitted matcher writes each capture that takes part at most once in its scope to fixed local positions and builds `T` from them: it allocates no event storage. Under the direct or table engine, the matcher of a pattern with only such captures allocates nothing. The NFA engine keeps its thread lists and their histories on the heap, and a repeated capture allocates its result slice; `ergo inspect` shows each such matcher as allocating. Test: `TestPatternLoweringAgrees` counts the allocations of each emitted parse matcher at run time, and those of a fixed plan under the direct and table engines are zero.
4. **Linear find.** For a fixed pattern, the work of `FindT` per byte of `s` is bounded by a constant of the pattern: it runs the starts of all positions in one pass, earlier starts first, and does not restart at each position after a failed prefix. Test: `TestPatternLoweringAgrees` (a work counter that the matcher exposes grows linearly with the input on failing inputs, at small sizes; no time is measured).
5. **Shared and cached.** Patterns with equal canonical plans, grammar profile, mode and capture names share one matcher; each derived type keeps its own typed adapter. A cache of built matchers is keyed by that identity and the compiler's build identity, so a matcher built by another compiler build is never reused. A pattern that no reachable code uses emits nothing. Test: `TestBudgetsAndIdentity`; `TestPatternLoweringAgrees`.
6. **The reference lowering.** `-X lower.patternLowering=reference` builds every pattern as the canonical NFA. It stays selectable, every example's `ergo test` passes under both lowerings, and the derived laws compare each parse with it in the test build. A test may also force the direct or the table form on every pattern that has a deterministic candidate; the build never does. Test: `TestPatternLoweringAgrees` runs seeded generated patterns and inputs (required, optional and repeated captures, nested records under each, and unions) under the selected engine, the reference, and the forced direct and table forms. Each engine is reached, and every one gives the reference's results. A failing seed prints the Ergo source, both outputs and the replay command.
7. **Speed.** The target for a parse is at most the instructions of the faster of Go's `regexp`, compiled once beforehand and producing the same captures, and an optimised hand-written scanner, with no more bytes and allocations per operation than that scanner. A claim of speed is measured on the same host at base and head; until then none is made. Test: none; receipts are measured.

## Coherence with codecs

1. **Codecs are unchanged.** A derived type has the wire form the [codec rule](types.md#codecs) gives the same declaration written by hand: a pattern record of strings is wire by its structure, and a derive adds no `Wire`. A `Wire(x T) string` written in the file of the derive forms a by-name pair with the derived `ParseT`, and the pair's round-trip law is derived as for a written pair. The derivation never invents an inverse of a parse. Test: `TestDeriveModel`.
2. **Authority is unchanged.** A derived record is an ordinary record: construction authority follows its field names as for a written record ([types](types.md#structs)), and the derive gives no guarantee that a value spells a word of its pattern. A type that guarantees its original text keeps that text in an unexported field and is built only by its own package's parse function. Test: `TestDeriveModel`.
3. **Rows are unchanged.** `ParseT` fails `NoMatch` only; a caller that converts a capture further (a number's range, a calendar date) writes that conversion and its failure row. Test: `TestDeriveModel`.

## Expansion examples

```ergo
import regex

type Date derive regex.Pattern(`(?<Year>[0-9]{4})-(?<Month>[0-9]{2})(-(?<Day>[0-9]{2}))?`)
// type Date { Year string, Month string, Day Option[string] }
// func ParseDate(s string) Date fails NoMatch
// func FindDate(s string, from int) Option[(Date, int, int)]
// law DateMatches(s string) …; law DateAccepts(w string) …
// ParseDate("2026-11") is Date{Year: "2026", Month: "11", Day: None{}}
// ParseDate("2026-1x") fails NoMatch{Type: "Date", At: 6}

type Query derive regex.Pattern(`(?<Pair>(?<Key>[a-z]+)=(?<Value>[0-9]*)&?)*`)
// type QueryPair { Key string, Value string }
// type Query { Pair []QueryPair }
// ParseQuery("a=1&b=") is Query{Pair: []QueryPair{{Key: "a", Value: "1"}, {Key: "b", Value: ""}}}

type Path derive regex.Pattern(`(/(?<Seg>[a-z0-9]+))+`)
// type Path { Seg []string }

// package ids, a user package
import content
import regex

func Fixed(prefix string, width int) content.Plan {
	regex.Pattern("\(prefix)-(?<Num>[0-9]{\(width)})")
}

// package app
import app/ids

type Ticket derive ids.Fixed("TK", 6)
// type Ticket { Num string }; ParseTicket("TK-004211") is Ticket{Num: "004211"}
// ids.Fixed("T(K", 6) is S108 at the ( in app's literal "T(K": "unclosed group", derived at the Ticket line
```

## Prior art

- CTRE (C++) parses a pattern in templates at compile time and specialises the matcher; it admits backreferences, so it is not a DFA guarantee. Zig's `ctregex` uses `comptime` with an evaluation branch quota, the model of the plan budget. ArkType's `arkregex` infers capture types in TypeScript's type checker and documents its depth limits; Ergo derives types from a value at one declaration instead of a type-level parser.
- Tyre and `ppx_tyre` (OCaml) type captures as options, lists, records and variants, the model of the capture shapes; their matcher is the `Re` library at run time, and a match on them has no exhaustiveness check. Ergo's union form is matched exhaustively.
- re2c emits direct Go control flow from regular expressions with tags for submatches, last-position and history tags, and a choice between code and tables; Ragel emits tables or code with actions. Ergo takes ordered history tags and the code/table choice, with the construction check.
- Rust removed its compile-time `regex!` plugin in 2017 as unmaintained and slower than the run-time engine; its 1.13 `regex!` compiles lazily at run time. `regex-automata` keeps several engines (PikeVM, bounded backtracker, one-pass, DFAs) apart and selects by measurement. Ergo keeps the NFA reference selectable and makes no speed claim before receipts.
- Go's `regexp` compiles at run time and selects one-pass, bounded backtracking or an NFA; it returns the last occurrence of a repeated group. Ergo returns every occurrence.
- Elixir's `~r` sigil compiles a literal pattern during compilation and embeds the result for Erlang's `:re` (PCRE); captures are maps. ReScript's `%re` and its regex literals emit a JavaScript regex and leave matching to the host engine. Gleam's `gleam/regexp` binds the target's engine and returns positional `Option` captures. None derives a typed record or union from a pattern, and each matches in the host's run-time engine; Ergo checks the pattern at check time and emits a matcher per pattern.
- MoonBit documents checked regex literals and their composition, with first and longest match forms.
- Effect Schema derives a decoder, an arbitrary and typed issues from one schema value at run time; Ergo takes that purpose (one declaration gives a parser, its failure, a generator and laws) as check-time declarations, without a schema object at each match.
