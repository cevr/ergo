# Go interop: `import go`, bindings and adapters

Specifies `import go`. Terms (`Go import`, `Host package`, `Ambient`) are in [glossary](../../GLOSSARY.md).

Status: **implemented** per section: **Binding files** and **Type mapping** are implemented by `ergo bind go` (`internal/gobind`, IG1), and the bindings of Go's standard library are embedded (`std/gostd`). **Checking** is implemented (IG2): the checker reads the bindings, and a binding declaration in user source stays S109 (only a binding declares one). **Lowering** is implemented (IG3): Level 1 calls are direct Go calls. **Level 2 adapters** are implemented (IG4): a user extern names a binding's function and is checked against it. **Go modules** are implemented (IG7): go.mod and go.sum beside ergo.mod, stamped bindings under ergo.bind/. **Host calls** are implemented (IG10): a hidden `context.Context` that interruption cancels. **Go calls Ergo** is implemented (IG11): `ergo lib` exports a library's functions to Go, and an Ergo value converts to a Go interface.

## Two levels, one mechanism

1. **Level 1.** `import go P` exposes exported declarations of Go package `P` via its generated **binding** (`ergo bind go`), with no user declarations.
2. **Level 2.** `extern go P.F func name(sig)` adapts a Level 1 signature and checks against the binding ([grammar.md](grammar.md#declarations), Declarations 2).
3. Mapping `go.Error` to a closed union uses an Ergo function with `catch`.

## Which Go declarations import

| Go declaration | Ergo form |
| --- | --- |
| exported function | `extern go P.F func F(sig)` |
| generic function (`any`, `comparable`, `cmp.Ordered`, `~[]E`, `~map[K]V`) | `func F[E ordered](…)`; core-type parameters use their core type; other constraints and unconstrained-before-constrained parameters refused |
| variadic `...T` | `[]T` parameter, `// ergo:variadic`, lowered `xs...` |
| first parameter `context.Context` (outside `context`) | hidden parameter, `// ergo:context`; passes task context, needs `go.Foreign` ([Host calls](#host-calls)) |
| method of named Go type (not Go interface; includes promoted) | `extern go P.T.M func (r T) M(sig)` if in `T`'s method set, else `(r *T)` |
| exported named type | `extern go P.T type T …` ([Type mapping](#type-mapping)) |
| constant | `extern go P.C let C T`: typed keeps type; untyped takes Go default if it fits (`math.Pi`), else refused (`math.MaxUint64`) |
| `error` variable (`io.EOF`) | `extern go P.V let V go.Error` |
| `Close()` / `Close() error` variable | borrowed resource (Resources 4); pointer is `Option[go.Ref[T]]` |
| `runtime/v1.GoReadOnlyVars` variable (`os.Args`) | `extern go P.V let V T`, read-only; pointer is `go.Ref[T]`, never nil ([Go package variables](#go-package-variables)) |
| other variable | refused: "a Go variable is host state; call a function" |
| generic named type | refused, except `iter.Seq[T]` (prelude `Seq[T]`) |
| alias declaration | refused; uses map the aliased type |
| unexported, `internal`/`vendor`, `unsafe`, `builtin`, `C` | not bound |

Unmappable declarations appear in the binding with their refusal reason so diagnostics fire at **use**, never import.

## Type mapping

| Go type | Ergo type | Rule |
| --- | --- | --- |
| `bool`, `string`, numeric, `byte`, `rune` | same basic type | direct |
| `time.Duration` | `duration` | direct; methods bind as `time.DurationString(d)` ([Methods of Ergo's own types](#methods-of-ergos-own-types)) |
| `uintptr`, `unsafe.Pointer` | none | refused |
| named basic type | nominal host type | `extern go io/fs.FileMode type FileMode uint32` |
| `[]T` | `[]T` | value rule: copied unless fresh, dead, or read-only (Lowering 2-3) |
| `map[K]V` | `Map[K, V]` | as `[]T` |
| `[N]T` | `[N]T` ([types.md](types.md#arrays)) | copied whole; refused if elements hold slice or `Map` (`[2][]int`) |
| `*S`, `S` named Go type (not Go interface), parameter | `*S` | borrow ([types.md](types.md#borrows)); `go.Ref[S]` accepted |
| `*S` beside last `error`, proven non-nil | `go.Ref[S]` | `ergo bind go` proves via forward flow (checks, derefs, named results, loops, gotos, non-empty ranges, helpers) all returns give non-nil pointer or error (including typed nils); unread Go pointers (`time.UTC`) count as set once |
| `*S` beside last `error`, unproven | `Option[go.Ref[S]]` | `nil, nil` -> `None` (`http.ProxyFromEnvironment`) |
| `*S` as other result or field | `Option[go.Ref[S]]` | `nil` -> `None` |
| `*S` in element, `Map` value, callback result; pointer to unnamed/Go interface | none | refused: pointers map only as parameter, result, or field |
| named Go struct `S` | `extern go P.S type S { Field T, … }` | exported mappable fields, **read-only**; unmappable fields refused |
| named Go interface `I` | `extern go P.I type I { M(sig), … }`, operation type | exported methods; empty, methodless, constraint Go interfaces refused |
| `error` | `go.Error` | native error unchanged |
| last result `error` | `fails go.Error` | other results dropped on failure |
| `any`, `interface{}` | `go.Any` | [Go any](#go-any): Go-form values only; keys no `Map` |
| unnamed non-empty Go interface or Go struct | none | refused |
| `func(…) …` or named Go functiontion parameter | Ergo function type without parameter names | <=1 result; sync shares call rows, else `own` ([Callbacks](#callbacks)) |
| `func` result, field, or element; function inside callback | none | refused |
| `chan T` | none | refused: "Ergo has no channels (196c); wrap the Go channel in a Go function of your module, or use std queue" |
| multiple results without `error`, `(T, bool)` | tuple | `(T, bool)` stays tuple (`strings.CutPrefix`) |
| named array type | `extern go P.T type T [N]E` | as `[N]T` |
| named func, chan, or pointer type | none | refused |

Outside parameters, Go pointers map to opaque non-nil `go.Ref[T]`, never `*T`.

### Go values by address

`go.New[T]()` returns `go.Ref[T]` to Go's `new(T)` for non-copyable pointer-receiver Go types (`go.New[sync.Mutex]()`).

1. **T** is an imported Go type, not a Go interface or resource; Ergo, basic, `go.Any`, and `go.Ref` types are S108 `"go.New[T]: …"`.
2. **Sharing.** Copies share one Go value; pointer-receiver methods call on it (Checking 3) and lend it (Resources 5).
3. **Rows.** Identity allocation is opaque in footprints. `go.New[T]()` charges `go.Foreign` if `T` reaches (rule 8) a host-touching or Go interface method; memory-only ([Purity and authority](#purity-and-authority)) or methodless types charge nothing (promoted methods stay `go.Foreign`).
4. **Lowering.** `new(T)`.

**Set at construction.** `go.New(v)` returns `go.Ref[T]` to a Go `T` copying `v` (for read-only Go struct fields); `go.Zero[T]()` returns Go's zero `T` as explicit spread base for Go struct literals (all fields named): `go.New(T{..go.Zero[T](), F: v})`.

5. **T** follows rule 1. `go.New(v)` refuses `T` holding slice or `Map` fields (S108 "go.New(v) of os.ProcAttr: its field Env holds a slice or Map that an Ergo value may share …"); `go.Ref` fields are admitted.
6. **Rows.** `go.New(v)` charges as `go.New[T]()` (rule 3); `go.Zero[T]()` charges nothing.
7. **Lowering.** `n := v; &n` for `go.New(v)`; `*new(T)` for `go.Zero[T]()`. Spreads copy and store named fields ([types.md](types.md#structs) 3).
8. **One task.** Go types are confined if reaching (self, fields, embedded, elements, `Map` keys/values, `Option[go.Ref[U]]`, `go.Ref`) a memory-only method outside `v1.GoConcurrentTypes` (listed types stop the walk; Go interfaces are foreign). Confined values stay in their creating task ([types.md](types.md#interface-assignability) 6): no escaping closure/`task.Go`, type argument (`queue`, `sync.Ref`, `Task`, generic), package `let`, or Ergo operation conversion (S108 "p holds go.Ref[rand.PCG], whose Go value's memory-only methods are not safe for concurrent use, so it is confined to the task that made it, …"). Exceptions: local `Option`/`Some`, Go interface arguments, `v1.GoConcurrentTypes`.

## Purity and authority

Call rows come from reviewed `runtime/v1` tables, never Go signatures:

| tier | which Go | row |
| --- | --- | --- |
| reviewed pure | `v1.PureImports` minus `v1.PureImportsExcept` | none; transparent in footprints |
| memory-only | `gofacts.Effects` row with active guard line | none; opaque in footprints |
| host | `gofacts.Hosts` row with active guard line | `needs Ambient`; not pure |
| foreign | all other Go functions, methods, Go interface methods | `needs go.Foreign` |

Memory-only calls (`sync/atomic`, `math/rand/v2.PCG`) access only argument-reachable memory, read no host state, and never wait (wait `none`, tier `memory`), taking no row and staying opaque in footprints. `ergo bind go` writes `// ergo:effect none (vouched: <reason>)` with a valid guard line ([Foreign facts](#foreign-facts) 7); invalid guard lines are S108 ("math/rand/v2.PCG.Uint64 is bound as memory-only without a reviewed row that acts (…)"). Waiting (`sync.Mutex.Lock`, `WaitGroup.Wait`) and process calls (`os.Getpid`) stay foreign. Promoted methods from embedded Go struct fields inherit via `// ergo:effect none from <target> (vouched: <reason>)` (matching name required, else S108); overriding methods have no row.

Host calls access only host state (env, cwd, clock, path-resolved `os` file ops, returning caller-owned values without callbacks/goroutines). `os.Open`/`Create`/`OpenFile` return owned `go.Ref[os.File]`, whose handle methods (except refused `Fd`/`SyscallConn` and `go.Foreign` `ReadFrom`/`WriteTo`) act on that handle and need `Ambient`. `os.Stat`/`Lstat`/`ReadDir` bind to `runtime/v1/hostfs` (`hostfs.Info`, `Entry`); `(*os.File).Stat`/`ReadDir`/`Readdir` target `hostfs.FileStat`/`FileReadDir`/`FileReaddir` (lent receiver via `v1.GoArgClauses`). Extern targets are `path.Type.Method` or receiver-first `path.Func`. Non-`os` `fs.FileInfo`/`DirEntry` stay Go interfaces needing `go.Foreign`. Pure value methods on `fs.FileMode` and `time.Time` instant methods (`Unix*`, `IsZero`, `Before`, `After`, `Equal`, `Compare`, `Sub`, `Add`, `UTC`) are memory-only; zone methods (`Year`, `Hour`, `Format`, `In`) stay `go.Foreign`. Calls returning/keeping open files (`os.Open`, `os.Create`) and `fs.FileInfo`/`DirEntry` methods stay `go.Foreign`. `ergo bind go` writes `// ergo:effect ambient (vouched: <reason>)` and `needs Ambient` with a valid guard line ([Foreign facts](#foreign-facts) 7); invalid guard lines are S108 ("os.Getenv is bound as a host call without a reviewed row that acts (…)"), and `needs Ambient` without a host row is S108 ("os.Unsetenv is bound with needs Ambient and no host line: only a host row of internal/gofacts charges Ambient for a Go call (…)"). Providers calling host functions capture `Ambient` at construction ([types.md](types.md#capabilities) 4). Only `main` provides `go.Foreign`; user source asserts no trust fact.

## Binding files

1. **Form.** Binding trees (`ergo.bind/`, `gostd/src`) carry `ergo.gen` (`kind bind`, digests; [api.md](api.md)) so formatters/comment passes skip them. Headers: `// Code generated by ergo bind go; DO NOT EDIT.`, `// ergo:bind <import path> <go1.N> <platforms>`, then `import go` declarations (aliased on collision/keyword).
2. **Entries.** Name-sorted (types then methods): `// ergo:go <Go declaration>`, optional `// ergo:context`, `// ergo:variadic`, `// ergo:reads <binder>…`, `// ergo:writes <binder>`, then `extern go <target> …` or `// ergo:refused <Name>: <reason>` (`<Name>` is `T.M` for methods/members).
3. **Grammar.** Extends `ExternDecl` ([grammar.md](grammar.md#declarations)): `"extern" "go" import_path "." identifier ( "func" [ "(" identifier Type ")" ] … | TypeDecl | LetDecl )`. Binding-only; S109 in user packages.
4. **Generator.** `ergo bind go [-o DIR] PACKAGE…` runs `go list -deps -export -json` and `go/importer`, writing `DIR/<import path>/<last>.ergo` (`ergo.bind/` in modules, stdout outside).
5. **Platforms.** Bindings cover `darwin/amd64`, `darwin/arm64`, `linux/amd64`, `linux/arm64` (`CGO_ENABLED=0`; [tooling](../tooling.md#platforms)). Platform-specific declarations are refused `"platform-specific"`, except Go structs on all four with differing fields (`syscall.SysProcAttr`, `Stat_t`, `Timeval`), which bind common fields and refuse others (`"platform-specific: Go declares it only on linux/amd64, linux/arm64"` or "its Go declaration differs by platform"; literals zero refused fields). Checking requires target membership in `// ergo:bind` for module bindings (else S104); two-platform bindings check on stated platforms. Phone targets (`ios/arm64`, `android/arm64`, `android/amd64`) check against `darwin/arm64`, `linux/arm64`, `linux/amd64`; phone-only declarations check on emitted Go.
6. **Go's standard library.** Embedded bindings cover non-`internal`/`vendor`/`builtin`/`unsafe`/cgo/sanitizer std packages at `go1.N` (`go generate ./std/gostd`); checker reads files only.
7. **Third-party and local packages** commit bindings under `ergo.bind/<import path>/` with `go.mod`/`go.sum` beside `ergo.mod` ([Go modules](#go-modules)), line 3 `// ergo:module <module> [<version>]` (` => <replacement> [<version>]` if replaced).
8. **Closed.** Declarations referencing refused types are refused ("it names the refused type syscall.RawConn"); Go struct fields or Go interface methods referencing one are refused members. Prelude types (`Map`, `Seq`, `Option`) are refused where shadowed.

## Checking

1. **Import.** `import go P` checks embedded std bindings first, then `ergo.bind/<P>/<last element>.ergo` by Go import-path rules; missing binding is S104 with `ergo bind go`. Binds Go package name (last element, or before major-version suffix). One package set gives each host type one identity.
2. **Lazily, per declaration.** Imports read nothing until a member is used; only that member (and read underlying host types) resolves. Never runs Go tools.
3. **Uses.** Calls, constants, types, methods (Go's method set), and read-only fields check against the binding. `*T`-only methods need `go.Ref[T]` or borrow (S109). `go.Ref[T]` accesses fields/methods; borrows `*T` match Go `*T` parameters and never become `go.Ref` (S108). Go interfaces are host types, not capabilities; [written slices](#go-writes-in-place) returned to callers leave Go interface method results unchanged. Refused declarations are S109 at use.
4. **Rows.** Calls inherit `fails go.Error` and `needs go.Foreign` (outside pure/memory/host tiers). Field reads via `go.Ref`, borrows, or borrowed resource variables charge `go.Foreign`, except **fresh handles**: immutable `let`s holding `go.Ref` from pure-tier Go calls, used in-frame only for field reads or method calls outside function literals (`let u = try url.Parse(raw); u.Scheme`). Escaping, `let mut`, or non-pure/Ergo handles charge `go.Foreign`. Functions charging `go.Foreign` declare it (S102); only `main` provides it ([rows.md](rows.md), Entry 4).
5. **A wrong binding.** Uncheckable, edited, or stale bindings are S108 at import with first diagnostic and repair command.
6. **A carried package** declares nothing (`time/tzdata`), acting via init. Import counts as a use (not S110) only in `main`'s package; elsewhere it is S108 ("Go package time/tzdata declares nothing; it is carried into the binary for its initialization, and only the package of main, which makes the binary, carries it"). Packages with declarations need a use (S110); aliases (`_` included) stay S108 ([grammar.md](grammar.md#declarations), Imports 1). `Info.Carries` lists carried paths ([stdlib.md](stdlib.md#build-time-assets) 5).

## Lowering

1. **Direct calls.** Calls, methods, and field reads lower directly to Go (`url.Parse(raw)`, `u.Hostname()`, `u.Path`) with no wrapper or poll. `go.Ref[T]` is `*T`. Pure-tier calls without function arguments are footprint-transparent; user externs stay opaque.
2. **Values in.** Slice/`Map` operands copy unless fresh, dead after call ([types.md](types.md)), or covered by `reads` ([Foreign facts](#foreign-facts) 6).
3. **Values out.** Slice/`Map` results copy unless covered by an active `fresh` row in `gofacts.Rows` ([Foreign facts](#foreign-facts) 7). **Go's memory stays Go's while only Go uses it**: Go slices/`Map`s from Go calls or `go.Ref` fields (`r.Header`) skip copying when used only as whole Go call operands (`w.Header().Set(k, v)`) or in immutable `let`s whose every use is such an operand. Other uses copy `h` at binding; void Go methods on that copy are S108 ("h is a copy of the Map or slice Go gave it, because the program also uses h as an Ergo value; this Go method writes only the copy, …"), while result-returning methods (`h.Get`) are allowed. Go struct value fields keep the value rule. Multiple results form a tuple; last `error` is `fails go.Error`.
4. **Nil.** Nil Go pointers or Go interfaces mapping to `Option[T]` become `None`, else `Some`. Proven non-nil `go.Ref[S]` results omit checks; Level 2 adapters asserting `go.Ref[S]` fail with `"Go returned nil without an error at <file:line:col>: <function>"`.
5. **Variadic.** Last argument of `// ergo:variadic` spreads (`filepath.Join(parts...)`).
6. **Panics.** Go panics in imported calls are defects caught by task recover, with `//line` at the Ergo call site.
7. **Callbacks** lower per [Callbacks](#callbacks).
8. **Go function values.** Non-variadic Go functions with direct signatures (basic, non-generic Go types, `go.Error`, borrow parameters; <=1 result; no type parameters; no failure except `go.Error`) are values (Go convention at Go callbacks, Ergo shape elsewhere). Others are call-only (S108). Ergo callbacks use [Callbacks](#callbacks).
9. **Seq.** `iter.Seq[T]` converts at boundaries between Go `iter.Seq` and Ergo `Seq[T]`, stopping when yield returns false.
10. **Imports a program does not write.** Go types in Go call results emit their Go package imports even if unimported in Ergo, without entering Ergo scope.
11. **Go methods are called.** Go methods of Go structs or Go interfaces are call-only externs: `let f = recv.ReadDir` is S108 ("recv.ReadDir is an extern and is not a value; pass func(n int) []fs.DirEntry fails go.Error needs go.Foreign { recv.ReadDir(n) }").
12. **A carried package** (Checking 6) emits `import _ "time/tzdata"` in `main`'s package and lowered tests.
13. **Go builtins.** Packageless `extern go` targets lower to Go builtins (`append` at `[T](xs []T, x T) []T` or `(xs []byte, s string) []byte`, `len`/`cap` at `[T](xs []T) int`, `copy` at `[T](dst *[]T, src []T) int`, `clear` at `[T](xs *[]T)`, `min`/`max` at `(a T, b T) T` for ordered `T`; else S108), with no function value. **`cap` is unspecified** beyond `MakeSlice[T](c)` having >= `c` elements: portable programs compute identical values regardless of `cap`. `appendString(out []byte, s string) []byte` lowers to `append(out, s...)`, evaluates at check time, models string concatenation symbolically ([types.md](types.md#laws) 14), and appends in place when chained.

## Foreign facts

Foreign facts state operand behaviour: **checked** (pinned toolchain), **vouched** (reviewed row), or **validated** (vouched with current passing guard line, item 7). Checked/validated facts transform code; vouched-only facts do not. Laws guard facts, never license them.

1. **`reads p`.** Neither writes through, keeps, returns part of, nor calls `p`; derived for slice parameters/receivers whose elements reach no map, Go interface, function, channel, or unsafe pointer.
2. **Derivation.** `ergo bind go` compiles with `-gcflags='-m -d=escapemutationscalls=1'` on all four platforms (Binding files 5) and reads `<file>:<line>:<col>: p does not escape, mutate, or call`, requiring all four; assembly, generics, and ungiven packages get none.
3. **Why the type limit.** Go prints "m does not escape, mutate, or call" for map writes (`m[k] = v`, `delete(m, k)`), mutating only `clear(m)`, so maps and slices reaching maps get no derived fact.
4. **In the binding.** `// ergo:reads <binder>…` names Ergo binders; unknown binders or non-slice operands are S108.
5. **Report.** `ergo inspect facts` prints `fact-go-reads` rows; `ergo build -report copies` prints `COPY` lines (`copy`, `no copy`, `shared`) and facts.
6. **`reads` skips the copy.** Run builds skip copying a live slice operand when: binding has `reads`, elements are scalars/strings, operand is a binding or field path in its declaring frame, call has no callback, and all other Map/slice operands have `reads`. Test builds copy and compare element-by-element after the call (NaNs equal, `-0`/`+0` equal), raising `Go wrote <p>, which its binding says <function> only reads, at <file:line:col>` on mismatch.
7. **Vouched `reads`.** `go run ./scripts/stdlaws` runs guards and writes `fact go <target> <kind> validated by guard with go1.27.4 h1:…`:
   - `gofacts.Rows` `reads` (assembly/function-variable targets like `bytes.IndexByte`; `// ergo:reads <binder> (vouched: <reason>)`): missing/stale keeps copy, refuted stops build ("bytes.IndexByte is vouched to only read b, and its guard refuted it").
   - `gofacts.Rows` `fresh` (`strings.Split`, `regexp.Regexp.FindAllString`): mutates strings and compares calls; missing/stale copies, refuted stops build ("strings.Split is vouched to return a new result, and its guard refuted it").
   - `v1.GoSyncCallbacks` and `v1.PureImports` minus `v1.PureImportsExcept`: guarded for sync callbacks and host-state determinism; missing/stale gives "sort.Search declares a non-escaping Go callback without a reviewed clause that acts (the guard line for go sort.Search sync callbacks is stale …)", refuted gives "… and its reviewed clause does not hold: its guard refuted it".
   - `gofacts.Effects` (memory-only, `sync/atomic.Int64.Add`) and `gofacts.Hosts` (host, `os.Getenv`): guarded across host states for determinism / host-state dependence, fresh slices, and no leaked goroutines. `v1.GoArgClauses` (`lent`) is review-only.
8. **The view.** Run builds pass `v1.BytesView(s)` (nil if empty) when operand is a view-marked call (`//ergo:view BytesView`, e.g. `strings.Bytes`), parameter's `reads` row allows a view (`gofacts.Row.View`: `crc32.ChecksumIEEE`, `crc32.Update`, `sha256.Sum256`) and is validated, no callback exists, and no other operand is written (derived facts take no view). Test builds pass guarded read-only pages (`v1.GuardBytes`), faulting on writes, reads past end, or post-call reads with `crc32.ChecksumIEEE wrote to its argument data, which its row vouches it only reads (main.ergo:13:15); remove the row` (verbs: "read past the end of", "kept"). `-views=off` disables views.
9. **`total`.** Proved on all four platforms by `ergo bind go` over Go AST/types (no panics, bounds/nil/div-zero/shift-safe; excludes OOM, stack overflow, non-termination) and written `// ergo:total`, letting IR drop panic edges. Admits locals, parameters, read-only basic package variables, basic ops, constant/unsigned shifts, non-zero-constant `/` and `%`, conversions, `if`, `switch` on basics, `for`, integer ranges, `min`/`max`, string/array `len`, and intra-package total calls.

## Resources

1. **A Go resource.** Go types declaring `implements Closer` (for `Close()`/`Close() error`; `implements io.Closer` if package declares `Closer`; `..io.Closer` in Go interfaces), `go.Ref[T]` of one, and Go interfaces including `io.Closer` are resources ([resources.md](resources.md) R1).
2. **Owned results.** Returned Go resources (`try os.Open(p)`) are owned and auto-released LIFO on every exit; `try f.Close()` consumes `f` (later use is S108).
3. **The release.** Auto-release runs masked via `v1.Release`; non-nil `Close() error` is defect `release of the value acquired at <file:line:col>: <error>`.
4. **Borrowed package variables.** Resource package variables are borrowed and never closed or taken (S108 "a Go package variable, borrowed from Go"). Pointer variables (`os.Stdout`) map to `Option[go.Ref[T]]`, snapshotted on read (`nil` -> `None`), matched to lend without closing/writing.
5. **Arguments default to kept.** Resource-capable parameters (and Go interfaces like `io.Reader`) take ownership (`own` in binding, enforced even if omitted): lent resources cannot pass, owned ones transfer to Go; only `v1.GoArgClauses` narrows to lend (`io.Copy` stays unnarrowed).
   **A receiver is lent.** Go methods and Go interface operations lend their receiver except `Close() error` (R19) and resource methods whose result may hold it (`mayHold`), which keep it.
   **Keeps.** Results holding `go.Ref`, Go interface, or resource keep the receiver's owner in-frame ([resources](resources.md) R31): owner cannot close/move while live (unless a resource result closes first), nor can result be returned, passed to non-borrow Ergo parameters, captured beyond owner lifetime, or stored past it (S108 "this value comes from c.Get and keeps c: …" or "c cannot be released or handed off here: cmd, the result of c.Get, keeps it, …"). Go arguments may take kept results. Matching `Option[go.Ref[T]]` into an owned binding requires record pattern `case Some{Value: c}:` (`case Some[go.Ref[T]] as s:` is S108, R39). `own` on non-resource parameters is inert.
6. **Generic Go functions** copy type parameters; `v1.MovesOnly` lists none, so resource instantiation is S108. Go pointer parameters can keep borrows (S108 if passed to kept argument/receiver without reviewed lend). Direct Go interface conversions use enclosing function's lifetime clause (not nested expressions/function literals).

## Go modules

Modules import non-std Go via Go's module files and committed bindings; `ergo check` reads files only.

1. **Layout.** `go.mod`/`go.sum` sit beside `ergo.mod` (`module`, `trust go MODULE`; [grammar](grammar.md#source-files) 1). Bindings live at root `ergo.bind/<import path>/<last>.ergo` (dot prevents Ergo loading; `ergo fmt`/examples skip it). Never run `go mod tidy` there.
2. **Binding.** `ergo bind go PACKAGE…` runs `go list -mod=readonly` in module root, writing `ergo.bind/` plus transitive non-std packages; refuses std, `main`, `internal`, `vendor`.
3. **Stamp.** Bindings record the Go module stamp from `go list`; loader compares against `go.mod` (missing `go.mod`, unrequired module, or mismatch is S104: "the binding of Go package "example.com/x" is stale: it was made for example.com/x v1.4.0, and go.mod now names example.com/x v1.5.0; run ergo bind go example.com/x"). `internal`/`vendor` imports are S109.
4. **Emitted module.** Emitted `go.mod` merges user requirements/replacements (relative paths absolute, own module replaced by root) with Ergo's (`github.com/cevr/ergo v0.0.0 => ./ergo`, `ergo.local/program`) and copies `go.sum`. Conflicting replacements fail at the later `go.mod` line unless one is `./ergo` with identical bytes ("the Ergo runtime (ergo/) replaces github.com/cevr/ergo with ./ergo, and go.mod:7 replaces it with /src/ergo: /src/ergo holds another runtime/v1/text.go than this compiler emits"). `go.mod`, `go.sum`, and bindings enter the build key; `go build` checks calls at `//line`.
5. **Proof.** Module imports, stamps, and emitted `go.mod` merging agree with `go list` and `go mod edit -json` offline.

## Host calls

1. **Hidden context.** First parameter `context.Context` (outside `context`) is hidden (`// ergo:context`) and charges `needs go.Foreign`.
2. **The task's context.** Passes `rt.GoContext(task)` (lazy `Done`, `Err` is `context.Canceled` on stop, no deadline/values, zero alloc if unread).
3. **Masks.** Masked regions (exits, acquisitions) pass `context.Background()` ([runtime.md](runtime.md) I2).
4. **Interruption wins.** An interruption point follows the call; if stopped, `context.Canceled` is suppressed, catch arms skip, and exits run.
5. **Not claimed by shape.** Calls ignoring or lacking `context.Context` are uninterruptible host waits (`ergo inspect`; [tooling](../tooling.md#inspect)).
6. **Proof.** Context-aware waits unwind on `Stop` without catch arms, finish masked exits before `Stop` returns, and satisfy `context.Context` under concurrent interrupts.

## Go writes in place

Go functions writing a slice in place and returning nothing (`slices.Sort*`, `slices.Reverse`, `sort.Ints`, `Float64s`, `Strings`) return that slice in Ergo: `let ys = slices.Sort(xs)`.

1. **Fact.** `runtime/v1.GoWrites` lists each function and written parameter (`// ergo:writes <binder>`, result type equals parameter). Invalid writes lines are S108.
2. **Values.** Value rule copies live slices and passes dead/fresh ones directly; Ergo bindings stay unchanged.
3. **Calls only.** User externs are S109 ("writes its slice argument in place; call it through import go").
4. **Lowering.** `w := <operand>; slices.Sort(w)`, yielding `w`.
5. **Methods and results.** Methods (`(*os.File).Read`, `ReadAt`) return the written slice first (`([]byte, int) fails go.Error needs Ambient`), holding the written copy or dead local on failure. Loop `buf = b` ends the old buffer for zero-copy reuse; `reads`-marked slices (`b[:n]`, e.g. `File.Write`) do not escape.

## Methods of Ergo's own types

Go types mapping to Ergo types (`time.Duration` -> `duration`) bind value methods as receiver-first functions `<Type><Method>` (`extern go time.Duration.String func DurationString(d duration) string`, `DurationAbs`, `Hours`, etc.).

1. **Calls and values.** Usable as calls and function values, charging `go.Foreign`.
2. **Lowering.** Lowers to Go's method expression `time.Duration.String(d)`.
3. **Pointer methods.** Only value methods bind.

## Go package variables

Go package variables never written after init bind as read-only `let`s (`base64.StdEncoding`, `crc32.IEEETable`, `time.UTC`, `os.Args`).

1. **Fact.** `runtime/v1.GoReadOnlyVars` lists each (no Go interface variables); pointers bind as `go.Ref[T]`. Other non-error, non-resource variables stay refused.
2. **Never nil.** Pointer variables in the table are `go.Ref[T]`, never `Option[go.Ref[T]]`.
3. **Values.** Slice variables (`os.Args`) are Go memory, copied on Ergo write or in-place Go call. Assigning/mutating/borrowing is S108 ("cannot assign to os.Args", "os.Args is another package's variable, read-only in Ergo; copy it into a let mut first").
4. **Lowering.** Direct Go variable (`base64.StdEncoding`).

## Go any

Go's empty Go interface (`any`, `interface{}`) is `go.Any`.

1. **In.** Accepts basic values (`duration`), Go types, `go.Any`, `go.Ref` of Go types, and slices/arrays/`Map`s of them. Borrows `&x` pass only directly in Go call arguments or its `[]go.Any` literal. Ergo types, functions, tuples, type parameters, `go.Error`, and resource-holding values are S108 ("go.Any takes a value Go reads as itself: …; R is an Ergo type, whose Go form is Ergo's own; pass its fields"). Slices/`Map`s follow Lowering 2.
2. **Out.** Only `go.As[T](a)` extracts `Option[T]` (`T` has a Go form; no slice, `Map`, or `go.Any`). Never converts to other types or Go interfaces ("only go.As[T](a) takes a value out of a go.Any").
3. **Ergo has no any.** No operators (`==` refused), `match` allows only `_` and bindings, Ergo records cannot store it (S108, "an Ergo record does not store a go.Any"), and it keys no `Map`. Go structs in bindings may hold it.
4. **Lowering.** `go.Any` is `any`; `go.As[T](a)` is `v, ok := a.(T)`.

## Go errors

`go.Error { Text string }` preserves the underlying Go `error` for `errors.Is` and `errors.As`.

1. **Made.** Non-nil last `error` results (including typed nils), bound error variables (`io.EOF`), and field/non-last `error`s (`go.Error{}` if nil) become `go.Error`. `go.Error{Text: s}` creates a Go error (equal texts match via `go.Is`).
2. **Text** reads `Error()` lazily; `Text` is read-only (S108 "cannot assign"), spread updates via `go.Error{..e, Text: s}`.
3. **Passed to Go.** Passes underlying Go error (`go.Error{}` is `nil`), including `[]go.Error` for `...error`.
4. **`go.Is(e go.Error, target go.Error) bool`** lowers to `errors.Is(e, target)`.
5. **`go.As[T](e go.Error) Option[T]`** lowers to `errors.As`. `T` must be a bound Go type whose method set has `Error() string` (value receiver, `go.Ref[S]`, or Go interface); else S108 ("implements error through a pointer receiver; write go.Ref[strconv.NumError]").
6. **Equality.** `==` compares `Text`; `go.Error` is equatable, not `comparable` (cannot key `Map`, S108).
7. **Lowering.** `v1.GoError` wraps error; `Text` -> `Text()`, `go.Is` -> `errors.Is`, `go.As[T]` -> `errors.As`.

## Callbacks

`v1.GoSyncCallbacks` requires a nonempty source reason; unreviewed non-escaping annotations are diagnostics. Go function parameters accept Ergo functions via row generics.

1. **Synchronous.** `v1.GoSyncCallbacks` entries run synchronously on caller's goroutine and retain no callback. Bound functions take `CE, CR` (`fn` fails `CE` / needs `CR`, call fails `CE | go.Error` and needs `CR`); callbacks returning an error the call omits fail `go.Error`. Methods take no row parameters (need nothing, fail at most `go.Error`).
2. **Escaping.** Other callbacks may run after the call on any goroutine: `own func(…)` (`extern go time.AfterFunc func AfterFunc(d duration, f escaping func()) …`), no `needs` row (S102 if capturing; [rows.md](rows.md), Footprints 5), failing at most `go.Error`.
3. **Shape.** <=1 result; pointer results refused; Go `error` parameters -> `go.Error`; `fails` matches Go callback `error`.
4. **Lowering.** Wraps Ergo function in a Go closure closing over caller task and capabilities, copying slices/`Map`s. Defects panic to outer recover.
5. **Failures through Go.** `go.Error` passes as Go error (`v1.GoCallbackError`, e.g. `fs.SkipDir`); other failures tunnel via `*v1.GoTunnel` and unwrap via `v1.GoUntunnel`.

## Level 2 adapters

`extern go P.F func name(sig)` adapts a Level 1 signature and checks without Go tools ([grammar.md](grammar.md#declarations), Declarations 2):

| written | Level 1 (Go) | lowering |
| --- | --- | --- |
| Level 1 signature, any names | any | as `import go` call |
| `T` | `Option[T]` (nilable Go pointer or Go interface, no error) | nil fails with `v1.GoNilDefect` |
| `Option[T]` | `(T, bool)` | `Some(v)` if true, else `None` |
| `(R…, Option[go.Error])`, no `fails` | `R… fails go.Error` | keeps values beside `Option[go.Error]`; refused if `R` is `go.Ref` |

1. **Parameters** match Level 1 identically; generic targets infer type arguments from written parameters (explicit type parameters refused).
2. **Rows.** `needs go.Foreign` iff binding requires it; error-returning targets write `fails go.Error` or the partial adapter. Adapters do not compose.
3. **Trust** facts (purity, sync callbacks, read-only slices, fresh results) come only from reviewed `runtime/v1` tables; user source states none.
4. **Lowering.** Identical signatures over basic types and basic callbacks lower as direct calls (and are function values); others are call-only and follow [Lowering](#lowering) before adapter checks, staying opaque in footprints ([stdlib.md](stdlib.md), Pure bodies 3).

## Trusted Go

Runtime Go API (`github.com/cevr/ergo/runtime/v1`) uses body contracts ([stdlib](stdlib.md#the-body-contract), [Hidden arguments](stdlib.md)) checked via `check.BodyOf`.

1. **The trust line.** `ergo.mod` lists `trust go MODULE` once per vouched module ([grammar](grammar.md#source-files) 1). A module trusts its own Go with its own name (`trust go app`). Std and prelude are implicitly trusted; `trust go` of std is S108 in `ergo.mod`.
2. **The door.** Trusted modules may bind `runtime/v1` bodies (`extern go github.com/cevr/ergo/runtime/v1.ContextBound func contextBound(key string) bool`) and lower with hidden arguments. Untrusted packages, missing modules, non-`runtime/v1` targets, and unlisted bodies are S108.
3. **A module's own Go bodies.** Packages bind Go functions from their own `go.mod` without a trust line (`trust go` is only for another module's Go). **Effect-free** bodies need no row/mark: their file imports only `v1.PureImports`, references no package-level functions/variables, starts no goroutines, uses no channels, takes no hidden arguments/functions, and is Go (not assembly). Other bodies declare `needs go.Foreign`, may take hidden arguments (`*v1.Scope`, `v1.Site`, `v1.Sleeper`, `v1.ContextPackage`, `*rt.Task`), and carry `//ergo:wait KIND`. Checker reads Go files matching `GOOS`, `GOARCH`, `GOEXPERIMENT`. Bodies are plain exported functions (no methods, type parameters, `Releaser`, or runtime ownership forms), take/return only basic types or slices of them (`[]byte`/`[]uint8`, `duration` as `time.Duration`), have no failure row, copy slice arguments (`slices.Clone`), and are call-only. Missing `go.Foreign` or `//ergo:wait` on effectful bodies is S108. Checked Go files enter the build key.
4. **Not yet.** Required-module trust, non-basic/slice body types, zero-copy body slices, cross-package law licences, and `ergo inspect deps` toolchain lines remain unbuilt.
5. **Pure by a law.** Rewrite laws ([types.md](types.md#laws) 14) equating an Ergo reference to an effect-free body call enter scope once `ergo test` validates across ambient states (keyed by module Go hashes). Stale keys disable the rewrite; refuted laws stop the build; test builds shadow-check both sides.
6. **A verdict's build.** Law ledger entries key by build only where reached Go code differs across builds ([runtime.md](runtime.md#tests) 10). *Assumption:* std entries key by Go version/toolchain alone across platforms. Runtime and module entries include platform/experiments when files differ by build tags; `go.sum` modules always key by build.

## Go-backed providers

A provider of an Ergo operation type may call Go (`needs go.Foreign`), charging `go.Foreign` (and `Ambient` or other capabilities) only where constructed ([types.md](types.md#capabilities) 4; [rows.md](rows.md) Context 2). Generic constraints (`[P Files]`) are not constructions and admit no such provider; operation-type laws skip them because law cases never hold `go.Foreign` ([types.md](types.md#laws) 10).

## Go calls Ergo

1. **An Ergo value as a Go interface.** Ergo types declaring `implements I` for an imported Go interface `I` (with matching functions, or sealed std values like `json.Cursor`) convert to `I` via adapters binding the converting task (never pure) and bridging arguments, errors, and panics like callbacks. Ergo operation types and type parameters do not convert to Go interfaces with methods (S108, "the operations of S take Ergo's calling convention, not the Go methods of fmt.Stringer"), and nothing converts to `go.Error` (S108, "go.Error holds a Go error, which a Go call or go.Error{Text: s} makes").
2. **A library.** `ergo lib FILE|DIR -o DIR` emits a Go module (no `main`) exporting non-generic root functions over basic, slice-of-basic, or Go types, needing at most `Console`, `Ambient`, and `go.Foreign`, taking `context.Context` first and returning `error` last (`// Not exported to Go: F: <reason>.` for others). Slice results copy; arguments pass as is. Package-level `let`s run once in the first call's task (caching defects/interruptions). Lowered through IR.
3. **The host entry.** Exported functions run as a root task on the calling goroutine (`v1.Call`), finishing child tasks before return; typed failures return as errors, defects name call sites, and interruptions return `rt.Interrupted`.
4. **Inbound cancellation.** Cancelled `ctx` interrupts the task ([runtime.md](runtime.md) I1), runs masked releases, and returns `ctx.Err()`. Uncancelled `ctx` cleans up `context.AfterFunc` before return without leaking goroutines.
5. **Limits.** Adapter methods run on the converting task (escaped Go interfaces run on an ended task). Functions over Ergo records, unions, `Map`s, or functions are not exported. Multiple Ergo libraries in one Go program share `github.com/cevr/ergo` and require the same compiler.
