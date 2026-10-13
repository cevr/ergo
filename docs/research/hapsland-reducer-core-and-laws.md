# Hapsland: a reducer core, its laws and its simulation

Status: research record for the wf10 `hapsland` spike, 2026-10-13. It changes no compiler or runtime behaviour. The only executable addition is [`examples/advice-quiescence.ef`](../../examples/advice-quiescence.ef), which runs on today's checker. Every recommendation below is a candidate for the unit it names; none is decided here.

Owner request (2026-10-13, verbatim): "id like you to spike https://github.com/dearlordylord/hapsland".

## Decisions in brief

| Question | Classification | Feeds | Strongest evidence |
| --- | --- | --- | --- |
| Q1 Laws: a mutant that each law refutes | **BORROW** as an admission rule for the law corpus | #125 (L2), #145 (M4a), #124 | Hapsland's gate refuses a law set unless every law refutes a compiling mutant (`check-progress.mjs:185`). In the experiment, seven mutants were each refuted by exactly their own check on Go and JS, and an eighth survived and exposed an unpinned branch ([mutants](#mutant-results)). |
| Q1 Laws: premises on conditional laws | **BORROW** premises as a named part of a law | #125 (L1, L6) | Hapsland states each liveness premise as a typed hypothesis and names what the host must do (`progress-proof/LAWS.bend:61-71, 87-105`). spike-laws has only a proposed filtering guard (its Q9). |
| Q1 Laws: laws over production transitions | **BORROW** as a rule | #125 (L6), #145 | Hapsland's proof drivers import the production modules (`progress-proof/core.bend:1-7`). A separately written model is labelled "tested model" (agent-flow-bend `README.md:59-60, 104`). |
| Q1 Laws: the LAWS/PROOF split, "tested, not proved" | Split: **BORROW** isolation only. Proof terms: **REJECT**. Reporting: Effra already has it. | #125 | Most of Hapsland's `PROOF.bend` entries are `{==}` normalisations of closed instances (`PROOF.bend:21-34`). Effra keeps "tested, never proved" (NORTH_STAR.md:52). |
| Q2 An ordered output stream with three kinds | **BORROW** the classification, **REJECT** a list on decisions for now | #3, #47, #120 (not M2–M7) | `Canonical.Output` distinguishes requested actions, established facts and policy decisions (`Canonical.bend:499-502`). Effra's `decision<S, O>` carries output only on `done`. |
| Q2 The event budget as a termination measure | **BORROW** as a pattern plus a law | #143 (M2), #145 (M4a) | Runs today as `BoundedQuietRound`. Its law refutes the "budget not spent" mutant m6. |
| Q2 Terminal phases that self-loop | **BORROW** as a derived plan fact plus a law | #145 (M4a), #149 (M7) | `Bounded.Spent => ignore` runs today. Mutant m7 (`reject`) is refuted. |
| Q2 "Native supplies facts, the core decides" | **BORROW** as a guide pattern | #149 (M7) | The step in `advice-quiescence.ef` is pure, and the host's measurements arrive in the event. |
| Q2 Source-free replay through the production reducer | **OPTIONAL INTEGRATION** | new follow-up against #3 and #47 | Hapsland's dashboard replays recorded events through the compiled production step (`agent-flow-viz/src/canonical-replay.ts:288-296`). |
| Q3 Deterministic simulation | **BORROW** seeded scenarios and fault schedules as data. **DEPEND ON** spike-laws' runner. **REJECT** recorded-input replay for now. | #124, #150 | Hapsland's simulator orders work by time, then insertion order (`Scheduler.bend:6-9`). Effra's Go `TestScheduler` uses the same order (`runtime/effra/scheduler.go:40-45`), but JavaScript release order is unspecified (`docs/testing.md:32`). |
| Q4 Live Hapsland review of Effra lanes | **OPTIONAL INTEGRATION**; owner question, recommend not now | — | Go is reviewed for type declarations only, `.ef` needs a new adapter, and review sends code to a paid external classifier ([owner questions](#owner-questions)). |
| Q5 Effect 4 corpus | **REJECT** as conformance corpus | — | Hapsland has no license and no behaviour tests of Effect. Its Effect use is application code on 4.0.0 plus `effect/ai`. |

## The source and its pin

- **Repository.** [dearlordylord/hapsland](https://github.com/dearlordylord/hapsland) at `a0773f79ffa4babdba219c773832fa3a61cc803c` ("Reset preparation miniature after its operation completes"), cached on 2026-10-12 at `~/.cache/repo/dearlordylord/hapsland`. Every `path:line` below is at this commit, relative to the repository root unless a package is named.
- **License.** None. `gh api repos/dearlordylord/hapsland --jq .license` printed `null` on 2026-10-13, and the tree has no LICENSE file. This note and the example re-express ideas in Effra's own words and code. No Hapsland source or prose is copied. Bend identifiers appear only as cited names.
- **How each claim was established.**
  - **[read]** means established by reading the source at the pin.
  - **[ran]** means established by running a command, which is quoted.

  The Bend 2.0.36 toolchain that Hapsland pins (agent-flow-bend `package.json`, `hapsland.toolchain`) is not installed on this machine (`which bend` printed nothing). No Hapsland check was run, so every Hapsland claim below is [read]. Every Effra claim about the experiment is [ran].
- **Two readings were delegated** and then spot-checked against the source:
  - monkey-business, the dashboard replay and the product docs, with spot checks of `Scheduler.bend:1-40`, `Random.bend:15-32` and `Engine.bend:311`;
  - the product shape, the ledger and the methodology, with spot checks of the ledger at TS-009b and of `AGENTS.md:110-113`.

### Files read

| Area | Paths |
| --- | --- |
| Reducer core | `packages/agent-flow-bend/{Quiescence,Canonical,ImportGraph,EditHistory}.bend`, its `README.md` |
| Laws and proofs | `packages/agent-flow-bend/{LAWS,PROOF}.bend`; `import-graph-proof/LAWS.bend`; `progress-proof/{LAWS,core}.bend`, `mutants.json`; `journey-proof/LAWS.bend` (header); `scripts/check-progress.mjs` |
| Simulation | `packages/monkey-business-bend/{Scheduler,Random,Engine,QuietScenario}.bend`, its `README.md`; `packages/monkey-business/README.md` |
| Boundary and product | `docs/typescript-decision-boundary-ledger.md`, `docs/testing-matrix.md`, `docs/adding-language-support.md`, `docs/review-providers.md`, `README.md`, `AGENTS.md` |

### What Hapsland is, with corrections to the brief

The brief's reading holds, with six corrections and sharpenings, all [read]:

1. **There is no separate TypeScript simulator.** The public monkey-business `Run` executes JavaScript that the Bend compiler emitted from `NativeRun.bend` (`packages/monkey-business/src/native-run-host.ts:1`; monkey-business-bend `README.md:20-38`). So "TypeScript against Bend" means three builds of one Bend source: native C, emitted JavaScript and the public TypeScript API.
2. **Most of `PROOF.bend` is proof by evaluation.** Each top-level quiet-round law is a closed equality, such as one input tuple and its expected decision (`LAWS.bend:77-98`). Its proof is `{==}`, which normalises both sides (`PROOF.bend:21-34`). That is a kernel-checked unit test. The quantified theorems, with `for` binders, are in `import-graph-proof/`, `progress-proof/` and `journey-proof/`.
3. **The event budget `4 × work + 2` and the terminal self-loop are stated in the package README** (agent-flow-bend `README.md:33-39`), and the budget is defined at `ImportGraph.bend:896-897`. `docs/advice-progress-laws-draft.md` states the progress premises in Russian (`:33-50`).
4. **The exact phrase "tested, not proved" does not occur.** The nearest wording labels models: "a separate tested model" (`README.md:59-60`) and "Other aggregate events remain tested models" (`README.md:104`). It also scopes claims: the journey proof does not prove arbitrary fan-out or eventual agent receipt (`README.md:296-300`).
5. **The BORROW / DEPEND ON / OPTIONAL INTEGRATION / REJECT methodology** lives in a sibling repository that is not public here. Hapsland's `AGENTS.md:110-113` only requires it. This note applies the four labels by their plain meaning.
6. **Hapsland reviews Go type declarations only.** Functions and methods are outside its Go profile (`README.md:262`; `docs/adding-language-support.md:153-154`).

## Q1. Laws (#125)

### What Hapsland does

- **Statement and evidence live in separate files.** A law states a typed proposition in `LAWS.bend`, optionally with universally quantified binders (`for x: T`) and hypotheses (`for h: {… : Bool}`). Its evidence is a term in `PROOF.bend`, checked by the BendTT kernel, and for the import graph re-checked with `--verdict` (agent-flow-bend `package.json`, `test` script). [read]
- **Literal instances are falsified first.** The progress gate builds closed instances of each law from fixed seeds and sizes and checks them before any proof. A planted lifecycle bug must be caught at that stage (`scripts/check-progress.mjs:170-177`). [read]
- **A law must refute a mutant.** `mutants.json` pairs each law with a one-site source edit. The gate requires, for each law:
  - every law has a mutant (`check-progress.mjs:185`);
  - the edit site occurs exactly once;
  - the mutant compiles (`:244`);
  - the literal witness fails on the mutant (`:248`);
  - the isolated proof is refused at the law's own location, or at a named shared lemma (`:254`).

  The README restates the rule (agent-flow-bend `README.md:253-259`). The content-isolation projector has the same gate over seven laws (`README.md:197`). [read]
- **Progress laws carry premises.** Examples:
  - `runnable_advice_reaches_handoff` takes a hypothesis that the lease is runnable, and its comment names freshness and a responsive writer as host obligations (`progress-proof/LAWS.bend:61-71`);
  - `every_responsive_completion_order_resolves` takes a typed `Responsive` witness and a count equality, and says that no terminal conclusion is assumed (`:87-105`);
  - the import-graph termination theorem holds for any event list plus a fallback event, and excludes a command that never returns (`import-graph-proof/LAWS.bend:92-111`).

  [read]
- **Laws are stated over production transitions.** The progress drivers "call the production transitions" (`progress-proof/core.bend:6-7`). The journey laws import `../Canonical.bend` (`journey-proof/LAWS.bend:4`). The simulator drives `Canonical.step` (monkey-business-bend `Engine.bend:311`). A model that is not production is labelled as such (agent-flow-bend `README.md:59-60, 110-111`). [read]

### Recommendations to the spike-laws unit

These are against spike-laws `docs/research/laws.md` at its committed head `603fcacc`, cited by section because that worktree has uncommitted edits in progress. The committed note never mentions a premise, and it mentions mutants once, where RS1's causal mutants become ordinary refutations (§7). It has no rule that every law must refute a mutant. Each item can be taken or rejected on its own.

1. **R1. Mutant admission for the law corpus (take).**
   - **The rule.** Every law that Effra itself ships must have at least one checked-in, compiling mutant that the law refutes. That covers the RS1 runtime laws, the machine D-laws and the conformance laws.
   - **What the runner checks.** The unmutated program passes, the mutant checks, and the named law refutes it, on both targets. A refutation by another law does not count.
   - **Where Effra already does this.** RS1's causal mutants (`docs/research/lawful-runtime-contract.md:137-146`) and statecharts §5's provider mutants already follow the pattern, but as fixtures, not as a rule over every law.
   - **Why it matters.** A law that refutes no mutant is vacuous or redundant. The rule also catches the vacuous guard that spike-laws Q9 worries about.
   - **For user programs,** offer `ef test --mutants FILE` as opt-in, not as a gate.
   - **Unit.** L2 (runner), with the corpus rule in M4a (#145) and #124.
2. **R2. Premises are part of a law, not a filter (take).**
   - **The form.** A law may name its premises, for example `law terminates(…) given responsive(…)`. Inspection and receipts show the premises, so a receipt reads "tested under: the host answers every command".
   - **Two kinds of premise.**
     - A *data premise* restricts the quantified inputs. Prefer satisfying it by construction: quantify over a reparametrised domain, as `waitingKeepsStart` does with `now = from + offset % window`. Discarding cases is the fallback, under Q9's guard floor (§9, vacuous passes).
     - A *host premise*, such as "every command eventually receives its fact", cannot be generated. It is recorded beside the receipt as an assumption, in the trusted category's vocabulary, never as tested.
   - **Unit.** L1 for the declaration, and L6 for machine liveness.
3. **R3. A transition-law form on machines (take).**
   - **The gap.** spike-laws §1.6 admits only invariants over reachable states, with one State parameter. Every Hapsland quiet law, and five of the six checks in the experiment, are *transition laws*: given a pre-state and an event, the decision has a shape.
   - **The form.** Admit `law name(state: S, event: E)` on a machine, checked over generated pairs, and optionally restricted to reachable states.
   - **How a body tests a decision.** Its body matches the decision with ordinary `match`, because a decision is neither comparable with `==` (EF106) nor constructible outside a decision-returning function (EF143). See [friction](#friction-found-writing-the-example) F3 and F4.
   - **Unit.** L6.
4. **R4. A bounded-liveness form (take).**
   - **The gap.** Termination within an event budget is neither an invariant nor a transition law: "from any state with measure m, every run of m + 1 events reaches a terminal phase".
   - **What runs today.** Effra has no sequence type (#120), so the experiment drives a seeded event stream. That is the same device as Hapsland's "event list plus fallback" (`ImportGraph.bend:950-954`).
   - **The form.** Admit `law name(state: S) within measure(state) + 1` on a machine, generated like §1.6's event sequences, with a trace counterexample.
   - **Unit.** L6, and M4a for the D5-based terminal row.
5. **R5. Laws bind the production declaration (take; spike-laws already holds this for satisfactions).**
   - A law's subject is always the declaration its satisfaction or machine binds, by binding identity, as spike-laws §1.8 does. A machine law runs the machine's own step.
   - **A guard to add in L6:** a machine law's runner calls the plan's step callable, never a second function with the same signature.
   - A separately written model may carry laws of its own, but its receipt names the model as the subject, so inspection never presents model evidence as production evidence. That is how Hapsland labels `Lifecycle.bend`.
6. **R6. Keep proofs out (take; it confirms spike-laws §2.9).**
   - **What Hapsland's proofs mostly are.** Most of its proof volume is closed instances decided by evaluation. In Effra a closed law decided by evaluation is simply a test case with a budget of 1, and its honest status is `tested`.
   - **The quantified theorems** need a dependent kernel, Bend's BendTT re-checked by Lean, and Effra has no proof checker (spike-laws §2.9).
   - **What to borrow is the reporting shape, not the kernel.** That is the scope statement ("does not establish …") that Hapsland writes beside each proof.
7. **R7. Explicit regression examples are the durable counterexample (take; it confirms spike-laws Q6).**
   - The experiment's survivor m8 is the case. No generated domain in the six checks covers a clock that runs backwards, and none of Hapsland's five quiet laws does either: none has `now` below the start (`LAWS.bend:77-98` against `Quiescence.bend:23-28`).
   - An explicit example on the satisfaction pins that branch. Mutation is how you find that it needs pinning.

### The experiment's laws under the spike-laws shape

`advice-quiescence.ef` states each law as a `test_` function. The test runs a seeded sweep of 200 cases (`sweep`, Park–Miller generator, root seed 0) and reports the first refuting seed. Below, each check's shape under spike-laws is written in the provisional spelling (#135), with `and`, `or` and `not` as spike-laws Q9 proposes. Generators for the reparametrised domains are structural over `i64`, `bool` and `Idle`.

| Check (`advice-quiescence.ef`) | Re-expresses (Hapsland, [read]) | Shape under spike-laws (provisional) | Mutant it refutes |
| --- | --- | --- | --- |
| `activityKeepsActive` | `quiet_round_begins_only_when_quiet`, `LAWS.bend:77-78` | `law activityKeepsActive(now, window: i64, idle: Idle)` on `QuietRound`: `calm(idle) or match intervalStep(Interval.Active {}, Observation.Tick(now, window, idle)) { ignore => true … => false }`, a transition law (R3) | m1: activity opens an interval |
| `firstCalmOpens` | `quiet_round_starts_at_first_quiet_observation`, `:80-81` | `law firstCalmOpens(now, window: i64)`: the calm tick from `Active` decides `enter Interval.Quiet { from: now }` (R3) | m2: the interval opens at `now + 1` |
| `waitingKeepsStart` | `quiet_round_waits_before_deadline`, `:83-88` | `law waitingKeepsStart(from, offset, window: i64) given window > 0`, with `now = from + offset % window`: `stay` with the same `from`. The data premise is satisfied by reparametrisation (R2). | m3: waiting renews the start, so a continuously quiet round never retires |
| `deadlineRetires` | `quiet_round_expires_at_deadline`, `:90-95` | `law deadlineRetires(from, late, window: i64) given window > 0 and late >= 0`: `done from` at `now = from + window + late`. The boundary `late = 0` comes from the generator's boundary table. | m4: `>` for `>=` at the deadline |
| `activityBreaks` | `quiet_round_activity_breaks_interval`, `:97-98` | `law activityBreaks(from, offset, window: i64, idle: Idle) given not calm(idle)`: `enter Interval.Active` (R2, R3) | m5: activity ignored while quiet |
| `budgetTerminates` | `import_graph_zero_event_fuel_is_terminal` and `import_graph_responsive_termination` (`import-graph-proof/LAWS.bend:81-111`), the README's self-loop (`README.md:39`) | `law budgetTerminates(start: Bounded) within budget(start) + 1` on `BoundedQuietRound`, plus a terminal-row law: `Spent` decides `ignore` for every event (R4) | m6: the budget is not spent; m7: the terminal phase rejects |

### Mutant results

Each mutant is a one-site edit of a scratch copy of the example. The edit site must occur exactly once. The mutant must check, and then it runs under `ef test` on both targets. The script, the mutant table and the full output are in `/home/exedev/.cache/baton/wf10/hapsland/` (`mutants-1.txt`); the table below is that output. [ran]

```
for each mutant: bin/ef check advice-quiescence.ef
                 bin/ef test advice-quiescence.ef --target go
                 bin/ef test advice-quiescence.ef --target js
```

| Mutant (edit) | `ef check` | Go: exit, refuted by | JS: exit, refuted by |
| --- | --- | --- | --- |
| m1 `else { ignore }` → `else { enter Interval.Quiet(now) }` (Active tick) | exit 0, checked | 1, `test_activity_keeps_active`: received "refuted at seed 1" | 1, same, seed 1 |
| m2 `enter Interval.Quiet(now)` → `enter Interval.Quiet(now + 1)` (Active tick) | exit 0, checked | 1, `test_first_calm_opens`, seed 1 | 1, same, seed 1 |
| m3 `stay state` → `stay Interval.Quiet(now)` (`quietTick`) | exit 0, checked | 1, `test_waiting_keeps_start`, seed 1 | 1, same, seed 1 |
| m4 `now - from >= window` → `now - from > window` | exit 0, checked | 1, `test_deadline_retires`, seed 6 | 1, same, seed 6 |
| m5 `else { enter Interval.Active {} }` → `else { stay state }` (Quiet tick) | exit 0, checked | 1, `test_activity_breaks`, seed 1 | 1, same, seed 1 |
| m6 `spend(interval, left - 1, …)` → `spend(interval, left, …)` | exit 0, checked | 1, `test_budget_terminates`, seed 2 | 1, same, seed 2 |
| m7 `Bounded.Spent => ignore` → `Bounded.Spent => reject` | exit 0, checked | 1, `test_budget_terminates`, seed 2 | 1, same, seed 2 |
| m8 clock-regression branch `enter Interval.Quiet(now)` → `stay state` | exit 0, checked | **0, survives** | **0, survives** |

What the matrix shows:

- **Each check refutes its own mutant and no other.** Every refuted mutant failed exactly one check, the one named in its row, so each check passes Hapsland's admission rule (R1).
- **Go and JavaScript agree on every verdict and every refuting seed.**
- **m8 survives,** which is the expected result. It changes only the branch for a clock that runs backwards, which none of the six checks pins, and none of Hapsland's five quiet laws pins either (R7). Under R1 it is a finding: a survivor names behaviour that no law states.
- **This is tested, not proved.** Each check ran its 200 cases at root seed 0, and a different defect could need more cases or an explicit example (spike-laws §2.11).

## Q2. Machines and statecharts (#46 landed; #143–#149 open)

Hapsland's production core is a pure reducer. `Canonical.step` returns either an advanced state with an ordered list of outputs, or a rejection with a reason (`Canonical.bend:515-517`). Every accepted transition passes a whole-state invariant check, and a violating post-state rolls back to the original state as `InconsistentLedger` (`Canonical.bend:4296-4332`). Effra's counterpart is a step returning `decision<S, O>`: `enter`, `stay`, `ignore`, `reject` or `done`.

| Hapsland element [read] | Effra today | Gap | Unit | Classification |
| --- | --- | --- | --- | --- |
| **Ordered output stream with three kinds.** `ActionRequested`, `EventEstablished` and `PolicyDecided` (`Canonical.bend:499-502`). Consumers run the requested actions and react to facts without reapplying state changes (agent-flow-bend `README.md:48-50`). | `done output` is the only output, published once after cleanup ([provider contract](../specs/machine-provider-contract.md), line 88). Requested work is the state's entry work, and the provider derives observations of `enter` and `stay`. An effectful step may also call services directly (NORTH_STAR.md:40). | A pure step cannot emit an ordered list of facts or requests. There is no sequence type (#120). Quiet ticks in `Active` that change nothing are `ignore` in the example, where Hapsland emits an established "busy" fact (`Canonical.bend:933-936`). | None of M2–M7. It belongs to the provider contract (#3) and runtime (#47), and needs #120. | **BORROW** the three-way classification of a provider's step observations: requested work (entry start), established fact (`enter`/`stay` committed) and policy decision (`done`/`reject`). **REJECT** a general output list on `decision` until #120 lands and two callers need it: it would duplicate entry work and make lowering costlier (M6). |
| **Event budget as a termination measure.** `2 + 4 × work` events (`ImportGraph.bend:896-897`). At zero the graph is forced terminal (`:913-943`). Termination is proved for every finite profile (`import-graph-proof/LAWS.bend:105-111`). | Expressible today as a delegating wrapper machine: `BoundedQuietRound` in the example. | The wrapper is monomorphic, since user generics are EF127 (F7). The plan flattens the inner machine, so `ef graph --kind machine` shows only `Counting` and `Spent` (F8). The lift of inner decisions is unchecked (F9). | M2 (#143): the wrapper is a parent with one region (`region Counting.interval QuietRound`), whose plan facts and lift rules close F8 and F9. M4a (#145): the termination law (R4) with mutant m6. | **BORROW** as a pattern plus a law. No budget syntax. |
| **Terminal phases self-loop.** A terminal graph returns itself with no command (`ImportGraph.bend:913-925`; agent-flow-bend `README.md:39`). | Both forms exist. `done` is provider-terminal (statecharts law D5: later sends observe `Stopped`), and an absorbing state answers `ignore`: `Bounded.Spent` in the example. | The plan does not mark absorbing variants, so inspection cannot show them and no law row covers them. | M4a (#145): a row "an absorbing variant decides `ignore` for every event", with mutant m7. M7 (#149): a guide section on choosing `done` or an absorbing state. The plan fact (every arm of a variant is `ignore`) is derivable with no syntax; it extends #46's plan facts. | **BORROW**. **REJECT** a `final` keyword: it is already an EF002 statechart word (`docs/specs/state-machines.md:147`). |
| **"Native supplies facts, the core decides."** The quiet decision takes four idle facts, a clock reading and a window (`Quiescence.bend:3-4`). Ledger TS-009b keeps timers, clocks and configuration in TypeScript and the elapsed-time decision in Bend (`docs/typescript-decision-boundary-ledger.md:208-216`). | A pure `fn` step is already checked effect-free. The example's facts arrive in `Observation.Tick`, while `machine-breaker.ef` shows the effectful alternative. | Nothing in the language. What is missing is guidance and an inspectable account of which inputs are host-measured. | M7 (#149): the "facts in events, decisions in steps" pattern with this example. | **BORROW** as guidance. **REJECT** requiring pure steps, since the owner admitted effectful steps (NORTH_STAR.md:40). The decision-boundary ledger is application practice, not language. |
| **Source-free replay through the production reducer.** The dashboard replays recorded source-free events through the compiled production `Canonical.step` (`agent-flow-viz/src/canonical-replay.ts:7-17, 288-296`, via `canonical-policy/src/canonical/canonical-boundary.ts:40-46`). The projection is a lens, "not a second reducer" (`agent-flow-projection/README.md:12-28`). | `ef graph --kind machine` projects the static plan. A pure step is an ordinary exported function on both targets, so any host can call it. The example's `trace` replays a seeded run identically on Go and JS. | No machine event-log format, no provider-recorded trace and no replay tool. | None of M2–M7. New follow-up against #3 (provider observation) and #47. | **OPTIONAL INTEGRATION**. Borrow the rule that a replay calls the compiled production step and never a reimplementation. |

## Q3. Runtime laws and testing (#124, #150)

### What monkey-business does [read]

- **Virtual clock.** Time jumps from event to event. The scheduler's queue is ordered by time, then by insertion order (`monkey-business-bend/Scheduler.bend:3-9`), and taking an entry advances `now` to its time (`:34-37`). There is no wall clock (monkey-business `README.md:21`).
- **Seeded workloads.** xorshift32 streams are seeded by hashing a stream name with the run seed (`Random.bend:17-30`; `Session.bend:191-207`). The seed and the algorithm name are recorded in the replay (`monkey-business/src/index.ts:69-71, 189-200`).
- **Faults are explicit timed controls, not random draws:** outcome mixes, credential loss and restore, request interventions and suspended arrivals (monkey-business `README.md:202-204, 354-366`). A named fault stream is created (`Random.bend:29-30`), but no consumer of it was found.
- **Exact replay re-executes recorded inputs.** It refuses a mismatched logic identity, sequence or timeline (`index.ts:599-645`), and the logic identity is a SHA-256 over the Bend sources and adapters (`monkey-business-bend/build-run.mjs:9-48`). Checkpoints are timeline coordinates, not state snapshots (monkey-business `README.md:87`).
- **Targets agree by whole-vector equality.** Native C and emitted JavaScript run the same scenarios, and the test requires equal case vectors (`native-run-conformance.test.ts:46-60`).
- **No interleaving exploration and no shrinking.** The docs disclaim "every possible interleaving" (monkey-business `README.md:313-315`) and any "Cartesian campaign" (`:326`). Failures surface as assertion diffs.

### Effra's comparable machinery and the gap

| monkey-business | Effra | Gap and recommendation |
| --- | --- | --- |
| Virtual time, ordered by (time, insertion order) | Go `TestScheduler`: "a serialized virtual timer driver", timers ordered by deadline and registration sequence (`runtime/effra/scheduler.go:40-45`). JS: the scheduler-backed clock fixture on Effect's scheduler ([docs/prototype.md](../prototype.md), execution section). | **For #150:** Hapsland's total order is what makes its replay exact and lets it compare targets by equality. Effra's semantic contract is a partial order (RS1 traces, `lawful-runtime-contract.md:104-109`), and the release order of several waiters is unspecified (`docs/testing.md:32`). Recommendation: keep the partial order as the semantic contract, and consider pinning the test scheduler's tie-break on both targets to (deadline, registration sequence), which Go already uses. A seeded RS1 run then replays exactly on each target, and cross-target comparison stays modulo the partial order. |
| `advance` returns idle, time limit or event limit (`NativeRun.bend:7288-7293`) | The quiescence barrier and `Scheduler.advance` (GLOSSARY.md:232; `docs/testing.md:32`) | Equivalent. Effra's barrier is stronger: a wake in flight is not idle. No change. |
| Physical callback delivery yields a checkpoint before its logical event (monkey-business-bend `README.md:32-38`) | Latch handoff: the signaller keeps its turn, and waiters resume on their own turns (GLOSSARY.md:234) | Equivalent in spirit: both fix where an outside callback becomes a logical step. No change. |
| Seeded workloads, seed recorded | spike-laws' runner: per-law seeds from a fixed root seed, recorded in receipts (laws.md §2.5) | **DEPEND ON** spike-laws L2. RS1 scenario parameters, such as resource counts, delays and failure placement, should be generated by that runner with the seed in the receipt, instead of a fixed set of hand-written programs. |
| Fault schedules as explicit timed controls | Fixture providers are ordinary checked provision (`docs/testing.md:24`) | **BORROW**. An RS1 caller program takes a fault schedule as data (an enum of timed faults), interpreted by fixture providers. That keeps faults visible in the law's parameters, as spike-laws §1.7's `Script` does for programs. |
| Replay by recorded inputs and a logic identity | Receipts bind revision, seed and digest (laws.md §2.2) | **REJECT** recorded-input replay for now. Under a fixed tie-break, re-running the seed is the replay. Recording is needed only for live inputs, which never gate. |
| No shrinking | spike-laws' choice-sequence shrinking (laws.md §2.4) | Effra is ahead. Keep it. |
| Mutants per law | RS1 causal mutants m1–m3 (`lawful-runtime-contract.md:137-146`) | Extend to every R-law (R1 above), as #124 acceptance. |

## Q4. Tooling: Hapsland as live review of Effra lanes

[read], from the delegated product reading and spot checks:

- **What the hooks send.** Hooks in Claude Code, Codex and Pi send edit events to a local resident over versioned IPC (`docs/architecture.md:114-116, 131-151`).
- **What the classifier receives.** For each rule question it receives one declaration plus the related code reached through local references. It does not receive the full file, the diff or the conversation (`README.md:36-41, 59-69`). The byte caps come from `graphLimits` (`docs/configuration.md:217-225`).
- **Providers.** Jev (`TYPESAFE_API_KEY`) is the default. Cloudflare and an OpenAI profile are the alternatives (`docs/review-providers.md:107-170`). No local classifier exists. The README warns that Jev may store your data (`README.md:52`), and that the setup check may use paid credits (`README.md:204`).
- **Language reach for Effra.**
  - **Go:** type declarations only (`README.md:262`), so the compiler's logic, which lives in functions, would not be reviewed.
  - **`.ef`:** needs a new adapter with a grammar, extraction, bindings, import candidates and a probe (`docs/adding-language-support.md:33-74`), in a static registry (`:20-23`).
  - **TypeScript:** reviewed in full, but in Effra only `benchmarks/laws/ts`, `examples/compare` and generated declarations are TypeScript.

The decision to use it is the owner's; see [owner questions](#owner-questions). Classification: **OPTIONAL INTEGRATION**, not now.

## Q5. Effect 4 corpus

Briefly: no.

- **What Hapsland uses.** It pins `effect`, `@effect/ai-typesafe` and the platform packages at 4.0.0 (root `package.json:232-244`). `Decision` and `DecisionModel` come from `effect/ai`, with `TypeSafeDecisionModel` from `@effect/ai-typesafe` (`packages/review-execution/src/jev-decision.ts:3, 8`).
- **What it lacks.** It has no behaviour tests of Effect: `conformance/*.json` are canonical-policy traces of its own resident.
- **Why it does not fit Effra.** Effra's upstream conformance comes from Effect's own licensed test suite at 4.0.1 ([conformance](../conformance.md)). Hapsland's code is unlicensed application code, so it can be neither vendored nor counted. `effect/ai` is outside Effra's bundled surface.
- **The one use.** It is a reading sample of idiomatic Effect 4 services, `Context.Service` with `Layer.effect`, for a framework corpus, and even that only with a license. **REJECT**.

## Friction found writing the example

All observed on `fb762763` with `bin/ef` built from this branch. [ran]

| # | Friction | Kind | Candidate |
| --- | --- | --- | --- |
| F1 | A decision carries output only on `done`. A step cannot report "nothing changed, but here is a fact" (Hapsland's busy fact) or request work without entering a state. | Missing construct, by design so far | #3/#47 observation classes (Q2) |
| F2 | No sequence type. An ordered output list, an event script in a law and Hapsland's list of responses cannot be written. The example drives a seeded event stream instead. | Missing construct | #120 |
| F3 | `==` on two `decision<Interval, i64>` values is EF106 ("operator requires matching primitive values"), and so is `==` on enums and records. Each law hand-matches the decision. | Missing construct | Derived structural equality (#139 derive by field fold) or spike-laws' `Eq` contract (#125 L1) |
| F4 | `stay next` outside a decision-returning function is EF143. A law cannot build an expected decision and compare it; it must match. Working as designed. | Law shape | #125 L6: a decision-pattern test in law bodies (R3) |
| F5 | No `&&`, `!` or `!=` (EF003). `calm` is three nested `if`s, and law bodies are long. | Awkward syntax | #135 (spike-laws Q9's `and`/`or`/`not`) |
| F6 | The divisor proof is syntactic. `r / 97 % window` with `let window = 1 + r / 7 % 9` is EF150, so the example carries a dead `if window == 0` branch. | Diagnostic is right, but the proof is weak | Low priority: literal-offset range facts for EF150 |
| F7 | No user generics (EF127). The budget wrapper cannot be written once for every machine. | Missing construct | #135, or M2's region binding (#143) |
| F8 | The plan flattens a delegating machine. `ef graph --kind machine` shows `BoundedQuietRound` as `Counting` and `Spent` only, with `enter: Tick \| Reset` self-edges, and the inner `QuietRound` transitions are invisible. | Inspection gap | M2 (#143) region plan facts |
| F9 | Lifting inner decisions is hand-written and unchecked. Lifting an inner `enter` as an outer `stay` would compile and hide a re-entry. | Unchecked composition | M2 (#143) `<-` and its rules |
| F10 | Timestamps and windows are `i64`, so a negative window is representable, and `now - from` assumes a non-negative domain. Hapsland uses `Nat`. | Missing evidence | #15 (`pub readonly`), M5 (#147) validated `Millis` |
| F11 | Laws are `test_` functions with a hand-written generator, sweep and seed report. There is no shrinking, and a counterexample is reported only as a seed. | Missing construct | #125 L2 and L6 |
| F12 | Go/JS divergence: none. `ef run`, `ef test` and every mutant verdict and refuting seed are identical on both targets. | — | — |
| F13 | Term clash. Effra's GLOSSARY "Quiescence" is scheduler idleness (GLOSSARY.md:232); Hapsland's is a product-level quiet interval. The example says "quiet interval" and keeps `quiescence` only in its file name, after the source. | Terminology | None. No new glossary term is introduced. |
| F14 | No mutation runner. The experiment used a scratch script that applies one-site edits. | Missing tool | #125 L2 (`ef test --mutants`, R1) |

## Prior-art comparison

The comparison languages and checkers were read at the pins below on 2026-10-13. One reading was delegated and then spot-checked: the gen_statem lines and MoonBit's driver. Rows marked "web" were read online and were not verified against a local clone. PRIOR_ART.md already has rows for gen_statem, Gleam, ReScript, Elixir, MoonBit, P and Bend. StreamData, qcheck, TLC, Apalache, Quint, FoundationDB, TigerBeetle and Lean appear only in this note, and in spike-laws §9 where it cites them.

### Ordered outputs from a step (Q2)

| Source | What a step returns | Lowering and cost | Bearing on Effra |
| --- | --- | --- | --- |
| **Erlang/OTP `gen_statem`** `516126e9` | The new state plus an ordered list of actions. Actions run in list order, and for transition options the last of each kind wins (`lib/stdlib/src/gen_statem.erl:1025-1030, 1087-1100`). Only `reply` takes effect at once; the others are applied during the transition (`system/doc/design_principles/statem.md:384-391`). `next_event` actions go ahead of queued events (`gen_statem.erl:1040-1048`). The transition runs in a fixed order: actions, enter call, postpone, queue reset, timeouts (`:770-800`). | The runtime interprets the action list after each callback. | This is the closest precedent for Hapsland's ordered `Output` stream. It is also why the list belongs to the provider contract (#3, #47): its order is a runtime protocol, not a value the step computes. |
| **Elixir** `91ee75bb` | No `gen_statem` wrapper. `lib/elixir/lib` has `gen_server.ex` and `gen_event.ex`. gen_statem appears only in Logger's crash-report translation (`lib/logger/lib/logger/translator.ex:61-62, 326`). | Uses OTP's. | Elixir lowers to OTP's runtime protocol rather than adding its own. Effra's provider-independent `machine` (NORTH_STAR.md:42) has the opposite constraint and cannot lean on one host's runtime. |
| **Gleam**, gleam_otp v1.3.0 (web) | An opaque `Next(state, message)`, built by `continue(state)`, `stop()` or `stop_abnormal(reason)`. There is no command list; replies are sent with `process.send` inside the handler. | Effects run directly in the handler, so no list is allocated or interpreted. | This matches Effra's effectful steps (NORTH_STAR.md:40). It supports rejecting a general output list on `decision` until #120 and two callers exist. |
| **ReScript** `30ce3698` | No reducer construct. The only reducer is an `external useReducer` binding to React in a test fixture (`tests/dependencies/rescript-react/src/React.res:138-139`). | — | No precedent either way. |
| **MoonBit** core `e96ede8b` | No machine construct in core. Enums and exhaustive `match` (PRIOR_ART.md, MoonBit section). | — | No precedent for outputs. |

**What carries over.** A step returns one tagged value, and a runtime applies its outputs in a protocol order. gen_statem and Hapsland both separate the decision from its effects. Gleam folds the effects into the handler. Effra's `decision<S, O>` sits between the two: `done` carries one output, and `enter`'s work is entry work the provider runs.

**Lowering.** In this experiment the pure step is an ordinary function on both targets, called directly by `sweep` and `trace`, and Go and JS give identical output. Whether a provider adds cost per step is M6's (#148) question; nothing here is measured.

### Laws, generation and evidence (Q1)

| Source | Generation, seeds, shrinking | Proof | Bearing on Effra |
| --- | --- | --- | --- |
| **Elixir StreamData** `7e161eb7` | `check all` (`lib/ex_unit_properties.ex:515-525`) defaults to 100 runs and 100 shrinking steps (`mix.exs:47-50`). The seed defaults to ExUnit's, so `mix test --seed N` replays a run (`ex_unit_properties.ex:448-453, 539-545`). A failure shrinks to the smallest failing input (`:65-82`). | None. | The default is the same as spike-laws' (§2.4, §2.5), apart from the seed source. There is no mutant or premise construct. |
| **Gleam qcheck** v1.0.5 (web) | Integrated shrinking. Config takes `test_count` (1000 by default), `max_retries` and `seed`. The docs do not say whether a failure reports its seed. | None. | No mutant or premise construct. |
| **MoonBit** core `e96ede8b`, docs `8d9f3ba2` | `@quickcheck.check` defaults to 100 cases, 100 shrinks and a fixed `seed = 37`, with a splitmix stream per case and greedy shrinking (`quickcheck/driver.mbt:365-415`). `derive(Arbitrary)` is documented (`next/language/derive.md:105`). | `moon prove` (experimental) lowers `.mbtp` specifications to Why3, which dispatches to SMT solvers (`next/language/verification.md:1-12, 67-69`). | Its fixed seed matches Effra's fixed root seed. Its proof path is a separate, opt-in tool with a solver in the trusted base, which is the shape spike-laws §2.9 reserves for any future `verified`. |
| **Bend** `51ab8e8e` | None. | A `law` must be proved by a paired `def` (`guide/GUIDE.md:281-300`). `{==}` proves an equality when both sides compute to the same term (`GUIDE.md:333-337`). `--verdict` runs an unverified TypeScript translation, then the BendTT kernel proved in Lean (`README.md:206, 247`; `bend2/docs/BendTT/main.typ:1082-1090`). | Hapsland's ground laws are `{==}` normalisations. |
| **Lean 4** `db7f10e9` | — | `decide` synthesises a `Decidable` instance for a closed proposition and reduces it. `+kernel` reduces in the kernel; `+native` evaluates compiled code and admits the result by axiom, which enlarges the trusted base (`src/Init/Tactics.lean:1445-1515`). | A closed law decided by evaluation is a proof only when the evaluator is trusted. Effra's evaluator is the compiled program, so its honest status is `tested` (R6, owner question 2). |

**What no comparison source has.** None of these ships a rule that every law must refute a mutant, or premises as a named part of a property. Both are Hapsland's own gate discipline, layered over Bend's kernel. R1 and R2 are therefore borrowed from an application, not from a language. That is why they are proposed for Effra's own law corpus first and opt-in for users.

### Simulation and replay (Q3, and replay in Q2)

| Source | Exploration | Seed and replay | Bearing on Effra |
| --- | --- | --- | --- |
| **TLA+ TLC** `94d0c507` | `-simulate` generates random behaviours, with `-depth` defaulting to 100 (`tlatools/org.lamport.tlatools/src/tlc2/TLC.java:1889-1905`). | A random seed by default, printed in the banner and summary (`tlc2/output/MP.java:1190, 1267`). The counterexample is a numbered behaviour (`MP.java:666, 753`). | spike-laws §1.6 already takes this shape for machine invariants. |
| **Apalache** `8677897c` | Bounded symbolic model checking over k steps, with `--length` defaulting to 10, using z3 (`docs/src/apalache/running.md:30-32, 68-77, 163-164`). | — | Exhaustive within a bound. A future option for machine laws, not a near-term one. |
| **Quint** (web) | `quint run` takes `--seed`, `--max-samples` (10 000 by default) and `--max-steps` (20 by default). `quint verify` uses Apalache or TLC. | A failure prints `Use --seed=0x… to reproduce`. | Effra's receipt carries the seed (spike-laws §2.2), which serves the same purpose. |
| **P** `260da928` | `p check -s N` explores N schedules, with `sch-random` by default and PCT and others available (`Src/PCompiler/PCommandLine/Options/PCheckerOptions.cs:73-106`). | A bug writes a `.schedule` file, and `--replay` re-runs it (`Docs/docs/advanced/debuggingerror.md:71-82`). PObserve checks P monitors against parsed real service logs (`Docs/docs/advanced/pobserve/pobserve.md:5-27`). | Recorded-schedule replay is P's equivalent of Hapsland's recorded-input replay. PObserve is the precedent for the replay follow-up in Q2: checking specifications over production logs. |
| **FoundationDB** (web) | Deterministic simulation of a whole cluster in one single-threaded process, with injected network, machine and disk faults. Each `buggify` site is enabled once per run and then fires with a deterministic random check (`flow/include/flow/Buggify.h`). | Runs are perfectly repeatable from a seed. | The seed is the replay, which supports rejecting recorded-input replay in favour of a seed plus a fixed scheduler order (Q3). |
| **TigerBeetle VOPR** (web) | Runs the production code with a simulated clock, network and disk. Swarm testing draws per-run fault rates from the seed (`src/vopr.zig`). | A seed plus a git commit reproduces a run, and a liveness failure prints the seed. | A seed plus a commit is the same identity as Hapsland's seed plus logic identity, and as Effra's receipt (seed plus revision). Fault rates drawn from the seed are a stronger form of "faults as data" than Hapsland's fixed, explicit timed controls. Both are open to RS1 scenarios (#124). |

**What carries over.** Every source that replays exactly fixes a total order of execution, then reproduces from a seed and a code identity. Hapsland fixes it with (time, insertion order). That is the evidence behind the #150 recommendation to pin the test scheduler's tie-break on both targets, while the semantic contract stays a partial order.

## Follow-ups

| Candidate | Scope | Feeds | Evidence here |
| --- | --- | --- | --- |
| Mutant admission | Each shipped law has a compiling mutant it refutes; `ef test --mutants` for users | #125 L2, #145, #124 | R1, F14, [mutant results](#mutant-results) |
| Named premises | Data premises satisfied by construction; host premises recorded as assumptions in receipts | #125 L1, L6 | R2, `waitingKeepsStart` |
| Transition and bounded-liveness laws on machines | `law name(state, event)` and `law name(state) within measure + 1` | #125 L6 | R3, R4, the six checks |
| Absorbing-variant plan fact and law row | Derive "every arm `ignore`" as a plan fact. Add an M4a row with mutant m7. | #46 follow-on, #145 | Q2, m7 |
| Budget wrapper as a region | Use `BoundedQuietRound` as an M2 acceptance program (F8, F9) | #143 | Q2, F7–F9 |
| Facts-in-events guide | The pattern and this example in the composition guide | #149 | Q2 |
| Step observation classes | Requested work, established fact or policy decision, per committed step | #3, #47 | Q2, F1 |
| Machine event log and replay | A provider-recorded event log replayed through the compiled step, with a graph overlay | #3, #47 (new) | Q2 |
| Pinned test-scheduler tie-break | (deadline, registration sequence) on both targets for exact seeded replay | #150 | Q3 |
| Seeded RS1 scenarios and fault schedules as data | RS1 callers driven by spike-laws' runner, with faults as an enum script | #124 | Q3 |
| Structural equality on data | `==` or a derived `Eq` on enums, records and decisions | #139, #125 L1 | F3 |
| Boolean connectives | `and`, `or`, `not` | #135 | F5 |
| Validated time values | A non-negative `Millis` by owner construction | #15, #147 | F10 |

## Owner questions

1. **Live Hapsland review of Effra agent lanes.** Using it means sending declarations and related code from Effra lanes to an external classifier (Jev by default, which may store data) under a paid key, and installing hooks in every lane.
   - **What it would cover today.** Go type declarations only, no `.ef`, and Effra's small amount of TypeScript.
   - **What full coverage needs.** An `.ef` adapter, plus Go function support upstream.
   - **Recommendation: not now.** Coverage of the code that matters, the compiler's Go functions and `.ef` sources, is near zero. Effra's own gate, counsel review and the planned law runner cover the same ground without external data sharing.
   - **If you want a trial,** run it on one throwaway lane that edits only `benchmarks/laws/ts`, with a key you control, and judge the advice. Nothing has been run.
2. **A proof tier.** Hapsland shows that kernel-checked laws are affordable when most of them are closed instances decided by evaluation, while its quantified theorems need a dependent kernel.
   - **Why it is yours to decide.** Adding `verified` needs an amendment to the five categories (spike-laws §2.9).
   - **Recommendation: no amendment.** Report closed laws as `tested` with a budget of 1, and revisit only if a client needs a quantified proof that testing cannot give.

Contacting Hapsland's author about a license is not needed: nothing is vendored, and the ideas are re-expressed.
