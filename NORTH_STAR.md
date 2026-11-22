# North star

Ergo is a general application language for servers, tools, terminal and graphical programs and games. It has Go's simplicity and fast native builds, makes Effect's guarantees part of the language (typed failures, dependencies, cancellation, completed cleanup, owned lifetimes), and adds algebraic data, laws and machines. It has its own syntax and compiles to native Go executables through Go's toolchain, runtime and libraries. `.ergo` is its source format and `ergo` its command. Three aims run through every construct, unordered: traceability and observability; laws and proofs; agent interpretability, so that an agent reads a program's contracts from its source and from the one checked model that the CLI and MCP report. They are language concerns.

## North stars

Six principles, in order: when two pull apart, the higher wins.

1. **Guarantees.** A checked contract (a failure row, a requirement, ownership, cancellation, cleanup, a law) is never removed to gain anything below it. The illegal states a contract covers cannot be written in checked source. Unsupported or foreign behaviour is a diagnostic or an explicit trust, never admitted in silence.
2. **Composability.** A feature composes when a value of it can be named, passed, returned, stored, made generic, nested and combined with another of its kind, by the same rules everywhere, and doing so loses no row, owner, law or instruction. A declaration form is sugar for a value an ordinary function could build. A refusal names the guarantee it protects, or is a listed gap.
3. **Consistency.** One idea has one spelling and one rule set, and a hole gets one rule across the language, not a construct-local fix. Where two forms stay, the spec states the rule that chooses between them, and the conversion is one call. Std and the prelude follow the rules a user package follows. Consistency is with the language as it should be: a prior is reopened when a change serves these principles better.
4. **Simplicity.** A small set of regular concepts, readable local control flow and predictable costs. Code reads expressive, declarative and explicit, and signatures read with Go's simplicity while they keep their checked meaning. Simplicity does not mean removing abstractions so that every application repeats them.
5. **Performance.** Ergo is as fast as the Go floor, then lowers the floor by any lever: SIMD, the fork of the Go compiler, the IR path. The floor is the fastest Go one would write for the job. Costing more than hand-written Go doing the same work is a bug; above the floor it is a bug with an owner until Ergo reaches it. A feature that is not used costs nothing in code, initialisation or binary size. A lever never changes a result: a program built with stock Go is correct and gives the same outputs, and each lever rests on a proof, on a law with its evidence, or is a hint whose removal changes no result. Build, check and test speed count as well as run speed.
6. **No ceremony.** Last where the ceremony is a written contract: a signature clause is never elided. First where it carries no contract: a closure that only forwards, a restated law, a type argument the checker can infer.

## Tiebreaks

These apply the order to recurring cases; none reverses it.

- **Explicit local signatures** beat **inference**: every function writes its needs, failures and its given, gives, keeps and takes clauses; an unwritten clause is the empty clause; the checker checks each body against its own signature and never infers a clause; `ergo fix` writes a missing one. Agents write most code; explicitness serves them.
- **Explicit contracts** beat **terse syntax**: shorter syntax that hides a requirement, a target restriction or a foreign trust is refused.
- **A small regular language with deep libraries** beats **one-to-one API syntax**: a shared mechanism comes before a special compiler operation, and a library feature earns its interface by simplifying two unrelated callers.
- **Go idioms** beat **novel notation**: start from Go's spelling and shape; depart only where a principle gains.
- **Syntax for compiler-known constructs** beats **special-cased library items**: where the compiler must know a meaning, it is syntax or a predeclared name. No library item is recognised by identity, in checking, lowering, optimisation, evidence or tooling.
- **A primitive function plus library** beats **a construct that fails the guardrail or portability test**. A construct uses a keyword or block form distinct from dot chaining; a dot or pipe form is always library.
- **Laws** beat **API resemblance**: a provider is admitted by its laws and the conformance corpus.
- **Completed owned cleanup** beats **deadline punctuality**: a timeout may wait for cooperative shutdown; an early return needs a surviving owner.
- **Truthful limits** beat **feature parity**: an unsupported operation is a diagnostic until a provider proves its contract.
- **Capabilities as services a context provides** beat **built-in providers**.
- **Measured evidence** beats **familiar names**: similar names and copied tests prove no parity.
- **Structural correctness** beats **fast move-in-place**: fix the cause.

## Owner rules

- Go is the only target; any other target is a diagnostic. Effect is prior art for the guarantees, not a runtime, and TypeScript meets Ergo only as a peer on a wire. Ergo shares Go's runtime and interop, not its grammar.
- IR is the only build path: an unsupported construct is a work item, never a fallback to emitted Go source. No build stage repeats work another stage did. The fork's patch stays small enough to rebase: our code in new files, thin hooks in Go's compiler and runtime files, each new IR form mapped onto an existing gc node kind; what can be decided before gc is decided in the lowering.
- A speed lowering keeps its reference lowering selectable, and a seeded, replayable property that reaches every branch proves the two equal.
- Evidence is reported as it is: "proved" only when a proof discharges the obligation, and a passing finite law suite is "tested". Tested evidence never changes emitted code; proved and validated evidence may ([facts](docs/spec/facts.md#evidence)).
- Ergo has no nil or null. Absence is `Option`; a failure is a named type in a row, never an error string.
- The standard library has no privileges. No checker rule, lowering, optimiser, cache or tool keys on a std name or on std membership; anything std does, a user module does through the same written mechanism, and std's speed comes from Ergo alone. `trust go` binds an external Go library for any module alike. The predeclared names and the seam by which the toolchain finds std are the only lists.
- Std takes Effect's behaviour and guarantees and Go's names and conventions. It uses Ergo's constructs where Effect works around TypeScript, states laws on every operation type and family of pure functions, and aims below Go's own std where Ergo's guarantees allow, with Go's behaviour as the oracle. From any source, Ergo takes the intent and purpose, never a workaround.
- `unsafe` appears only in listed bodies (`internal/residue/testdata/unsafe.txt`), each with its invariant and the law or test that holds it; Ergo source has no unsafe block. Where laws prove an unsafe operation sound, the same mechanism is open to user code. A SIMD kernel has a scalar Ergo reference and a law that the vector body equals it, and a stock build runs the reference.
- A userland provider implements a construct's meaning through the public provider boundary, admitted by its laws and the conformance corpus. Ergo's own runtime is the first provider; the compiler dispatches to no built-in engine.
- Feedback is a product goal: a cold build of a real server, after download, under one second; a warm no-change build under one millisecond; a check or a test never waits on a Go build it does not need.
- No compatibility before release: a renamed form has one spelling.

## v1

v1 is done when the decided language is the only one `ergo` accepts, and `fmt`, `check`, `build`, `run` and `test` work on it through the IR path on Linux and macOS. Laws run with generated inputs and shrinking. Resources, borrows and captures are checked. Interruption, masking, task context and defects lower. Go interop covers imports, host calls, callbacks and generated C bindings. Codecs derive with no reflection. Refinements and construction authority hold, and a function parameter with a row can be pure. Std covers the modules the examples call and the metric core, with no hand-written Go bodies beyond the runtime provider. Isolated, supervised processes run: a needs row is a process's whole permission, it restarts under its supervisor, step, byte and time budgets bound it, and a child OS process is the hard wall. The language server and `ergo mcp` (over stdio through each generated CLI) give diagnostics, hover with rows, go-to, references, rename and fix-its. The example programs (a GUI, a terminal UI, a game, a compiler, a server, CLIs) build, run and pass their tests and laws. The compiler is self-hosted in stages, each one byte-identical to the Go compiler on the corpus and no more costly. v1 closes with a full verification on both.

After v1: the proof tier, typed Luau extensions, lint traits, a transactional memory library, call diffs, distribution.

## Rejected

| Candidate | Why it stays rejected |
| --- | --- |
| Kernel, freestanding or hard real-time execution | outside an application language's scope |
| A well-known keyword, such as `else`, with a new meaning | the reader's knowledge misleads |
| A construct that looks like ordinary dot chaining | a construct is visually distinct; dot and pipe forms are library |
| A provider that must share Effect's API | a provider is admitted by laws |
| Host type declarations as proof of foreign behaviour | breaks **Guarantees**: foreign facts are explicit ([interop](docs/spec/interop.md#foreign-facts)) |
| A platform that owns every capability | capabilities are separate services a context provides |
| An authoritative graph database in place of `.ergo` source | the source is authoritative |
