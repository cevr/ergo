# ergo-self lint of the whole tree

Why `bin/ergo-self lint ./...` exits 1, measured on 2026-12-24 at e8bbe7119e
from the repository root. `CI=1 bin/ergo lint ./...` (stage 0) exits 0 there.
Counts are of that one run.

check diagnostics: 22
causes: 3
ratchets over their ceiling: 8

"causes" counts the causes of the check diagnostics. The ratchets have their
own table. The run also exits 1 for lint findings of severity error (last
section), so clearing the check diagnostics alone does not make it exit 0.

## Causes of the check diagnostics

1. **FALSE REFUSAL: the typed lint checks a package in one pass (18 findings).**
   `ergo check` checks a package that holds a call derive, or a Hashing
   provider without a written NormalForm, a second time with the declarations
   the first pass derives (compiler/check/modcheck/check.ergo, `callsAt` and
   `normalAt`). `loadLintWorkspace` (compiler/cmd/ergo/lint_cmd.ergo) calls
   `load.LoadAll` once, so the derived names are missing. Its guard for
   unexpanded derives does not cover these: `HasInlineDerive` skips a derive
   with type parameters (`type Calls[S] derive Calls(Of[S]())`), and the guard
   drops only S104 and S110. Measured: `lint` of each of the two packages alone
   gives none of these findings, and `lint --lint-config ergo.lint.json`, which
   turns the typed rules on, gives all of them. The one-pass reading is from the
   source; no fix was tried. Row: none.
   Behind it, `bin/ergo-self check ./file` in examples/kvstore gives another
   false refusal, log.ergo:171:51 S108 "cannot index func() Calls__kv_Store",
   which this run does not show. Row: CHECK-SELF-HOSTED-ACCEPTS-A-DRAW-CALL-OF-A-CALL-DERIVE-INSIDE-A-FUNCTION-LITERAL-AS-STAGE-0.
2. **FALSE REFUSAL: an own type parameter's value handed to a function value
   (1 finding).** `bin/ergo-self check ./serve` in modules/atlas gives it too.
   Row: CHECK-SELF-HOSTED-ADMITS-AN-OWN-TYPE-PARAMETERS-VALUE-HANDED-ON-ON-EVERY-PATH-AS-STAGE-0
   (fixed on its branch at 858e42e544, not in this tree).
3. **Four programs in one folder that is no package (3 findings).** Each file of
   conformance/agree is a program with its own `Main`, and each checks clean
   alone under both compilers. No ergo.mod is above the folder: stage 0's
   `./...` does not visit it, and ergo-self's reads it as one package. Named
   directly, the folder gives the same three S108 under both, so the diagnostic
   is right and the visit is the difference. Row: none.

## Each finding

False refusals first. "stage 0" is what `bin/ergo` says at that place.

| place | code | ergo-self says | stage 0 | cause | row |
| --- | --- | --- | --- | --- | --- |
| examples/triage/entry/host.ergo:13:29 | S106 | HostCase does not implement maps.Hashing[string]: HostCase has no method NormalForm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:100:7 | S110 | the binding Calls__kv_Store__Get is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:102:7 | S108 | this case is already covered by the earlier case `Calls__kv_Store__Get` (unreachable) | accepts | 1 | none |
| examples/kvstore/file/log.ergo:104:7 | S108 | this case is already covered by the earlier case `Calls__kv_Store__Get` (unreachable) | accepts | 1 | none |
| examples/kvstore/file/log.ergo:106:7 | S108 | this case is already covered by the earlier case `Calls__kv_Store__Get` (unreachable) | accepts | 1 | none |
| examples/kvstore/file/log.ergo:108:7 | S108 | this case is already covered by the earlier case `Calls__kv_Store__Get` (unreachable) | accepts | 1 | none |
| examples/kvstore/file/log.ergo:147:8 | S110 | the binding Returns__kv_Store__Get is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:147:37 | S110 | the binding Returns__kv_Store__Get is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:149:8 | S110 | the binding Returns__kv_Store__Put is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:149:37 | S110 | the binding Returns__kv_Store__Put is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:151:8 | S110 | the binding Returns__kv_Store__Delete is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:151:40 | S110 | the binding Returns__kv_Store__Delete is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:153:8 | S110 | the binding Returns__kv_Store__Keys is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:153:38 | S110 | the binding Returns__kv_Store__Keys is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:155:8 | S110 | the binding Returns__kv_Store__Compact is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:155:41 | S110 | the binding Returns__kv_Store__Compact is read nowhere in its arm | accepts | 1 | none |
| examples/kvstore/file/log.ergo:171:51 | S104 | unknown name DrawCall | accepts | 1 | none |
| examples/kvstore/file/log.ergo:172:66 | S104 | unknown name ApplyCall | accepts | 1 | none |
| modules/atlas/serve/daemon_tree.ergo:41:2 | S108 | held is dropped at the end of its scope, and a generic body does not release a value of its type parameter yet (#197 Gap 42), and H is marked own, so its value has one owner as a resource's has | accepts | 2 | CHECK-SELF-HOSTED-ADMITS-AN-OWN-TYPE-PARAMETERS-VALUE-HANDED-ON-ON-EVERY-PATH-AS-STAGE-0 |
| conformance/agree/lent_head.ergo:8:6 | S108 | Main is already declared in this package | not visited; the same S108 when the folder is named | 3 | none |
| conformance/agree/lent_pass.ergo:12:6 | S108 | Main is already declared in this package | not visited; the same S108 when the folder is named | 3 | none |
| conformance/agree/lent_tail.ergo:8:6 | S108 | Main is already declared in this package | not visited; the same S108 when the folder is named | 3 | none |

## Ratchets

Over their ceiling. For a rule whose ratchet names sites, a site is a file, a
package or a declaration, and the run fails on any site the file does not name.

| rule | sites | ceiling | sites not named | row |
| --- | --- | --- | --- | --- |
| one-field-key | 20106 | 16637 | counts only | none open; LINT-ONE-FIELD-KEY-HOLDS-ITS-CEILING was dropped on 2026-12-18 for one whole-tree `ergo fix` |
| compact-catch | 3772 | 2941 | counts only | none |
| redundant-type-args | 1011 | 911 | counts only | none open; LINT-REDUNDANT-TYPE-ARGS-HOLDS-ITS-CEILING is in the tree and the count rose again |
| bare-call-on-type | 2337 | 2170 | 262 | none |
| orphan-package | 106 | 85 | 29 | none open; LINT-ORPHAN-PACKAGE-HOLDS-ITS-CEILING is in the tree |
| with-at-entry | 115 | 110 | 15 | none open; LINT-CEILINGS-WITH-AT-ENTRY-AND-DOMAIN-IMPORTS-HOLD is in the tree |
| concept-file-names | 6 | 4 | 2: compiler/check/expr/literal_types.ergo, compiler/nativert/prebuilt_darwin_arm64_live.ergo | none |
| law-names-test-decl | 1 | 0 | 1: compiler/cmd/ergo/test_cmd.ergo | none |

The first three are the "three ratchets" of the request that asked for this
table: only they print "rose above". The other five print "has unratcheted
sites outside".

Under their ceiling, and still failing the run by a site not named:

| rule | sites | ceiling | sites not named | row |
| --- | --- | --- | --- | --- |
| law-ignores-parameter | 11 | 20 | 11 | MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS (open) for 5; none for the other 6 |
| foreign-outside-adapter | 3 | 7 | 3: modules/atlas/kernel/luauvm/luauvm.ergo, modules/sqlite/sqlite/files.ergo, modules/sqlite/sqlite/sqlite.ergo | none |

At least 5 of the 11 law-ignores-parameter sites are named in the ratchet by
another key: the run says cmd/ergo/cases_cmd.ergo (from the module's folder),
the file says compiler/cmd/ergo/cases_cmd.ergo (from the root). Those five are
a key mismatch and no new site, and they are the five files of
MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS.
The other six are check/expr/pkg.ergo, check/types/elide.ergo, files/files.ergo,
memory/memory.ergo, nb2/fromcheck/types.ergo and nb2/laws/paramwhere.ergo. Why the key lacks its module's folder is not
measured.

## Lint findings of severity error

| rule | findings | row |
| --- | --- | --- |
| law-ignores-parameter (L191) | 14 | MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS (open) for 5 of the 11 files; none for the other 6 |
| worthless-test (L182): compiler/nativert/prebuilt_test.ergo:124, compiler/nb2/judgecmd/run.ergo:25, compiler/source/source.ergo:61 | 3 | none |
| law-names-test-decl (L183) | 1 | none |

"none" is a search by file, code and rule name in the run's unit folders and
its owed list on 2026-12-24, not a proof that no row exists.
