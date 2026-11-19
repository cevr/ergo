# regex

A small regular expression engine and a grep over it. `regex PATTERN` prints the lines of standard input that hold a match of PATTERN; `-x` matches whole lines, `-c` prints the count of matching lines, and `-r` runs the reference engine in place of the NFA, and `-g` prints, after each matching line, every occurrence of each named group (`START-END=TEXT`, or `none` when the group took no part). The status is 0 when a line matches, 1 when none does, and 2 on a usage or pattern error. The syntax is literals, `.`, classes (`[a-z]`, `[^0-9]`), `\d` (ASCII digits), `*`, `+`, `?`, counted repeats (`{n}`, `{n,}`, `{n,m}`, at most 1000), `|`, groups, named groups `(?<name>…)` and `\` escapes, over bytes (owner q125: the byte/ASCII subset).

Tag: `default`. It is an original program, not a port. Its goldens were written by hand, and `grep -E` (GNU grep 3) gives the same lines for the cases `match`, `count-whole`, `reference` and `pathological`.

## Layout

The program is a module of packages (`ergo.mod`: `module regex`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `syntax/` | The pattern as a tree. `node.ergo` (the `Node` union, `Class.Has`, `Literal`, `Search`, `Size`), `parse.ergo` (`Parse` by recursive descent over a `*parser`; six typed failures and the named row `SyntaxError` that gathers them), `print.ergo` (`Print`, which parses back), `sample.ergo` (trees and texts from a seed, for the laws), `tests.ergo`; each law stands beside what it is about. It is pure. |
| `engine/` | The domain contract. `engine.ergo`: the operation type `Engine` (`Compile(pattern)` for Whole, `Search(pattern)` for Inside), `Matcher` (`Matches`, `Lines`, laws `Repeatable` and `LinesAgree`), the union `Mode` (`Whole`, `Inside`) and `Select`/`Grep`, which keep the original tree until algorithm selection, compile once and filter a `Seq` of lines. `ergo test` runs these laws in `nfa` and `backtrack`, against the providers declared there. |
| `backtrack/` | The reference engine: it walks the tree with continuations (`func(j int) bool`) and tries each choice in turn. Short, obviously right, and exponential on `(a?)^n a^n`. |
| `nfa/` | The fast engine. `program.ergo`: Thompson's construction into a program of `Inst` (`Byte`, `AnyByte`, `Set`, `Split`, `Save`, `Accept`); `capture.ergo`: the tagged machine for captures. `machine.ergo`: the simulation as a machine, `type Simulation machine[Scan, Signal]`, whose state is the set of instructions it could be at and whose signals are `Read{C}` and `End`; `Step` is `Done` with `false` as soon as the set is empty. Its laws stand beside what they are about: `AgreesWithBacktrack` in `machine.ergo`, `ProgramIsLinear` in `program.ergo`. |
| `cmd/regex/` | The binary. `main.ergo` reads the flags, parses the pattern, and binds `engine.Engine` to `nfa.Engine` (context `Fast`) or `backtrack.Engine` (context `Reference`); it is the only place that chooses an engine. |

## What it shows

- **Typed captures (RC1).** A match records its history: every `Open`/`Close` event of a named group in order (`syntax/capture.ergo`). A group that took no part has no events; one that matched the empty text has an `Open` and a `Close` at one offset. `Occurrences` keeps every occurrence of a repeated group (owner q124); `Last` is the separate last-capture projection that Go's regexp reports. `syntax.Check` is the construction authority: only it makes a `Pattern`, and it refuses what RC3's plan compiler and patterns.md refuse (a repeat whose operand matches the empty text, a class with no byte, any second group of a name, across an `Alt` too, named by its place and text; a repeat that may run more than once whose operand holds two or more groups that no group of the operand holds, named at the repeat, as patterns.md Shapes 4 refuses `((?<K>a)=(?<V>b);)*` and admits `(?<Pair>(?<K>a)=(?<V>b);)*`). A counted repeat is a `Count` node: `Of` and the counts as written, and `As`, the repeat written out by `Counted`, which matching uses. So `(?<X>a){2}` has one group that captures once per copy, a tree that was not checked never multiplies its size by a count, and Parse refuses a repeat whose copies would hold more than 4096 nodes. Check refuses a `Count` whose `As` is not its `Counted`. `backtrack/capture.ergo` is the reference: continuations that return the first history in priority order (Left before Right, one more copy before stopping). `nfa/capture.ergo` is a tagged machine, `type Tagger machine[Tags, Signal]`: ordered threads, `Save` instructions, first visitor wins, Find restarts at each start and cuts threads of lower priority than an accept. `CapturesAgree` compares both for Parse and Find event for event over generated checked patterns (`CaptureSample`), their words (`Witness`) and other texts; `TagWorkIsBounded` counts thread steps; `DateCaptures` is the owner's Date sketch. Go's regexp cannot be the oracle here: an Ergo test never gets `go.Foreign` (interop.md q33); RC3 compares its plans with Go's last-capture projection in Go.

- **Ordinary prefix search.** `syntax.Leading` derives a required leading literal and whether it is the complete pattern. Inside complete literals use `strings.Contains`, without starting the NFA. Other prefixes use `strings.Index` to skip impossible starts, merge each candidate into the live NFA configurations, and accept as soon as the pattern does. Advancing one byte between starts preserves overlaps. Nullable/no-prefix patterns retain the original search expansion; Whole stays anchored. `SearchCompiled` keeps no mutable scan scratch. `Measure` retains the R1 implementation as a selectable reference, with candidate-start and byte-transition counters.
- **Iterator-owned scratch.** `Matcher.Lines` filters a sequence. Each NFA iterator invocation owns two frontier spans and visited-generation marks in `workspace.ergo`. Lines reset counters and advance the generation, not allocate new frontiers; transitions write the other span with indexed writes, not slice assignment or Append. Rollover clears marks in place. `RunSearch` and `RunWhole` report actual starts/transitions; `Storage` counts initialized slots, not host allocations. Standalone `SearchCompiled.Matches` uses private scratch per call. The unchanged `Compiled.Matches`/`Simulation` and backtracker remain references.
- **Search agreement and work laws.** `SearchAgreesWithReferences` compares seeded ASTs/texts with the unchanged Simulation and bounded backtracker. `WorkspaceAgreesWithReferences` adds repeated reset/run sequences, both modes and generation rollover. `SearchTransitionsAreLinear` bounds counted byte transitions on overlapping failed candidates, not wall time. The smallest nullable/overlap/early-accept repros and `testdata/mutants.json` guard the algorithm. Hardware parity and zero match-loop allocation receipts remain separate post-batch-17 measurement obligations, not claims from storage counters.

- **Unions and exhaustive match.** The tree, the instructions, the signals and the parse failures are unions; every function over them names every variant. Trees compare with `==`.
- **Typed failures.** `Parse` fails `SyntaxError`, the named row `Unclosed | Unopened | NothingToRepeat | TrailingEscape | UnclosedClass | BadRange`; the parts of the parser fail the smaller row `nested`. `main` catches the row as one value and describes it with `Describe`.
- **A contract with laws and two providers.** `Engine` states what every engine keeps: a literal matches itself, a star matches the empty text, an Alt is either side, `p+` is `pp*`, a search finds a match inside any text. Both engines' tests run the same checks. The NFA's own law is that it agrees with the reference on every sampled pattern and text (four texts per pattern), and `SamplesMatchSometimes` shows that both answers occur. `ergo test` runs the laws; for each law a mutant of the program fails it (`regex-mutants.json` of the run, 12 of 12 killed).
- **A machine.** The NFA simulation is a machine over a state and a signal, and its input is the program: `Matches` starts it with `machines.Start(Simulation{}, program)`, moves with `machines.Next`, and stops at the first `Done`.
- **Contexts.** The binary chooses the engine by binding a context; the tests compare the two engines through the same `run`, with no mock.
- **Linear time.** `PathologicalPatternIsLinear` and the case `pathological` run `(a?)^30 a^30`, which the backtracker cannot finish in practice.

## Run it

```sh
go build -o bin/ergo ./cmd/ergo
./bin/ergo build examples/regex/cmd/regex -o /tmp/regex
printf 'the cat\nthe dog\n' | /tmp/regex 'c.t|d[aeiou]g'
./bin/ergo test examples/regex/nfa       # and syntax, backtrack, cmd/regex
go run ./scripts/examples regex
```

## Limits found

New gaps (in `gaps-ex-e.md` of the run):

- **G-ex-e-1**: `nfa`'s package function is `Build`, not `Compile`, because `Engine`'s `Compile` provider takes the name.
- **G-ex-e-3**: no exit with a status and no message, so "no line matches" is written to standard error, which grep does not do.
- **G-ex-e-6**: measured on a loaded host before batch 12, `regex -c` is 17x to 24x slower than Go's regexp: each step of the value-state machine allocates.

Gaps that other lanes found, met here too:

- A byte has no conversion to text (G-ex-d-1): `ByteText` slices a 256-byte table, and the parse failures carry the source text of the operator or range.
- A property test cannot choose its generator (G-ex-d-4): the laws take an `int` seed and build trees with `Sample`.
- Closed in L9: G-ex-e-2. A function on an operation type is a dot call: `Grep` calls `Engine.Compile(…).Filter(lines)`, and `Filter` is a function on `Matcher`.
- Closed in batch 13: G-exup-1. `ergo test` runs `Engine`'s and `Matcher`'s laws in the providers' packages, so `checks.ergo` and the tests that restated the laws are gone; `nfa.NewCompiled` builds each `Compiled` the `Matcher` law runs against.
- A machine's state is a union (G-ex-c-16; measured: a record is S108 "a machine's state type must be a union"): `Scan` is a union of one variant.

Closed in batch 12: G-ex-e-4 (S2: `slices.Repeat`), G-ex-e-5 (W2: a pure function that appends has no hidden environment), G-ex-c-14 (L2: `fails SyntaxError`), G-ex-d-5 (W3: `Node` has `==`, `syntax.Equal` is gone), G-ex-d-11 (V2 and V4: the machine's input is the program, `machines.Start`/`machines.Next`), G-ex-b-2 (T3), and the property tests that restated the laws (V1: the laws run, with the tests' steering moved into them).
