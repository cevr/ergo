# Receipt: every signed overflow the tree's own laws, tests and examples reach

OVERFLOW-EVERY-SIGNED-OVERFLOW-THE-TREES-LAWS-TESTS-AND-EXAMPLES-REACH-IS-A-SITE-WITH-A-CLASS, 2026-12-31, at 74eb457852. A signed `+`, `-` or `*` past its type is to stop the program ([types](../spec/types.md#integer-overflow)); today it wraps. This receipt names each place in the tree's code where one wraps when the tree's laws, tests and examples run. It changes no code.

| what | sites |
| --- | ---: |
| wants a wrap | 318 |
| a bug | 110 |
| a duration | 24 |
| all sums, differences, products and negations | 452 |

One bug shows without a law's extreme draw: `modules/render/path2d/path.ergo:242` squares a distance in 16.16 units, which passes `int` for a curve a few pixels wide, so the curve is taken for flat and drawn as a straight line. Of 20,000 random curves up to 200 pixels wide, 9,960 got the wrong answer when checked against exact arithmetic.

The list is what these runs reached, not a proof that no other site exists: a law draws 100 cases from one seed, and the packages named below did not run or did not finish.

## How the sites were found

The Go route. A scratch edit of the lowering (`internal/stage0/lower`) turned each signed `+`, `-`, `*`, `/`, unary minus, `+=`, `-=` and `*=` whose operands are not constant into a call. The call does the same wrapping operation, and when the true result is outside the type it appends the operator's file, line and column, the type, the operator and the function to the file `ERGO_OVF_RECORD` names. It never stops a run. This route was taken because the edit builds in seconds and runs each module's laws and tests as `bin/ergo test` does. The evaluator would need a rebuilt `bin/ergo-self`, and the native emitter has no position at the jump.

The trial: of the 15 programs in `compiler/nb2/testdata/overflow-programs`, the ten that must stop each recorded their sites (49 in all), and the other five (`ovfconst`, `ovfconv`, `ovfshift`, `ovfunsigned`, `ovfwrapping`) recorded nothing.

The commands, from each module's folder:

- `ERGO_OVF_RECORD=FILE bin/ergo test --fresh --native ./...`; a module that ran out of time was run again one package at a time.
- Compiler packages the edited tool could not build ran with a second build of it, its lowering inliner off.
- Each `workload` script of the benchmarks and examples, each agreement program of `compiler/nb2/testdata` and `compiler/nb2/emit/testdata` through `bin/ergo run`, and `go run ./scripts/examples`.
- The packages that were red under the edit, once more without it.

Each site was read before it was classed. The edit is `overflow-sites.patch` and the recorded lines are `overflow-sites.raw.txt`, both in the unit's folder (`tmp/orchestrate/wf10/units/`, under this receipt's unit name). Apply the patch, build `bin/ergo` and set `ERGO_OVF_RECORD` to run it again.

## What ran and what did not

Passed: laws and tests that passed at least once under the edit, by name.

| top folder | modules | passed | what did not run or finish, and why |
| --- | ---: | ---: | --- |
| std | 1 | 2446 | `std/http`: 65 passed, then its test program ends in a deadlock and exit 2, with and without the edit. Three laws of `journal/file` are red with and without it. One law each of `json`, `strings` and `process` is red only under the edit; in the first two it counts allocations, and the recorder allocates. |
| compiler | 114 | 3450 | Not run: `cmd/ergo` (137 laws and tests; its Go did not build under the edit) and `cmd/execkeeper` (native only, S109). Out of time: `nb2/fuzz` (6 of 33 passed), `nb2/fromcheck` (168 of 242) and `nb2/emit` (174 of 177). Five laws of `nb2/interp` are red: they need the built `execkeeper`. One law of `gen` is red with and without the edit. The diagnostics' own modules under `testdata` are refused, as they should be. Agreement programs: 360 started; 3 use `extern c`, which this route refuses, and 38 end with a non-zero exit, most of them by design. |
| modules | 29 | 2971 | Not run: `modules/atlas/pool` (its Go did not build under the edit; it passes without it). One law of `board` and one of `cells` are red only under the edit: they count steps and allocations. |
| examples | 136 | 1843 | Not run: `examples/draw-gui/script` (its Go did not build under the edit; it passes without it) and the `orchestrate` workload (it names a Go package the tree no longer has). One law of `catalog` is red only under the edit. The other 13 workloads ran. `scripts/examples` ran to its end and was red under the edit, because it also compares the lowered text. |
| conformance | 166 | 69 | 91 modules are refused by the checker, and most exist to be refused. The other 75 ran. |
| benchmarks | 35 | 52 | 117 of 120 workloads ran. The `nbexp` workloads `plain`, `plainint` and `repeatplain` stop part way with a panic. |
| cmd | 12 | 6 | 7 modules are fixtures the checker refuses. The other 5 ran. |
| scripts | 11 | 0 | All 11 were checked; none holds a law or a test. |
| internal | 2 | 16 | `internal/linked/code/ergo` ends in `check failed` after its 16 passed. |
| site | 1 | 17 | One law is red with and without the edit: `NeverNegative`. |

Not measured at all: what the evaluator and the native route reach alone, and laws that only `ergo check` runs.

## The sites

One row a site, not a hit. `neg` is unary minus, which overflows only on the least value ([rule 2](../spec/types.md#integer-overflow)). "Reached by" names one law, test or run and how many more reach the site.

| site | type | operator | class | reached by | why |
| --- | --- | --- | --- | --- | --- |
| compiler/check/expr/call.ergo:6765:21 | int | `neg` | bug | law PackageLetGenericLiteralInfersLikeFunctionLet, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: `m % 8` happens to be 0, so the law still draws a case. |
| compiler/check/expr/match_checks.ergo:3051:43 | int | `+` | wrap | law EmptyBracesAreNoTypeTest, and no other | A drawn number picks a pattern kind modulo 3; any value does. |
| compiler/check/task/ready.ergo:595:65 | int | `+` | wrap | law ReadyGivesEachJobItsInputs, and 3 more | A drawn weight is mixed with the package's index, then reduced to 1..9 by a modulo. |
| compiler/check/types/kinds.ergo:1162:56 | int | `+` | wrap | law VariantsShareTheirUnionsKinds, and no other | A drawn number is mixed with the variant's index to pick a field by a modulo. |
| compiler/check/types/kinds.ergo:1163:23 | int | `neg` | bug | law VariantsShareTheirUnionsKinds, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: `at % 3` is then negative and picks the last arm whatever the draw. |
| compiler/check/types/roles_test.ergo:7:34 | int | `*` | wrap | law ReadRoleResolvesForeignOperationTypes, and no other | The step of a linear congruential generator, reduced modulo 2^31. |
| compiler/cmd/ergo-nb2/main_test.ergo:124:77 | int | `+` | wrap | law FindingLineFormatsLocationCodeAndMessage, and no other | The law wants a column that differs from the drawn line; any other value does. |
| compiler/cmd/ergo-nb2/main_test.ergo:127:71 | int | `+` | wrap | law FindingLineFormatsLocationCodeAndMessage, and no other | The text the law expects for the column line 124 made. |
| compiler/eval/cases.ergo:2592:25 | int64 | `*` | wrap | law GenerateValCallsPackageNew, and no other | The law repeats the sum a generated package function makes of a drawn number, so it expects what the evaluator's own `+` and `*` give, which wraps today. |
| compiler/eval/foldvalue.ergo:263:16 | int | `+` | wrap | law FoldValueFnMaterializesFixedArraysAndNestedRecords, and no other | The law repeats the sum the folded program makes of two drawn numbers, so it expects what the evaluator's own `+` gives, which wraps today. |
| compiler/eval/ops.ergo:351:34 | int64 | `+` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/ops.ergo:351:69 | int64 | `-` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/ops.ergo:351:104 | int64 | `*` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/ops.ergo:364:34 | int8 | `+` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/ops.ergo:364:69 | int8 | `-` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/ops.ergo:364:104 | int8 | `*` | wrap | law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other | The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does. |
| compiler/eval/vm.ergo:1512:13 | int | `+` | wrap | law OneNameMapLoopBindsTheValue, and no other | The law compares two sums of the same drawn values, modulo 2^64. |
| compiler/eval/vm.ergo:1523:18 | int | `+` | wrap | law OneNameMapLoopBindsTheValue, and no other | The law compares two sums of the same drawn values, modulo 2^64. |
| compiler/fix/edits.ergo:324:48 | int | `+` | wrap | law EditsApplyDisjoint, and no other | A drawn number is shifted by one to draw a second span; clampSpan reads its bits as unsigned and reduces them. |
| compiler/format/laws.ergo:419:10 | int | `+` | bug | law Layouter.Lines, and no other | The sum is meant to be a nesting depth and the function exists to refuse a large one; it is added before it is checked, and the wrapped sum is refused only because it is far below -1000. |
| compiler/lint/copystore/copystore.ergo:516:57 | int | `+` | wrap | law SavedFileIsTheEncoding.func3, and 2 more | A drawn number is mixed with a length to pick a subset by parity. |
| compiler/mutants/derive.ergo:1923:21 | int | `neg` | bug | law DeriveIsDeterministic, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the remainder is then -8, still below every draw the program meant. |
| compiler/nb2/backend/score.ergo:2270:21 | int | `neg` | bug | law CauseKeyKeepsAnExternNameWhole, and no other | The code wants a drawn number without its sign as part of a name, but the least int negated stays negative and the name holds a minus sign. |
| compiler/nb2/cmd/nb2/externs.ergo:160:21 | int | `*` | wrap | law NativeExternGapsReportOnlyMissingTargets, and no other | The step of a linear congruential generator, masked to 31 bits. |
| compiler/nb2/emit/externc_test.ergo:564:51 | int | `+` | wrap | law ExternCCallMatchesSysVClassesAmd64, and no other | A drawn seed is moved by the round's index; any value is a seed. |
| compiler/nb2/emit/faultedge_test.ergo:811:24 | int | `neg` | bug | law FaultEdgeHandlesBalanceAndEmit, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the picks by modulo can then be negative. |
| compiler/nb2/emit/func.ergo:273:26 | int | `+` | wrap | law FuncKeyIsByMeaning, and no other | The law wants a code that differs from the drawn one; the wrapped sum differs too. |
| compiler/nb2/emit/iface_clo_rc_test.ergo:273:29 | int | `neg` | bug | law ClosedFailsetIfaceAndClosureRCBalancesAndEmits, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the remainder is then negative or 0, and a negative one is no index. |
| compiler/nb2/emit/seq_test.ergo:1219:17 | int | `*` | wrap | test EmitSeqCapAgreesWithInterpAndRC, and no other | The step of a linear congruential generator, masked to 31 bits. |
| compiler/nb2/emit/testdata/fuint64.ergo:5:37 | int | `+` | wrap | the program itself | An agreement program adds up the bits of converted uint64 values to compare them between routes; any fixed mix does. |
| compiler/nb2/emit/testdata/manyargs.ergo:10:74 | int8 | `-` | wrap | the program itself | An agreement program takes 1 from the least int8 on purpose, to see that each route keeps the narrow width. |
| compiler/nb2/emit/testdata/minint.ergo:7:8 | int | `+` | wrap | the program itself | The agreement program adds its two wrapped quotients into one number to compare. |
| compiler/nb2/emit/testdata/mutargs.ergo:5:12 | int8 | `+` | wrap | the program itself | An agreement program counts an int8 from 120 up 20 times, past 127 on purpose, to see that a borrowed field keeps its width. |
| compiler/nb2/emit/testdata/recursion.ergo:26:16 | int8 | `+` | wrap | the program itself | An agreement program's int8 accumulator, which passes 127 on purpose in 50000 calls. |
| compiler/nb2/fromcheck/blockexit_test.ergo:213:53 | int | `*` | wrap | law BlockEndRunsItsExits, and no other | The seed of a linear congruential generator, masked to 31 bits. |
| compiler/nb2/fromcheck/blockexit_test.ergo:262:8 | int | `*` | wrap | law BlockEndRunsItsExits, and no other | A fingerprint: a list of ids is folded into one number and compared with the number the generated program folds the same way. |
| compiler/nb2/fromcheck/calls.ergo:891:21 | int | `neg` | bug | law DerivedProviderConstructionLowers, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative, so the law draws a value below 0. |
| compiler/nb2/fromcheck/expr.ergo:764:8 | int | `*` | wrap | law realStd.BuiltinCodecAppendPairAgrees, and 2 more | The lowering keeps an unsigned literal above the greatest int as its bits in an int; the checker has already refused a literal past its own type. |
| compiler/nb2/fromcheck/expr.ergo:764:14 | int | `+` | wrap | test NativeDurableMatchesOrBeatsGoFloor, and 1 more | The lowering keeps an unsigned literal above the greatest int as its bits in an int; the checker has already refused a literal past its own type. |
| compiler/nb2/fromcheck/expr.ergo:1032:29 | int | `-` | wrap | test NativeDurableMatchesOrBeatsGoFloor, and no other | The least int is written as a minus sign and a literal one past the greatest int; the literal wrapped at line 764, and the negation must keep the bits. |
| compiler/nb2/fuzz/calls.ergo:652:50 | int | `+` | bug | law TheRowsAndTheRuntimesOwnSumToTheTotal, and no other | The code wants a drawn seed's parity spread as 0 or 1, but the sum passes the type near the largest seed. |
| compiler/nb2/interp/fiber.ergo:1643:40 | int | `+` | wrap | law APushTakenBeforeAStopRunsOn, and no other | A drawn number plus one is a value of the program the law writes; any value does, as long as line 1671 expects the same one. |
| compiler/nb2/interp/fiber.ergo:1671:43 | int | `+` | wrap | law APushTakenBeforeAStopRunsOn, and no other | The law expects the value line 1643 put in the program, a drawn number plus one. |
| compiler/nb2/interp/fibers_test.ergo:205:36 | int | `-` | bug | law TasksOnTheRunQueueInterleaveAsGo, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative, so the law draws a value below its range. |
| compiler/nb2/interp/handle.ergo:224:26 | int | `+` | wrap | law AtomicCellsShareAndSwap, and no other | The interpreter's model of the atomic integer's add, which wraps, as std/atomic's does. |
| compiler/nb2/interp/handle.ergo:527:29 | int | `+` | wrap | law HandleCopiesShareTheCell, and no other | The law repeats the sum and the product the program makes of a drawn number. |
| compiler/nb2/interp/handle.ergo:527:46 | int | `+` | wrap | law HandleCopiesShareTheCell, and no other | The law repeats the sum and the product the program makes of a drawn number. |
| compiler/nb2/interp/handle.ergo:527:49 | int | `*` | wrap | law HandleCopiesShareTheCell, and no other | The law repeats the sum and the product the program makes of a drawn number. |
| compiler/nb2/interp/handle.ergo:546:84 | int | `+` | wrap | law AtomicCellsShareAndSwap, and no other | A drawn number plus one is only a value unlike the stored one; the wrapped sum is unlike it too. |
| compiler/nb2/interp/handle.ergo:556:37 | int | `+` | wrap | law AtomicCellsShareAndSwap, and no other | The law expects what the atomic add of a drawn number and 3 gives, which wraps. |
| compiler/nb2/interp/handle.ergo:556:51 | int | `+` | wrap | law AtomicCellsShareAndSwap, and no other | The law expects what the atomic add of a drawn number and 3 gives, which wraps. |
| compiler/nb2/interp/handle.ergo:842:63 | int | `+` | wrap | law ScriptOpsRecordHoldReleaseRC, and no other | The sum of two drawn numbers is only a value the script records; any value does. |
| compiler/nb2/interp/hostwrite.ergo:121:30 | int | `+` | wrap | law hostwriteProbe.DurableHowsAnswerAsTheRuntime, and no other | A drawn number plus one is only read for its parity, which wrapping keeps. |
| compiler/nb2/interp/interp.ergo:612:22 | int | `*` | wrap | law SetIndexUpdatesInPlaceAndKeepsHoldersIsolated, and no other | A fingerprint: the law folds what it read into one number and compares it with the number the program folds the same way. |
| compiler/nb2/interp/interp.ergo:619:21 | int | `*` | wrap | law SetIndexUpdatesInPlaceAndKeepsHoldersIsolated, and no other | A fingerprint: the law folds what it read into one number and compares it with the number the program folds the same way. |
| compiler/nb2/interp/interp.ergo:638:20 | int | `*` | wrap | law SetIndexUpdatesInPlaceAndKeepsHoldersIsolated, and no other | A fingerprint: the law folds what it read into one number and compares it with the number the program folds the same way. |
| compiler/nb2/interp/interp.ergo:1656:35 | int | `-` | wrap | law EmitScalarAndBranchMatchesInterpOnAmd64Model, and no other | The native middle form's interpreter gives what the program's own unary minus gives, which wraps today; once a program stops, it must detect the overflow and not stop itself. |
| compiler/nb2/interp/interp.ergo:2177:10 | int | `+` | wrap | law BareMemberLawTrailingBlockAndGenericOpsRun, and 4 more | The native middle form's interpreter gives what the program's own `+` gives, which wraps today; once a program stops, it must detect the overflow and not stop itself. |
| compiler/nb2/interp/interp.ergo:2179:10 | int | `-` | wrap | law DurationInterpolatesAsGoString, and 2 more | The native middle form's interpreter gives what the program's own `-` gives, which wraps today; once a program stops, it must detect the overflow and not stop itself. |
| compiler/nb2/interp/interp.ergo:2181:10 | int | `*` | wrap | law BareMemberLawTrailingBlockAndGenericOpsRun, and 7 more | The native middle form's interpreter gives what the program's own `*` gives, which wraps today; once a program stops, it must detect the overflow and not stop itself. |
| compiler/nb2/interp/interp.ergo:2394:73 | int | `+` | wrap | law MapEqualityIsOrderFreeAndValueSensitive, and no other | A drawn value plus one is only a value unlike the stored one; the wrapped sum is unlike it too. |
| compiler/nb2/laws/domain.ergo:1195:25 | int | `-` | wrap | law AMachinesLawIsNamedByItsType, and no other | The shrinker negates a value, wraps it to its type and keeps it only when positive, so the least value drops out by the wrap. |
| compiler/nb2/mir/verify.ergo:66:25 | int | `*` | wrap | law AFunctionReadsBackFromItsRows, and 6 more | The step of a linear congruential generator, masked to 63 bits. |
| compiler/nb2/mir/verify.ergo:66:46 | int | `+` | wrap | law AFunctionReadsBackFromItsRows, and 6 more | The step of a linear congruential generator, masked to 63 bits. |
| compiler/nb2/mir/verify.ergo:72:23 | int | `+` | wrap | law LayoutRefusesSelfHoldingTypes, and 1 more | The seed of a linear congruential generator is a drawn number plus one; any value does. |
| compiler/nb2/opt/inline.ergo:395:4 | int | `*` | wrap | law InlinedProgramsMeanWhatTheyMeant, and no other | The step of a linear congruential generator, masked to 63 bits. |
| compiler/nb2/opt/inline.ergo:395:25 | int | `+` | wrap | law InlinedProgramsMeanWhatTheyMeant, and no other | The step of a linear congruential generator, masked to 63 bits. |
| compiler/nb2/rc/capacity.ergo:51:12 | int | `*` | wrap | law CapacityIsOnePolicy, and no other | The law's model of a hash that the drawn program computes with wrapping steps. |
| compiler/nb2/rc/insert.ergo:829:15 | int | `*` | wrap | law PerceusPreservesValueAndBalancesSeeded, and no other | The step of a linear congruential generator over the whole int. |
| compiler/nb2/rc/insert.ergo:839:9 | int | `-` | bug | law PerceusPreservesValueAndBalancesSeeded, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the seed stays negative, which the next step happens to repair. |
| compiler/nb2/rc/insert.ergo:841:17 | int | `+` | wrap | law PerceusPreservesValueAndBalancesSeeded, and no other | A seed is moved by a constant before the generator starts; any value is a seed. |
| compiler/nb2/testdata/recursionshallow.ergo:32:16 | int8 | `+` | wrap | the program itself | The same int8 accumulator in 20000 calls. |
| compiler/nb2/testdata/seqshare.ergo:20:12 | int | `*` | wrap | the program itself | An agreement program's hash of a list's elements. |
| compiler/objfmt/amd64model/model.ergo:663:73 | int64 | `+` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/objfmt/amd64model/model.ergo:663:138 | int64 | `-` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/objfmt/amd64model/model.ergo:663:203 | int64 | `*` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/objfmt/amd64model/model.ergo:664:71 | int64 | `+` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/objfmt/amd64model/model.ergo:664:143 | int64 | `-` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/objfmt/amd64model/model.ergo:665:75 | int64 | `-` | wrap | law ModelComputesAsErgoDoes, and no other | The law's reference for the machine's add, subtract, multiply and negate, which wrap. |
| compiler/obs/recording.ergo:34:32 | int | `+` | bug | law ProfileSegmentsRoundTrip, and no other | A function's number is an index or -1, never the end of int; only a law's draw takes it there, and the round trip holds because the add and the subtraction both wrap. |
| compiler/obs/recording.ergo:44:45 | int | `+` | bug | law ProfileSegmentsRoundTrip, and no other | A region's parent is an index or -1, never the end of int; only a law's draw takes it there, and the round trip holds because the add and the subtraction both wrap. |
| compiler/obs/recording.ergo:94:67 | int | `-` | bug | law ProfileSegmentsRoundTrip, and no other | The way back from a function's number plus one, which wrapped on the way out. |
| compiler/obs/recording.ergo:105:86 | int | `-` | bug | law ProfileSegmentsRoundTrip, and no other | The way back from a parent's number plus one, which wrapped on the way out. |
| compiler/stage0front/digest.ergo:904:67 | int | `+` | wrap | law DigestReachesTheOverTable, and no other | The law wants a value that differs from d, for every d. |
| compiler/syntax/dump/columns.ergo:111:18 | int | `+` | wrap | law FixLinesRoundTrip, and no other | A drawn seed is mixed with the class, then reduced modulo 9973. |
| compiler/syntax/parse_expr.ergo:142:16 | int | `*` | wrap | law TryParensAndSelectorAgree, and no other | The step of a generator, masked to 31 bits. |
| compiler/syntax/scan.ergo:436:22 | int | `+` | wrap | law SemiMasksAreTheRule, and no other | A drawn number shifts a loop over 0..255, reduced modulo 256; the wrap keeps the residue because 256 divides 2^64. |
| compiler/syntax/scan.ergo:645:31 | int | `+` | wrap | law ClassesAreTheRule, and no other | A drawn number shifts a loop over 0..255, reduced modulo 256; the wrap keeps the residue because 256 divides 2^64. |
| compiler/toolchain/modfetch.ergo:688:49 | int | `+` | wrap | law TamperedZipOrNoteLeavesStoreUnchanged, and no other | The law wants a second seed that differs from the first. |
| examples/calc/eval/eval.ergo:59:11 | int | `neg` | wrap | law Arithmetic, and 1 more | Calc's integers are 64 bits and wrap: its README and the law IntWraps say so. |
| examples/calc/eval/eval.ergo:102:16 | int | `+` | wrap | law Arithmetic, and 4 more | Calc's integers are 64 bits and wrap: its README and the law IntWraps say so. |
| examples/calc/eval/eval.ergo:104:16 | int | `-` | wrap | law Arithmetic, and 3 more | Calc's integers are 64 bits and wrap: its README and the law IntWraps say so. |
| examples/calc/eval/eval.ergo:106:16 | int | `*` | wrap | law Arithmetic, and 3 more | Calc's integers are 64 bits and wrap: its README and the law IntWraps say so. |
| examples/calc/eval/eval.ergo:246:51 | int | `+` | wrap | law Arithmetic, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:249:51 | int | `-` | wrap | law Arithmetic, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:252:51 | int | `*` | wrap | law Arithmetic, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:255:31 | int | `neg` | wrap | law Arithmetic, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:281:63 | int | `+` | wrap | law IntWraps, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:284:63 | int | `-` | wrap | law IntWraps, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:287:63 | int | `*` | wrap | law IntWraps, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:290:31 | int | `neg` | wrap | law IntWraps, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/eval/eval.ergo:349:25 | int | `+` | wrap | law LetShadows, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/opt/fold.ergo:111:15 | int | `neg` | wrap | law Optimizer.KeepsTheType, and 1 more | Folding a negation must give what calc's wrapping evaluator gives. |
| examples/calc/opt/fold.ergo:224:61 | int | `+` | wrap | law FoldsConstants, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/opt/fold.ergo:227:61 | int | `-` | wrap | law FoldsConstants, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/calc/opt/fold.ergo:230:61 | int | `*` | wrap | law FoldsConstants, and no other | A law states what calc's wrapping arithmetic gives. |
| examples/csvreport/report/group.ergo:41:47 | int64 | `*` | bug | law GroupsSumToTotal, and no other | An energy or a count of hours of a meter file; a wrapped total would be a wrong report. A file can hold such a row, not only a law. |
| examples/csvreport/report/group.ergo:45:56 | int | `+` | bug | law GroupsSumToTotal, and no other | An energy or a count of hours of a meter file; a wrapped total would be a wrong report. A file can hold such a row, not only a law. |
| examples/csvreport/report/group.ergo:45:84 | int64 | `+` | bug | law GroupsSumToTotal, and no other | An energy or a count of hours of a meter file; a wrapped total would be a wrong report. A file can hold such a row, not only a law. |
| examples/csvreport/report/group.ergo:60:9 | int | `+` | bug | law TotalIsFold, and no other | The law's own total of the same readings, which must stay the true sum. |
| examples/csvreport/report/group.ergo:61:10 | int64 | `+` | bug | law TotalIsFold, and no other | The law's own total of the same readings, which must stay the true sum. |
| examples/csvreport/report/group.ergo:61:28 | int64 | `*` | bug | law TotalIsFold, and no other | The law's own total of the same readings, which must stay the true sum. |
| examples/csvreport/report/group.ergo:76:9 | int | `+` | bug | law GroupsSumToTotal, and no other | The law's own total of the same readings, which must stay the true sum. |
| examples/csvreport/report/group.ergo:77:10 | int64 | `+` | bug | law GroupsSumToTotal, and no other | The law's own total of the same readings, which must stay the true sum. |
| examples/dash-gui/feed/board.ergo:164:10 | int | `*` | wrap | law AdvanceCountsEveryDrop, and 2 more | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:13 | int | `+` | wrap | law NextFrameKeepsThePolicy, and 1 more | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:20 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:24 | int | `+` | wrap | law NextFrameKeepsThePolicy, and 1 more | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:30 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:33 | int | `+` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/feed/board.ergo:164:35 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/panel/feed.ergo:91:14 | int | `-` | bug | a test of examples/dash-gui; the record names no law | The age of a feed in frames; for a frame far below the last one seen the wrapped difference can read as stale or fresh wrongly. Frames count up from 0, only a law's draw is negative. |
| examples/dash-gui/screen/app.ergo:81:10 | int | `*` | wrap | law App.NotesReachTheOutput, and 2 more | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:13 | int | `+` | wrap | law App.NotesReachTheOutput, and 1 more | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:20 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:24 | int | `+` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:30 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:33 | int | `+` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/screen/app.ergo:81:35 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The seed, source, frame and index are mixed, then reduced by a modulo. |
| examples/dash-gui/synth/synth.ergo:43:20 | int | `+` | wrap | law Sensors.ReadIsRepeatable, and no other | The frame and source are mixed, then reduced modulo 200 to a place on a wave. |
| examples/dash-gui/synth/synth.ergo:43:27 | int | `*` | wrap | law Sensors.ReadIsRepeatable, and no other | The frame and source are mixed, then reduced modulo 200 to a place on a wave. |
| examples/deploys/deploys/deploy.ergo:71:13 | int | `+` | bug | law TotalIsTheSumOfUnits, and no other | A total of memory; the package bounds its units so that a total stays far from the end of int, but the law draws units outside the bounds. |
| examples/deploys/deploys/deploy.ergo:71:25 | int | `*` | bug | law TotalIsTheSumOfUnits, and no other | A total of memory; the package bounds its units so that a total stays far from the end of int, but the law draws units outside the bounds. |
| examples/deploys/deploys/deploy.ergo:78:40 | int | `+` | bug | law TotalIsTheSumOfUnits, and no other | A total of memory; the package bounds its units so that a total stays far from the end of int, but the law draws units outside the bounds. |
| examples/domain-search/search/cache/cache.ergo:176:23 | int | `neg` | bug | law AtMostCapSettled, and 1 more | The code wants the absolute value of a drawn number, but the least int negated stays negative: the kind and the key are then negative remainders. |
| examples/download/domain/faulty_tests.ergo:12:37 | int | `+` | bug | law Downloader.EmptyURLIsRejected, and no other | A count of the reads counts up from 0 and cannot reach the end of int; the law runner draws the counter itself, so it starts at the largest int. |
| examples/draw-gui/canvas/shape.ergo:151:40 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:151:54 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:155:28 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:155:45 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:157:39 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:157:60 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:159:32 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:159:51 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:159:79 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:159:96 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | The law's model of the same shift, which must stay the true sum. |
| examples/draw-gui/canvas/shape.ergo:163:49 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | A coordinate plus a delta; a wrapped one puts the point on the other side of the plane. The tool keeps points inside the world, the law's draw does not. |
| examples/draw-gui/canvas/shape.ergo:163:63 | int | `+` | bug | law ShiftMovesEveryShapeByTheDelta, and no other | A coordinate plus a delta; a wrapped one puts the point on the other side of the plane. The tool keeps points inside the world, the law's draw does not. |
| examples/draw-gui/canvas/tool.ergo:17:55 | int | `*` | bug | law Tool.ShapesStayInWorld, and no other | A screen coordinate times 100; it wraps before `Bound` can hold the point in the world. |
| examples/draw-gui/canvas/tool.ergo:17:84 | int | `*` | bug | law Tool.ShapesStayInWorld, and no other | A screen coordinate times 100; it wraps before `Bound` can hold the point in the world. |
| examples/events/conn/tally.ergo:16:47 | int | `+` | bug | law AddCountsEach, and 1 more | A tally of bytes sent; a wrapped tally is wrong. |
| examples/extract/receipt/receipt.ergo:28:9 | int | `+` | bug | law CheckFindsTheTotal, and no other | The sum of a receipt that a model read; a wrapped sum could equal a wrong total and pass Check. |
| examples/extract/receipt/receipt.ergo:28:18 | int | `*` | bug | law CheckFindsTheTotal, and no other | The sum of a receipt that a model read; a wrapped sum could equal a wrong total and pass Check. |
| examples/extract/receipt/receipt.ergo:52:80 | int | `+` | wrap | law CheckFindsTheTotal, and no other | The law wants a total that differs from the sum, for every offset but 0. |
| examples/extract/receipt/receipt.ergo:53:135 | int | `+` | wrap | law CheckFindsTheTotal, and no other | The law wants a total that differs from the sum, for every offset but 0. |
| examples/forge/light/light.ergo:133:40 | duration | `+` | duration | law PhasesDoNotDrift, and no other | The time a phase began plus its length; a drawn beginning near the greatest duration wraps to a time long past. |
| examples/gent/agent/model.ergo:127:49 | int64 | `*` | duration | law EveryStateShowsItsExit, and 2 more | Milliseconds become nanoseconds by a multiply; past 292 years the wait wraps, and can be negative. |
| examples/logstat/report/summary.ergo:140:9 | int | `+` | bug | law EncodeEscapesHTML, and 2 more | The total of bytes over a log's requests; a wrapped total is a wrong report. |
| examples/logstat/stats/percentile.ergo:130:7 | int | `+` | bug | law EncodeEscapesHTML, and 2 more | The sum under a mean; a wrapped sum gives a mean outside the values. |
| examples/lru/cache/cache.ergo:36:117 | int | `*` | wrap | law MostRecentKept, and no other | A law's sample value, the double of the key; both sides make it alike. |
| examples/lru/cache/cache.ergo:120:21 | int | `*` | wrap | law CapacityBound, and 3 more | A law's sample value, the double of the key; both sides make it alike. |
| examples/lru/cache/model.ergo:23:9 | int | `*` | wrap | law CapacityBound, and 4 more | The step of a linear congruential generator, reduced modulo 2^31. |
| examples/model-paths/probe/ownedreturn/return.ergo:13:20 | int | `+` | bug | law View.StaysOpenBeforeClose, and no other | A count of the closes counts up from 0 and cannot reach the end of int; the law runner draws the counter itself, so it starts at the largest int. |
| examples/model-paths/probe/ownedreturn/return.ergo:21:56 | int | `+` | bug | law View.StaysOpenBeforeClose, and no other | A count of the closes counts up from 0 and cannot reach the end of int; the law runner draws the counter itself, so it starts at the largest int. |
| examples/npm/npm/lock.ergo:143:57 | int | `+` | wrap | law LockIsAFixedPoint, and no other | A drawn seed is moved by one, then reduced modulo 4. |
| examples/npm/npm/semver.ergo:415:22 | int | `+` | wrap | law SemverRangeMatchesModel, and no other | Two drawn numbers are mixed, then reduced modulo 3. |
| examples/pairing/pad/pad.ergo:52:25 | int | `neg` | bug | law EraseUndoesDigit, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the digit becomes -8. |
| examples/pairing/pair/flow.ergo:234:44 | int | `neg` | bug | law CodeOnlyAfterSend, and 2 more | The code wants the absolute value of a drawn number, but the least int negated stays negative: the digit becomes -8. |
| examples/pairing/pair/flow.ergo:246:21 | int | `neg` | bug | law CancelAlwaysEnds, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the picks by modulo are then negative or 0. |
| examples/particles/record/op.ergo:59:36 | int | `+` | wrap | law CallsRecordOldestFirstAndCopiesShareLatestAnswer, and no other | A law's sample answer over every int; the law compares it with the same sum. |
| examples/particles/record/op.ergo:64:22 | int | `+` | wrap | law CallsRecordOldestFirstAndCopiesShareLatestAnswer, and no other | A law's sample answer over every int; the law compares it with the same sum. |
| examples/particles/record/op.ergo:71:32 | int | `+` | wrap | law CallsRecordOldestFirstAndCopiesShareLatestAnswer, and no other | A law's sample answer over every int; the law compares it with the same sum. |
| examples/particles/record/op.ergo:74:31 | int | `+` | wrap | law CallsRecordOldestFirstAndCopiesShareLatestAnswer, and no other | A law's sample answer over every int; the law compares it with the same sum. |
| examples/pipeline/run/run.ergo:131:32 | int | `+` | bug | a test of examples/pipeline; the record names no law | The number of a stage as a person reads it, from an index; only a law's draw is the largest int. |
| examples/regex/engine/engine.ergo:33:34 | int | `+` | wrap | law Engine.AltIsEither, and no other | Two seeds are mixed into a third; any value is a seed. |
| examples/regex/nfa/capture.ergo:188:42 | int | `+` | wrap | law CapturesAgree, and no other | The law wants a second seed that differs from the first. |
| examples/regex/nfa/machine.ergo:129:78 | int | `+` | wrap | law AgreesWithBacktrack, and no other | The law wants a second seed that differs from the first. |
| examples/regex/syntax/sample.ergo:125:30 | int | `*` | wrap | law ParsedIsCanonical, and no other | A drawn seed is mixed with an index or a constant; any value is a seed or is reduced by a modulo. |
| examples/regex/syntax/sample.ergo:127:20 | int | `+` | wrap | law ParsedIsCanonical, and no other | A drawn seed is mixed with an index or a constant; any value is a seed or is reduced by a modulo. |
| examples/regex/syntax/sample.ergo:166:26 | int | `+` | wrap | law AgreesWithBacktrack, and 7 more | A drawn seed is mixed with an index or a constant; any value is a seed or is reduced by a modulo. |
| examples/regex/syntax/witness.ergo:16:37 | int | `+` | wrap | law CapturesAgree, and no other | A drawn seed is moved by a constant before the generator starts; any value is a seed. |
| examples/regex/syntax/witness.ergo:29:26 | int | `+` | wrap | law CapturesAgree, and no other | A drawn seed is moved by a constant before the generator starts; any value is a seed. |
| examples/regex/syntax/witness.ergo:101:37 | int | `+` | wrap | law CapturesAgree, and no other | A drawn seed is moved by a constant before the generator starts; any value is a seed. |
| examples/regex/syntax/witness.ergo:140:26 | int | `+` | wrap | a test of examples/regex; the record names no law | A drawn seed is moved by a constant before the generator starts; any value is a seed. |
| examples/scoped-engine/engine/engine.ergo:16:38 | int | `*` | bug | law Panel.ComputeNeedsAnEngine, and no other | The square a person reads on the panel; a wrapped one is wrong. |
| examples/scoped-engine/engine/panel.ergo:38:22 | int | `+` | bug | law Panel.ComputeNeedsAnEngine, and no other | A count of computes, which starts at 0; only a law's draw is the largest int. |
| examples/scoped-engine/engine/panel.ergo:81:23 | int | `+` | bug | law Panel.ComputeNeedsAnEngine, and no other | The law's own count and square, which must stay the true ones. |
| examples/scoped-engine/engine/panel.ergo:82:92 | int | `*` | bug | law Panel.ComputeNeedsAnEngine, and no other | The law's own count and square, which must stay the true ones. |
| examples/shards/shards/shards.ergo:267:21 | int | `neg` | bug | law SummaryOnlyAfterWritten, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo is then 0 or negative, and a negative one picks the last arm. |
| examples/shards/shards/shards.ergo:282:21 | int | `neg` | bug | law SummaryOnlyAfterWritten, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo is then 0 or negative, and a negative one picks the last arm. |
| examples/shards/shards/targets.ergo:12:21 | int | `neg` | bug | law WriteAlwaysAnswers, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 3 is then -2 and picks the last arm. |
| examples/shards/shards/targets.ergo:140:9 | int | `+` | bug | law SharesCoverExactly, and 1 more | The size of a write's shares; a wrapped sum could equal the size to cover and pass. |
| examples/stack-builder/stack/editor.ergo:37:54 | int | `+` | wrap | law NestedPartsInsideParent, and no other | An index is mixed with a drawn count, then reduced modulo 3. |
| examples/stackvm/vm/verify.ergo:613:55 | int | `+` | wrap | law ExecAgreesWithChecked, and no other | A drawn seed is moved by a constant; any value is a seed. |
| examples/stackvm/vm/verify.ergo:614:41 | int | `+` | wrap | law ExecAgreesWithChecked, and no other | A drawn seed is moved by a constant; any value is a seed. |
| examples/stackvm/vm/verify.ergo:777:55 | int | `+` | wrap | law ExecAgreesWithChecked, and no other | A drawn seed is moved by a constant; any value is a seed. |
| examples/stackvm/vm/verify.ergo:778:32 | int | `+` | wrap | law ExecAgreesWithChecked, and no other | A drawn seed is moved by a constant; any value is a seed. |
| examples/stars-gui/catalog/star.ergo:150:21 | int | `neg` | bug | law FrameMarksTheCursor, and 1 more | The size of a number to print; the least int stays negative, so its text has two minus signs. |
| examples/station-stats/weather/stats.ergo:29:65 | int | `+` | bug | law AddIsMergeOfOne, and 2 more | The sum and the count of a station's readings; a wrapped sum gives a wrong mean. The laws draw whole summaries, readings from a file are small. |
| examples/station-stats/weather/stats.ergo:29:89 | int | `+` | bug | law AddIsMergeOfOne, and 2 more | The sum and the count of a station's readings; a wrapped sum gives a wrong mean. The laws draw whole summaries, readings from a file are small. |
| examples/station-stats/weather/stats.ergo:35:67 | int | `+` | bug | law AddIsMergeOfOne, and no other | The sum and the count of a station's readings; a wrapped sum gives a wrong mean. The laws draw whole summaries, readings from a file are small. |
| examples/station-stats/weather/stats.ergo:35:92 | int | `+` | bug | law AddIsMergeOfOne, and no other | The sum and the count of a station's readings; a wrapped sum gives a wrong mean. The laws draw whole summaries, readings from a file are small. |
| examples/sudoku/board/rules.ergo:122:28 | int | `+` | wrap | law SolvesNeedsGivens, and no other | The law wants a second seed that differs from the first. |
| examples/tidewalk-replay/walk/moves.ergo:71:21 | int | `+` | bug | law BlockedIsRejected, and no other | A position one step east; a wrapped one is on the far west side, and only the board's bounds then refuse it. Only a law's draw stands at the largest int. |
| examples/timetable/timetable/departure.ergo:173:13 | int64 | `-` | wrap | law AWeekIsSevenDays, and 4 more | A law's helper moves any int64 into a range by a modulo; the comment says it covers every n. |
| examples/twig/eval/machine.ergo:152:14 | int | `neg` | wrap | law ArithmeticAgreesWithModel, and no other | The law's model of twig's arithmetic, which wraps on overflow. |
| examples/twig/eval/machine.ergo:161:19 | int | `+` | wrap | law ArithmeticAgreesWithModel, and no other | The law's model of twig's arithmetic, which wraps on overflow. |
| examples/twig/eval/machine.ergo:163:19 | int | `-` | wrap | law ArithmeticAgreesWithModel, and no other | The law's model of twig's arithmetic, which wraps on overflow. |
| examples/twig/eval/machine.ergo:165:19 | int | `*` | wrap | law ArithmeticAgreesWithModel, and no other | The law's model of twig's arithmetic, which wraps on overflow. |
| examples/twig/eval/run.ergo:128:11 | int | `neg` | wrap | law ArithmeticAgreesWithModel, and no other | Twig's ints wrap: the comment on Binary says so. |
| examples/twig/eval/run.ergo:225:15 | int | `+` | wrap | law ArithmeticAgreesWithModel, and no other | Twig's ints wrap: the comment on Binary says so. |
| examples/twig/eval/run.ergo:227:15 | int | `-` | wrap | law ArithmeticAgreesWithModel, and no other | Twig's ints wrap: the comment on Binary says so. |
| examples/twig/eval/run.ergo:229:15 | int | `*` | wrap | law ArithmeticAgreesWithModel, and no other | Twig's ints wrap: the comment on Binary says so. |
| examples/wtcache/settings/settings.ergo:85:39 | int | `+` | bug | law Backing.ReadsTheLastWrite, and no other | A count of the reads counts up from 0 and cannot reach the end of int; the law runner draws the counter itself, so it starts at the largest int. |
| modules/atlas/direct/prefix.ergo:148:21 | int64 | `+` | duration | law Clock.ElapsedIsNowSub, and 2 more | A scripted clock's reading in milliseconds, base + n*step; a drawn step wraps it to a time before the last one, which the next lines hide by repeating the last reading. |
| modules/atlas/direct/prefix.ergo:148:24 | int64 | `*` | duration | law Clock.ElapsedIsNowSub, and 1 more | A scripted clock's reading in milliseconds, base + n*step; a drawn step wraps it to a time before the last one, which the next lines hide by repeating the last reading. |
| modules/atlas/instabox/boxes.ergo:264:33 | int | `-` | bug | law OrgCapHolds, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 4 happens to give 0, so the law still draws a case. |
| modules/atlas/kernel/callhost.ergo:23:34 | int | `+` | bug | law CallHost.EachCallAnsweredOnce, and no other | The law bounds `k` to 0..3, so its sum is small. Under a `context` provider the test runner drops the law's `where` and draws from all of int (`testplan.Context` carries no `Where`). |
| modules/atlas/kernel/callhost.ergo:24:35 | int | `+` | bug | law CallHost.EachCallAnsweredOnce, and no other | The law bounds `k` to 0..3, so its sum is small. Under a `context` provider the test runner drops the law's `where` and draws from all of int (`testplan.Context` carries no `Where`). |
| modules/atlas/kernel/host/engine.ergo:530:26 | int | `+` | wrap | law HostAnswersEachCallOnce, and no other | A drawn pick is mixed with the index, then reduced to 0..count-1. |
| modules/atlas/kernel/host/engine.ergo:858:36 | int | `+` | bug | law CallHost.EachCallAnsweredOnce, and no other | A count of the calls asked cannot reach the end of int; the law runner draws the host's counter itself, so it starts at the largest int. |
| modules/atlas/kernel/worker/frames.ergo:742:57 | int64 | `*` | wrap | law HostFramesRoundTrip, and no other | A seed for the host's generator is derived from a drawn number; any value is a seed. |
| modules/atlas/kernel/worker/frames.ergo:797:96 | int | `+` | wrap | law WorkerFramesRoundTrip, and no other | The law wants a second drawn value that differs from the first. |
| modules/atlas/kernel/worker/frames.ergo:807:17 | int | `+` | bug | law WorkerFramesRoundTrip, and no other | A frame's sequence number is meant to be positive (`pos` is made so on purpose), and the largest int plus one is the least. |
| modules/atlas/kernel/worker/step.ergo:205:36 | int | `+` | wrap | law ACutEndsACellTheHostInterrupted, and no other | A drawn number is mixed with the index to pick a scripted cell. |
| modules/atlas/kernel/worker/step.ergo:220:58 | int | `+` | wrap | law ACutEndsACellTheHostInterrupted, and no other | A drawn number is mixed with the count to pick a scripted cell. |
| modules/atlas/kernel/worker/step.ergo:615:24 | int | `+` | wrap | law AToolNotListedFailsWithItsReason, and no other | A drawn number is mixed with the index to pick an id. |
| modules/atlas/memory/unitrun.ergo:435:21 | int | `*` | wrap | law ARulingOpensOneVerifierRound, and no other | A seed is hashed by a multiply and an add, then reduced to a prime's residues. |
| modules/atlas/providers/direct/client.ergo:1185:40 | int | `neg` | bug | law NoRetryAfterFirstDeltaAcrossAllProviders, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 4 happens to give 0, so the index stays in range. |
| modules/atlas/providers/direct/wire_anthropic.ergo:897:28 | int | `neg` | bug | law AnthropicSSEChunkingInvariantAndFoldAgreement, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the chunk size becomes -7 where 1 to 13 is meant. |
| modules/atlas/refusal/desk.ergo:477:72 | int | `+` | wrap | law FailoverHoldsOnlyItsLogin, and no other | The law wants a second seed that differs from the first. |
| modules/atlas/termstatus/end.ergo:128:26 | int | `+` | wrap | law EveryStateIsShown, and no other | A seed is mixed with the index to pick a unit by a modulo. |
| modules/atlas/turn/limit.ergo:349:81 | int64 | `+` | wrap | law LimitKeyIncludesThreadKindAndReset, and no other | The law wants a second reset time that differs from the first; it reads no order between them. |
| modules/atlas/unitrun/brief.ergo:215:20 | int | `+` | wrap | law ARefusedUnitNameSaysWhy, and no other | A seed is mixed with the index to pick a letter by a modulo. |
| modules/atlas/unitrun/brief.ergo:221:20 | int | `+` | wrap | law ARefusedUnitNameSaysWhy, and no other | A seed is mixed with the index to pick a letter by a modulo. |
| modules/atlas/unitrun/workspace.ergo:111:20 | int | `+` | wrap | law LaneNameIsAUnitNameAWorkspaceTakes, and no other | A seed is mixed with the index to pick a letter by a modulo. |
| modules/board/board/task_laws.ergo:88:11 | int | `-` | bug | law PrerequisiteGraphMatchesReference, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the first modulo by 3 is then negative; the generator's next step masks it. |
| modules/board/board/task_laws.ergo:108:13 | int | `*` | wrap | law PrerequisiteGraphMatchesReference, and no other | The step of a generator, masked to 31 bits. |
| modules/board/sqlite/store_test.ergo:57:26 | int | `neg` | bug | law SqliteSuite.TestSqliteAgreesWithMemory, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 9 is then -8 and picks the last arm. |
| modules/board/surfaces/surfaces.ergo:161:21 | int | `neg` | bug | law SurfacesAgree, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 6 is then -2 and picks the last arm. |
| modules/cells/host/host.ergo:4413:57 | int | `+` | wrap | law HostFrameIsTheWholeDiff, and no other | A drawn seed is moved by a constant; any value is a seed. |
| modules/domain/sourced_laws.ergo:19:37 | int | `+` | wrap | law KeepKeepsTheTimer, and no other | A law's sample machine folds drawn notes into an int state; any total step does. |
| modules/fluid/motion/motion.ergo:137:35 | int | `+` | wrap | law NoTickWhenSettled, and no other | Drawn numbers are mixed to make a clip, whose fields reduce them by a modulo. |
| modules/fluid/motion/motion.ergo:137:40 | int | `+` | wrap | law NoTickWhenSettled, and no other | Drawn numbers are mixed to make a clip, whose fields reduce them by a modulo. |
| modules/fluid/motion/motion.ergo:137:99 | int | `+` | wrap | law NoTickWhenSettled, and no other | Drawn numbers are mixed to make a clip, whose fields reduce them by a modulo. |
| modules/fluid/motion/track.ergo:41:50 | duration | `-` | duration | law StageSettleIsIdempotentMono_i1364185560, and 1 more | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:98:24 | duration | `+` | duration | law StageShowIsStableMono_i1364185560, and no other | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:100:23 | duration | `+` | duration | law StageShowIsStableMono_i1364185560, and no other | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:100:43 | duration | `+` | duration | law StageShowIsStableMono_i1364185560, and no other | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:107:24 | duration | `+` | duration | law StageSettleIsIdempotentMono_i1364185560, and 1 more | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:107:62 | int64 | `*` | duration | law StageSettleIsIdempotentMono_i1364185560, and 1 more | A time on a spring's track, moved by a step, or the span between two such times; a drawn track begins near an end of duration. |
| modules/fluid/motion/track.ergo:127:62 | int | `*` | wrap | law TracesAreSmooth, and no other | A drawn number is mixed with an index, then reduced modulo 1001. |
| modules/fluid/part/gen.ergo:11:74 | int | `+` | wrap | law AccessOfGuiIsAccessOfPart, and 1 more | The next number of a law's generator, mixed with its place and reduced by a modulo. |
| modules/git/source/source.ergo:255:40 | int | `+` | wrap | law Source.SetIsCompareAndSet, and no other | A drawn pick is moved by one, then reduced to an index by FloorMod. |
| modules/git/wire/types.ergo:202:29 | int | `neg` | bug | law WireCodec.OversizedPacketRefused, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 32 happens to give 0. |
| modules/orchestrate/orchestrate/decide.ergo:1375:25 | int | `neg` | bug | law LaneHeldAtMostOneLive, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the picks by modulo are then 0 or negative, and a negative one names a unit or an actor no other step names. |
| modules/orchestrate/orchestrate/decide.ergo:1450:25 | int | `neg` | bug | law NoMutationByNonOwner, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the picks by modulo are then 0 or negative, and a negative one names a unit or an actor no other step names. |
| modules/render/deferq/deferq.ergo:156:24 | int | `*` | wrap | law UrgentFirst, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:159:30 | int | `*` | wrap | law UrgentFirst, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:160:27 | int | `*` | wrap | law UrgentFirst, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:163:58 | int | `*` | wrap | law UrgentFirst, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:202:24 | int | `*` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:202:26 | int | `+` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:205:50 | int | `*` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:205:53 | int | `+` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:206:38 | int | `*` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:206:41 | int | `+` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:211:24 | int | `*` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/deferq/deferq.ergo:212:28 | int | `*` | wrap | law DeferredNeverStarves, and no other | A drawn seed is mixed with constants and an index, then reduced by a modulo. |
| modules/render/mesh3d/sample.ergo:151:37 | int | `*` | wrap | law BilinearMatchesNearestAtTexelCenters, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:152:37 | int | `*` | wrap | law BilinearMatchesNearestAtTexelCenters, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:164:42 | int | `+` | wrap | law ConstantTextureIsFilterAndUvInvariant, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:164:60 | int | `+` | wrap | law ConstantTextureIsFilterAndUvInvariant, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:164:78 | int | `+` | wrap | law ConstantTextureIsFilterAndUvInvariant, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:206:20 | int | `+` | wrap | law LambertMonotoneInCosineAndBounded, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/sample.ergo:207:22 | int | `+` | wrap | law LambertMonotoneInCosineAndBounded, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:198:49 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:198:67 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:198:85 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:203:33 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:203:53 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:204:23 | int | `*` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:204:53 | int | `*` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:211:154 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/mesh3d/scene3d.ergo:211:195 | int | `+` | wrap | law MeshRoundTrip, and no other | Drawn numbers are mixed, then reduced to a channel or a small range by a modulo. |
| modules/render/path2d/path.ergo:242:7 | int | `*` | bug | law PathRasterizer.TilesEqualWhole, and no other | The squared distance of a curve's control point, in 16.16 units: it passes int for a curve a few pixels wide, not only for a law's extreme draw. The curve of `samplePath`, 12 pixels wide, is then taken for flat and drawn as one straight line. |
| modules/render/path2d/path.ergo:242:32 | int | `*` | bug | law PathRasterizer.TilesEqualWhole, and no other | The squared distance of a curve's control point, in 16.16 units: it passes int for a curve a few pixels wide, not only for a law's extreme draw. The curve of `samplePath`, 12 pixels wide, is then taken for flat and drawn as one straight line. |
| modules/render/raster/raster.ergo:77:62 | int | `-` | bug | law Renderer.PureDeterministic, and no other | The width or height of a rectangle after it is cut to the frame; for one that lies far outside, the cut leaves sides in the wrong order and the wrapped difference is positive, a wide rectangle where none is meant. |
| modules/render/raster/raster.ergo:77:82 | int | `-` | bug | law Renderer.PureDeterministic, and no other | The width or height of a rectangle after it is cut to the frame; for one that lies far outside, the cut leaves sides in the wrong order and the wrapped difference is positive, a wide rectangle where none is meant. |
| modules/render/raster/raster.ergo:80:62 | int | `-` | bug | law Renderer.PureDeterministic, and no other | The width or height of a rectangle after it is cut to the frame; for one that lies far outside, the cut leaves sides in the wrong order and the wrapped difference is positive, a wide rectangle where none is meant. |
| modules/render/raster/raster.ergo:80:82 | int | `-` | bug | law Renderer.PureDeterministic, and no other | The width or height of a rectangle after it is cut to the frame; for one that lies far outside, the cut leaves sides in the wrong order and the wrapped difference is positive, a wide rectangle where none is meant. |
| modules/render/rig/machine.ergo:88:30 | int | `*` | wrap | law Animator.FrameOrderIndependent, and no other | Two drawn numbers are mixed, then reduced to a frame or a value by a modulo. |
| modules/render/rig/machine.ergo:88:32 | int | `+` | wrap | law Animator.FrameOrderIndependent, and no other | Two drawn numbers are mixed, then reduced to a frame or a value by a modulo. |
| modules/render/rig/machine.ergo:550:27 | int | `+` | wrap | law ClipColorTrackIsRefused, and no other | Two drawn numbers are mixed, then reduced to a frame or a value by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:608:29 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:614:30 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:614:35 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:621:29 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:621:36 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:621:43 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:622:37 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:622:39 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:622:41 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:623:27 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:623:31 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:647:25 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/sqlmap/sqlmap/file.ergo:658:25 | int | `+` | wrap | law MigrationsAreTheCompanions, and no other | A drawn seed is mixed with indexes, then reduced by a modulo. |
| modules/stm/stmcore/tx.ergo:325:22 | int | `+` | wrap | law FailureUndoes, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:329:14 | int | `+` | wrap | law FailureUndoes, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:333:33 | int | `+` | wrap | law FailureUndoes, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:446:22 | int | `+` | wrap | law OrElseUndoesFirst, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:452:16 | int | `+` | wrap | law OrElseUndoesFirst, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:466:16 | int | `+` | wrap | law OrElseUndoesFirst, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:466:50 | int | `+` | wrap | law OrElseUndoesFirst, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/stm/stmcore/tx.ergo:485:17 | int | `+` | wrap | law OrElseRetriesWhenBothDo, and no other | A law's sample value over every int, to be stored; the law compares it with the same sum. |
| modules/work/classes/classes.ergo:292:39 | int | `-` | bug | law JsonCarriesAReorder, and 8 more | The code wants the absolute value of a drawn number, but the least int negated stays negative: the key is then -2, outside the few keys 0 to 5 that are meant. |
| modules/work/classes/text.ergo:726:11 | int | `+` | bug | law MergeTextWorkIsBounded, and no other | The number of longest pairings of two texts, which grows as a power of their length. MergeTextIsTheTable asks whether it is 1, which a wrapped count could be by chance; MergeTextWorkIsBounded, which reaches the site, drops the count. |
| modules/work/classes/text.ergo:729:11 | int | `+` | bug | law MergeTextWorkIsBounded, and no other | The number of longest pairings of two texts, which grows as a power of their length. MergeTextIsTheTable asks whether it is 1, which a wrapped count could be by chance; MergeTextWorkIsBounded, which reaches the site, drops the count. |
| modules/work/classes/text.ergo:732:11 | int | `-` | bug | law MergeTextWorkIsBounded, and no other | The number of longest pairings of two texts, which grows as a power of their length. MergeTextIsTheTable asks whether it is 1, which a wrapped count could be by chance; MergeTextWorkIsBounded, which reaches the site, drops the count. |
| modules/work/journal/laws.ergo:202:29 | int | `+` | wrap | law ReplayCopiesEachRecordAtMostTwice, and 1 more | A drawn number is mixed to pick a state or to fill a time that the law only carries through. |
| modules/work/journal/laws.ergo:203:22 | int64 | `*` | wrap | law ReplayCopiesEachRecordAtMostTwice, and 1 more | A drawn number is mixed to pick a state or to fill a time that the law only carries through. |
| modules/work/memory/hooks.ergo:195:37 | int | `neg` | bug | law HooksRunInOrder, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of hooks is then negative. |
| modules/work/memory/language.ergo:949:69 | int | `+` | wrap | law TreeMergeStartsThePluginTwice, and no other | The law wants values that differ from file to file, for every drawn value. |
| modules/work/memory/protocol.ergo:411:31 | int | `*` | wrap | law SchedulesKeepTheInvariants, and no other | Eight seeds are derived from one; any value is a seed. |
| std/actor/actor.ergo:357:31 | int | `+` | wrap | law CanIsTheStep, and 2 more | A law's sample machine folds drawn signals into an int state; both sides fold alike, and any total step does. |
| std/actor/actor.ergo:429:30 | int | `+` | wrap | law SinkGetsEachOutput, and no other | A law's sample machine folds drawn signals into an int state; both sides fold alike, and any total step does. |
| std/actor/actor.ergo:484:49 | int | `+` | wrap | a test of std/actor; the record names no law | A law's sample machine adds a drawn number to its state; the actor and the fold must agree on any total step. |
| std/actor/actor.ergo:554:27 | int | `+` | wrap | law ActorStageAgreesWithFold, and no other | The reference fold of the staged machine; it must give what stagedStep gives for every draw. |
| std/atomic/atomic.ergo:24:36 | int64 | `+` | wrap | law Int64.StoresAndAdds, and no other | The law wants an old value that is not the one stored, for every b. |
| std/atomic/atomic.ergo:25:11 | int64 | `+` | wrap | law Int64.StoresAndAdds, and no other | The law states what an atomic `Add` gives, and rule 1 says an atomic `Add` wraps. |
| std/base64/base64.ergo:281:9 | int | `*` | wrap | law DecodeAgreesWithGo, and 1 more | The step of a generator, masked to 31 bits. |
| std/base64/base64.ergo:297:9 | int | `*` | wrap | law DecodeAgreesWithGo, and no other | The step of a generator, masked to 31 bits. |
| std/bench/referee.ergo:115:27 | int | `neg` | bug | law Meter.ReadsEverySeries, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the least int gives the count -3, so the law measures no series. |
| std/cache/cache.ergo:552:8 | int64 | `*` | wrap | law ModelAgrees, and no other | The step of a 64-bit linear congruential generator, whose modulus is 2^64. |
| std/cache/cache.ergo:552:29 | int64 | `+` | wrap | law ModelAgrees, and no other | The step of a 64-bit linear congruential generator, whose modulus is 2^64. |
| std/civil/date.ergo:224:13 | int64 | `-` | wrap | law AddDaysInverts, and 16 more | A law's helper moves any int64 into a range by a modulo; the comment says it covers every n. |
| std/civil/relative.ergo:282:40 | int64 | `+` | wrap | law DistanceMirrors, and no other | Two drawn numbers are mixed, then moved into the range of a time by a modulo. |
| std/civil/relative.ergo:292:19 | int64 | `+` | wrap | law DistanceDatesCountsDates, and no other | Two drawn numbers are mixed, then moved into the range of a date by a modulo. |
| std/cmp/cmp.ergo:64:94 | int | `+` | wrap | law MaxMinSplit, and no other | The law compares the sum of the larger and the smaller with a+b, both modulo 2^64. |
| std/cmp/cmp.ergo:64:109 | int | `+` | wrap | law MaxMinSplit, and no other | The law compares the sum of the larger and the smaller with a+b, both modulo 2^64. |
| std/code/generate.ergo:106:19 | int | `*` | wrap | law AffectedLawsMatchGraphReach, and 22 more | A hash of a seed and a salt, reduced by a modulo; the comment calls it a hash. |
| std/code/generate.ergo:106:28 | int | `+` | wrap | law ApiDiffBreaksOnANewTake, and 8 more | A hash of a seed and a salt, reduced by a modulo; the comment calls it a hash. |
| std/code/generate.ergo:106:40 | int | `+` | wrap | law AppliedIsPlanned, and 5 more | A hash of a seed and a salt, reduced by a modulo; the comment calls it a hash. |
| std/collections/collections.ergo:81:41 | int | `+` | wrap | law SliceThenAssociates, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:82:38 | int | `*` | wrap | law SliceThenAssociates, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:92:41 | int | `+` | wrap | law SliceThenIsFold, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:181:30 | int | `*` | wrap | law SeqMapFuses, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:182:30 | int | `-` | wrap | law SeqMapFuses, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:188:54 | int | `+` | wrap | law SeqThenAssociates, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:189:51 | int | `*` | wrap | law SeqThenAssociates, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:195:30 | int | `+` | wrap | law SeqFoldOfMap, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:196:40 | int | `*` | wrap | law SeqFoldOfMap, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:196:43 | int | `+` | wrap | law SeqFoldOfMap, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/collections/collections.ergo:229:73 | int | `+` | wrap | law SeqThenStops, and no other | A law's sample function over every int; both sides of the law apply it, and any total function does. |
| std/datafile/json5.ergo:262:24 | int | `neg` | bug | law JSONCMapsAsTheJSONOfItsValue, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a negative pick places the comment by a negative remainder. |
| std/exec/exec.ergo:930:47 | int | `+` | wrap | law ScriptReplaysRecorded, and no other | The law wants a second status that differs from the first, for every status. |
| std/exec/exec.ergo:939:79 | int | `+` | wrap | law ScriptReplaysRecorded, and no other | The law compares with the second status it stored, computed the same way. |
| std/json/json5.ergo:860:27 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/json5.ergo:862:27 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/json5.ergo:878:49 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/json5.ergo:891:34 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/json5.ergo:892:25 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/json5.ergo:1111:56 | int | `+` | wrap | law JSON5PrintedFormsReadBack, and no other | A drawn seed is mixed with a position to pick a spelling by a modulo. |
| std/json/jsonc.ergo:331:12 | int | `+` | wrap | law JSONCIgnoresCommentsAndTrailingCommas, and no other | A drawn seed is mixed with a token count to pick a comment or a comma by a modulo. |
| std/json/jsonc.ergo:353:18 | int | `+` | wrap | law JSONCIgnoresCommentsAndTrailingCommas, and no other | A drawn seed is mixed with a token count to pick a comment or a comma by a modulo. |
| std/llm/memory/scripted_model.ergo:275:29 | int | `neg` | bug | law ScriptedModelExhaustedFailsClosed, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: the modulo by 4 happens to give 0. |
| std/llm/memory/sequence.ergo:224:38 | int | `+` | bug | law MeteredIsTransparent, and 1 more | A law adds up token counts it drew from the whole of int; no usage is negative or near the end of int. |
| std/llm/memory/sequence.ergo:224:69 | int | `+` | bug | law MeteredIsTransparent, and 1 more | A law adds up token counts it drew from the whole of int; no usage is negative or near the end of int. |
| std/llm/memory/sequence.ergo:224:107 | int | `+` | bug | law MeteredIsTransparent, and 1 more | A law adds up token counts it drew from the whole of int; no usage is negative or near the end of int. |
| std/llm/memory/sequence.ergo:224:150 | int | `+` | bug | law MeteredIsTransparent, and 1 more | A law adds up token counts it drew from the whole of int; no usage is negative or near the end of int. |
| std/llm/policy.ergo:158:47 | int64 | `*` | duration | law RetryFollowsSafety, and no other | The wait a vendor asked for, in milliseconds, becomes nanoseconds by a multiply; past 292 years it wraps, and can become a negative wait. |
| std/llm/policy.ergo:282:23 | int | `+` | bug | law MeteredCountsStreamUsage, and 2 more | The sum of two token counts; only a law's unbounded draw takes it past int, and a wrapped count would be a wrong bill. |
| std/llm/policy.ergo:282:51 | int | `+` | bug | law MeteredCountsStreamUsage, and 2 more | The sum of two token counts; only a law's unbounded draw takes it past int, and a wrapped count would be a wrong bill. |
| std/llm/policy.ergo:282:86 | int | `+` | bug | law MeteredCountsStreamUsage, and 2 more | The sum of two token counts; only a law's unbounded draw takes it past int, and a wrapped count would be a wrong bill. |
| std/llm/policy.ergo:282:126 | int | `+` | bug | law MeteredCountsStreamUsage, and 2 more | The sum of two token counts; only a law's unbounded draw takes it past int, and a wrapped count would be a wrong bill. |
| std/machines/machines.ergo:309:20 | int | `*` | wrap | law StartKeepsTheMachine, and no other | A law's sample machine over every int; the law compares two uses of the same step. |
| std/machines/machines.ergo:318:45 | int | `*` | wrap | law StartKeepsTheMachine, and no other | A law's sample machine over every int; the law compares two uses of the same step. |
| std/machines/machines.ergo:375:22 | int | `+` | wrap | law RunSplits, and 1 more | A law's sample machine over every int; the law compares two uses of the same step. |
| std/machines/machines.ergo:377:21 | int | `+` | wrap | law UntimedRunsAsRun, and no other | A law's sample machine over every int; the law compares two uses of the same step. |
| std/maps/combine.ergo:65:55 | int | `*` | wrap | law FilterAndTransformKeepKeys, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/maps/combine.ergo:68:142 | int | `*` | wrap | law FilterAndTransformKeepKeys, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/maps/maps.ergo:108:18 | int | `+` | wrap | law ValuesMatchKeys, and no other | The law compares two sums of the same drawn values in two orders, modulo 2^64. |
| std/maps/maps.ergo:116:13 | int | `+` | wrap | law ValuesMatchKeys, and no other | The law compares two sums of the same drawn values in two orders, modulo 2^64. |
| std/maps/maps.ergo:159:62 | int | `+` | wrap | law UpdateSeesTheOldValue, and no other | The law wants a first value that differs from v, for every v. |
| std/option/option.ergo:116:4 | int | `*` | wrap | a test of std/option; the record names no law | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:120:32 | int | `*` | wrap | law MapOrMatchesOption, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:30 | int | `*` | wrap | law OptionMapAndFoldAgree, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:33 | int | `+` | wrap | law OptionMapAndFoldAgree, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:61 | int | `*` | wrap | law OptionMapAndFoldAgree, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:64 | int | `+` | wrap | law OptionMapAndFoldAgree, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:116 | int | `+` | wrap | a test of std/option; the record names no law | A law's sample function over every int; both sides of the law apply it. |
| std/option/option.ergo:131:127 | int | `+` | wrap | law OptionMapAndFoldAgree, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/ratelimit/memory/memory.ergo:250:8 | int64 | `*` | wrap | law AgreesWithTheModel, and no other | The step of a 64-bit linear congruential generator, whose modulus is 2^64. |
| std/ratelimit/memory/memory.ergo:250:29 | int64 | `+` | wrap | law AgreesWithTheModel, and no other | The step of a 64-bit linear congruential generator, whose modulus is 2^64. |
| std/slices/select.ergo:26:35 | int | `*` | wrap | law FilterMapIsFilterThenMap, and no other | A law's sample function over every int; both sides of the law apply it. |
| std/slices/slices.ergo:226:5 | int | `*` | wrap | law SortByEndsUnderAnUnlawfulOrder, and no other | A hash of two elements modulo 3, on purpose no order. |
| std/slices/slices.ergo:226:7 | int | `+` | wrap | law SortByEndsUnderAnUnlawfulOrder, and no other | A hash of two elements modulo 3, on purpose no order. |
| std/slices/slices.ergo:226:9 | int | `*` | wrap | law SortByEndsUnderAnUnlawfulOrder, and no other | A hash of two elements modulo 3, on purpose no order. |
| std/slices/slices.ergo:608:15 | int | `+` | wrap | law CloneCopies, and no other | The law wants a value that differs from the one it overwrites, for every element. |
| std/slices/slices.ergo:866:30 | int | `*` | wrap | law TransformComposes, and no other | A law's sample function or sum over every int; both sides of the law compute it. |
| std/slices/slices.ergo:867:30 | int | `-` | wrap | law TransformComposes, and no other | A law's sample function or sum over every int; both sides of the law compute it. |
| std/slices/slices.ergo:956:13 | int | `+` | wrap | law FoldSumMatchesLoop, and no other | A law's sample function or sum over every int; both sides of the law compute it. |
| std/slices/slices.ergo:958:45 | int | `+` | wrap | law FoldSumMatchesLoop, and no other | A law's sample function or sum over every int; both sides of the law compute it. |
| std/sync/sync.ergo:62:31 | int | `+` | wrap | law UpdateComposes, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/sync/sync.ergo:63:31 | int | `*` | wrap | law UpdateComposes, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/sync/sync.ergo:64:15 | int | `+` | wrap | law UpdateComposes, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/sync/sync.ergo:64:18 | int | `*` | wrap | law UpdateComposes, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/sync/sync.ergo:110:6 | int | `+` | wrap | law DefectInMaskNeverCutsCleanupAndUnlocksRef.func5, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/sync/sync.ergo:118:45 | int | `+` | wrap | law DefectInMaskNeverCutsCleanupAndUnlocksRef, and no other | A law's sample update over every int; both sides of the law compute it. |
| std/tasks/racenative.ergo:302:24 | int | `+` | wrap | law RaceBodyAgreesWithGo, and no other | A drawn mask is mixed with a length, then reduced to 1..5. |
| std/tasks/tasks.ergo:392:57 | int | `*` | wrap | law TransformEqualsLoop.func1, and no other | A law's sample function over every int; both sides of the law compute it. |
| std/tasks/tasks.ergo:392:60 | int | `-` | wrap | law TransformEqualsLoop.func1, and no other | A law's sample function over every int; both sides of the law compute it. |
| std/tasks/tasks.ergo:395:29 | int | `*` | wrap | law TransformEqualsLoop, and no other | A law's sample function over every int; both sides of the law compute it. |
| std/tasks/tasks.ergo:395:31 | int | `-` | wrap | law TransformEqualsLoop, and no other | A law's sample function over every int; both sides of the law compute it. |
| std/testing/script.ergo:141:55 | int | `+` | wrap | law HeldCallWaitsForRelease.func2, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:146:54 | int | `+` | wrap | law HeldCallWaitsForRelease, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:151:21 | int | `+` | wrap | law HeldCallWaitsForRelease, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:151:37 | int | `+` | wrap | law HeldCallWaitsForRelease, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:169:55 | int | `+` | wrap | law ReleaseAnswersOldestFirst.func3, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:178:55 | int | `+` | wrap | law ReleaseAnswersOldestFirst, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:183:32 | int | `+` | wrap | law ReleaseAnswersOldestFirst, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/script.ergo:183:48 | int | `+` | wrap | law ReleaseAnswersOldestFirst, and no other | The law wants answers that differ from a, for every a, and compares them with the same sums. |
| std/testing/shadow.ergo:528:26 | int | `neg` | bug | law GroupByFingerprintPreservesTotalCount, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of records becomes negative or 0. |
| std/testing/shadow.ergo:530:26 | int | `neg` | bug | law GroupByFingerprintPreservesTotalCount, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of records becomes negative or 0. |
| std/testing/shadow.ergo:568:27 | int | `neg` | bug | law CohortCompareFiltersStrictlyByRequiredTags, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of records becomes negative or 0. |
| std/testing/shadow.ergo:569:27 | int | `neg` | bug | law CohortCompareFiltersStrictlyByRequiredTags, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of records becomes negative or 0. |
| std/testing/shadow.ergo:571:27 | int | `neg` | bug | law CohortCompareFiltersStrictlyByRequiredTags, and no other | The code wants the absolute value of a drawn number, but the least int negated stays negative: a count of records becomes negative or 0. |
| std/testing/shadow.ergo:657:49 | int | `+` | wrap | law DifferentialMatchesOnlyWhenIdentical, and no other | The candidate must answer something other than its input, for every input. |
| std/testing/shadow.ergo:658:10 | int | `+` | wrap | law DifferentialMatchesOnlyWhenIdentical, and no other | The candidate must answer something other than its input, for every input. |
| std/testing/shadow.ergo:667:45 | int | `+` | wrap | law DifferentialMatchesOnlyWhenIdentical, and no other | The law compares with the candidate's answer, computed the same way. |
| std/time/civil.ergo:133:43 | int64 | `-` | wrap | law AgreesWithRecordedGo, and no other | floorDiv(a, b)*b leaves int64 near the least a and the subtraction brings it back, so the result is right only because both wrap. |
| std/time/civil.ergo:133:59 | int64 | `*` | wrap | law AgreesWithRecordedGo, and no other | floorDiv(a, b)*b leaves int64 near the least a and the subtraction brings it back, so the result is right only because both wrap. |
| std/time/duration.ergo:31:12 | int64 | `*` | duration | law TimesKeepsTheSign, and 1 more | Times multiplies first and checks by dividing back, so its saturating rule rests on the wrapped product. |
| std/time/layout.ergo:1098:17 | int64 | `+` | duration | law AgreesWithRecordedGo, and no other | The sum of a base second and a shift is checked after it is made, by its sign. |
| std/time/time.ergo:138:20 | int64 | `+` | duration | law AddDropsAnOverflowedReading, and no other | Add makes the monotonic sum first and drops the reading when the wrapped sum is on the wrong side. |
| std/time/time.ergo:183:17 | int64 | `+` | duration | law SubSignFollowsInternalOrder, and no other | Sub works on Go's internal seconds, which its comment says wrap as Go's do. |
| std/time/time.ergo:184:13 | int64 | `-` | duration | law SubSignFollowsInternalOrder, and no other | Sub makes the difference in nanoseconds modulo 2^64, then checks by adding it back. |
| std/time/time.ergo:184:17 | int64 | `*` | duration | law Clock.ElapsedIsNowSub, and 6 more | Sub makes the difference in nanoseconds modulo 2^64, then checks by adding it back. |
| std/time/time.ergo:194:17 | int64 | `+` | duration | law SubSignFollowsInternalOrder, and no other | Sub's check: the sum of the seconds saturates after its sign shows that it wrapped. |
| std/time/time.ergo:243:17 | int64 | `+` | duration | law SubSignFollowsInternalOrder, and no other | A law compares two times by the internal seconds Sub uses, wrapped as Sub's are. |
| std/time/time.ergo:522:18 | int64 | `+` | duration | law RoundAndTruncateAgreeWithGo, and no other | Unix's normalisation, which its comment says wraps as Go's int64 sums do. |
| std/time/time.ergo:535:24 | int64 | `+` | duration | law AgreesWithRecordedGo, and 1 more | The internal seconds of an instant, for Go's remainder; they wrap as Go's do. |
| std/time/time.ergo:615:16 | int64 | `+` | duration | law AgreesWithRecordedGo, and 1 more | addNanos works on Go's internal seconds, which wrap as Go's do. |
| std/time/time.ergo:616:16 | int64 | `+` | duration | law AgreesWithRecordedGo, and 1 more | addNanos saturates after the sign of the wrapped sum shows that it left int64. |
| std/time/time.ergo:618:19 | int64 | `-` | duration | law AgreesWithRecordedGo, and 1 more | The way back from the internal seconds to Unix seconds, which undoes the wrap. |
| std/tz/resolve.ergo:234:13 | int64 | `-` | wrap | law FixedOffsetIsFixed, and 3 more | A law's helper moves any int64 into a range by a modulo; the comment says it covers every n. |
| std/ui/presence.ergo:351:10 | int | `*` | wrap | law NoTickWhenRowsSettle, and 2 more | The step of a linear congruential generator, reduced modulo 2^31. |
| std/ui/presence.ergo:443:10 | int | `*` | wrap | law TransitionEndsAtLayout, and no other | The step of a linear congruential generator, reduced modulo 2^31. |
| std/ui/presence.ergo:512:20 | int | `+` | wrap | law PresenceKeepsTheList, and no other | A drawn seed is moved by a constant before the generator starts. |
| std/ui/presence.ergo:515:10 | int | `*` | wrap | law PresenceKeepsTheList, and no other | The step of a linear congruential generator, reduced modulo 2^31. |
| std/ui/presence.ergo:729:10 | int | `*` | wrap | law NoTickWhenRowsSettle, and no other | The step of a linear congruential generator, reduced modulo 2^31. |
| std/ui/scene/damage.ergo:36:24 | int | `+` | bug | law Renderer.PureDeterministic, and no other | The next whole pixel above a coordinate; at the largest int it wraps to the least, so a far right edge becomes a far left one. |

Rule 2 also makes the least value divided by -1 a defect. The runs reached it at 5 places. A division is no sum, difference or product, so no count here holds them, and `std/bits` is to have no operation for it: each needs a test for -1 before it divides.

- `compiler/eval/ops.ergo:351:139` (int64, wrap; law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo, and no other): The law's reference for the evaluator's signed operators: it states that the result wraps, as Go's does.
- `compiler/nb2/emit/testdata/minint.ergo:4:12` (int, wrap; the program itself): An agreement program divides the least int by -1 to compare what each route gives; rule 2 makes it a defect.
- `compiler/nb2/emit/testdata/minint.ergo:6:21` (int8, wrap; the program itself): The same at int8.
- `examples/calc/eval/eval.ergo:111:16` (int, wrap; law IntWraps, and 1 more): Calc's integers are 64 bits and wrap: its README and the law IntWraps say so.
- `std/time/duration.ergo:34:6` (int64, duration; law TimesSaturatesAtTheRangeEnds, and no other): The check that divides back divides the least int64 by -1, which its comment relies on giving the least int64.

## By class

| top folder | wrap | bug | duration | all |
| --- | ---: | ---: | ---: | ---: |
| std | 97 | 17 | 14 | 128 |
| compiler | 74 | 15 | 0 | 89 |
| modules | 78 | 24 | 8 | 110 |
| examples | 69 | 54 | 2 | 125 |
| conformance | 0 | 0 | 0 | 0 |
| benchmarks | 0 | 0 | 0 | 0 |
| cmd | 0 | 0 | 0 | 0 |
| scripts | 0 | 0 | 0 | 0 |
| internal | 0 | 0 | 0 | 0 |
| site | 0 | 0 | 0 | 0 |
| all | 318 | 110 | 24 | 452 |

### The bugs and the fix each wants

Many are in the law and not in the program: the law draws a value the program never holds, or takes an absolute value the least `int` does not have. Each will still stop its law on the day the routes stop.

The two in `modules/atlas/kernel/callhost.ergo` show a fault of the test runner, which a three-law module repeats without the edit: for a provider bound in a `context`, it drops the law's `where` and draws values the law excludes.

| fix | sites | where |
| --- | ---: | --- |
| take the remainder first, then its absolute value | 33 | compiler/check/expr/call.ergo 6765:21; compiler/check/types/kinds.ergo 1163:23; compiler/mutants/derive.ergo 1923:21; compiler/nb2/emit/faultedge_test.ergo 811:24; compiler/nb2/emit/iface_clo_rc_test.ergo 273:29; compiler/nb2/fromcheck/calls.ergo 891:21; compiler/nb2/interp/fibers_test.ergo 205:36; examples/domain-search/search/cache/cache.ergo 176:23; examples/pairing/pad/pad.ergo 52:25; examples/pairing/pair/flow.ergo 234:44, 246:21; examples/shards/shards/shards.ergo 267:21, 282:21; examples/shards/shards/targets.ergo 12:21; modules/atlas/instabox/boxes.ergo 264:33; modules/atlas/providers/direct/client.ergo 1185:40; modules/atlas/providers/direct/wire_anthropic.ergo 897:28; modules/board/board/task_laws.ergo 88:11; modules/board/sqlite/store_test.ergo 57:26; modules/board/surfaces/surfaces.ergo 161:21; modules/git/wire/types.ergo 202:29; modules/orchestrate/orchestrate/decide.ergo 1375:25, 1450:25; modules/work/classes/classes.ergo 292:39; modules/work/memory/hooks.ergo 195:37; std/bench/referee.ergo 115:27; std/datafile/json5.ergo 262:24; std/llm/memory/scripted_model.ergo 275:29; std/testing/shadow.ergo 528:26, 530:26, 568:27, 569:27, 571:27 |
| draw shapes and deltas inside the world's bounds, which `Bound` gives | 12 | examples/draw-gui/canvas/shape.ergo 151:40, 151:54, 155:28, 155:45, 157:39, 157:60, 159:32, 159:51, 159:79, 159:96, 163:49, 163:63 |
| bound a reading's hours and kW where a row is read, and draw the laws' readings inside the bound | 8 | examples/csvreport/report/group.ergo 41:47, 45:56, 45:84, 60:9, 61:10, 61:28, 76:9, 77:10 |
| give the law a provider whose counter starts at 0, or a counter refined to a small range | 4 | examples/download/domain/faulty_tests.ergo 12:37; examples/model-paths/probe/ownedreturn/return.ergo 13:20, 21:56; examples/wtcache/settings/settings.ergo 85:39 |
| draw the count from 0 to a bound whose square fits, such as 1000000 | 4 | examples/scoped-engine/engine/engine.ergo 16:38; examples/scoped-engine/engine/panel.ergo 38:22, 81:23, 82:92 |
| draw readings inside the bounds a line is read with, and build each summary from readings | 4 | examples/station-stats/weather/stats.ergo 29:65, 29:89, 35:67, 35:92 |
| hold a rectangle's sides to the frame's own range (0..MaxSide) before the subtraction | 4 | modules/render/raster/raster.ergo 77:62, 77:82, 80:62, 80:82 |
| draw the usages from 0 to a bound such as 1000000, and keep the plain sum | 4 | std/llm/memory/sequence.ergo 224:38, 224:69, 224:107, 224:150 |
| keep the plain sum, which is then a defect past int; bound the draw of the laws that reach it (sequence.ergo's `meter`) | 4 | std/llm/policy.ergo 282:23, 282:51, 282:86, 282:126 |
| draw units inside the bounds the package already states (MaxReplicas, MaxMem, MaxUnits), as its comment on MaxReplicas intends | 3 | examples/deploys/deploys/deploy.ergo 71:13, 71:25, 78:40 |
| give the laws that want only the length a helper that does not count | 3 | modules/work/classes/text.ergo 726:11, 729:11, 732:11 |
| draw the profiles of the round-trip law with numbers from -1 to the length of their table | 2 | compiler/obs/recording.ergo 34:32, 44:45 |
| hold the screen point in a bound before the multiply | 2 | examples/draw-gui/canvas/tool.ergo 17:55, 17:84 |
| refuse a count or a price outside a bound as a Problem before it is multiplied | 2 | examples/extract/receipt/receipt.ergo 28:9, 28:18 |
| keep a law's `where` when it runs under a context, in the test runner; this file needs no change | 2 | modules/atlas/kernel/callhost.ergo 23:34, 24:35 |
| compare the two products at 128 bits (bits.Mul64), or in coarser units | 2 | modules/render/path2d/path.ergo 242:7, 242:32 |
| refuse an `Indent` whose `By` is outside -1000..1000 before adding it | 1 | compiler/format/laws.ergo 419:10 |
| draw a uint64, or print the bits as one | 1 | compiler/nb2/backend/score.ergo 2270:21 |
| take seed % 2 and seed / 32 % 2 apart, then add | 1 | compiler/nb2/fuzz/calls.ergo 652:50 |
| draw a uint64 for the seed | 1 | compiler/nb2/rc/insert.ergo 839:9 |
| the same draw as line 34 | 1 | compiler/obs/recording.ergo 94:67 |
| the same draw as line 44 | 1 | compiler/obs/recording.ergo 105:86 |
| draw frames from 0 up | 1 | examples/dash-gui/panel/feed.ergo 91:14 |
| draw each event's bytes from 0 to a bound | 1 | examples/events/conn/tally.ergo 16:47 |
| bound a request's bytes where a line is read, and draw the laws' requests inside the bound | 1 | examples/logstat/report/summary.ergo 140:9 |
| bound a request's micros where a line is read, and draw the law's numbers inside the bound | 1 | examples/logstat/stats/percentile.ergo 130:7 |
| draw the stage below the count of stages | 1 | examples/pipeline/run/run.ergo 131:32 |
| draw share sizes from 0 to a bound, and refuse one outside it where a share is made | 1 | examples/shards/shards/targets.ergo 140:9 |
| print from the magnitude as a uint64 | 1 | examples/stars-gui/catalog/star.ergo 150:21 |
| draw positions on the board | 1 | examples/tidewalk-replay/walk/moves.ergo 71:21 |
| run the call host's laws on a host whose counter starts at 0, as `onScriptedCalls` does for ScriptedCalls | 1 | modules/atlas/kernel/host/engine.ergo 858:36 |
| draw `pos` below the largest int, such as by a modulo, before adding 1 | 1 | modules/atlas/kernel/worker/frames.ergo 807:17 |
| hold the coordinate to the scene's range before the conversion, or saturate | 1 | std/ui/scene/damage.ergo 36:24 |

### The durations

13 of the 24 are in `std/time`, where the code makes the wrapped value first and checks it after. They need the wrapping operations too, or a check before the sum. The other 11 make a time or a wait that nobody checks: a stop is what the rule asks for there, or `time.Times`, which saturates. Their laws draw durations from the whole range, and must draw from a bounded one or state the stop.

## What row (b) moves

331 sites in 116 files of 80 packages: the 318 wrap sites and the 13 of `std/time`. A negation becomes `bits.WrappingSub(0, x)`.

[Rule 7](../spec/types.md#integer-overflow) and the program `ovfwrapping` name fifteen operations: `WrappingAdd`, `WrappingSub` and `WrappingMul`, each on `int` and at 8, 16, 32 and 64 bits. **None of them is in `std/bits` yet**; row (b) adds all fifteen. The sites use these 9:

| operation | sites |
| --- | ---: |
| `bits.WrappingAdd` | 184 |
| `bits.WrappingMul` | 81 |
| `bits.WrappingSub` | 20 |
| `bits.WrappingAdd64` | 19 |
| `bits.WrappingMul64` | 10 |
| `bits.WrappingSub64` | 10 |
| `bits.WrappingAdd8` | 4 |
| `bits.WrappingSub8` | 2 |
| `bits.WrappingMul8` | 1 |

The files row (b) must be allowed to write, besides `std/bits`:

| package | sites | operations | files |
| --- | ---: | --- | --- |
| compiler/check/expr | 1 | WrappingAdd 1 | match_checks.ergo |
| compiler/check/task | 1 | WrappingAdd 1 | ready.ergo |
| compiler/check/types | 2 | WrappingAdd 1, WrappingMul 1 | kinds.ergo, roles_test.ergo |
| compiler/cmd/ergo-nb2 | 2 | WrappingAdd 2 | main_test.ergo |
| compiler/eval | 10 | WrappingMul64 2, WrappingAdd 3, WrappingAdd64 1, WrappingSub64 1, WrappingAdd8 1, WrappingSub8 1, WrappingMul8 1 | cases.ergo, foldvalue.ergo, ops.ergo, vm.ergo |
| compiler/fix | 1 | WrappingAdd 1 | edits.ergo |
| compiler/lint/copystore | 1 | WrappingAdd 1 | copystore.ergo |
| compiler/nb2/cmd/nb2 | 1 | WrappingMul 1 | externs.ergo |
| compiler/nb2/emit | 3 | WrappingAdd 2, WrappingMul 1 | externc_test.ergo, func.ergo, seq_test.ergo |
| compiler/nb2/emit/testdata | 5 | WrappingAdd 2, WrappingSub8 1, WrappingAdd8 2 | fuint64.ergo, manyargs.ergo, minint.ergo, mutargs.ergo, recursion.ergo |
| compiler/nb2/fromcheck | 5 | WrappingMul 3, WrappingAdd 1, WrappingSub 1 | blockexit_test.ergo, expr.ergo |
| compiler/nb2/interp | 19 | WrappingAdd 12, WrappingMul 5, WrappingSub 2 | fiber.ergo, handle.ergo, hostwrite.ergo, interp.ergo |
| compiler/nb2/laws | 1 | WrappingSub 1 | domain.ergo |
| compiler/nb2/mir | 3 | WrappingMul 1, WrappingAdd 2 | verify.ergo |
| compiler/nb2/opt | 2 | WrappingMul 1, WrappingAdd 1 | inline.ergo |
| compiler/nb2/rc | 3 | WrappingMul 2, WrappingAdd 1 | capacity.ergo, insert.ergo |
| compiler/nb2/testdata | 2 | WrappingAdd8 1, WrappingMul 1 | recursionshallow.ergo, seqshare.ergo |
| compiler/objfmt/amd64model | 6 | WrappingAdd64 2, WrappingSub64 3, WrappingMul64 1 | model.ergo |
| compiler/stage0front | 1 | WrappingAdd 1 | digest.ergo |
| compiler/syntax | 3 | WrappingMul 1, WrappingAdd 2 | parse_expr.ergo, scan.ergo |
| compiler/syntax/dump | 1 | WrappingAdd 1 | columns.ergo |
| compiler/toolchain | 1 | WrappingAdd 1 | modfetch.ergo |
| examples/calc/eval | 13 | WrappingSub 6, WrappingAdd 4, WrappingMul 3 | eval.ergo |
| examples/calc/opt | 4 | WrappingSub 2, WrappingAdd 1, WrappingMul 1 | fold.ergo |
| examples/dash-gui/feed | 7 | WrappingMul 4, WrappingAdd 3 | board.ergo |
| examples/dash-gui/screen | 7 | WrappingMul 4, WrappingAdd 3 | app.ergo |
| examples/dash-gui/synth | 2 | WrappingAdd 1, WrappingMul 1 | synth.ergo |
| examples/extract/receipt | 2 | WrappingAdd 2 | receipt.ergo |
| examples/lru/cache | 3 | WrappingMul 3 | cache.ergo, model.ergo |
| examples/npm/npm | 2 | WrappingAdd 2 | lock.ergo, semver.ergo |
| examples/particles/record | 4 | WrappingAdd 4 | op.ergo |
| examples/regex/engine | 1 | WrappingAdd 1 | engine.ergo |
| examples/regex/nfa | 2 | WrappingAdd 2 | capture.ergo, machine.ergo |
| examples/regex/syntax | 7 | WrappingMul 1, WrappingAdd 6 | sample.ergo, witness.ergo |
| examples/stack-builder/stack | 1 | WrappingAdd 1 | editor.ergo |
| examples/stackvm/vm | 4 | WrappingAdd 4 | verify.ergo |
| examples/sudoku/board | 1 | WrappingAdd 1 | rules.ergo |
| examples/timetable/timetable | 1 | WrappingSub64 1 | departure.ergo |
| examples/twig/eval | 8 | WrappingSub 4, WrappingAdd 2, WrappingMul 2 | machine.ergo, run.ergo |
| modules/atlas/kernel/host | 1 | WrappingAdd 1 | engine.ergo |
| modules/atlas/kernel/worker | 5 | WrappingMul64 1, WrappingAdd 4 | frames.ergo, step.ergo |
| modules/atlas/memory | 1 | WrappingMul 1 | unitrun.ergo |
| modules/atlas/refusal | 1 | WrappingAdd 1 | desk.ergo |
| modules/atlas/termstatus | 1 | WrappingAdd 1 | end.ergo |
| modules/atlas/turn | 1 | WrappingAdd64 1 | limit.ergo |
| modules/atlas/unitrun | 3 | WrappingAdd 3 | brief.ergo, workspace.ergo |
| modules/board/board | 1 | WrappingMul 1 | task_laws.ergo |
| modules/cells/host | 1 | WrappingAdd 1 | host.ergo |
| modules/domain | 1 | WrappingAdd 1 | sourced_laws.ergo |
| modules/fluid/motion | 4 | WrappingAdd 3, WrappingMul 1 | motion.ergo, track.ergo |
| modules/fluid/part | 1 | WrappingAdd 1 | gen.ergo |
| modules/git/source | 1 | WrappingAdd 1 | source.ergo |
| modules/render/deferq | 12 | WrappingMul 9, WrappingAdd 3 | deferq.ergo |
| modules/render/mesh3d | 16 | WrappingMul 4, WrappingAdd 12 | sample.ergo, scene3d.ergo |
| modules/render/rig | 3 | WrappingMul 1, WrappingAdd 2 | machine.ergo |
| modules/sqlmap/sqlmap | 13 | WrappingAdd 13 | file.ergo |
| modules/stm/stmcore | 8 | WrappingAdd 8 | tx.ergo |
| modules/work/journal | 2 | WrappingAdd 1, WrappingMul64 1 | laws.ergo |
| modules/work/memory | 2 | WrappingAdd 1, WrappingMul 1 | language.ergo, protocol.ergo |
| std/actor | 4 | WrappingAdd 4 | actor.ergo |
| std/atomic | 2 | WrappingAdd64 2 | atomic.ergo |
| std/base64 | 2 | WrappingMul 2 | base64.ergo |
| std/cache | 2 | WrappingMul64 1, WrappingAdd64 1 | cache.ergo |
| std/civil | 3 | WrappingSub64 1, WrappingAdd64 2 | date.ergo, relative.ergo |
| std/cmp | 2 | WrappingAdd 2 | cmp.ergo |
| std/code | 3 | WrappingMul 1, WrappingAdd 2 | generate.ergo |
| std/collections | 11 | WrappingAdd 6, WrappingMul 4, WrappingSub 1 | collections.ergo |
| std/exec | 2 | WrappingAdd 2 | exec.ergo |
| std/json | 8 | WrappingAdd 8 | json5.ergo, jsonc.ergo |
| std/machines | 4 | WrappingMul 2, WrappingAdd 2 | machines.ergo |
| std/maps | 5 | WrappingMul 2, WrappingAdd 3 | combine.ergo, maps.ergo |
| std/option | 8 | WrappingMul 4, WrappingAdd 4 | option.ergo |
| std/ratelimit/memory | 2 | WrappingMul64 1, WrappingAdd64 1 | memory.ergo |
| std/slices | 9 | WrappingMul 4, WrappingAdd 4, WrappingSub 1 | select.ergo, slices.ergo |
| std/sync | 6 | WrappingAdd 4, WrappingMul 2 | sync.ergo |
| std/tasks | 5 | WrappingAdd 1, WrappingMul 2, WrappingSub 2 | racenative.ergo, tasks.ergo |
| std/testing | 11 | WrappingAdd 11 | script.ergo, shadow.ergo |
| std/time | 15 | WrappingSub64 3, WrappingMul64 3, WrappingAdd64 9 | civil.ergo, duration.ergo, layout.ergo, time.ergo |
| std/tz | 1 | WrappingSub64 1 | resolve.ergo |
| std/ui | 5 | WrappingMul 4, WrappingAdd 1 | presence.ergo |

Two kinds of site need more than the swap. An agreement program under `compiler/nb2` that overflows on purpose compares what the routes give; with the wrapping operation it no longer tests the operator, which `compiler/nb2/testdata/overflow-programs` now does. The evaluator (`compiler/eval`) and the native middle form's interpreter (`compiler/nb2/interp`) carry out the program's own operator: they take the wrapping operation now, and must detect the overflow when the routes stop.
