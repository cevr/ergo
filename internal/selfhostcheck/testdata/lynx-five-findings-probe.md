# Lynx's five reader findings, probed by runs

Unit LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS r1. Source of the findings:
tmp/orchestrate/wf10/research/PRIOR-ART-LYNX/2026-12-10-lynx.md (rank 4, rank 8,
section 4.1, row A5). Every finding below was run on both CLIs:

- `bin/ergo`: the Go build, `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo`.
- `/tmp/lynx-ergo`: the self-hosted compiler/cmd/ergo, `cd compiler && ../bin/ergo build -o /tmp/lynx-ergo ./cmd/ergo` (exit 0).

Tree: commit d591eab53a88932d98e0d7df3add0562cd062486, tree bcc2026efb316bf870c97ce0282367a435775b9b.
Scratch folders /tmp/lynx-probe.* were deleted after the runs; each program is
given here in full. `bin/ergo check` prints JSON when stdout is not a terminal;
the outputs below quote its `diagnostics` array and its last line. A `ergo.cases`
file the runs wrote in a scratch folder was deleted between runs, so no seed
replays another's stored case.

| # | Finding | Verdict |
|---|---------|---------|
| 1 | `facts.Complement` returns values outside dom | INTERNAL PRECONDITION GAP |
| 2 | `facts.Intersect` keeps values outside dom | INTERNAL PRECONDITION GAP |
| 3 | `types.Join` depends on the order of the branches | REAL BUG (surface reachable) |
| 4 | a law with no parameters prints "proved: 1 case" | BY DESIGN |
| 5 | uint8, int8 and byte parameters are drawn, not listed | REAL BUG (surface reachable) |

## Finding 1: Complement admits values outside its domain

Claim (compiler/check/facts/refine.ergo, `Complement`): spans of `a` past `dom`
give a result past `dom`. Complement's doc does not state that `a` lies in `dom`.

### Direct call (package-level probe)

A temporary file `compiler/check/facts/lynxprobe.ergo` (deleted after the run, never committed):

```ergo
// lynxShow is a's spans as lo..hi, space-separated (scratch probe, not committed).
func lynxShow(a []Span) string {
	let mut out = ""
	for s in a {
		out = out + " " + NumText(s.Lo) + ".." + NumText(s.Hi)
	}
	out
}

// LynxProbeComplementOutOfDomain: a holds 100..150 and 200..210, past int8's top.
test LynxProbeComplementOutOfDomain {
	let dom = Span{Lo: NumOf(-128), Hi: NumOf(127)}
	let a = []Span{Span{Lo: NumOf(100), Hi: NumOf(150)}, Span{Lo: NumOf(200), Hi: NumOf(210)}}
	assert lynxShow(Complement(a, dom)) == " -128..99"
}

// LynxProbeIntersectOutOfDomain: the same a intersected with itself in int8.
test LynxProbeIntersectOutOfDomain {
	let dom = Span{Lo: NumOf(-128), Hi: NumOf(127)}
	let a = []Span{Span{Lo: NumOf(100), Hi: NumOf(150)}, Span{Lo: NumOf(200), Hi: NumOf(210)}}
	assert lynxShow(Intersect(a, a, dom)) == " 100..127"
}

// LynxProbeInDomainControl: spans inside int8 give in-domain results.
test LynxProbeInDomainControl {
	let dom = Span{Lo: NumOf(-128), Hi: NumOf(127)}
	let a = []Span{Span{Lo: NumOf(100), Hi: NumOf(110)}, Span{Lo: NumOf(115), Hi: NumOf(120)}}
	assert lynxShow(Complement(a, dom)) == " -128..99 111..114 121..127" && lynxShow(Intersect(a, a, dom)) == " 100..110 115..120"
}
```

Command (cwd lane root): `bin/ergo test compiler/check/facts -k LynxProbe --fresh`

```
FAIL LynxProbeComplementOutOfDomain: assert failed at lynxprobe.ergo:14:2: lynxShow(Complement(a, dom)) == " -128..99": left " -128..99 151..199", right " -128..99"
FAIL LynxProbeIntersectOutOfDomain: assert failed at lynxprobe.ergo:21:2: lynxShow(Intersect(a, a, dom)) == " 100..127": left " 100..150", right " 100..127"
ok LynxProbeInDomainControl
FAIL (2 of 3 tests)
error: 2 of 3 tests failed
EXIT_CODE: 1
```

Command (cwd lane root): `/tmp/lynx-ergo test compiler/check/facts --fresh` (the self-hosted CLI refuses `-k`: "--filter needs the compiled test runner, which is not self-hosted yet"; exit 2)

```
FAIL LynxProbeComplementOutOfDomain: assert failed at lynxprobe.ergo:14:2: lynxShow(Complement(a, dom)) == " -128..99": left " -128..99 151..199", right " -128..99" (evaluated)
FAIL LynxProbeIntersectOutOfDomain: assert failed at lynxprobe.ergo:21:2: lynxShow(Intersect(a, a, dom)) == " 100..127": left " 100..150", right " 100..127" (evaluated)
ok LynxProbeInDomainControl (evaluated)
...
FAIL (9 of 14 tests)
error: 9 of 14 tests failed
EXIT_CODE: 2
```

(The other 7 failures are base laws of the package the self-hosted evaluator cannot run, see Follow-ups.)

So the function does return `151..199`, past int8's top 127, when `a` holds spans past dom. The reading is right about the function.

### Surface reachability

Every caller in the tree: refine.ergo `set` (`!`: `Complement(h.Spans, r.dom)`; `&&`: `Intersect(a, c, r.dom)`),
`compare` (`==` and `!=`: `Intersect(one(v, v), []Span{dom}, dom)`, the other operators through `clip`), and
compiler/nb2/laws/paramwhere.ergo (`pwClip`, `!`, `&&`, and a refined type's stored spans). Every leaf span is
`clip`ped to dom or is a single span `Intersect`ed with `[dom]`; a single span's Complement and Intersect stay in
dom (worked: `one(300, 300)` and `one(-200, -200)` give `[]`). So a span set past dom never reaches Complement.

Program (/tmp/lynx-probe.f12/probe.ergo), literals past int8 in a where:

```ergo
// Hi is int8's values 100..150 or 200..210: literals past int8's top.
type Hi int8 where it >= 100 && it <= 150 || it >= 200 && it <= 210

// NotHi is the complement of Hi's where in int8.
type NotHi int8 where !(it >= 100 && it <= 150 || it >= 200 && it <= 210)

// Both is Hi's where and-ed with itself: Intersect of two span sets.
type Both int8 where (it >= 100 && it <= 150 || it >= 200 && it <= 210) && (it >= 100 && it <= 150 || it >= 200 && it <= 210)

// Odd is a literal past int8's top under == and !=.
type Odd int8 where it != 300 && !(it == -200)

// Use takes each type so the package has a subject for its laws.
func Use(a Hi, b NotHi, c Both, d Odd) int {
	int(int8(a)) + int(int8(b)) + int(int8(c)) + int(int8(d))
}

// HiStaysInInt8: Hi's values are 100..127, none past int8.
law HiStaysInInt8(x Hi) { int(int8(x)) >= 100 && int(int8(x)) <= 127 }

// BothStaysInInt8: Both's values are 100..127.
law BothStaysInInt8(x Both) { int(int8(x)) >= 100 && int(int8(x)) <= 127 }

// NotHiIsTheRest: NotHi's values are -128..99.
law NotHiIsTheRest(x NotHi) { int(int8(x)) <= 99 }
```

Command (cwd /tmp/lynx-probe.f12): `bin/ergo check .` — the Go floor refuses every literal past int8:

```
probe.ergo:2:39: error S108: the constant 150 overflows int8 (types.md, Basic types 2)
probe.ergo:2:52: error S108: the constant 200 overflows int8 (types.md, Basic types 2)
probe.ergo:2:65: error S108: the constant 210 overflows int8 (types.md, Basic types 2)
probe.ergo:5:44: error S108: the constant 150 overflows int8 (types.md, Basic types 2)
probe.ergo:5:57: error S108: the constant 200 overflows int8 (types.md, Basic types 2)
probe.ergo:5:70: error S108: the constant 210 overflows int8 (types.md, Basic types 2)
probe.ergo:8:42: error S108: the constant 150 overflows int8 (types.md, Basic types 2)
probe.ergo:8:55: error S108: the constant 200 overflows int8 (types.md, Basic types 2)
probe.ergo:8:68: error S108: the constant 210 overflows int8 (types.md, Basic types 2)
probe.ergo:8:96: error S108: the constant 150 overflows int8 (types.md, Basic types 2)
probe.ergo:8:109: error S108: the constant 200 overflows int8 (types.md, Basic types 2)
probe.ergo:8:122: error S108: the constant 210 overflows int8 (types.md, Basic types 2)
probe.ergo:11:27: error S108: the constant 300 overflows int8 (types.md, Basic types 2)
probe.ergo:11:42: error S108: the constant -200 overflows int8 (types.md, Basic types 2)
check failed
EXIT_CODE: 1
```

(`bin/ergo test . --fresh` prints the same 14 lines, exit 1.)

Command (cwd /tmp/lynx-probe.f12): `/tmp/lynx-ergo check .` — the self-hosted checker admits them (see Follow-ups, overflow miss):

```
ergo check: 1 packages, 5 files read, 0 rewritten, 0 remaining; 0 from the store, 3 computed (1 parsed, 1 checked)
EXIT_CODE: 0
```

Command (cwd /tmp/lynx-probe.f12): `/tmp/lynx-ergo test . --fresh` — and the spans it built stay inside int8:

```
ok law HiStaysInInt8 (proved: all 28 cases) (evaluated)
ok law BothStaysInInt8 (proved: all 28 cases) (evaluated)
ok law NotHiIsTheRest (proved: all 228 cases) (evaluated)
ergo test: .: refused: law HiWhere: the evaluator runs an obligation the package does not declare under that name; bin/ergo answers it with its compiled test binary, which is not self-hosted yet
ergo test: .: refused: law NotHiWhere: the evaluator runs an obligation the package does not declare under that name
ergo test: .: refused: law BothWhere: the evaluator runs an obligation the package does not declare under that name
ergo test: .: refused: law OddWhere: the evaluator runs an obligation the package does not declare under that name
EXIT_CODE: 2
```

28 = 100..127 and 228 = -128..99: the `!` (Complement) and `&&` (Intersect) of spans whose literals pass int8 give
exactly the in-domain sets, because `compare` clips each leaf first.

VERDICT: INTERNAL PRECONDITION GAP. The function misbehaves on spans past dom (measured), no caller can hand it
such spans (read, and the surface run above agrees on both CLIs). The follow-up is the precondition stated on
`Complement` (spans of `a` inside `dom`) or a clip of `a` at entry, with Lynx's rank 4 law
(`SpanOpsAreBooleanOnEveryDomain`) drawing spans past dom; it changes no program's verdict today.

## Finding 2: Intersect preserves values outside its domain

Claim (refine.ergo, `Intersect` = `Complement(Union(Complement(a, dom), Complement(b, dom)), dom)`): out-of-domain spans survive.

Run: the same two runs as Finding 1 (one probe file). `LynxProbeIntersectOutOfDomain`: `Intersect(a, a, dom)` with
a = 100..150, 200..210 and dom = int8 gives `100..150` (want `100..127`) on both CLIs; `LynxProbeInDomainControl`
(spans inside dom) passes on both. Surface: the `Both` type above is Intersect of two such where sets; bin/ergo
refuses its literals (S108 overflow, EXIT_CODE: 1), the self-hosted CLI lists exactly 28 values (100..127),
EXIT_CODE: 2 only for the refused `*Where` obligations.

Only a span set with two or more spans, one of them past dom and followed by another, leaks: the inner Complement
then emits a gap past dom (151..199) and the outer one turns it back into 100..150. A single span is safe, which
is why `compare`'s `Intersect(one(v, v), []Span{dom}, dom)` and paramwhere's `pwClip` are correct.

VERDICT: INTERNAL PRECONDITION GAP. Same follow-up as Finding 1 (it is the same missing precondition).

## Finding 3: Join depends on the order of the branches

Claim (compiler/check/types/join.ergo `Join`, called by compiler/check/expr/values.ergo `joinBranch`): with
`U1 = A | B | C` and `U2 = A | C`, arms in order A, B, C join to U1; in order A, C, B, `listing(A, C)` is U1 and
U2, so Join gives none.

Program (/tmp/lynx-probe.f3a/main.ergo, order A, B, C):

```ergo
type A { x int }
type B { y int }
type C { z int }
type U1 = A | B | C
type U2 = A | C

// pick joins three arm values with no expected type.
func pick(n int) U1 {
	let v = match n {
	case 0:
		A{x: 1}
	case 1:
		B{y: 2}
	case 2:
		C{z: 3}
	case _:
		A{x: 0}
	}
	v
}
```

Program (/tmp/lynx-probe.f3b/main.ergo, order A, C, B; the same but for the arm order):

```ergo
type A { x int }
type B { y int }
type C { z int }
type U1 = A | B | C
type U2 = A | C

// pick joins three arm values with no expected type.
func pick(n int) U1 {
	let v = match n {
	case 0:
		A{x: 1}
	case 2:
		C{z: 3}
	case 1:
		B{y: 2}
	case _:
		A{x: 0}
	}
	v
}
```

Command (cwd /tmp/lynx-probe.f3a): `bin/ergo check .`

```
"diagnostics":[]
EXIT_CODE: 0
```

Command (cwd /tmp/lynx-probe.f3b): `bin/ergo check .`

```
"diagnostics":[{"code":"S108","file":"main.ergo","message":"cannot use C as A in the branch's value","span":{"offset":213,"length":7,"line":13,"column":3}}]
check failed
EXIT_CODE: 1
```

Command (cwd /tmp/lynx-probe.f3a): `/tmp/lynx-ergo check .`

```
fixed one-field-key: 1 files rewritten
ergo check: 1 packages, 7 files read, 1 rewritten, 0 remaining; 0 from the store, 4 computed (2 parsed, 1 checked)
EXIT_CODE: 0
```

Command (cwd /tmp/lynx-probe.f3b): `/tmp/lynx-ergo check .`

```
fixed one-field-key: 1 files rewritten
main.ergo:13:3: error S108: cannot use C as A in value
ergo check: 1 packages, 7 files read, 1 rewritten, 1 remaining; 0 from the store, 4 computed (2 parsed, 1 checked)
EXIT_CODE: 1
```

Reordering the arms of one valued `match` turns a program both CLIs accept into an S108 on both. The diagnostic
even names the wrong join: the join of A and C fell to none, the first arm's A stayed the join, and C is "not A".
Also: the two CLIs word it differently ("in the branch's value" vs "in value").

VERDICT: REAL BUG (surface reachable), on both CLIs. Follow-up unit: Lynx's rank 8 law (`BranchJoinIsOrderFree`,
beside `joinBranch`) and a join that does not depend on arm order (for example: join over all arm types at once,
picking the one declared union that lists every arm, as Go's floor would require the programmer to write
`let v U1 = ...`); the weaker law Lynx names (a join, once found, lists every branch) kills
`Has(vs, a) && Has(vs, b)` → `||` in `listing`. A rule change in docs/spec/types.md is needed either way: today no
written rule says which.

## Finding 4: a parameterless law prints "proved: 1 case"

Claim (compiler/eval/verdict.ergo, `plan.Listed` with no parameters): a law with no parameters whose body loops over
seeds is labelled "proved: 1 case".

Program (/tmp/lynx-probe.f4/probe.ergo):

```ergo
// Probe is a scratch subject for the laws below.
func Probe(s int) bool { s != 1234 }

// SeedLoop checks seeds 0..999 of a claim that is false at seed 1234.
law SeedLoop() {
	for s in 0..1000 {
		if !Probe(s) {
			return false
		}
	}
	true
}

// SeedLoopFails checks seeds 0..1999 of the same claim.
law SeedLoopFails() {
	for s in 0..2000 {
		if !Probe(s) {
			return false
		}
	}
	true
}
```

Command (cwd /tmp/lynx-probe.f4): `bin/ergo test . --seed 1 --fresh` (and `--seed 7`: the same text)

```
ergo test: main: 0 of 2 obligations proved and skipped, 2 run
ok law SeedLoop (proved: 1 case) (evaluated)
FAIL law SeedLoopFails (case 1 of 1, every value): law refuted at probe.ergo:18:11: the law is false (evaluated)
	law declared at probe.ergo:15:1
	replay: ergo test . --law SeedLoopFails
FAIL (1 of 2 tests)
error: 1 of 2 tests failed
EXIT_CODE: 1
```

Command (cwd /tmp/lynx-probe.f4): `/tmp/lynx-ergo test . --seed 1 --fresh` (and `--seed 7`: the same text)

```
ok law SeedLoop (proved: 1 case) (evaluated)
FAIL law SeedLoopFails (case 1 of 1, every value): law refuted at probe.ergo:21:2: the law is false (evaluated)
	law declared at probe.ergo:15:1
	replay: ergo test . --law SeedLoopFails
FAIL (1 of 2 tests)
error: 1 of 2 tests failed
EXIT_CODE: 1
```

The body runs once per run ("case 1 of 1"; the seed changes nothing), and the 1000 or 2000 iterations are inside
that one case. "1 case" is the count of executions, and "proved" is true of the law as written: it has no input,
so its one case is every case. `SeedLoop` is proved about seeds 0..999, which is what its body says; that it reads
as a claim about every seed is in its name, not in the verdict. The earlier draft of this probe with `let mut n`
counting iterations printed the same `proved: 1 case` (bin/ergo and the self-hosted CLI, EXIT_CODE: 0).
Also: the refutation site differs, 18:11 (the `return false`) on bin/ergo, 21:2 (the final `true`) self-hosted.

VERDICT: BY DESIGN (docs/spec/types.md, "One rule decides each run", and its example `ok law Repo.Fresh under Live
(proved: 1 case)`). No follow-up on the verdict; a lint that a parameterless law looping over a numeric range
should take the seed as a parameter is a separate idea, not a bug.

## Finding 5: uint8, int8 and byte are drawn, not listed

Claim (compiler/eval/cases.ergo `finDomainRec`: refinement, bool, tuple, record, union; no branch for a plain
integer kind): a uint8 parameter is 100 drawn cases, not all 256, against docs/spec/types.md ("When every value …
can be listed (finite types <= 256 values, product <= 4096 cases), every combination runs and passes as proved").

Program (/tmp/lynx-probe.f45/probe.ergo):

```ergo
// Probe is a scratch subject for the laws below.
func Probe(x uint8) uint8 { x }

// ByteHole holds for every uint8 but 173.
law ByteHole(x uint8) { Probe(x) != uint8(173) }

// Int8Hole holds for every int8 but -77.
law Int8Hole(x int8) { x != int8(-77) }

// ByteTypeHole holds for every byte but 173.
law ByteTypeHole(x byte) { x != byte(173) }

// SeedLoop checks 1000 seeds of a claim that is false at seed 1234.
law SeedLoop() {
	let mut n = 0
	for s in 0..1000 {
		n = n + 1
		if s == 1234 {
			return false
		}
	}
	n == 1000
}
```

Command (cwd /tmp/lynx-probe.f45), for s in 1..20, `ergo.cases` deleted after each run:
`bin/ergo test . --seed $s --fresh` and `/tmp/lynx-ergo test . --seed $s --fresh`. Both CLIs printed the same
verdicts for every seed:

```
seed 1: ok law ByteHole (100 cases);ok law Int8Hole (100 cases);ok law ByteTypeHole (100 cases);ok law SeedLoop (proved: 1 case); exit 0
seed 2: all ok; exit 0
seed 3: FAIL law Int8Hole (case 30 of 100, seed 3, size 7: x = -77); exit 1
seed 4..9: all ok; exit 0
seed 10: FAIL law ByteTypeHole (case 8 of 100, seed 10, size 2: x = 173); exit 1
seed 11: all ok; exit 0
seed 12: FAIL law ByteHole (case 80 of 100, seed 12, size 20: x = 173); exit 1
seed 13: FAIL law Int8Hole (case 35 of 100, seed 13, size 8: x = -77); exit 1
seed 14: all ok; exit 0
seed 15: FAIL law Int8Hole (case 85 of 100, seed 15, size 21: x = -77); exit 1
seed 16: FAIL law Int8Hole (case 56 of 100, seed 16, size 14: x = -77); FAIL law ByteTypeHole (case 6 of 100, seed 16, size 1: x = 173); exit 1
seed 17: all ok; exit 0
seed 18: FAIL law ByteTypeHole (case 81 of 100, seed 18, size 20: x = 173); exit 1
seed 19, 20: all ok; exit 0
```

Verbatim, seed 12 on bin/ergo (`bin/ergo test . -k '^ByteHole$' --seed 12 --fresh`, cwd /tmp/lynx-probe.f45):

```
FAIL law ByteHole (case 80 of 100, seed 12, size 20: x = 173): law refuted at probe.ergo:5:25: the law is false
	law declared at probe.ergo:5:1
	replay: ergo test /tmp/lynx-probe.f45 --law ByteHole --seed 12
FAIL (1 of 1 tests)
error: 1 of 1 tests failed
EXIT_CODE: 1
```

Seed 1, both CLIs, verbatim (`bin/ergo test /tmp/lynx-probe.f45 --fresh`, cwd lane root):

```
ergo test: main: 0 of 4 obligations proved and skipped, 4 run
ergo test: main: law ByteHole: runs: --fresh
ergo test: main: law Int8Hole: runs: --fresh
ergo test: main: law ByteTypeHole: runs: --fresh
ergo test: main: law SeedLoop: runs: --fresh
ok law ByteHole (100 cases) (evaluated)
ok law Int8Hole (100 cases) (evaluated)
ok law ByteTypeHole (100 cases) (evaluated)
ok law SeedLoop (proved: 1 case) (evaluated)
PASS (4 tests)
EXIT_CODE: 0
```

Missed: ByteHole 19 of 20 seeds, Int8Hole 15 of 20, ByteTypeHole 16 of 20 (uniform draws would miss
(255/256)^100 ≈ 68%; the size schedule draws small values first, so 173 is rarer still).

Control, the same 256 values as a refined span (/tmp/lynx-probe.f5r/probe.ergo):

```ergo
// Octet is the uint8 values as a refined span.
type Octet int where 0 <= it && it <= 255

// Probe is a scratch subject for the law below.
func Probe(x Octet) int { int(x) }

// OctetHole holds for every Octet but 173.
law OctetHole(x Octet) { Probe(x) != 173 }
```

Command (cwd /tmp/lynx-probe.f5r): `bin/ergo test . --seed $s --fresh`, s = 1, 2, 3, each the same:

```
ok law OctetWhere (proved: all 256 cases) (evaluated)
FAIL law OctetHole (case 174 of 256, every value: x = Octet(173)): law refuted at probe.ergo:8:26: the law is false (evaluated)
	law declared at probe.ergo:8:1
	replay: ergo test . --law OctetHole
FAIL (1 of 2 tests)
error: 1 of 2 tests failed
EXIT_CODE: 1
```

`/tmp/lynx-ergo test . --seed $s --fresh`, s = 1, 2, 3: the same `FAIL law OctetHole (case 174 of 256, every value: x = Octet(173))`
(OctetWhere is refused by the self-hosted evaluator as in Finding 1), EXIT_CODE: 1.

VERDICT: REAL BUG (surface reachable), on both CLIs: the spec says a type of at most 256 values is listed and proved;
uint8, int8 and byte (and so a product of them up to 4096) are drawn and labelled tested, and a one-value hole is
missed on most seeds while the same 256 values as a refined span are refuted on every seed. Follow-up unit (Lynx
row A5): a branch in `finDomainRec` for the 8-bit integer kinds that lists them as the refined span does; the
mutant it kills is dropping that branch (the 43 laws Lynx counted then print "proved: all N cases").

## Follow-ups met on the way (not fixed here; orchestrator: record, fix nothing)

1. Overflow miss, self-hosted only. A where's literal past the base type is S108 on bin/ergo and accepted by the
   self-hosted checker (/tmp/lynx-probe.f12 above: bin/ergo 14 × "the constant … overflows int8", EXIT_CODE: 1;
   /tmp/lynx-ergo EXIT_CODE: 0). It is the where's constants only: a plain constant is caught by both.
   Program /tmp/lynx-probe.ov/probe.ergo:

   ```ergo
   // Over is an int8 constant past its top.
   func Over() int8 {
   	let x int8 = 150
   	x
   }
   ```

   `bin/ergo check /tmp/lynx-probe.ov` (cwd lane root): `"diagnostics":[{"code":"S108","file":"probe.ergo","message":"the constant 150 overflows int8 (types.md, Basic types 2)","span":{"offset":75,"length":3,"line":3,"column":15}}]`, `check failed`, EXIT_CODE: 1.
   `/tmp/lynx-ergo check /tmp/lynx-probe.ov` (cwd lane root): `/tmp/lynx-probe.ov/probe.ergo:3:15: error S108: the constant 150 overflows int8 (types.md, Basic types 2)` (and L184 orphan-package, a lint of the lane-root cwd), EXIT_CODE: 1.
2. `check` rewrites source, self-hosted only. On a fresh copy of the Finding 3 program (A, B, C):
   `bin/ergo check /tmp/lynx-probe.rwgo` (cwd lane root): EXIT_CODE: 0, file unchanged (`A{x: 1}`, `A{x: 0}`).
   `/tmp/lynx-ergo check /tmp/lynx-probe.rwself` (cwd lane root): `fixed one-field-key: 1 files rewritten`, then
   `ergo check: 1 packages, 666 files read, 1 rewritten, 11 remaining; …`, EXIT_CODE: 1 (L184 of the lane-root cwd); the file now
   holds `A{1}`, `A{0}`. From the scratch cwd (`cd /tmp/lynx-probe.rwself2 && /tmp/lynx-ergo check .`): the same
   rewrite, EXIT_CODE: 0. No flag asked for fixes, and no `ERGO*` variable was set in the environment.
3. The self-hosted evaluator fails 7 base laws of compiler/check/facts (`/tmp/lynx-ergo test compiler/check/facts --fresh`):
   six with `defect: cannot convert () to int at dense.ergo:354:19` (RefinedBeforeAndEmptyWheresRefused,
   PatternSubjectShapeChecked, LawParamWhereStands, ParamWhereAdmissionStands, OutsideComparisonRefusedAtSide,
   LenMethodIsSubject) and ParseIntReadsDecimal with `defect: unsupported binary operator 14 on () and uint64 at refine.ergo:1125:22`.
4. Self-hosted `ergo test` refuses `-k` and a stored case in `ergo.cases`, and refuses a refined type's `*Where`
   obligation (messages quoted above); bin/ergo runs all three.
5. Wording drifts between the CLIs: "cannot use C as A in the branch's value" vs "in value" (Finding 3), the law
   refutation site 18:11 vs 21:2 (Finding 4).
