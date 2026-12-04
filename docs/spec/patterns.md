# Derived types and patterns

Status: **implemented**: `std/regex` implements typed byte regular expressions (`regex.Pattern`) as a zero-privilege pure Ergo content mapper emitting `ParseT` and linear one-pass `FindT` over the unified `content.ContentInput -> content.MappedErgo` contract; compiler-hardcoded `TypePlan` constructors (`Record`, `Union`, `Optional`, `List`, `Refine`), `internal/stage0/regexpplan`, `internal/stage0/derive`, and `lower/pattern.go` are retired.

A declaration `type T derive E` evaluates `E`, a `content.Plan` ([content-mappers.md](content-mappers.md)), at check time and derives a bundle of ordinary declarations owned by `T`: `T`, helper types, parse/find functions, and laws. Plans are built by mapper constructors (such as `regex.Pattern`) and pure plan functions in any package. All pattern checking and matcher lowering happen at compile time; no pattern is parsed or compiled at run time.

Examples below are fenced as `ergo` because single blocks span multiple packages.

```ergo
// package formats
import content
import regex

func DateShape() content.Plan {
	regex.Pattern(`(?<Year>[0-9]{4})-(?<Month>[0-9]{2})(-(?<Day>[0-9]{2}))?`)
}

// package app
import app/formats
import regex

type Date derive formats.DateShape()
// derives Date { Year string, Month string, Day Option[string] }, ParseDate, FindDate

type Token derive regex.Pattern(`(?<Word>[A-Za-z]+)|(?<Number>[0-9]+)`)
// derives type Token = Word { Value string } | Number { Value string }

func describe(text string) string fails NoMatch {
	match try ParseToken(text) {
	case Word as w: "word \(w.Value)"
	case Number as n: "number \(n.Value)"
	}
}
```

## Derivation

1. **Syntax.** `type T derive E` is a type declaration whose body is `E`. `derive` is contextual: it has meaning only after a type name and before an expression-starting token on the same line; elsewhere `derive` is an identifier (`type T derive` at line end declares `T` over a type named `derive`). A derived type takes type parameters only on a direct `Provider` call ([Provider plans](#provider-plans)), and `derive` does not combine with `where` or a body (each is S001 at `derive`).
2. **The plan.** `E` has type `content.Plan` ([Plans](#plans)) and is a plan expression: a call of a mapper constructor or plan function ([Plan functions](#plan-functions)) whose arguments are constants or plan expressions. The checker evaluates `E` once at check time under [content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity) budgets; any other expression is S108 at `E`.
3. **The bundle.** `E`'s value determines the declarations owned by `T`: `T`, shape types ([Capture shapes](#capture-shapes) 5), functions, and laws ([The pattern bundle](#the-pattern-bundle), [Coherence](#coherence-with-codecs)). The parser places them after `T` marked derived; the formatter prints `type T derive E` as written and does not print what it derives. Derived declarations are ordinary declarations of `T`'s package: calls, `match`, codecs, the checker, and `ergo inspect` find them by name as written ones.
4. **Names.** Derived names follow standard visibility: upper-case `T` derives `ParseT` and `FindT`, lower-case `t` derives `parseT` and `findT` ([Refinements](types.md#refinements) 4). Capture and field names stay as written, never capitalised or renamed. Collision with any written or derived declaration in the package is S108 at the derive, naming both: "DateEntry is already declared in this package: the derive of Date generates it".
5. **Order and cycles.** The checker evaluates each derive after the plan functions it calls and before any declaration using a derived name. A cycle through derives, plan functions, and mappers is S108 at the first derive, naming each step ([content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity) 5).
6. **No other door.** Only `type … derive` turns a plan into types; elsewhere a plan function returns a `content.Plan` value and no function's result type depends on an argument's value. Derivation keys on the plan value, never the function or package name that built it: std and user functions building equal plans derive equal bundles.
7. **Inspection.** `ergo inspect` reports each derived type's evaluated plan and derived declarations, plus for patterns: byte grammar profile, matching mode (whole text for parse, leftmost for find), selected engine, why faster engines are skipped, and [Budgets](#budgets) 4 counts.

## Plans

1. **A plan is a content-mapper plan.** A derive's plan is a `content.Plan` record (`std/content`): mapper function, media kind, input bytes, and companions ([content-mappers.md](content-mappers.md#core-contract)). `regex.Pattern(text)` builds a byte-pattern plan; any package may declare a mapper and constructor. Derivation keys on plan value, never package ([content-mappers.md](content-mappers.md#zero-std-privilege-and-separation-from-provider-derives) 1).
2. **The retired algebra.** The predeclared `TypePlan` constructors (`Refine`, `Record`, `Union`, `Optional`, `List`, `Pattern`, `Field`, `FieldPlan`) are retired. Span refinements use `where` (`type Port int where 1 <= it && it <= 65535`, [Refinements](types.md#refinements)); records, unions, options, and slices use ordinary declarations and the [codec rule](types.md#codecs). `Of[X]()` remains syntax only as an argument of [Provider plans](#provider-plans); `NoMatch` ([The pattern bundle](#the-pattern-bundle) 2) stays predeclared.

## Provider plans

A derived provider is a test provider of a capability derived by the checker from the capability's declared operations without name lists or reflection. `testing.Script[S]` ([stdlib.md](stdlib.md#testing), Testing 7–12) is declared `type Script[S] derive Provider(Of[S](), Of[Op](), Of[NoArgs]())`; any package may declare another, with no package or type name special-cased. `Provider` derives inspect capability operations inside the checker and remain distinct from byte-asset [content mappers](content-mappers.md#zero-std-privilege-and-separation-from-provider-derives).

1. **The plan.** `type T[S] derive Provider(Of[S](), Of[F](), Of[N]())`: a direct `Provider` call where `T` has one type parameter named in the first `Of`. Each argument is syntax, giving `T` an empty record body without running derive evaluation, so every package parsing `T` sees the same declaration. Any other direct `Provider` shape is S001 at `derive`; an indirect `Provider` plan (e.g. from a plan function) is S108 at `derive` because plan functions lack type parameters ([Plan functions](#plan-functions) 1).
2. **The instance.** `T[X]` is a record with one field per operation `m` of `X`, named `m`, of type `F[A, G]` (`A` is `m`'s single parameter type, tuple of parameters, or `N` for none; `G` is `m`'s function signature type). `T[X]` implements `X`: each operation records its arguments and calls its field's answer. A non-capability, sealed capability, or operation returning `Task` or taking a function, borrow, or resource is S108 at the instance (`stdlib.md`, Testing 7). The checker reads operations and builds the record when instantiating `T[X]`.
3. **The field type.** `F` takes two type parameters and has one of two forms; `N` is an empty record; else S108 naming the missing part.
   - **A runtime field type** names `extern go …/runtime/v1.V` with `NewV` and `V.Call`. Naming `V` requires a trusted module ([interop.md](interop.md)); `testing.Op` is open to all modules.
   - **An Ergo field type** is an exported Ergo type whose package declares `func NewF[A, G]() F[A, G]` ([runtime.md](runtime.md#tests), Tests, Capabilities) and `func Call[A, G](r F[A, G], a A) Option[G]` (records arguments and returns any set answer). Neither has a row, since the provider answers on the caller's task with no capability of its own. Modules may write full recorders in Ergo (`examples/particles/record`), and `testing.Op` is one field type among others.
4. **Lowering.** An instance is a Go struct with one field per operation (`F[A, G]`), initialized by `NewV` or `NewF[A, G]`. Its conversion to `X` builds an adapter whose methods record calls and invoke answers (runtime fields lock, append, and call; Ergo fields call `Call` on the caller's task and narrow `Option`). Missing answers are the same defect in both.

## Plan functions

1. **What a plan function is.** A function returning `content.Plan` with no `fails` or `needs` row, no `extern`, and no type parameters, whose arguments from derives are constants or plan expressions. It is pure and capability-free ([content-mappers.md](content-mappers.md#pure-evaluation-budgets-and-hermeticity)): any `import go`, capability, or task use is S108 at that use.
2. **Ordinary and exported.** An ordinary package function exported by an upper-case name; user packages may declare plan functions and other packages derive from them. Derivation extends only via content mappers: packages cannot register syntax, solvers, or type-checker hooks.
3. **Evaluated at check time.** A derive evaluates its plan and named mapper at check time; the program runs only the derived declarations.
4. **Across packages.** Package summaries include the checked body of each exported plan function, so changing that body re-checks dependent deriving packages.

## Budgets

1. **Plan evaluation.** Derive evaluation stops with S108 at the derive when exceeding 100,000 evaluation steps (expression nodes), call depth 64, 65,536 string bytes built, or 4,096 plan nodes: "the derive of Log stopped at 100000 evaluation steps in formats.Repeat; a plan is built in bounded steps". Evaluation performs no Go calls, I/O, clock reads, or reflection.
2. **Pattern construction.** Pattern expansion stops with S108 at the crossing byte when exceeding 4,096 nodes, 65,536 NFA instructions, or nesting depth 256. Bounded repeats count their expansion before construction (e.g. `a{1000}{1000}` fails without building a million nodes).
3. **Matcher selection.** Deterministic construction allows up to 4,096 states and 1,000,000 work steps (closure, edge, tag work): direct Go up to 8,192 source bytes, else table up to 65,536 encoded bytes, else canonical NFA. Exceeding a budget selects the next engine and is never an error ([Lowering](#lowering) 1).
4. **Visible.** `ergo inspect` reports each limit, reached count, and selection reason. Limits may vary across compiler versions and never change a pattern's language or parse values.

## Pattern grammar

1. **Bytes.** Patterns match `string` bytes, one byte at a time. Pattern text must be printable ASCII; any other byte is S108 there: "a pattern is ASCII; write the byte as \xC3".
2. **Atoms.** Literal byte; `.` (any byte except `\n`); escaped metacharacters (`\.`, `\\`, `\(`, `\[`, `\{`, `\|`, `\*`, `\+`, `\?`, `\^`, `\$`, `\-`, `\]`, `\}`, `\)`); `\n`, `\r`, `\t`, `\f`, `\v`; `\xHH`; classes `\d` (`[0-9]`), `\w` (`[0-9A-Za-z_]`), `\s` (`[\t\n\f\r ]`) and 256-byte complements `\D`, `\W`, `\S`; bracket class `[…]` with ranges `a-z`, escapes, and `^` complement over 256 bytes. Inverted ranges, empty classes, or empty complements are S108 at the class. Meanings match Go's `regexp` on ASCII.
3. **Operators.** Concatenation; left-priority alternation `|`; greedy repeats `*`, `+`, `?`, `{n}`, `{n,}`, `{n,m}` (`n, m <= 1000`, `n <= m`); non-capturing group `( … )`; named capture `(?<Name> … )`, `Name` an identifier.
4. **Refused, with the form to write.** Each is S108 at its first byte with a message naming the replacement: lazy/possessive repeats (`*?`, `+?`, `*+`); backreferences (`\1`, `\k<…>`); lookaround (`(?=`, `(?!`, `(?<=`, `(?<!`); flag groups (`(?i)`) or `(?:` ("write ( … ): a group captures only with a name"); `(?P<`; anchors (`^`, `$`, `\A`, `\z`, `\b`, `\B`: "a parse matches the whole text and a find the leftmost match; drop ^"); Unicode classes (`\p{…}`); POSIX classes (`[[:alpha:]]`); any other escape.
5. **Languages the engine refuses.** Empty-language patterns (`[^\x00-\xff]`) and repeats whose body matches empty text (`(a?)*`, `(?<X>)+`) are S108 at the repeat: "the body of this repeat can match no bytes; each repetition must consume a byte".
6. **Matching.** Parse matches the whole input. Find returns the first-starting match, breaking ties by branch priority and greedy repeats (matching anchored Go `regexp` on ASCII), identically across engines ([Lowering](#lowering) 1).

## Capture shapes

1. **The scope of a capture.** The nearest enclosing named capture, or the whole pattern. Capture names are unique within a pattern; a duplicate is S108 at the second, naming the first.
2. **Field type by participation.** Per successful scope match: participating in every match gives `S`; at most once gives `Option[S]`; possibly more than once (under a repeat with max > 1 inside its scope) gives `[]S` in input order (`S` is `string` or a rule 5 record). Thus `(?<X>a+)` gives `X string` and `(?<X>a)+` gives `X []string`.
3. **Absent is not empty.** Non-participating captures yield `None` (or empty slice for repeated captures); empty-byte participation yields `Some("")`. Repeated captures hold every occurrence in order; the last occurrence alone is not a field, and `slices.Last(v.X)` names it.
4. **Repeated groups keep their records.** A repeat with max > 1 (`*`, `+`, or count max > 1) whose body holds two or more named captures not inside another named capture of that body is S108 at the repeat: "name the repeated group, (?<Entry>…)*, so each occurrence is one record". `?` and max-1 counts (e.g. `((?<K>a)(?<V>b))?`) and single-capture bodies (e.g. `(?<Pair>(?<K>a)=(?<V>b);)*`) are admitted.
5. **Nested records.** A named capture `X` containing named captures produces record `<Owner>X` with one field per inner capture of its scope in pattern order (without `X`'s own text), typed by rule 2 participation.
6. **The record form.** A top-level pattern not in rule 7's union form gives record `T` with one field per whole-pattern capture in pattern order; a pattern with no named captures gives `T {}` and its parse only accepts or refuses.
7. **The union form.** A top-level alternation where every branch is one named capture gives union `T` with one variant per branch in branch order (`Name { Value string }`, or rule 5 fields). Mixed named/unnamed branches are S108 at the first unnamed branch: "every branch of Token is a named capture, or none is: name this branch, or group the alternation as ( … ) for a record". Grouping (`((?<A>x)|(?<B>y))`) gives record `{ A Option[string], B Option[string] }`.
8. **Equality.** Values are equal when their fields (including slice elements) are equal, using `==` where comparable and structural equality otherwise.

## The pattern bundle

1. **Parse.** `type T derive regex.Pattern(p)` derives `func ParseT(s string) T fails NoMatch`, succeeding when `s` as a whole matches `p` with [Pattern grammar](#pattern-grammar) 6 and [Capture shapes](#capture-shapes).
2. **The failure.** Prelude `NoMatch { Type string, At int }` is the sole failure: `Type` is `T`'s name; `At` is the longest valid-prefix length (`len(s)` if truncated; for `[0-9]{4}`, `"12x4"` fails at 2, `"123"` at 3, `"12345"` at 4), identical across engines.
3. **Find.** `func FindT(s string, from int) Option[(T, int, int)]` returns the [Pattern grammar](#pattern-grammar) 6 match starting at or after `from` with byte offsets (`None` for `from < 0` or `from > len(s)`). It is stateless: callers advance from the match end, or +1 byte after an empty match.
4. **Substrings.** Captured `string` values are substrings sharing `s`'s backing bytes (as Go slicing does), so holding a capture keeps `s` alive.
5. **Laws.** The derive emits two laws run by `ergo test`:
   - `TMatches(s string)`: `ParseT(s)` and `FindT(s, 0)` agree with the reference matcher ([Lowering](#lowering) 6) on outcome, `At`, spans, and [Capture shapes](#capture-shapes) 8 equality (half from rule 6 witnesses, half arbitrary bytes).
   - `TAccepts(w string)`: every rule 6 witness `w` parses.

   Both report as tested, never proved ([Laws](types.md#laws) 10).
6. **Witnesses.** The witness generator walks the pattern tree, picking alternation branches, class bytes, and repeat counts bounded by case size so every word is reached at large enough sizes; it covers absent/present options and 0/1/multi repeats. Generated words need not match via the generating branch: the reference decides the value. Failures print seed, pattern, text, both values, and replay command.

## Evidence

1. **The compiler's checks decide the matcher.** Plan evaluation, shape derivation, and matcher construction/verification ([Lowering](#lowering) 1–2) solely decide the emitted engine.
2. **The laws decide nothing.** `TMatches` and `TAccepts` are regression evidence only: they never select engines, remove checks, prove facts, or admit rewrites; a refuted law fails `ergo test`.
3. **No proof claim beyond its domain.** Finite checks prove statements only over their checked cases; [Lowering](#lowering) 2 is checked per pattern, not a machine proof about the Go compiler.

## Diagnostics

1. **Inside the literal.** Pattern errors (bad escapes, ranges, classes, bounds, capture names, duplicates, refused forms, crossed limits) report S108 at the offending byte's source line and column, mapped through string escapes and raw-string newlines.
2. **Built text.** Pattern text assembled from concatenation, interpolation, plan parameters, or cross-package constants preserves per-byte literal positions and reports errors there, adding related info when coming from another package or plan function ("derived at app/date.ergo:4:6").
3. **One mistake, one diagnostic.** A refused derive declares `T` as a refused type so uses of `T`, `ParseT`, and `FindT` emit no cascading diagnostic ([diagnostics](diagnostics.md)). Refused patterns never fall back to `any`, a capture map, a wider type, or a runtime panic.

## Lowering

1. **Built at compile time.** Each pattern compiles to one canonical ordered tagged NFA (the reference). If [Lowering](#lowering) 2 holds within [Budgets](#budgets) 3, the compiler emits direct Go control flow or a table of the same transitions; otherwise it emits the canonical NFA. Ordered open/close capture events preserve repeated occurrences and record nesting. No pattern is parsed or compiled at run time, and matchers share no mutable package variables or scratch.
2. **The construction check.** Every tree form (empty, bytes, concatenation, alternation, capture, repeat) builds NFA paths preserving language, branch priority, and full event tree. A deterministic candidate is used only after checking every reachable state against all 256 bytes and EOF on the emitted Go edges/tables to confirm each edge follows one NFA path with identical ordered events; ambiguity or budget exhaustion falls back to the NFA.
3. **Typed results.** Captures taking part at most once in their scope write to fixed locals without event storage (zero heap allocations under direct or table engines). NFA thread lists/histories and repeated capture slices allocate; `ergo inspect` flags allocating matchers.
4. **Linear find.** For a fixed pattern, `FindT`'s work per byte of `s` is bounded by a pattern constant: it tracks all starts in one pass (earlier starts first) without restarting after failed prefixes.
5. **Shared and cached.** Patterns with equal canonical plans, grammar profile, mode, and capture names share one matcher with per-type adapters, cached by that identity and the compiler's build identity. Unreachable patterns emit nothing.
6. **The reference lowering.** `-X lower.patternLowering=reference` forces the canonical NFA for every pattern; `ergo test` passes under both lowerings and derived laws compare parses against the reference. A test may force direct or table forms on patterns with deterministic candidates; the build never does.
7. **Speed.** The target parse cost is at most the faster of Go's `regexp` (compiled once with matching captures) and an optimized hand-written scanner, with no more bytes or allocations per operation. Speed claims require same-host base/head measurements.

## Coherence with codecs

1. **Codecs are unchanged.** Derived types follow the [codec rule](types.md#codecs) without adding `Wire`. A `Wire(x T) string` in the derive's file pairs by name with `ParseT` for a round-trip law; derivation never invents a parse inverse.
2. **Authority is unchanged.** Derived records have ordinary field-based construction authority ([types](types.md#structs)) with no guarantee that values spell valid pattern inputs unless fields are unexported and built only by `ParseT`.
3. **Rows are unchanged.** `ParseT` fails `NoMatch` only; further capture conversions declare their own failures.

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

- Zig `ctregex` (`comptime` branch quota), ArkType `arkregex` (type-level capture inference), and C++ CTRE (compile-time template matching).
- OCaml Tyre / `ppx_tyre`: typed `Option`, list, record, and variant captures without exhaustive union checks or compile-time automata.
- re2c and Ragel: direct control-flow vs table lowering with ordered history tags.
- Rust `regex-automata` and Go `regexp`: multi-engine matching; Go `regexp` returns only the last occurrence of a repeated group, while Ergo returns every occurrence.
