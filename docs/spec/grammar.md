# Grammar

Status: **implemented**: the parser `compiler/syntax` and the formatter `compiler/format` (both linked into `ergo`) implement the decided grammar of the v1 language, and nothing else. Each production below has a grammar fixture of its name (`internal/stage0/fixtures/fixtures.go`), and each fixture names a production below. Where the productions are silent, the rules below decide; each says why. A syntax error is S001 ([diagnostics](diagnostics.md)), with one exception, S108 for a type that mixes fields and operations ([Declarations](#declarations) rule 5).

Any Go form outside this grammar is an error, never a host passthrough; a Go habit gets a message naming the Ergo form ([Old spellings](#old-spellings)).

## Source files

1. A source file ends in `.ergo`. Every surface refuses any other extension with "source file must have .ergo extension", the same for `.ef` and `.txt`. The directory names the package: a file has no `package` clause.
   - **Packages and modules.** A package is a folder of `.ergo` files (byte order; leading `.` or `_` ignored; subfolders are separate packages; name is the last import-path element). `ergo.mod` marks the module root (`module NAME`, at most one `ergo VERSION`, `trust go MODULE` lines); `NAME`'s first element cannot be a std path or `prelude` (else S108). Local import paths are `NAME/subpath`. Without `ergo.mod`, only std may be imported (else S104). A broken std package import is S104 chaining its first diagnostic through each std package (`package "actor" does not check: actor.ergo:3:8: S104 package "tasks" does not check: tasks.ergo:9:2: S101 …`). A nested `ergo.mod` ends the outer module there (importing from it is S104). Import cycles are S108 at the closing import of the first file by name, before checking. Packages check once in dependency order, skipping packages with import diagnostics; diagnostics report paths relative to the module root. `ergo check|diagnostics|build|run|test DIR` reads `DIR`'s package; `ergo build FILE` reads one file importing std only.
   - **Required modules.** Non-std imports outside the program's module name packages of modules required by `go.mod` beside `ergo.mod`, hashed in `go.sum`:
     (a) The holding module is the longest required module path that equals or prefixes the import path (a required path longer than the program's module holds its paths). Unmatched imports are S104 naming `ergo get MODULE@VERSION`. Root `go.mod` names every required module, including transitive ones.
     (b) Minimal version selection picks the highest version across root `go.mod` and each pinned requirement's `cache/download/PATH/@v/VERSION.mod`, verified by `go.sum`'s `/go.mod` line (unreadable graph is S104).
     (c) A module folder is its Go module cache copy (`GOMODCACHE`, else first `GOPATH/pkg/mod`, else `$HOME/go/pkg/mod`, encoding uppercase as `!` + lowercase) verified by `go.sum`'s `h1` hash, or an unhashed `replace` folder in root `go.mod`. Missing `go.sum`, cache entry, or hash mismatch is S104 (first two name `ergo get PATH@VERSION`); checking runs no subprocess or network.
     (d) A required module root must contain `ergo.mod` naming its module path; else S104 `"…: module M@V is a Go module, not an Ergo module: its root holds no ergo.mod"`.
     (e) Dependency packages are read-only and checked once; diagnostics use `PATH@VERSION/relpath`. Unexported names stay private (Visibility 2); methods, by-name codecs, and constraint answers come only from the type's own package and module. Cross-module import cycles are S108.
     (f) The build key includes each admitted dependency package's path and bytes. `ergo test` runs only the target package's tests; laws of a dependency's operation type run against root providers ([types.md](types.md#laws) Laws 10).
   - **Which ergo.** `ergo.mod` may hold one `ergo VERSION` line (tag `v1.2.3` or pseudo-version, no build metadata); bad syntax or a second `ergo` line is S108. An `ergo` older than any module's `VERSION` refuses that module with S108 at `VERSION` (`"ergo.mod needs ergo V or newer, …"`). An unstamped (`devel`) build reads every module with one stderr notice.
   - **Trusted Go.** (a) Dependency packages reach the host only via row capabilities (`Console`, `Ambient`, `go.Foreign`), which only `main` provides ([rows.md](rows.md): Entry 4). (b) `import go P` or `extern go T` in a required module requires `trust go MODULE` in root `ergo.mod`, else S108 at the use (Go builtin externs need no trust line). `trust go` names a module path (not version); only root `ergo.mod` trust lines apply. Root module packages need no trust line for Go stdlib, and use `trust go NAME` for Ergo runtime or own Go package bindings ([interop](interop.md#trusted-go)). (c) `ergo.mod` holds `module` once and each `trust go` module once; other lines are S108. (d) A trusted dependency's non-stdlib `import go P` reads root `ergo.bind/P/…` ([interop](interop.md#go-modules)) at root `go.mod`'s version.
2. A source file is UTF-8 text. Invalid UTF-8 is an error in identifier position. A string literal's value is its decoded bytes ([Literals](#literals)).
3. White space is space (U+0020), tab, carriage return and newline. Newlines are significant for semicolon insertion.
4. A comment starts with `//` to end of line. `/* … */` block comments do not nest; unterminated is S001, and multiline counts as a newline for semicolon insertion. Inside `\( … )`, single-line `/* … */` is a comment, while `//` or multiline `/* … */` leaves the string unterminated (S001).
5. **Semicolon insertion.** The lexer inserts a semicolon at a newline and EOF when the line's last token is:
   - an identifier (not a keyword), or `return`, `break`, `continue`;
   - an integer, float, rune, duration, or string literal, or end of an interpolated string;
   - `)`, `]`, or `}`;
   - `++` or `--` (refused at its own token).

   **Union continuation:** an inserted semicolon followed by `|` inside a union declaration does not end it, allowing one variant per line with or without leading `|` ([Declarations](#declarations) rule 4).

## Identifiers

```ebnf
identifier = letter { letter | digit } .
letter     = "_" | <a code point with Unicode general category L> .
digit      = <a code point with Unicode general category Nd> .
```

1. The lexer decodes each code point before testing it, never testing a single byte of a multi-byte sequence.
2. An identifier starts with a letter or `_`, and continues with letters, digits or `_` (`go/token.IsIdentifier`): `xª` is an identifier; `x⪪` is not.
3. A code point that cannot start an identifier, or invalid UTF-8, where an identifier may start is S001. A code point that cannot continue an identifier is S001 (`x⪪` is S001, not `x` plus an operator).

## Keywords

The decided grammar has **25 keywords**:

```text
break     case      continue  else      for       func      if
import    return    type
try       catch     needs     context   machine
let       mut       in        match     fails
test      law       assert    extern    with
```

- Ten are Go's (`break` to `type`); five are `try`, `catch`, `needs`, `context`, `machine`; ten are `let`, `mut`, `in`, `match`, `fails`, `test`, `law`, `assert`, `extern`, `with`. `escaping` and `takes` are ordinary names except in their old positions (S001 naming `own`, Declarations 13). `provides` is an ordinary name except `context provides A { … }` (S001 `"provides is gone: a context exposes every entry it binds; delete the provides clause"`).
- **`as`** is a keyword too (`case Declined as d:`), so the parser reserves 26 words. It binds a matched pattern's value narrowed to its type ([Expressions](#expressions) rule 6).
- **Contextual words.** `replace` (context), `initial`, `step`, `after` (machine), `reaches`, `never`, `path`, `always`, `sometimes` (machine/law headers and law-body statements followed by a same-line expression), `pure` (after parameter name, Declarations 16), `given`, `gives`, `keeps` (signature fact clauses, with `when` in `keeps P when cond`: Declarations 19), `skip` (statement start + string literal in test/law, Declarations 11), `go` (after `import`/`extern`), and `fail` (statement start + non-`(` operand: [rows.md](rows.md#error-rows) 4) have meaning only in those positions; elsewhere each is an ordinary name. `uses` is an ordinary identifier (plain S001 in `func f() uses A {}`).
- **`needs`** lists required capabilities: `fails NotFound | Declined needs Orders | Payments`.
- Constructs use keyword syntax; dot forms (`timeout.After`, `task.Go`, `scope.OnExit`) are always library ([runtime.md](runtime.md)).

## Reserved words

The 15 Go keywords that Ergo does not use stay **reserved**:

```text
chan      const     default   defer     fallthrough
go        goto      interface map       package
range     select    struct    switch    var
```

No name may use them ([Old spellings](#old-spellings)). `go` is also contextual in `import go`, `extern go`, and `go.Error`, `go.Foreign`, `go.Ref`, `go.Any`, `go.Is`, `go.As`, `go.New` ([interop.md](interop.md)).

## Reserved names

1. A keyword or a reserved word cannot be an identifier.
2. **Predeclared names** live in the universe block: basic types (`string`, `bool`, `int`, `int64`, `float64`, `byte`, `rune`), `duration`, `comparable`, `ordered`, `number`, and prelude names ([stdlib.md](stdlib.md#prelude), including `Map` and `Option`). Any declaration (type, inline union variant, func, `let`, context, import alias, type param, param, local, pattern binder) may shadow a prelude or universe name for the rest of its scope (Go shadowing); a package value named like a prelude type hides the type in type positions too. Other packages, std results, and prelude declarations keep prelude types. `Map[K, V]` parses as the map type (Parser 8) and resolves to a package's `Map` if declared. `Append`, `Get`, `Delete`, `Put` are dot-only and not scope names, so functions may share their names.
3. **Prototype limits (not language rules).** The prototype reserves as S109: Go's predeclared identifiers, `rt`, `time`, `fmt`, `init`, `Error`, `timeout`, `duration`, names containing `__` or ending in `_`, and field names `Error`, `__`, or trailing `_`. The main compiler mangles generated names instead.

## Literals

```ebnf
int_lit       = decimal_lit | binary_lit | octal_lit | hex_lit .
decimal_lit   = "0" | ( "1" … "9" ) [ [ "_" ] decimals ] .
binary_lit    = "0" ( "b" | "B" ) [ "_" ] binary_digit { [ "_" ] binary_digit } .
octal_lit     = "0" ( "o" | "O" ) [ "_" ] octal_digit { [ "_" ] octal_digit } .
hex_lit       = "0" ( "x" | "X" ) [ "_" ] hex_digit { [ "_" ] hex_digit } .
decimals      = decimal_digit { [ "_" ] decimal_digit } .
float_lit     = decimals "." [ decimals ] [ exponent ] | decimals exponent | "." decimals [ exponent ] .
exponent      = ( "e" | "E" ) [ "+" | "-" ] decimals .
duration_lit  = decimal_lit duration_unit .
duration_unit = "ns" | "us" | "ms" | "s" | "m" | "h" .
rune_lit      = "'" ( unicode_value | byte_value ) "'" .
string_lit    = interpreted_string | raw_string .
interpreted_string = `"` { unicode_value | byte_value | interpolation } `"` .
interpolation = `\(` Expression ")" .
import_path   = path_element { ( "/" | "." ) path_element } .
path_element  = letter { letter | digit | "-" } .
```

1. **Integers.** Decimal, binary (`0b1010`), octal (`0o600`), or hex (`0x80`, `0xFF`); prefix and hex digits are case-insensitive. `_` is allowed between digits or after a base prefix (`1_000_000`, `0x_1F`) and between decimal digits of floats/durations (`1_000.5`, `1_500ms`). Misplaced `_`, out-of-base digit, empty prefix, hex float (`0x1p4`), or based duration is S001. Multi-digit decimal with leading zero (`07`, `0_7`) is S108 (use `0o7`). Value must fit its context-expected type (S108); `ergo fmt` keeps the spelling.
2. **Floats.** Decimal forms (`2.5`, `1.`, `.5`, `1e9`, `2.5e-3`). Imaginary literals (`2i`) are S001. `1..n` is `1`, `..`, and `n`, never `1.` followed by `.n`. Literals take their context's type: there are no untyped constants.
3. **Durations.** Integer + unit (`500ms`, `2s`, `5m`) is a `duration` literal; nanoseconds must fit `int64` (S108). Other letter suffixes are S001.
4. **Strings.** Interpreted `"…"` uses Go escapes (invalid escape is S108); raw backquote strings never interpolate. Unescaped newline or missing quote is S001. Value is decoded bytes.
5. **Interpolation.** `"ok \(id)"` inserts `Expression` between `\(` and matching `)`. A type has a text form iff basic or defined over a basic type at any depth (formatted as Go's `%v` via `strconv` / duration `String`). Any other type is refused once: S109 `"a value of type T has no text form yet"` (record, union/variant, tuple, slice, `Map`/`Option[T]`, type param); S108 `"a value of type T has no text form"` (function, operation-type value, pointer). Nested interpolations/strings are valid; `\\(` is literal `(`; unterminated `\(` is S001 at `\`.
6. **Import paths and extern targets** are one unquoted token after `import` (with optional `go` and alias) and `extern go` (`net/http`, `example.com/json.Valid`). Quoted paths are S001 with the habit message.

## Operators and punctuation

Go's operators and punctuation, plus `..`, without the removed ones.

1. **`..`** (range) is non-associative and looser than `||`: `1..len(xs)-1` is `1..(len(xs)-1)`; `a..b..c` is S001.
2. **Removed operators still lex.** `:=`, `<-`, `++`, `--`, and `...` stay tokens (so `x <-y` is not `x < -y` and `x--` not `x - -`); each is S001 with its habit message. `~` is S001.
3. Binary precedence, loosest to tightest: `..`; `||`; `&&`; `==`, `!=`, `<`, `<=`, `>`, `>=`; `+`, `-`, `|`, `^`; `*`, `/`, `%`, `<<`, `>>`, `&`, `&^`. [types.md](types.md#operators) states which type-check.

## Declarations

```ebnf
SourceFile     = { ImportDecl ";" } { TopLevelDecl ";" } .
ImportDecl     = "import" [ "go" ] [ identifier ] import_path .
TopLevelDecl   = TypeDecl | FuncDecl | ExternDecl | TestDecl | LawDecl | LetDecl .
TypeDecl       = "type" identifier [ TypeParams ] ( Members [ "where" Expression ] | MachineType | "=" UnionType | Type [ "where" Expression ] ) [ Implements ] .
Implements     = "implements" TypeName [ TypeArgs ] { "," TypeName [ TypeArgs ] } .
TypeParams     = "[" TypeParam { "," TypeParam } "]" .
TypeParam      = identifier { "," identifier } [ "own" ] [ TypeName ] .
Members        = "{" [ Member { "," Member } [ "," ] ] "}" .
Member         = FieldDecl | ".." TypeName [ TypeArgs ] | [ "mut" ] identifier [ TypeParams ] Signature | MemberLaw .
FieldDecl      = identifier { "," identifier } Type [ string_lit ] .
LawDecl        = "law" identifier [ "always" | "sometimes" ] [ TypeParams ] Params ( Block | [ "when" Expression ] Block "==" Block ) .
MemberLaw      = "law" identifier [ "always" | "sometimes" ] [ TypeParams ] Params ( Block | [ "when" Expression ] Block "==" Block ) .
UnionType      = [ "|" ] Variant { "|" Variant } .
Variant        = TypeName [ TypeArgs ] [ Members ] .
MachineType    = "machine" TypeArgs "{" MachineEntry { "," MachineEntry } [ "," ] "}" .
MachineEntry   = identifier ":" Expression | "fair" ( "weak" | "strong" ) identifier | LawDecl
               | "law" identifier ( [ "never" ] "reaches" identifier | "path" "[" identifier { "," identifier } [ "," ] "]"
                                  | ( "always" | "sometimes" ) identifier ) .
Type           = TypeName [ TypeArgs ] | SliceType | ArrayType | FuncType | MutType | "(" Type { "," Type } ")" .
TypeName       = identifier [ "." identifier ] .
TypeArgs       = "[" Type { "|" TypeName [ TypeArgs ] } { "," Type { "|" TypeName [ TypeArgs ] } } "]" .
SliceType      = "[" "]" Type .
ArrayType      = "[" int_lit "]" Type .
MutType        = "mut" Type .
GoPointerType  = "*" Type .                  (a Go binding's Type only: Declarations 18)
FuncType       = [ "entry" ] "func" Signature .
FunctionClaim  = "implements" TypeName [ TypeArgs ] .
FuncDecl       = "func" identifier [ TypeParams ] Signature [ FunctionClaim ] Block .
ExternDecl     = "extern" "go" import_path "." identifier ( "func" [ "(" identifier Type ")" ] identifier [ TypeParams ] Signature [ FunctionClaim ] | TypeDecl | LetDecl ) .
TestDecl       = "test" identifier [ Params ] Block .
Signature      = Params [ Type ] [ FailsClause ] [ NeedsClause ] { FactClause } .
FactClause     = ( "given" | "gives" ) Expression | "keeps" Expression [ "when" Expression ] .
Params         = "(" [ Param { "," Param } [ "," ] ] ")" .
Param          = [ identifier { "," identifier } [ "pure" ] ] [ "own" ] Type [ "where" Expression ] .
FailsClause    = "fails" TypeName [ TypeArgs ] { "|" TypeName [ TypeArgs ] } .
NeedsClause    = "needs" CapName { "|" CapName } .
LetDecl        = "let" [ "mut" ] Pattern { "," Pattern } [ Type ] [ "=" Expression ] .
ContextBody    = "{" [ ContextEntry { "," ContextEntry } [ "," ] ] "}" .
ContextEntry   = [ "replace" ] CapName { "," CapName } ":" Expression | CapName .
CapName        = TypeName [ TypeArgs ] .
```

1. **Imports.** One `import` per line: `import [go] [alias] path`, unquoted. With two words after `import` or `import go`, the first is the alias. An alias is valid only when the path's last element clashes with another import's bound name or package-level name, or is a keyword (`import go gocontext context`; `import go context` is S108) or non-identifier (`import app/okra-repo` is S108); any other alias, `_` included, is S108. Std paths always name std (`import app/log` for local `log`). No grouped or dot imports. `import go` charges `go.Foreign` ([interop](interop.md)). Empty-binding Go packages (`time/tzdata`) are valid in `main` only (S108 elsewhere).
2. **Extern.** `extern go strings.ToUpper func Upper(s string) string` binds a Go target (unquoted; name after last `.` following last `/`, rest is import path). Bodiless Go bindings require `extern go`:
   - *Function values vs call-only:* Direct basic/Same/callback user externs and pure `runtime/v1` std externs (no hidden arg, function, type param, or deferred `Seq`) are values. Generic externs, hidden-arg std externs, and `import go` Go methods are call-only (non-call use is S108 `"an extern function is called directly; wrap it in a literal: func() { f() }"`).
   - *Callbacks:* User externs may take an unnamed function parameter with basic parameter types, at most one basic result, and no `fails`/`needs` row (row is S109). Evaluated once before the target runs; panics/stops unwind.
   - *Adapters:* User externs target embedded Go stdlib bindings ([interop](interop.md)):
     - *Parameters:* Same count/types as Level 1 (`...T` as `[]T`); generic targets infer type args from parameters (written type params are S108).
     - *Tier:* `needs go.Foreign` iff target is outside the pure list (missing/extra is S108).
     - *Results (one adapter, non-composing):* **Same** (Level 1 results/row); **Non-nil** (Level 1 `Option[T]` as `T`; nil defects); **Option** (Level 1 `(T, bool)` as `Option[T]`); **Partial** (Level 1 `R… fails go.Error` as `(R…, Option[go.Error])` without `fails`; `go.Ref` in `R…` is S108). Other signatures are S108.
     - *Lowering:* Basic Same/callback externs lower as direct calls; others follow `import go` boundary rules.
   - Refused targets are S109; missing S104; non-func S108; dotted non-stdlib S109 (unless trusted runtime).
   - *Trusted runtime:* `github.com/cevr/ergo/runtime/…` externs require `trust go MODULE` in root `ergo.mod` (else S108) and a matching runtime body (else S108).
   - *Unsafe:* `unsafe` targets are S108 `"Ergo has no unsafe; unsafe stays at the FFI edge"`.
   - *Errors:* Go targets ending in `error` require `fails go.Error` (value beside error dropped) or Partial `(…, Option[go.Error])` (else S108); `fails go.Error` on non-error targets or other `fails` rows are S108.
   - *Binding declarations:* `ergo bind go` bindings also declare Go methods (`extern go pkg.Type.Method func (r *Type) …`), host types, and constants/vars (`let Name T`); in user packages each is S109.
   - Duplicate extern parameter names are S108.
3. **Type parameters** appear in brackets with optional inline constraints: `[T ordered]`, `[A, B]`, `[K comparable, V]`. `own` before or instead of a constraint allows resource bindings (`[T own]`, `[T own Counter]`: [types](types.md) Generics 9). `[T lent C]` is S108 naming `[T C]` and `x mut T`. **Grouping:** a constraint applies back to the previous constraint (`[A, B ordered]`). `any` ends an unconstrained group before a constrained one (`[E any, K comparable]`), and is S104 `"Ergo has no any"` elsewhere (`[T any]`, `[A any, B]`). Kinds stay implicit (`fails` = error row, `needs` = capability row); bare uppercase letters are not implicit parameters.
4. **One type shape.** `type Name [TypeParams] { Members }` holds fields, or operations and laws; `{}` is a record. `f (A, B)` is a field beside a field, else an operation; `f [](A, B)` and `f [3](A, B)` are fields. Laws without operations are S108. Members are comma-separated. A **type-set member** starts with `~`, or is a type name followed by `|`, `}`, or `,` + non-field-group member (`type Count { ~int | ~int64 }`, `type K { comparable, Label() string }`): makes an operation type, at most one per type (S001 "an operation type has one type-set member; join the terms with |"), none in variants (S001 "a variant holds fields only"), `~` only there; lone bare name after a field (Go embedding) is S001. `..R` embeds record `R`'s fields in a record or inline variant. `type Name = Variant | …` is a union (optional leading `|`, multiline continuation; inline variant fields must be named: `Some{T}` is S001). `type Name = (A, B)` is S001. `type Name Type` is a defined type, not an alias.
5. **Records hold data.** A type with both fields and operations, or with a `law` among fields, is **S108** from the parser: "a record holds data; declare the operations in their own type".
6. **Machines.** `type Breaker machine[State, Signal] { initial: Closed{}, step: Step }` ([runtime.md](runtime.md#machines-and-actors)). Entries: `initial`, `step` (each once), optional `after`, `work`, `exit` (each at most once; contextual only as machine entry names), and `fair weak V` / `fair strong V` (multiple allowed; `fair`, `weak`, `strong` contextual only there). Unknown or duplicate entry is S001. Laws follow entries (entry after law is S001): `law L(params) { … }`, `law L reaches V`, `law L never reaches V`, `law L path [V1, V2]`, `law L always p`, `law L sometimes p`, `law L leadsto p q`, `law L never leadsto p q` (`reaches`, `never`, `path`, `always`, `sometimes`, `leadsto` contextual after machine law name).
7. **Results.** At most one result type (may be a tuple), then `fails`, then `needs`. A result tuple ending in `error`, and `error[…]`, are S001 with the `fails` message.
8. **No receivers.** `func Fee(o Order) int64` takes the receiver as its first parameter. A method value is a call's business, not a selector's.
9. **Capability rows are written with `|`.** A `needs` row separates its names with `|` in every position: `func g(h func() needs A | B)`. A comma between names is S001 `"a capability row separates its names with |: write needs A | B"` wherever it cannot end an enclosing list (declarations, function literals, context headers, members before a lone name, named parameters before an untyped name). In unnamed parameter or type argument lists a comma ends the element, so `func(func() needs A, B)` takes two parameters. A parenthesised row, `needs (A, B)` or `needs (A | B)`, is S001 `"a capability row takes no parentheses: write needs A | B"`. `with E, F`, context keys `A, B: x`, type arguments, and parameters keep commas.
10. **`let`.** `let x = e`, `let x T = e`, `let x T`, `let q, r = e`, and `let Point{X: px} = p` bind names; `let mut` binds a reassignable name (names only, no pattern; no package-level `let mut`). `let x` needs a type or value. Package-level `let` initializers run once before `main`; function bodies run on every call (no implicit memoization). Local binders never shadow enclosing scopes of the same function (literals and trailing blocks included); sibling scopes and package/prelude names may be reused. `let Name = context { … }` (package) and `let w = context { … }` (local recipe; no `mut` or type; local hides package context) declare contexts.
11. **Tests and laws.** `test Name { … }` (example), `test Name(x T) { … }` (property), `law Name(params) { body }` (top-level or operation-type member). Only top-level rewrite laws over functions (`law L[T](x T) { f(g(x)) } == { x }`, one expr per side, no `when`) take type params; other parameterized top-level laws, `when` on a top-level law, or multi-statement sides are S001. Top-level decls start with `type`, `func`, `extern`, `test`, `law`, or `let` (else S001). `skip "reason"` (contextual `skip` + uninterpolated string on same line, else S001) skips a test/law (S108 elsewhere). Member rewrite laws allow `when cond`. `test H` (at most one per operation type, S108; counts as a law for Declarations 4) names a harness. Top-level tests/laws must sit in a file declaring a subject (S115). A test declares no value; escaped failures fail it, and capabilities come only from its own `with` (S102). `assert cond` (`bool`, S108) is S108 inside a func literal within a test/law (trailing/`with` blocks stay in their owner). `ergo test [--seed N]` runs tests/properties (100 cases, default seed 1), exits 0/1/2 (defect), and prints failing `assert a OP b` operands (plus line diff for multiline strings).
12. **Visibility.** See [Visibility](#visibility).
13. **`own`.** `own` before a parameter's type (group `a, b own File`, unnamed `func(own File)`, operation `own Wait()`, Go binding receiver `func (r own *Reader) …`) means the callee keeps the value ([resources](resources.md)). `own` is contextual before a type (`own T` alone in a decl list is a parameter named `own`). Kept plain data is S110 ("… has no effect: int is not a resource"); keeping an unmarked parameter is S108 (`ergo fix` adds `own`). Old spellings `takes` and `escaping` in old positions are S001 naming `own`, and ordinary names elsewhere. In Go bindings, `own` on crossing values is inert and borrows cannot pass to kept parameters.
14. **Refinements and record invariants.** `where` after a defined type (`type Port int where …`), named law param, or record type (`type Asc { xs []T } where …`) starts a predicate; `where` is contextual. Defined-type `where` derives `ParseN` and `NWhere` (omitted by formatter); record `where` emits S109. `where` on a host type, operation type, or param group is S001.
15. **`implements`.** `type Mem { … } implements Store, Closer` (after body, union, base, or `where`) and `extern go os.File type File {} implements Closer` declare implemented operation types; `implements` is contextual. Operation types include others via `..I`.
16. **`pure`.** `pure` between a named param and its type (`f pure func(int) int`, `f, g pure …`, before `own` in `h pure own …`) requires a visible callee with empty footprint ([rows.md](rows.md#footprints) 6). Contextual before a type start (`identifier`, `go.`, `func`, `(`); valid only on func decl params of func or machine type (S108 elsewhere).
17. **`entry`.** `entry func(…)` is the type of an entry's send; contextual before `func`, valid only as a param type of a decl, func type, or func literal (S108 elsewhere).
18. **`mut`** before a parameter's type (`func Bump(t mut Tally)`, `func(v mut Tally)`) marks a borrow (write-in-place mode). `*T` is Go's pointer and valid only in Go bindings (`GoPointerType`); elsewhere `*T` is S108 `"write the borrow as mut T: *T is Go's pointer, written only in a Go binding"`. In bindings, `mut T` and `*T` are equivalent borrow types. `own mut T` puts `own` first. Calls write `&t` or dot syntax. `ergo fix` rewrites non-binding `*T` to `mut T`; `ergo bind go` writes `*T`.
19. **Signature fact clauses (`given`, `gives`, `keeps`).** Zero or more contextual clauses after parameters, result, `fails`, `needs`, and `defects` ([facts.md](facts.md)): `given cond`, `gives cond`, `keeps cond [when guard]` before `{`, `;`, `implements`, `,`, `)`, or `]`. A result type named `given`, `gives`, or `keeps` stays a result type unless an expression follows directly (not another clause word, `fails`, `needs`, `defects`, `implements`, `.`, or `[T]`). Parsed and formatted; checker emits S109.

## Visibility

1. A package-level name, record field, or operation is **exported** iff its first character is uppercase (Unicode category Lu).
2. Another package may name only exported declarations, fields, and operations (else S104). An operation type with an unexported operation can be implemented only within its own package (else S108); unexported operation identity includes package.
3. Outside its package, a record with an unexported field has no composite literal, record update, or implicit zero value (S114; [types.md](types.md#zero-values-and-definite-initialisation) 6).
4. There is no `pub` keyword.
5. Exported functions spell their rows ([rows.md](rows.md#capability-rows)).
6. **A former name says where it went.** Packages annotate former exported names for S104 guidance: `// ergo:was Old` on the replacing declaration's doc (suggests `pkg.New`), or `// ergo:moved Name path` anywhere in the package (suggests `path.Name`; `ergo fix` rewrites moved std test grants).

## Statements

```ebnf
Block          = "{" { Statement ";" } "}" .
Statement      = LetDecl | Expression | Assignment | ReturnStmt | "break" | "continue" | ForStmt | "assert" Expression | "always" Expression | "sometimes" Expression .
Assignment     = Expression assign_op Expression .
ReturnStmt     = "return" [ Expression ] .
ForStmt        = "for" [ Expression | Pattern { "," Pattern } "in" Expression ] Block .
```

1. **One `for`.** `for x in xs`, `for i, x in xs`, `for i in 0..n`, `for cond { }`, and `for { }`. On a `Map`, `for v in m` and `for k, v in m` visit entries in insertion order (updating a present key keeps its position; delete + re-insert appends at end). On a `string`, `for r in s` and `for i, r in s` iterate over runes and byte offsets. `Range[T]` and `Seq[T]` take one name. No three-clause `for`, `range`, or `:=`.
2. **Assignment** has one left and one right side (`x = e`, `x += 1`). Target must be a `let mut` local (or field/element from one), or through a `mut T` borrow (Declarations 18); parameters, `let`, patterns, `as`, `case err:`, loop bindings, and package `let`s are immutable. `&x` and dot calls `x.f()` taking `mut T` require `x` rooted at `let mut`. `*T` is Go's pointer and appears only in Go bindings. Unused `let mut` is S110. No `++`, `--`, or multiple assignment.
3. **`break` and `continue`** act on the innermost `for`, including inside a `match` arm. No labels.
4. There is no bare block statement and no init statement in an `if` or `match` header.
5. A `with` block and a trailing block yield their last expression. A `return` in a `with` block (or its `catch` arm) returns from the enclosing function after releasing `with` providers (innermost first) and exit actions (LIFO). `break`/`continue` leaving a `with` block, and `return`/`break`/`continue` leaving a trailing block, are S108. `return` in a `func` literal returns from that literal; `return` in a `catch`/`match`/`else` arm leaves the enclosing function.

## Expressions

```ebnf
ExpressionList = Expression { "," Expression } .
Expression     = [ "try" ] CatchExpr .
CatchExpr      = Binary [ "catch" "{" { CaseClause } "}" ] .
Binary         = Unary { binary_op Unary } .
Unary          = { unary_op | "try" } Postfix .
Postfix        = Primary { Selector | Index | Slice | Call } .
Selector       = "." identifier .
Index          = "[" ExpressionList "]" .
Slice          = "[" [ Expression ] ":" [ Expression ] [ ":" Expression ] "]" .
Call           = "(" [ ExpressionList [ "," ] ] ")" [ Block | FuncLit ] .
Primary        = Literal | identifier | CompositeLit | FuncLit | IfExpr | MatchExpr | WithExpr | ContextLit | "(" ExpressionList ")" .
Literal        = int_lit | float_lit | rune_lit | string_lit | duration_lit .
CompositeLit   = LiteralType LiteralValue .
LiteralType    = TypeName [ TypeArgs ] | SliceType | ArrayType .
LiteralValue   = "{" [ ( ".." Expression { "," Element } | Element { "," Element } ) [ "," ] ] "}" .
Element        = [ ( Expression | LiteralValue ) ":" ] ( Expression | LiteralValue ) .
FuncLit        = "func" "(" [ LitParam { "," LitParam } ] ")" [ Type ] [ FailsClause ] [ NeedsClause ] Block .
LitParam       = identifier [ Type ] .
IfExpr         = "if" Expression Block [ "else" ( IfExpr | Block ) ] .
MatchExpr      = "match" Expression "{" { CaseClause } "}" .
CaseClause     = "case" Pattern { "," Pattern } ":" { Statement ";" } .
WithExpr       = "with" ExpressionList Block .
ContextLit     = "context" [ FailsClause ] [ NeedsClause ] ContextBody .
Pattern        = PatternCore [ "as" identifier ] .
PatternCore    = "_" | identifier | [ "-" ] Literal | TypeName [ TypeArgs ] [ "{" [ FieldPattern { "," FieldPattern } ] "}" ] | "(" AltPattern { "," AltPattern } ")" .
FieldPattern   = [ identifier ":" ] AltPattern .
AltPattern     = Pattern { "|" Pattern } .
```

1. **`try` and `catch`.** `try` may start an `Expression` or any operand without grouping (`a - try f() - g()` parses as `a - f() - g()`). It covers every call evaluated after it to the end of the enclosing expression (ended by call arguments, indices, parentheses, `match` subject, `if` condition); uncovered fallible calls are S105. Failures belong to the innermost covering `try`; unused `try` is S108. Parentheses around `try` have no effect except grouping. A `try` in an unevaluated `&&`/`||` branch does not run. `catch` binds looser than binary operators; `try e catch { … }` is a partial catch ([rows.md](rows.md#catch)). No binder after `catch` (bind with `as` or `case err:`).
2. **`if` and `match` are expressions.** At statement start, `if`, `match`, and `for` form statements and are not continued by binary operators, selectors, or calls (Parser 3). In operand position they are expressions: `let v = if c { 1 } else { 2 }`.
3. **`match`.** Cases match patterns, not expressions (`case limit + 1:` is S001 naming `if`). `case _:` is the catch-all (no `default`). Tuple subjects use `match (a, b)` with tuple patterns.
4. **Composite literals** are all keyed or all positional (mixing is S001). Bare composite literals are refused in `if`, `match`, `for`, and `with` headers unless parenthesised (S001 "a composite literal in a header needs parentheses: write (Cfg{…}), or bind it with let first"); `context { … }` is allowed there. Positional literals are recognized when the first element on the brace's line is followed by `,`, or by `}` and the body's `{`.
5. **Function literals.** Parameters are all typed (Go grouping) or all untyped (mixing is S001). In value position `func` always starts a literal; `func(x)` without a block is S001 (rule 10).
6. **Patterns** mirror construction: `_`, name, literal (numeric literals may take leading `-`), type name with optional type args and field patterns, tuple. `P as name` binds the matched value with `P`'s type to `name` ([rows.md](rows.md#totality), Totality 1, 2, 6).
   **Nested alternatives.** `|` separates pattern alternatives at any depth (case top level, tuple element, record field, parenthesised pattern), expanding in order to every combination. Every alternative binds the same names (joined types); already-covered alternatives are S108. Local `let` and `for` take alternatives too (`let P = e`, `for P in xs`): non-total `let` pattern is S103, mismatched bindings are S108. `|` is S001 in package-level `let` ("a package let's pattern matches one shape"), `let mut` ("bind them with let, then copy into a let mut"), typed `let` ("convert the value, not the pattern"), `for` index/key ("match on it in the body"), and above 64 combinations ("split it into several cases", "match on the value instead"). Comma-separated top-level case patterns are deprecated (`case-commas`, `L181`) in favor of `|`.
7. **`with`.** `with E, F { body }` means `with E { with F { body } }` ([rows.md](rows.md#with) 7); `with (W) { … }` equals `with W { … }` and formats without parentheses.
8. **Context literals.** `context [fails …] [needs …] { A: x, B, C: y, replace D: z, Shared }` binds capabilities to providers, replaces entries of embedded contexts, and embeds contexts (`fails` before `needs`). Named context `fails` rows are checked and require `with try Name { … }`; inline/local `fails` rows are S109. Context literals stand only as a `with` operand or right side of a local/package `let` (S108 elsewhere).
9. **Trailing blocks.** `f(a) { body }` (no `return`, `break`, or `continue`) is `f(a, func() T { return body })`, with `T` and rows from `f`'s last parameter; requires call parentheses (Parser 6). A trailing function literal `f(a) func(t T) R { body }` on the call's line is `f(a, func(t T) R { body })` with full literal semantics. A call takes at most one trailing form, and neither stands in a control header (`if`, `for`, `match`).
10. **A type is never a value.** `Primary` has no type operand; bare types in value position (`func(int) int`, `[]int`, `[]byte(s)`, `Map[string, int]` without `{}`) are S001 ("a type is not a value; write a literal or a conversion"). Slice types appear in value position only in composite literals (`[]int{1, 2}`); conversions are calls of named types (`int64(x)`). Type arguments accept any type. The parser commits to a function literal at `func`.
11. **Record update and spread.** `T{..base, F: v}` builds a `T` copying shared fields from `base` (same record type or another) and overriding keyed fields. `..` and `base` come first, once, followed by keyed elements, with explicit `TypeName [TypeArgs]`. Positional elements after `..base`, a second base, non-first base, `..` in slice/Map/elided literals, and `..` in patterns are S001 ([types.md](types.md#structs) 3).
12. **Order of evaluation.** Operands, call arguments, composite-literal elements, and interpolation parts evaluate strictly left to right, reading variables when their place is reached. (The Go backend's late variable reads are a listed divergence: [direct backend](../specs/native-backend/direct-backend.md#differs-from-go-on-purpose).)

## Parser

1. **The decided grammar, and nothing else.** The parser accepts this file's productions plus Go's lexical forms (`identifier`, literals, `binary_op`, `unary_op`, `assign_op`). Every Go form outside them is S001 at its own token.
2. **Desugaring.** `let` desugars to `VarDecl`, `fails` to `ErrorRow`, literal-pattern `match` to `SwitchStmt` and other `match` to `TypeSwitchStmt`, `with E { … }` to a `with` call with trailing block, and package `let Name = context { … }` to `ContextDecl`. Unused legacy AST nodes are never built.
3. **Statement-leading forms.** `if`, `match`, and `for` at statement start form statements; a following binary operator, selector, or call is S001. `try` is allowed at Expression start and any operand (Expressions 1).
4. **Headers.** Composite literals are not parsed in `if`, `match`, `for`, or `with` headers unless parenthesised. Unnecessary outer parentheses around a single `with` context or `match` subject are dropped from the AST.
5. **Nesting limit.** Trees exceeding 1000 levels fail with S001 at the first token past the limit:
   - Types, statements, blocks, expressions (decl values, arguments, indices, elements, parenthesised insides), and `else if` each add 1 level.
   - Selectors, indices, calls, composite literals, binary operators, and unary operators add 1 level; parentheses add 2 levels (operand + inner expression).
   - Chains count their operand's full height; arguments/indices sit 1 level below their own link.
   - A control header's `{` opens a sibling body (header expression adds 3 levels total from enclosing function block).
   - Prefix operators (`!`, `-`, `+`, `^`, `*`, `&`) open their level before reading the operand.
6. **Paren-less trailing block.** Trailing blocks require call parentheses: `task.Go() { … }`. `task.Go { … }` is S001.
7. **Type assertions.** `x.(type)` and `x.(T)` are S001 with the `match` message.
8. **`Map[K, V]`.** Bare `Map` with two or three type arguments (`Map[K, V, H]` with Hashing provider) parses as the map type, resolved by the checker if shadowed (Reserved names 2).
9. **Context entry keys.** In a context body, comma-separated type names before `:` form one entry's key list across lines; an embedded context cannot stand immediately before a keyed entry. Entry order has no meaning.
10. **Tuples have two or more elements.** `(x,)` is S001 in expressions, types, and patterns.
11. **`Name (` in a type body is an operation.** `A (int64, string)` and `A(int64, string)` are identical tokens (both are an operation). A single tuple field names the tuple type; a field group `X, Y (int64, int64)` stays a field group.
12. **Capability names take type arguments.** `needs` and context entry keys accept `TypeName [TypeArgs]` (checked in [types.md](types.md#capabilities) 7); commas inside brackets stay type arguments.
13. **A field may declare its encoded key.** `NodeID int "node_id"` declares an uninterpolated encoded key (S001 on a field group); formatter keeps it after the type ([Codecs 2](types.md#codecs)).

## Old spellings

Every old spelling is S001 at its own token with byte span, line, and column; Go habits name the Ergo form in backticks:

| Go spelling | Message |
| --- | --- |
| `package p` | Ergo has no package clause; the directory names the package |
| `import ( … )` | write one import per line: `import net/http` |
| `import "p"` | an import path is unquoted: `import net/http` |
| `x := e` | Ergo declares names with `let x = e`, or `let mut x = e` for a name that is reassigned |
| `var x T` | Ergo has no `var`; declare with `let x = e`, `let x T = e` or `let mut x = e` |
| `const x = e` | Ergo has no const; declare with `let x = e`: a literal takes the type its context expects |
| `if x := f(); c` | an if or match header has no init statement; write `let x = f()` on the line before |
| `x++`, `x--` | Ergo has no ++ or --; write `x += 1` or `x -= 1` |
| `for i := 0; i < n; i++` | Ergo has no three-clause for; write `for i in 0..n` |
| `for k, v := range xs` | Ergo has no range; write `for x in xs` or `for i, x in xs` |
| `switch` | Ergo has no switch; write `match x { case p: … }` |
| `x.(type)` | Ergo has no `type switch`; write `match x { case T as t: … }` |
| `x.(T)` | Ergo has no type assertions; write `match x { case T as t: … }` |
| `default:` | write `case _:` for the arm that matches the rest |
| `struct` | Ergo has no `struct` keyword; declare a record with `type Name { fields }` |
| `interface` | Ergo has no `interface` keyword; declare operations with `type Name { operations }` and a union with `type Name = A \| B` |
| `func (r T) M()` | Ergo has no receivers; make the receiver the first parameter: `func M(r T, …)` |
| `(T, error)` | Ergo writes failures after the result: `func F(…) T fails E` |
| `go f()` | Ergo has no go statement; start a task with `task.Go() { f() }` |
| `defer f()` | Ergo has no defer; register cleanup with `scope.OnExit` |
| `chan T` | Ergo has no channels; use a typed queue |
| `<-ch` | Ergo has no channel operator; use a typed queue |
| `select` | Ergo has no select; race tasks with `task.Race` |
| `map[K]V` | Ergo has no map keyword; write `Map[K, V]` |
| `...T` | Ergo has no variadic parameters; take a slice `[]T` |
| `[...]T` | Ergo has no array of unknown length; write its length, `[N]T`, or use a slice `[]T` |
| `L:` | Ergo has no labels; break and continue act on the innermost for |
| `goto` | goto is not part of the language; use structured control flow |
| `fallthrough` | fallthrough is not part of the language; list the patterns in one case |

**A Go local declaration names its let form.** At statement start, `var x [T] = e` and `x := e` attach an exact fix to the habit error: `let mut` if a later statement in the declaring block (or nested block/literal) assigns `x`, else `let`. `var x T` without a value, multi-name `a, b := e`, and package-level `var` keep the plain habit message with no fix. `ergo fix` applies these fixes repeatedly until convergence.

**Old Ergo-only spellings** (`error[…]` rows, `wire Name { A = x }`, `catch e { … }`, bodiless functions with `//ef:go`, `uses`) get the plain S001 with no rename hint.
