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

Counted by `scripts/surface` (`go run ./scripts/surface -check docs/spec/README.md`).

<!-- surface: go run ./scripts/surface -write docs/spec/README.md -->

| Measure | Count | Members |
| --- | --- | --- |
| Keywords | 26 | `break`, `case`, `continue`, `else`, `for`, `func`, `if`, `import`, `return`, `type`, `try`, `catch`, `needs`, `context`, `machine`, `let`, `mut`, `in`, `match`, `fails`, `test`, `law`, `assert`, `extern`, `with`, `as` |
| Reserved Go keywords | 15 | `chan`, `const`, `default`, `defer`, `fallthrough`, `go`, `goto`, `interface`, `map`, `package`, `range`, `select`, `struct`, `switch`, `var` |
| Contextual words (the parser reads them by spelling) | 28 | `after`, `always`, `derive`, `die`, `entry`, `escaping`, `exit`, `fail`, `fair`, `implements`, `initial`, `leadsto`, `never`, `own`, `path`, `provides`, `pure`, `reaches`, `replace`, `skip`, `sometimes`, `step`, `strong`, `takes`, `weak`, `when`, `where`, `work` |
| Planned words (specified, not built) | 4 | `given`, `gives`, `isolated`, `keeps` |
| Productions (grammar.md) | 89 |  |
| Signature clause kinds | 4 | `fact`, `fails`, `given`, `needs` |
| Diagnostic rule bullets (diagnostics.md) | 112 |  |
| Spec words (docs/spec) | 261665 |  |

Uses count tokens, so neither a comment nor a string, in the 2521 `.ergo` files under `examples/`, `std/` and `modules/` (testdata left out; 0 that do not parse are not counted). A contextual word the syntax tree keeps as a name counts under Names, not as a use. A built form under 10 uses at two counts in a row is for the owner: delete or teach.

| Form | Kind | Uses | Names | Previous | Note |
| --- | --- | --- | --- | --- | --- |
| `break` | keyword | 454 |  | 434 |  |
| `case` | keyword | 65202 |  | 64107 |  |
| `continue` | keyword | 1224 |  | 1202 |  |
| `else` | keyword | 8383 |  | 8146 |  |
| `for` | keyword | 12739 |  | 12365 |  |
| `func` | keyword | 38862 |  | 38080 |  |
| `if` | keyword | 30217 |  | 29304 |  |
| `import` | keyword | 10983 |  | 10861 |  |
| `return` | keyword | 36708 |  | 35915 |  |
| `type` | keyword | 10500 |  | 10377 |  |
| `try` | keyword | 21116 |  | 20814 |  |
| `catch` | keyword | 10699 |  | 10421 |  |
| `needs` | keyword | 9145 |  | 9021 |  |
| `context` | keyword | 1691 |  | 1607 |  |
| `machine` | keyword | 241 |  | 234 |  |
| `let` | keyword | 75925 |  | 74090 |  |
| `mut` | keyword | 17285 |  | 16824 |  |
| `in` | keyword | 10857 |  | 10521 |  |
| `match` | keyword | 13062 |  | 12822 |  |
| `fails` | keyword | 12479 |  | 12303 |  |
| `test` | keyword | 893 |  | 801 |  |
| `law` | keyword | 4365 |  | 4238 |  |
| `assert` | keyword | 3478 |  | 3292 |  |
| `extern` | keyword | 10171 |  | 10153 |  |
| `with` | keyword | 1719 |  | 1637 |  |
| `as` | keyword | 27494 |  | 27095 |  |
| `after` | word | 21 | 766 | 21 |  |
| `always` | word | 472 | 9 | 446 |  |
| `derive` | word | 13 | 0 | 13 |  |
| `die` | word | 27 | 2 | 26 |  |
| `entry` | word | 50 | 641 | 50 |  |
| `escaping` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `exit` | word | 2 | 97 | 2 | for the owner: delete or teach |
| `fail` | word | 213 | 335 | 162 |  |
| `fair` | word | 9 | 2 | 9 | for the owner: delete or teach |
| `implements` | word | 780 | 0 | 768 |  |
| `initial` | word | 241 | 100 | 234 |  |
| `leadsto` | word | 8 | 0 | 8 | for the owner: delete or teach |
| `never` | word | 3 | 29 | 3 | for the owner: delete or teach |
| `own` | word | 1786 | 89 | 1774 |  |
| `path` | word | 12 | 3655 | 12 |  |
| `provides` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `pure` | word | 8 | 6 | 8 | for the owner: delete or teach |
| `reaches` | word | 7 | 25 | 7 | for the owner: delete or teach |
| `replace` | word | 6 | 11 | 6 | for the owner: delete or teach |
| `skip` | word | 0 | 56 | 0 | for the owner: delete or teach |
| `sometimes` | word | 439 | 0 | 418 |  |
| `step` | word | 241 | 710 | 234 |  |
| `strong` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `takes` | word | 0 | 13 | 0 | for the owner: delete or teach |
| `weak` | word | 9 | 0 | 9 | for the owner: delete or teach |
| `when` | word | 0 | 23 | 0 | for the owner: delete or teach |
| `where` | word | 191 | 124 | 175 |  |
| `work` | word | 20 | 6590 | 20 |  |
| `given` | planned | 0 |  | 0 | specified, not built |
| `gives` | planned | 0 |  | 0 | specified, not built |
| `isolated` | planned | 0 |  | 0 | specified, not built |
| `keeps` | planned | 0 |  | 0 | specified, not built |

<!-- surface end -->

## Pillars

P1 observability (G1–G3, `ergo inspect`); P2 Effect guarantees (rows, I1/I2, release); P3 Go spelling; P4 laws; P5 `fails`/`needs`/`context`/`with`; P6 diagnostics/tools; P7 erasure, direct calls.

