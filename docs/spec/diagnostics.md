# Diagnostics

Status: **implemented**: S001 by the parser `internal/stage0/syntax`, and the other codes by the checker `internal/stage0/check`, which `ergo check` and `ergo diagnostics` run. The checker's code table (`internal/stage0/check/codes.go`) mirrors this page; a test keeps the table, the emitted codes and the rows below in step. `ergo build` and `ergo run` run the checker first, then lower the checked program from the checker's output (`internal/stage0/lower`, check-v1); a form the lowering does not lower yet is refused at build with S109 naming the ticket or stage that owns it, at its position, and nothing is written (`internal/stage0front`). The checker's fixtures are in `conformance/check/accept/check/fixtures`; the prototype's fixtures (first line `// want CODE`) keep their outcome except the changes [the parity table](../../internal/stage0/check/testdata/parity.overrides) lists. The main compiler maps each rule to a code in its EF registry (README Gap 18).

A diagnostic has a position, a code and a message: `file:line:col: CODE message`. A file with any diagnostic does not build. The checker reports every diagnostic, sorted by position; an invalid operand or type suppresses every diagnostic that would follow from it, so one mistake gives one diagnostic (D3). A refused binder adds nothing at its reads; elsewhere the name means what it means without it. A type whose declaration is refused, and a case of a union that lost a variant, add no diagnostic where used.

**Messages.** A message names a type as the reporting package's source writes it, so it resolves where reported (`TestDiagnosticTypeNamesResolve`), and names what happened and the form to write (`TestDiagnosticMessagesSayWhatHappened`). Fixtures are in `conformance/check/accept/check/fixtures`.

## Codes

| Code | Rule | Spec section | Fixture example |
| --- | --- | --- | --- |
| S001 | Source text must lex and parse: valid identifiers, terminated strings, known number suffixes, no Go form outside the language, no mixed keyed and positional literal. | [grammar](grammar.md) | `probes/nonletter-name.ergo` |
| S101 | Every error that can escape a function must be in its declared `fails` row. | [rows: error rows](rows.md#error-rows) | `reject/undeclared-error.ergo` |
| S102 | Every capability a body charges must be in its capability row or discharged by an enclosing `with`. | [rows: capability rows](rows.md#capability-rows) | `reject/missing-capability.ergo` |
| S103 | Totality: a `catch` without `try` must handle every error in the caught row, a `match` must name every constructor (variants, nested; `bool` constants; tuples) or have `case _`, and a `let` or `for` pattern must cover its value. | [rows: catch](rows.md#catch), [rows: totality](rows.md#totality) | `reject/catch-not-total.ergo`, `type-switch-not-total` |
| S104 | Every name must resolve, in the role its position gives it: locals, functions, types, fields, methods, capabilities, contexts and error types. | [types](types.md), [rows](rows.md) | `reject/unknown-name.ergo` |
| S105 | A fallible expression must be tried, caught or returned; it cannot stand in a value position. | [rows: error rows](rows.md#error-rows) | `probes/composite-error.ergo` |
| S106 | A context provider must implement its capability, with the same signatures and no wider error row. | [rows: context](rows.md#context) | `probes/provider-parameter.ergo` |
| S107 | A function with a result must not reach the end of its body. | [rows: totality](rows.md#totality) | `missing-return` |
| S108 | Types and declarations must be used consistently: no type mismatch, duplicate declaration, invalid literal, unsatisfied constraint, kind conflict, context cycle or misuse of a construct. | [types](types.md), [rows](rows.md) | `probes/duplicate-field.ergo` |
| S109 | A construct another ticket owns is refused, naming that ticket; at build only, a form the lowering does not lower yet, naming its owner. | [rows: context](rows.md#context), [runtime: G1](runtime.md) | `context-constructor-is-37` |
| S110 | A declared local, binding or import must be read, and an expression statement must be a call, a receive, `try` or `catch`, as in Go. | [grammar: statements](grammar.md#statements) | `probes/unused-expression.ergo` |
| S111 | A context must not have two entries for one capability, except a `replace` of an embedded entry. | [rows: context](rows.md#context) | `duplicate-context-entry` |
| S112 | A map's key type must not be a resource in v0. | [resources: containers](resources.md#containers) | `TestResourceTypeModel` (generated); at an instantiation, `TestTakesInferenceModel` (generated) |
| S113 | The entry function `main` takes no parameters, returns no value (an error row is allowed) and is not called. | [rows: capability rows](rows.md#capability-rows) | `main-parameter`, `main-called`, `main-value-result` |
| S114 | Outside its package, a record with an unexported field is not built by a literal, a record update or an implicit zero value. | [types: zero values](types.md#zero-values-and-definite-initialisation) 6, [grammar: visibility](grammar.md#visibility) 3 | `TestConstructionAuthority`, `TestConstructionAuthorityShapes` |
| S115 | A top-level law or test stands in a file that declares one of its subjects, and names at least one declaration of its package. | [types: laws](types.md#laws) 15, [grammar: declarations](grammar.md#declarations) 11 | `TestLawPlacement` |

## Rules by code

### S001: syntax

The parser reports S001 with a specific message, a byte offset and length, a line and a byte column, and the first error only; the formatter refuses a file with S001. A type that mixes fields with operations or laws is S108 from the parser ([grammar](grammar.md#declarations) 5).

- An identifier is tested on decoded code points; invalid UTF-8 or a code point that cannot start or continue it is S001; a composite literal mixes keyed and positional elements.
- A Go habit outside the grammar names the Ergo form ([grammar: Old spellings](grammar.md#old-spellings)); an old Ergo-only spelling (`wire`, `catch e`, `uses`) is the plain S001; a `try` with no operand is S001.
- A keyword or reserved word used as a name; a parameter, field or pattern named `needs`; a word outside the language where a declaration or statement starts.
- A context header with `provides` ("provides is gone"); `takes` after a signature and `escaping` before `func` name `own` ([grammar](grammar.md#declarations) 13).
- A form the grammar does not admit: a local type declaration, a `~` constraint, a type parameter list on an operation, a trailing block without the call's parentheses, a statement-leading `if`, `match` or `for` continued by an operator, selector or call, `case limit + 1:`, a non-type-name in a `fails` row or a union.
- A top-level law with type parameters that is not a rewrite law over functions; a token that starts no declaration at top level ([grammar](grammar.md#declarations) 11).
- A malformed construct (an unknown machine entry, a machine without `step`, a capability row with commas or parentheses), an unterminated string or comment, an unknown number suffix, a tree higher than 1000 levels ([grammar](grammar.md#parser) 5).

### S101: undeclared error

- An error escapes through `try` and is not in the declared row; a partial `try … catch` leaves one.
- A function returns a value of an error type named in its package's error rows and its row does not list it; a declared result of that error type, or of a union that holds it, is returned as the value ([rows](rows.md#error-rows) 4).
- An inline context's provider expression can fail, and the enclosing function does not declare it; a named context's provider can fail while it is built and its header's `fails` row does not list it (with no header the row is empty).
- The step of an exported machine type spells its rows (the export guard).
- Every function declaration writes its rows; an unwritten `fails` clause is the empty clause ([rows](rows.md#capability-rows) 6). The diagnostic ends with the whole clause to write, written elements first and then the missing ones by spelling; it carries a `fix` that `ergo fix` applies, and an element of a package the file does not import is written qualified, with "(import P to write it)".

### S102: missing capability

- A body calls a capability its row does not list; a callee needs one no `with` provides; an inline context's provider needs one of its own context or one the enclosing function lacks.
- A named context's provider needs a capability its header's `needs` row does not list; a `with`, an embedding or a conversion builds a named context whose `needs` row lists a capability that no enclosing `with` provides and the function's row lacks ([rows](rows.md#context) Context 4).
- A provider expression of a local context needs a capability that neither a `with` around the `with` that builds it nor the function's written row provides: S102 at that `with` operand, once per such `with`, never at the `let` ([rows](rows.md#context) 9).
- A context converts to a `Context[R]` and binds no provider of a capability of `R` ([rows](rows.md#context) 10); one whose build acquires a provider with a `Close` converts to none (S109).
- The `with` scopes of a package need more than 16 × the package's source bytes + 65536 push steps: the S102 is at the first `with` operand whose push would pass it, once per package, and later pushes leave their frame unknown so none cascades ([rows](rows.md#with) 10).
- `timeout.After` without `Scheduler`.
- An unwritten `needs` clause is the empty clause, and S102 ends with the whole clause to write and carries a `fix`, as S101 does.
- `ergo fix` writes the clauses these diagnostics name: its clause writer (the row solver `check.Options.Infer`) writes the least rows of the functions that write none, then checks, applies every `fix` and repeats until no clause diagnostic is left, within (functions + 1) × (row elements + 1) rounds; it only adds elements and imports, writes each changed file once, and lists each widened signature. `--check` writes nothing and exits 1 when a signature would change; check, build and test never run it.
- A call of a foreign Go function or method charges `go.Foreign`; a test has no row and no context binds it, so a test never calls foreign Go; a read of a Go struct's field through a `go.Ref` or a borrow charges it too ([interop](interop.md)).


### S103: not total

- A `catch` without `try` omits an error of the caught row.
- A `match` names neither every constructor nor `case _`: a union's variants, nested through record patterns, `bool`'s two constants, a tuple's product; constants of other types never cover. The message names one missing pattern.
- A `let` or `for` pattern that does not cover its value's type.
- A multi-subject `match` leaves a tuple of variants unhandled; `_` matches any variant. Totality is a usefulness check over the case matrix, never an enumeration of the product, and the message names one missing tuple.
- A `match` whose proof, or the resolution of its cases, needs more than the source budget: the checker never accepts a match it has not proved, and the solver is deterministic ([rows: totality](rows.md#totality) 5). A case of a union that lost a variant adds no diagnostic, and no S107 follows an S103 for the same switch (D3).

### S104: unknown name

- An unknown local, function, type, field, method, package or context.
- A dot call `x.f(…)` that [Methods](types.md#methods) 1 does not reach while the package declares `f` on `x`'s type names the rule and the plain call; no S110 follows for a `let mut` receiver.
- Outside its package, an unexported field read, written, a keyed literal's key or in a record pattern, and an unexported operation called ([grammar](grammar.md#visibility) 2); another package's type that would implement an operation type with an unexported operation is S108.
- A Go built-in function other than `len`, whose message names the Ergo form; a bare call of a prelude function on a slice or `Map` is reached only by the dot form, and a dot call on a defined type over one names the assignment to the unnamed type.
- A local of the same name as a capability that the function's written row lists, in the same frame; a binder in an inner scope that reuses the name is S108.
- `import go P` where P has no binding, or whose module binding is stale for the go.mod beside ergo.mod (the standard library is embedded; a module's bindings are under `ergo.bind/`, [interop](interop.md)).
- A capability row or a context entry key names a type that is not a capability; an error row names a type that is not a named record type.

### S105: unhandled failure

- A fallible call in a record field value, a `timeout.After` duration, or an expression in a value position (`let` value, statement, operand, selector receiver, argument, `if` condition, `match` subject, `catch` arm value).
- A `with` of a named context whose header's `fails` row is not empty, without `try` on that operand ([rows](rows.md#context) Context 4, With 6); a `try` on an empty row is S108.
- A failing argument of a caught call: the catch handles the call's row, not its arguments' ([rows: catch](rows.md#catch) 5); when the call cannot fail, one S105 names the call and tells it to catch the argument first, and no "catch on an expression that cannot fail" follows.

### S106: bad provider

- A provider method's parameter types differ from the capability's; a provider lacks the capability's method, or its method's error row is wider; a provider method writes a capability row (only `go.Foreign` is captured, at the build) ([types](types.md#capabilities) 4).
- An implements clause whose instance breaks a bound of the operation type's own parameter, at the clause ([types](types.md#generics) 2); the clause's bounds are checked once every clause of the package is known.

### S107: missing return

- A body that needs a value and whose path ends in a statement with no value (`missing-return`; check-v1 stage C): a function or function literal with a result, a branch of a value `if` or `match`, a trailing block with a known result, a `catch` arm whose value is used. A body yields its last expression; a final `if` with an `else` and a total `match` yield through their branches; a branch ending in `return`, `break` or `continue` leaves. An `if` without `else` as a tail is S107 at the closing brace; a path ending in a no-result call names the call ([rows: totality](rows.md#totality)).

### S108: type or declaration misuse

- A Go import path that breaks Go's rule; a binding that does not check; a borrow where a `go.Ref` is expected ([interop](interop.md)).
- A foreign union variant; a union of another package, a self-listing union, or a union value or case variant the union lacks; a sub-union test inside a record or tuple pattern; an alias that names itself or takes type parameters ([types](types.md#unions)).
- A module import no go.mod requirement holds, that cannot be read, that is a Go module, or that another ergo.mod names ([grammar](grammar.md#source-files) 1).
- An `import go` or `extern go` in a package of a required module that the root's `ergo.mod` does not trust; an `ergo.mod` line that is neither `module NAME` nor `trust go MODULE`, a module trusted twice, an import path whose last element is not a name, and an import cycle.
- A predeclared or unnamed type against an operation constraint; an argument outside a constraint's type set (a set of more than 8 terms prints its first 8); an operation type with a type set as a value's type; a `~T` whose T is not a basic type; a term that is an operation type, a refined type or a type parameter; a second type set by `..I` ([types](types.md#generics) 2).
- A type, function, context, method, field, parameter or local declared twice in one scope; a type and a function sharing a name; a package value and a named context sharing a name, at the later of the two, in the later file across files; a `with` operand that hides a package context ([grammar](grammar.md#visibility)).
- An assignment not rooted at a `let mut` local (a `let`, parameter, pattern, `as`, `case err:`, loop or package binding, a call's result or a literal); a borrow or `*T` call of an immutable root; a package-level `let mut`; `let x` with no type or value either.
- A `die` or `defects` call in a function that does not declare `defects`, or in `main` or a package `let`.
- A machine `exit` not `func(S) Option[func() needs R]` with no type parameters, rows or error row ([runtime](runtime.md#machines-and-actors) 12a).
- A `testing.Script[S]` whose `S` is a type parameter, not a capability, sealed, borrow-bearing, resource-bearing or otherwise unfit; a Script literal with a field; a Script lacking an operation it converts to ([stdlib](stdlib.md#testing) 7, 9, 10).
- A local context outside a `with` operand, embedding or `Context[R]` position; bound by `let mut` or assigned; a `Context[R]` literal; a row-parameter conversion ([rows](rows.md#context) 9 and 10).
- A `with` operand whose type lacks `contextKey` or `contextText` with empty rows, or whose operations need a capability or can fail ([runtime](runtime.md#g1-context-through-with) 2).
- A binder that reuses a name bound in an enclosing scope, function literals and trailing blocks included (the inner binder still binds; the outer is not then unused); sibling scopes and package or prelude names may reuse.
- A plain call of a name several functions share; two functions of one name without distinct first-parameter types, beyond one plain function ([types](types.md#methods) 3).
- An import alias that resolves no clash; an import or alias that clashes, reported once; an unaliased path whose last element is a keyword.
- An owning `with` whose value holds a `Task` or `tasks.Set` ([types](types.md#task-ownership) 1).
- A union variant not a record of its package; an inline variant with other type arguments; a defined type over a type parameter or itself, or over anything but a basic, slice, `Map`, function, tuple or record type ([types](types.md#unions), [#defined-types](types.md#defined-types) 1).
- A write to a captured `let mut` an escaping frame may not see, and a write after the frame or sharing a loop, for-in or frame inside its scope.
- A borrow an escaping frame captures; two overlapping borrows of one call; a borrowing callback that accesses an overlapping place or a closure that may capture the lender's root ([types](types.md#borrows) 1 and 2).
- An assignment no clause of [Assignability](types.md#assignability) admits (a returned two-element tuple names `let (m, n) = pair(); return (m, n)`).
- A value `if` without `else`; branches of a value `if` or `match` with no expected type and two types; `let mut x = None` assigned another variant.
- A catch arm after `case err:` or `case _`, covered, or beside another pattern; patterns of one arm binding different names; an operator on a row value ([rows](rows.md#totality) 1).
- A pattern that does not fit its subject: a foreign type or constant, a float or duration constant, a wrong arity, `T{}`, a field twice, a type test on an operation-type value, a name bound twice or not by every pattern, a pattern name that names a value, a bare prelude constant as a binder, an unreachable or duplicate constant arm.
- A conversion other than numeric, `duration` and `int64`, or between a defined type and its base.
- A `for` over anything but a slice, `Map`, integer `Range[T]` or `Seq[T]`; a second name over a `Range` or `Seq`; `a..b` over non-integers; a non-`bool` `for cond`.
- An index by a range: Ergo has no sub-slice expression.
- A `Map` read `m[k]`: write `m.Get(k)`; an index or `len` through a pointer.
- A type switch on a non-union; a case that is not a variant or is already covered.
- A record that contains itself by value, through a generic instance too; an instantiation cycle, a generic type or function that instantiates itself with a growing argument.
- An initialization cycle: a package `var` initializer that refers to itself.
- A keyed literal leaving a field out; `let x T` of a type with no zero value; a positional literal with fewer values; a spread leaving a field it cannot give; a record field's value with no type ([types](types.md#zero-values-and-definite-initialisation) 2, 3).
- A `duration` multiplied or divided by an integer (write `duration(int64(d) / 4)`).
- An operator on undefined operands; `==` on incomparable values; operands of two types; a shift's left literal where a non-integer is expected ([types](types.md#operators) 2 and 3).
- A literal that cannot take its expected type (an integer is not a duration, a float only a float, a rune only an integer, a string only a string); a name of another basic type needs a conversion ([types](types.md#basic-types) 6 and 7).
- A constant that overflows its type; a leading-zero integer; an invalid escape; a `duration` overflowing `int64`; a rounded float or complex constant.
- A constant index that overflows `int` or is negative; an out-of-range index or bound; out-of-order slice bounds; a `make` length past its capacity; a duplicate map key.
- `:=` that declares no new name or repeats one; a name already declared in the block.
- `try` or `catch` on an infallible expression; a caught type not in the row or caught twice.
- An `assert` outside a test or law; a non-`bool` assert; a second `test`; a property parameter whose type is not generatable ([runtime](runtime.md#tests) 6).
- A law body not ending in `bool`; a second law of one name; a law named like an operation; a repeated parameter; an operation used as a value; a binder named like an operation; a `with` operand naming an operation and a package context ([types](types.md#laws)).
- A type with laws and no operations (write a top-level law); a duplicate top-level law; a top-level law and test sharing a name.
- `*T` outside a parameter or receiver; a function value with wider rows; a context literal outside `with`; an operation method with a capability row.
- `break` or `continue` across a `with` block, or `return`, `break` or `continue` across a block argument.
- An error type's method named `Error`; a named context that can reach its own build; entries that use each other's capabilities.
- A machine whose state or signal is not a union or record, whose initial value is not its state's, or whose step, after or start has a wrong type ([runtime](runtime.md#machines-and-actors) 1, 9, 10).
- An argument or operand with no value; a no-value function returning a value.
- An interpolated value that never has a text form (a function, an operation-type value, a pointer).
- A call-only extern used other than as a direct call; a generic extern or one whose literal cannot be spelled is wrapped in a literal.
- A user extern that is no adapter of its Go target's Level 1 signature: a wrong count or type, a missing or needless tier row, a wrong `fails` row, a `go.Ref` beside an error, a type parameter, an unfit generic or non-function target, other results ([interop](interop.md), Level 2 adapters).
- An extern of the Ergo runtime from an untrusted package, or a target outside `runtime/v1` or a body the runtime lacks, or a target in `unsafe` ([interop](interop.md#trusted-go)).
- A use of an owned value after a hand-off or on one path; a hand-off of a parameter the signature does not take or in a trailing block of a value the enclosing function owns; a lend and take in one call; a discarded resource ([resources](resources.md) R4-R21, R41-R43).
- A resource bound to an unmarked type parameter; a use after a hand-off in a marked body; a hand-off of a parameter the takes clause omits; differing takes clauses ([resources](resources.md) R19, R44).
- Resources inside values: a field or element handed off, a field taken in place and the record reused, a lent slice element handed off, a provider naming a package `let` ([resources](resources.md) R11, R14, R23, R35, R39).
- Others: a wrong argument or result count; a call of a non-function; a non-`bool` condition; a field set twice; an invalid assignment target; a duplicate label; a stray `break` or `continue`; `with` without a block.

### S109: owned by another ticket

The checker refuses a construct another ticket owns, naming it, not checking it partly; at build only, a form the lowering does not lower yet is refused at its position, naming an open owner.

- A context constructor entry; an inline or local context's `fails` row, or a `Context[R]` value of one; an inline or local context's header ([rows](rows.md#context) Context 4 and 8).
- A Go declaration that the package's binding refuses, at its use (a constant the untyped rule does not fit, a method or field the binding refuses, a Go method of `*T` only called on a copy) ([interop](interop.md)).
- `import go` of a path with an `internal` or `vendor` element: Go admits it only inside the tree that holds it, and the emitted program is outside every tree ([interop](interop.md), Go modules 3). The native tool (`bin/ergo-self`) refuses every `import go` outside the standard library's own packages, once, at the path: it reads no binding, so a call into one would go unchecked ([interop](interop.md), Checking 1).
- An interpolated value with no text form yet (a record, union, tuple, slice, `Map`, a defined type over one, or a type parameter), once, at the value (std codecs and I/O).
- A user extern outside its domain, once, at the declaration: a target outside Go's standard library, one its binding refuses, or a callback outside G1's domain ([interop](interop.md)).
- In an `extern c` declaration: a parameter or result type outside the Types table, at the type, naming it and the way out (a record, tuple, sum, `Map`, function, operation type, `Option` of a non-handle, generic instance, or `string` or a slice as a result); a declaration without `needs c.Foreign` or with `defects`, at its name; a `fails` type other than `c.Status` and `c.InteriorNul`, and a result beside `fails c.Status`; a literal or an implicit zero value of an `extern c` type, at the type ([interop](interop.md#c-interop-extern-c)).
- A node or field the decided parser never builds, in a tree built by hand: a channel, `select`, `go`, `defer`, a label, `++`/`--`, a variadic parameter or spread, a sized array, a receiver, a grouped import or `let`, a `:=` or multi-side assignment, a header statement.
- At `ergo build` and `ergo run` only, an extern with no compiled body (a model row of `native.externs`), once for each extern, at the program's own call that reaches it, naming the extern by its Ergo name and its place in std; `--json` lists it under `diagnostics` with `extern`, the name. A provider that is only held stands at its context.
- At build only, a form the lowering does not lower yet (std codecs and I/O; the v1 indexed slice literal); a site whose form a rule refuses is an internal compiler error naming the rule; a `main` the host cannot run is refused by `ergo build` and `ergo run` only.

### S110: unused

- A local is declared and never read; a `let` local whose type holds a resource is not (it is held for its release).
- An unread `as` binding, a non-call expression statement, and an unused import (Go's rule).
- A call's result is dropped and the call does nothing else: its function is pure (an empty footprint, or a std or Go extern the footprint counts as pure), cannot fail, starts no task, raises no defect by name, and touches no borrow or resource. A call returning its receiver's type on a place is told the rebinding; the rule reads the footprint, not a name.
- A `let mut` local is never reassigned (write `let n`); an assignment through a field or an index and a borrow count, also inside a callback the checker could not type, and a dot call S104 names with a plain call; a `let mut` read nowhere keeps only its unused diagnostic.

### S111: duplicate context entry

- A context has two entries for one capability, neither a `replace` of an embedded entry; two embedded contexts bind one capability, and no `replace` entry overrides it ([rows](rows.md#context) 7).
- A context whose embedding graph needs more than the package's fixed budget of 128 × (declarations and literals + entries + embeddings + written capability names + 1) steps, each charged before it runs, the single-pass reading being at most 12 × that size: the S111 is at the context being checked when the next step would pass, or at each inline context of one name; neither the verdict nor the place depends on declaration order ([rows](rows.md#context) 5).

### S112: resource map key

A map's key type must not be a resource in v0 ([resources: containers](resources.md#containers) R40); a type-parameter key is decided at its instantiation.

### S113: entry and test functions

- `main` takes parameters or type parameters; it returns a value (only an error row is allowed); it is called; it is used as a value.

### S114: construction authority

Outside the package that declares it, a record with an unexported field, a defined type over one, and a type that holds one by value are built only by that package ([types](types.md#zero-values-and-definite-initialisation) 6; [grammar](grammar.md#visibility) 3); the message names the package and up to three exported functions whose result is the record.

- A literal of the record or of a defined type over it, keyed, positional or empty; a key that names an unexported field is also S104.
- A record update of it, even of exported fields only.
- An implicit zero value: `let q lib.Q` with no value, in a body or at package level, also in a tuple type or an instance; a keyed literal of an enclosing record that leaves such a field unset is S108.

Not S114: a value an exported function returns, a conversion between a defined type and its base, a pattern, a copy, and an enclosing literal or update that sets the field.

### S115: law and test placement

A top-level law or test stands in a file that declares one of its subjects: the declarations of its own package that it names, through its helpers ([types](types.md#laws) 15). Reported at its name:

- A law or test in a file that declares none of its subjects: the message names each subject's file once, at the first subject it declares; `ergo fix` moves it beside its main subject.
- A law or test that names nothing in its package, only the prelude, std or imports.

Not S115: a member law of an operation type, a machine's law, and a law the parser derives, each standing in the declaration it is about; a package with any other diagnostic gets no S115 either.
