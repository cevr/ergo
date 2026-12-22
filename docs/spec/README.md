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
| Contextual words (the parser reads them by spelling) | 32 | `after`, `always`, `c`, `derive`, `die`, `entry`, `escaping`, `exit`, `fail`, `fair`, `implements`, `initial`, `leadsto`, `never`, `over`, `own`, `path`, `pin`, `provides`, `pure`, `reaches`, `replace`, `skip`, `sometimes`, `source`, `step`, `strong`, `takes`, `weak`, `when`, `where`, `work` |
| Planned words (specified, not built) | 4 | `given`, `gives`, `isolated`, `keeps` |
| Productions (grammar.md) | 92 |  |
| Signature clause kinds | 4 | `fact`, `fails`, `given`, `needs` |
| Diagnostic rule bullets (diagnostics.md) | 113 |  |
| Spec words (docs/spec) | 275062 |  |

Uses count tokens, so neither a comment nor a string, in the 2729 `.ergo` files under `examples/`, `std/` and `modules/` (testdata left out; 0 that do not parse are not counted). A contextual word the syntax tree keeps as a name counts under Names, not as a use. A built form under 10 uses at two counts in a row is for the owner: delete or teach.

| Form | Kind | Uses | Names | Previous | Note |
| --- | --- | --- | --- | --- | --- |
| `break` | keyword | 586 |  | 454 |  |
| `case` | keyword | 72038 |  | 65202 |  |
| `continue` | keyword | 1389 |  | 1224 |  |
| `else` | keyword | 10432 |  | 8383 |  |
| `for` | keyword | 14794 |  | 12739 |  |
| `func` | keyword | 45043 |  | 38862 |  |
| `if` | keyword | 37715 |  | 30217 |  |
| `import` | keyword | 12117 |  | 10983 |  |
| `return` | keyword | 42701 |  | 36708 |  |
| `type` | keyword | 11540 |  | 10500 |  |
| `try` | keyword | 22515 |  | 21116 |  |
| `catch` | keyword | 12839 |  | 10699 |  |
| `needs` | keyword | 9727 |  | 9145 |  |
| `context` | keyword | 1876 |  | 1691 |  |
| `machine` | keyword | 256 |  | 241 |  |
| `let` | keyword | 89548 |  | 75925 |  |
| `mut` | keyword | 20702 |  | 17285 |  |
| `in` | keyword | 12484 |  | 10857 |  |
| `match` | keyword | 14654 |  | 13062 |  |
| `fails` | keyword | 14112 |  | 12479 |  |
| `test` | keyword | 519 |  | 893 |  |
| `law` | keyword | 5129 |  | 4365 |  |
| `assert` | keyword | 2807 |  | 3478 |  |
| `extern` | keyword | 10237 |  | 10171 |  |
| `with` | keyword | 1831 |  | 1719 |  |
| `as` | keyword | 30015 |  | 27494 |  |
| `after` | word | 21 | 888 | 21 |  |
| `always` | word | 492 | 9 | 472 |  |
| `c` | word | 33 | 20119 |  |  |
| `derive` | word | 14 | 0 | 13 |  |
| `die` | word | 35 | 4 | 27 |  |
| `entry` | word | 53 | 690 | 50 |  |
| `escaping` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `exit` | word | 2 | 101 | 2 | for the owner: delete or teach |
| `fail` | word | 727 | 394 | 213 |  |
| `fair` | word | 18 | 32 | 9 |  |
| `implements` | word | 946 | 0 | 780 |  |
| `initial` | word | 256 | 102 | 241 |  |
| `leadsto` | word | 9 | 0 | 8 | for the owner: delete or teach |
| `never` | word | 3 | 29 | 3 | for the owner: delete or teach |
| `over` | word | 0 | 194 |  |  |
| `own` | word | 2119 | 106 | 1786 |  |
| `path` | word | 12 | 4837 | 12 |  |
| `pin` | word | 0 | 31 |  |  |
| `provides` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `pure` | word | 8 | 210 | 8 | for the owner: delete or teach |
| `reaches` | word | 7 | 27 | 7 | for the owner: delete or teach |
| `replace` | word | 6 | 11 | 6 | for the owner: delete or teach |
| `skip` | word | 0 | 103 | 0 | for the owner: delete or teach |
| `sometimes` | word | 467 | 0 | 439 |  |
| `source` | word | 0 | 620 |  |  |
| `step` | word | 256 | 799 | 241 |  |
| `strong` | word | 0 | 0 | 0 | for the owner: delete or teach |
| `takes` | word | 0 | 19 | 0 | for the owner: delete or teach |
| `weak` | word | 18 | 0 | 9 |  |
| `when` | word | 0 | 23 | 0 | for the owner: delete or teach |
| `where` | word | 245 | 131 | 191 |  |
| `work` | word | 20 | 7239 | 20 |  |
| `given` | planned | 0 |  | 0 | specified, not built |
| `gives` | planned | 0 |  | 0 | specified, not built |
| `isolated` | planned | 0 |  | 0 | specified, not built |
| `keeps` | planned | 0 |  | 0 | specified, not built |

<!-- surface end -->

## Pillars

P1 observability (G1–G3, `ergo inspect`); P2 Effect guarantees (rows, I1/I2, release); P3 Go spelling; P4 laws; P5 `fails`/`needs`/`context`/`with`; P6 diagnostics/tools; P7 erasure, direct calls.

