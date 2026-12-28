# Ergo language specification, v0

Normative specification of Ergo: "this will be effect for Go with this kind of new language as well". `.ergo` source is authoritative; other extensions are refused with "source file must have .ergo extension".

## Scope

Lexical rules, grammar, types, rows, resources, runtime, stdlib, diagnostics, interop, facts, patterns, tooling. Terms: [GLOSSARY.md](../../GLOSSARY.md). Direction: [NORTH_STAR.md](../../NORTH_STAR.md), [PRIOR_ART.md](../../PRIOR_ART.md).

## Conventions

"Must", "must not", and "is an error" are normative ([diagnostics.md](diagnostics.md)). Labels: **Checked; runs**, **Checked; build refused (S109)**, **Designed, not yet implemented** ([support.md](support.md)); the status of each construct is in [status.json](status.json), and [support.md](support.md) names each build refusal's owner (the check-v1 lowering inventory). Examples use `go` fences.

## Reading order

1. [grammar.md](grammar.md): tokens, keywords, productions.
2. [types.md](types.md): structs, unions, capabilities, generics, laws.
3. [rows.md](rows.md): `fails`/`needs`, `try`/`catch`, totality, `context`, `with`.
4. [resources.md](resources.md): ownership, release, moves, borrows.
5. [runtime.md](runtime.md): tasks, I1/I2, G1–G4, timeouts, machines, actors.
6. [stdlib.md](stdlib.md): standard library.
7. [diagnostics.md](diagnostics.md): diagnostic codes.
8. [interop.md](interop.md): Go imports, bindings.
9. [rpc.md](rpc.md): RPC wire, `ergo gen`.
10. [facts.md](facts.md): value-tied facts, invariants, evidence, lowering.
11. [patterns.md](patterns.md): derived types, patterns.
12. [inserted.md](inserted.md): compiler-inserted operations (G9).
13. [code.md](code.md): fact tables, `ergo code`.
14. [content-mappers.md](content-mappers.md): content mappers, `derive`, `lawcache`.
15. [check-hierarchy.md](check-hierarchy.md): check levels.

## Surface

Checked by `ergo verify hygiene`; written by `ergo verify hygiene --write`.

<!-- surface: ergo verify hygiene --write -->

| Measure | Count | Members |
| --- | --- | --- |
| Keywords | 26 | `break`, `case`, `continue`, `else`, `for`, `func`, `if`, `import`, `return`, `type`, `try`, `catch`, `needs`, `context`, `machine`, `let`, `mut`, `in`, `match`, `fails`, `test`, `law`, `assert`, `extern`, `with`, `as` |
| Reserved Go keywords | 15 | `chan`, `const`, `default`, `defer`, `fallthrough`, `go`, `goto`, `interface`, `map`, `package`, `range`, `select`, `struct`, `switch`, `var` |
| Contextual words (the parser reads them by spelling) | 36 | `after`, `always`, `c`, `defects`, `derive`, `die`, `entry`, `escaping`, `exit`, `fail`, `fair`, `given`, `gives`, `implements`, `initial`, `keeps`, `leadsto`, `never`, `over`, `own`, `path`, `pin`, `provides`, `pure`, `reaches`, `replace`, `skip`, `sometimes`, `source`, `step`, `strong`, `takes`, `weak`, `when`, `where`, `work` |
| Planned words (specified, not built) | 1 | `isolated` |
| Productions (grammar.md) | 94 |  |
| Signature clause kinds | 5 | `defects`, `fact`, `fails`, `given`, `needs` |
| Diagnostic rule bullets (diagnostics.md) | 113 |  |
| Spec words (docs/spec) | 276971 |  |

Uses count tokens, so neither a comment nor a string, in the 2850 `.ergo` files under `examples/`, `std/` and `modules/` (testdata left out; 0 that do not parse are not counted). A contextual word the syntax tree keeps as a name counts under Names, not as a use. A built form under 10 uses at two counts in a row is for the owner: delete or teach.

| Form | Kind | Uses | Names | Previous | Note |
| --- | --- | --- | --- | --- | --- |
| `break` | keyword | 600 |  | 600 |  |
| `case` | keyword | 78968 |  | 78959 |  |
| `continue` | keyword | 1449 |  | 1447 |  |
| `else` | keyword | 11069 |  | 11062 |  |
| `for` | keyword | 15401 |  | 15390 |  |
| `func` | keyword | 48804 |  | 48788 |  |
| `if` | keyword | 39630 |  | 39616 |  |
| `import` | keyword | 12830 |  | 12830 |  |
| `return` | keyword | 46772 |  | 46765 |  |
| `type` | keyword | 12210 |  | 12209 |  |
| `try` | keyword | 26146 |  | 26146 |  |
| `catch` | keyword | 14230 |  | 14224 |  |
| `needs` | keyword | 9992 |  | 9992 |  |
| `context` | keyword | 2024 |  | 2024 |  |
| `machine` | keyword | 258 |  | 258 |  |
| `let` | keyword | 96443 |  | 96392 |  |
| `mut` | keyword | 21536 |  | 21513 |  |
| `in` | keyword | 13002 |  | 12993 |  |
| `match` | keyword | 15984 |  | 15983 |  |
| `fails` | keyword | 15527 |  | 15525 |  |
| `test` | keyword | 525 |  | 525 |  |
| `law` | keyword | 5386 |  | 5383 |  |
| `assert` | keyword | 2957 |  | 2957 |  |
| `extern` | keyword | 10235 |  | 10235 |  |
| `with` | keyword | 1975 |  | 1975 |  |
| `as` | keyword | 33068 |  | 33067 |  |
| `after` | word | 21 | 916 | 21 |  |
| `always` | word | 496 | 9 | 496 |  |
| `c` | word | 33 | 21044 | 33 |  |
| `defects` | word | 194 | 2 | 194 |  |
| `derive` | word | 14 | 0 | 14 |  |
| `die` | word | 37 | 4 | 37 |  |
| `entry` | word | 53 | 695 | 53 |  |
| `escaping` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `exit` | word | 2 | 116 | 2 | for the owner: delete or teach |
| `fail` | word | 736 | 394 | 736 |  |
| `fair` | word | 18 | 32 | 18 |  |
| `given` | word | 0 | 173 | 0 | for the owner: delete or teach |
| `gives` | word | 0 | 37 | 0 | for the owner: delete or teach |
| `implements` | word | 1019 | 0 | 1019 |  |
| `initial` | word | 258 | 102 | 258 |  |
| `keeps` | word | 0 | 37 | 0 | for the owner: delete or teach |
| `leadsto` | word | 9 | 0 | 9 | for the owner: delete or teach |
| `never` | word | 3 | 29 | 3 | for the owner: delete or teach |
| `over` | word | 0 | 223 | 0 | for the owner: delete or teach |
| `own` | word | 2183 | 147 | 2183 |  |
| `path` | word | 12 | 5048 | 12 |  |
| `pin` | word | 0 | 31 | 0 | for the owner: delete or teach |
| `provides` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `pure` | word | 10 | 210 | 10 |  |
| `reaches` | word | 7 | 27 | 7 | for the owner: delete or teach |
| `replace` | word | 16 | 14 | 16 |  |
| `skip` | word | 0 | 108 | 0 | for the owner: delete or teach |
| `sometimes` | word | 487 | 0 | 485 |  |
| `source` | word | 0 | 704 | 0 | for the owner: delete or teach |
| `step` | word | 258 | 847 | 258 |  |
| `strong` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `takes` | word | 0 | 23 | 0 | for the owner: delete or teach |
| `weak` | word | 18 | 0 | 18 |  |
| `when` | word | 0 | 23 | 0 | for the owner: delete or teach |
| `where` | word | 271 | 140 | 271 |  |
| `work` | word | 20 | 8184 | 20 |  |
| `isolated` | planned | 0 |  | 0 | specified, not built |

<!-- surface end -->

## Pillars

P1 observability (G1–G3, `ergo inspect`); P2 Effect guarantees (rows, I1/I2, release); P3 Go spelling; P4 laws; P5 `fails`/`needs`/`context`/`with`; P6 diagnostics/tools; P7 erasure, direct calls.

