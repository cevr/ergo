# Atlas — Environments and Model Routes: Two Provided Layers of a Session Actor

Status: spec (ATLAS-ENVIRONMENTS-ARE-PROVIDED-LAYERS-SPEC, 2026-12-18). Frame: the root's decisions of 2026-12-17T22:58Z on the owner's direction "environments become … a provider level … this provider is proxied, this provider is local … environments are just … very easily attached" (tmp/orchestrate/wf10/plan.md). Checked by model **M15** [environment](models/environment/environment.ergo) ([machines.md](machines.md)). No actor code changes for this design: the seam is already in the code (section 1).

## 1. The two layers are Ergo contexts

A session actor (a thread's `Direct` loop, a subagent, a `Meta` adapter runner) names **capabilities only**. Two independent layers provide them:

| Layer | Capabilities | Providers (kinds) | Chosen |
| --- | --- | --- | --- |
| **Environment** | `fs.Files`, `fs.Writes`, `exec.Runner` | `Local`, `Workspace`, `Box(snapshot)`, `MacBox`, `Memory` | at the actor's start, stored as data in its thread record (section 4) |
| **Model route** | `llm.Model` | `Direct(account)`, `Pool(this host)`, `Proxied(endpoint)` | at the actor's start (section 7) |

Both are plain `with context { … }` bindings, not a new mechanism. Read at the base (9629699540):

- `modules/atlas/direct/loop.ergo:402`: `RunDirectLoop … needs llm.Model | fs.Files | fs.Writes | exec.Runner | tools.Approver | tools.KernelPort | time.Clock`.
- `modules/atlas/tools/dispatch.ergo:245,262`: `ExecuteBarrierCall`, `ExecuteToolCalls … needs fs.Files | fs.Writes | exec.Runner | Approver | KernelPort`.
- `modules/atlas/tools/ops_runtime.ergo:288`: `NewToolCallHost(files fs.Files, writes fs.Writes, runner exec.Runner, approver, port, …)`: the kernel's call host takes the three as values.
- The laws already bind `with context { fs.Files: mem, fs.Writes: mem, exec.Runner: script, … llm.Model: … }` (`direct/loop.ergo:643` and seven more): a `Memory` environment and a recorded model route, today, by hand.

What the spec lacked: it never named an environment. Providers were chosen once per process (`fs.NewHost()`, `exec.NewHost()` at the entry) or passed by hand; a remote machine existed only as a **peer** (spec.md section 10); `unitrun.Workspace` (`modules/atlas/unitrun/workspace.ergo`) makes a lane on this host's file system and hands back a path, not providers.

An actor runs as
```
let env = Environments.Attach(thread.Environment)   // providers from data, or a named refusal
with context { fs.Files: env.Files(), fs.Writes: env.Writes(), exec.Runner: env.Runner(), llm.Model: route } {
	RunDirectLoop(cfg, prompt, tools, steers)          // unchanged
}
```
"Swapping Local for Box changes no actor code and no transcript shape" is then a fact about providers, held by one law suite run against every provider (Row 1).

## 2. The environment's capability set

The census: every `needs` clause under `modules/atlas` (`git grep -h " needs " -- 'modules/atlas/**/*.ergo'`, 505 lines at the base), each capability counted:

| Capability | Clauses | Layer | Why |
| --- | --- | --- | --- |
| `fs.Files` | 74 | **environment** | the tools' reads, `unitrun` tree reads |
| `fs.Writes` | 55 | **environment** | the tools' edits and writes |
| `exec.Runner` | 47 | **environment** | shell tool, git (git is a program run through `exec.Runner`, not a fourth capability), the `Meta` adapters' CLIs |
| `llm.Model` | 3 | **model route** | the `Direct` loop |
| `http.Streaming` | 20 | model route (its transport) | the `Direct` providers' wire; a `Proxied` route's client |
| `time.Clock` | 30 | home | the journal's and the pool's time is the daemon's; a box's clock is never read |
| `time.Scheduler` | 19 | home | wakes, holds, deadlines are the actor's |
| `tools.Approver`, `Approver` | 33 | home | approvals stay with the actor (frame (a)) |
| `tools.KernelPort`, `KernelPort`, `VM` | 46 | home | the code-cell kernel stays with the actor (frame (a)) |
| `sql.Tx`, `Ledger`, `api.Api` | 129 | home | the store and the API are the daemon's |
| `go.Foreign`, `os.Ambient`, `os.TestAmbient` | 175 | home | the entry's and the tests' constructors; `os.Ambient` is what builds a `Local` provider, at home or in the box binary |
| `io.Stdin`, `io.Stdout`, `io.Stderr`, `term.Terminal` | 5 | home | the CLI's own streams |
| `net.UnixNetwork` | 1 | home | the daemon socket |
| `unitrun.Workspace` | 5 | home (a maker of environments) | `Make(unit)` gives the root a `Workspace` environment is attached at |
| `Images`, `code.Checker`, `pace.Pacing` | 13 | home | in-process services |

So the environment's set is exactly `fs.Files | fs.Writes | exec.Runner`, as the frame said (a). One machine read was found outside it: **`exec.Runner.Env()`** (the base environment a Runner lays under every Command) is part of `exec.Runner`, so it travels with the environment: a `Box` Runner's `Env()` is the box's, never the daemon's. No `os.Process` read appears in an actor's row (the census has none), so no home environment variable leaks into a box. No capability is added until a law needs it.

## 3. The kinds and what each is rooted at

| Kind | Rooted at | Files / Writes | Runner | Confines |
| --- | --- | --- | --- | --- |
| `Local{Root}` | a directory of the daemon's host (the thread's working directory) | `fs.NewHost()` | `exec.NewHost()`, working directory `Root` | nothing (today's behavior) |
| `Workspace{Origin, Unit}` | the lane `unitrun.Workspace.Make(Unit)` gives, a copy-on-write copy of `Origin` on this host | over `fs.OpenRoot(lane)` (`HostRoot`; a path that escapes fails `Escapes`, mapped onto `fs.Denied`) | `exec.NewHost()`, working directory the lane | file operations to the lane; a process is not contained (exec is not a sandbox) |
| `Box{Snapshot, Name, Root}` | `Root` (the checkout) inside the instabox sandbox `Name`, created from `Snapshot` | the box binary's `fs.NewHost()` | the box binary's `exec.NewHost()`, working directory `Root` | everything: no call reaches the home host |
| `MacBox{Host, Root}` | `Root` on a macOS machine reached over ssh | as `Box` | as `Box` | everything |
| `Memory{Seed}` | a tree in memory | `fstest.Memory` | `exec.Script` | everything; the law suite's reference provider |

`Name` carries its lineage (root, parent, session) as mods' `BoxTree.tla` `LineageNames` requires, so a restarted daemon and a reaper find the box by its name from the record alone.

## 4. The environment is data in the thread's durable identity

```
type Environment = Local{Root string}
	| Workspace{Origin string, Unit string}
	| Box{Snapshot string, Name string, Root string, Secrets []string}
	| MacBox{Host string, Root string, Secrets []string}
	| Memory{Seed string}
```

It is a field of `thread.Thread` (`modules/atlas/thread/thread.ergo:58`; absent today), written in the same transaction as the thread's start event, **before** any box is created (mods' `BoxPerSubagent` `recordAfterCreate` mutant: a record written from the create's answer loses the box across a restart). It holds the kind, its parameters and **Secret names** only (the instabox create-key Secret, the model placeholder Secret); never a live handle, a pid, a socket or a secret's value. A thread with no `Environment` field (every thread stored before Row 2) reads as `Local{Root: <its recorded working directory>}`: the one place `Local` is a default, and it is the behavior those threads already had.

**Restart.** A daemon restart drops every live handle and keeps the data. Boot reconcile reads each live thread's `Environment` and calls `Environments.Attach(data)`: the same environment's providers, or a named refusal `EnvironmentGone{Kind, Name, Reason}` that ends the actor's pending turn with `transport_error` and asks the owner; **never a silent `Local`** (M15 `HandleMatchesData`, mutant `SilentLocalOnRestart`). Calls in flight at the restart settle once as failed (M15 `CallsSettleOnce`; M13 `VolatileSettledOnceAsLost`).

**Life.** Attach at the actor's start; release exactly once, when its last holder ends or detaches; never under a call in flight; an explicit `Detach` settles a pending call with a failure first (M15).

## 5. Inheritance by a child

A child's start (`SpawnAndRunSubagent`, `direct/loop.ergo:527`) names an environment or names none. Naming none, the child's thread record gets a **copy of the parent's data** at that moment (not a reference: the parent's later detach does not move the child) and the child acts in the parent's environment (M15 `ChildActsInParents`, mutant `ChildStartsLocal`). Parent and child then hold one environment; it is released when the last of them leaves (M15 `ReleasedExactlyOnce`, mutants `ReleaseOnEveryLeave`, `LeakOnEnd`). A child that names its own (`Box` per subagent, mods' design) holds that one alone. A released environment is never held again (mods' `reuseBox`).

## 6. An environment is not a peer

spec.md section 10 is unchanged. A **peer** is another daemon (`atlas serve`) with its own store, where an actor lives: its journal, its pool, its approvals are there. An **environment** is where an actor's capabilities act while the actor (state, journal, model accounting, approvals, kernel) stays home. A box with no daemon is an environment; the workbox with its daemon is a peer. Delegating a thread to a peer moves the actor (`linkOrigin`, D63–D65); attaching an environment moves no actor.

## 7. The model route

`llm.Model` providers:

- **`Direct(account)`** (exists): `providers/direct` `DirectClient` over `http.Net` with one account's credential.
- **`Pool(this host)`** (exists): admission and placement of `modules/atlas/pool` choose the account per turn, then `Direct`.
- **`Proxied(endpoint)`** (new, additive): an `llm.Model` whose transport is the home pool's endpoint, holding one **placeholder Secret** (the real key never leaves home; instabox substitutes Secrets at the HTTPS host). Its two users: a `Meta` adapter whose CLI the environment's `exec.Runner` starts **in a box** (the CLI calls a model itself; its base URL is the home pool's endpoint), and a peer that holds no accounts.

The route is independent of the environment: a `Box` environment keeps the actor's `Pool(this host)` route for `Direct`; only the processes it starts need `Proxied`.

**The home endpoint has two surfaces, and each caller speaks one** (`modules/atlas/pool` `ServeModel`, which routes by path; any other path is answered 404 and counted nowhere):

- An Atlas peer with no accounts speaks Atlas's own **envelope** (`proxied.ForwardPath`) to Atlas's own pool endpoint: one home, one pool, one count. It never speaks to the mods `/v1` endpoint, which serves OpenCode's boxes and retires with the mods. The envelope stays whole-reply.
- A foreign CLI in a box (Claude's or Codex's own binary, given the endpoint as its base URL by `MetaInBox`) speaks its **provider's own wire** (Anthropic `POST /v1/messages`, the OpenAI chat completions route, the Codex responses route) to the same endpoint's second surface, at the path `adapter.WirePath` holds for the endpoint's driver. That is the one path table: `providers/direct` pins its requests to the same table. The surface checks the bearer against the endpoint's token, the grant's Secret: a wrong token is answered 401 and counted nowhere (law `ProviderWireRefusesAWrongToken`). It reads the model from the provider's body and admits the request through the same placement as the envelope: one `PlaceAndSend`, one counted start, the same start ids, the same price source. It answers in the provider's own response form; a held pool answers the provider's rate-limit form (429 with `retry-after`), a rejected upstream the provider's error form. Today only the Anthropic Messages wire is built; a driver whose wire is not built is answered 404. A request that asks for a stream (`"stream": true`) is answered as the provider streams: the placer's `PlaceAndStream` (beside `PlaceAndSend`: the same placement, the same single counted start, the same health marking and failover before the first frame) hands the provider's frames to the surface as they arrive, and the surface writes them unchanged. The placement runs in a task of its own, so the answer's status waits for the first frame: a pool that holds the request, or an upstream that rejects it before any frame, is still answered whole in the rate-limit or error form. A caller that goes away (a write fails) cancels the upstream request at the frame it could not take, and the start stays counted once; the placer meters the usage of the stream's last frame that carried one, once, at the stream's end (laws `FirstDeltaBeforeTheLast`, `CallerGoneCancelsUpstream`, `StreamedStartIsMeteredOnce`).
- Direct's origin policy is not loosened for either surface. `Direct` means the official origin with a login this peer holds, and a process in a box holds none, so it is served by the pool endpoint and never reached through `providers/direct`.

**Law `EachRequestCountedByOnePool`** (on the meter, `modules/atlas/pool`): for every model request, through any route or any chain of `Proxied` hops, the sum over all pools of its counted starts is exactly 1: the pool that admits it counts it; a `Proxied` route forwards and counts nothing; a `Direct(account)` outside a pool is admitted by its host's pool (`FixedAccountNeverMoves` keeps the account). Checked as a law over a home pool and a `Proxied` provider in memory: N requests over any mix of routes (the home pool's own route, a `Proxied` route to home, a `Proxied` route through a peer, and the provider's own wire to the home endpoint) give N counted starts in all, each in one pool.

## 8. The failure question: a lost transport is `Failed`

A remote provider has a failure the local one lacks: its transport (the box's stream, ssh) can be lost. The declared rows (read at the base):

- `fs.Files`/`fs.Writes`: `NotFound{Path} | Denied{Path} | Failed{Path, Reason}` (+ `CrossDevice` on `Rename`, `Exists` on `Mkdir`); `Failed` is "any other failure of an operation at Path" (`std/fs/fs.ergo`).
- `exec.Runner`: `Run`, `Start` fail `NotFound{Name} | Denied{Name} | Failed{Name, Reason}`; `Failed` is "any other failure to start the program" (`std/exec/exec.ergo`). `Running.Wait` has no failure row.

**Decision: no new row. The `Box` and `MacBox` providers map a lost transport onto the operation's existing `Failed`**, with the transport's text as `Reason`. The law, run on every provider by Row 1 with a transport that can be cut at any frame (`Memory` cannot lose one, so it holds vacuously there):

> **`LostTransportIsFailed`**: a call whose answer did not arrive fails with its operation's `Failed` (`fs.Failed` at its path, `exec.Failed` at its program); never `NotFound` or `Denied` (they claim a fact about the path or the program that nobody observed), never a success not observed, never a hang (the stream's end settles every pending call, M15 `CallsSettleOnce`). A `Run` whose program started and whose `Result` did not come back fails `Failed` too: no `Result` is the unknown outcome.

Why, and what every provider and caller must handle:

1. **Callers already handle it.** `Failed` is already "anything else", and a local `WriteFile` that fails `Failed` already leaves the file unknown; a lost write's unknown outcome is the same contract. No caller changes.
2. **The actor learns of the loss from its environment, not from parsing a failure.** The provider reports the transport's end to the environment's life (M15's `LoseBox1`): later calls fail fast; a restart refuses the actor with `EnvironmentGone`. So a distinct row would tell each caller what only the actor's life needs.
3. **The rejected option is non-additive.** A new `Unavailable` row on `fs.Files`, `fs.Writes` and `exec.Runner` changes three public operation types: every implementation must produce it and every `fails` row and exhaustive `catch` that names the three must name it. Counted at the base: **1025** `fails` rows spell `NotFound | Denied | Failed` (`git grep -cE "fails[^{]*(fs\.)?NotFound \| (fs\.)?Denied \| (fs\.)?Failed" -- '*.ergo'`); **19** files implement `Files`/`Writes` and **28** implement `Runner`; `fs.Failed` is named 3556 times (116 in `modules/atlas`), `exec.Failed` 324 (21). For no information a caller would act on (point 2).
4. **One doc edit, additive.** `std/exec`'s `Failed` comment says "failure to start"; Row 1 widens it to "or no `Result` came back" in std/exec, a wording change with no type change.

**A gap the decision exposes (not a row of the chain):** `exec.Running` is `runtimeOnly()`: an Ergo provider can build one only as `exec.Ended(result, streams)`, after the program ended. So `Box.Start` can give no live stream; it runs the program to its end and returns `Ended`. No Atlas caller uses `Runner.Start` today (`git grep -n "\.Start(" -- 'modules/atlas/**/*.ergo'` finds none on a Runner), so nothing waits on it; a provider-built `Running` over a stream is a std row for when a caller streams (Rows, R6).

## 9. How the Box provider is built

Not one remote call per file operation through a CLI, but **a small Ergo binary in the box** that binds the `Local` providers (`fs.NewHost()`, `exec.NewHost()` under its own `os.Ambient`, rooted at `Root`) and serves the three operation types over **one stream**: its standard input and output, started from home through `instabox exec <Name> -- atlas-env serve <Root>` (`Box`) or `ssh <Host> atlas-env serve <Root>` (`MacBox`). The home side starts it with `exec.Sessions.StartInteractive` (a writable stdin and `Chunks`, std/exec `pty.ergo:260`), a home capability.

Layout (Ergo's rule: implementations live in packages named after their dependency; a binary's package `cmd/<name>` binds them):

- `modules/atlas/envwire`: the frames: one request per operation (`ReadFile`, `ReadDir`, `Stat`, `Lstat`, `WriteFile`, `MkdirAll`, …, `Run`, `Env`) with a call id, one answer per id carrying the value or the declared failure as data. A frame names no path outside `Root` (the binary refuses it `Denied`).
- `modules/atlas/cmd/atlas-env`: the in-box binary: decodes, calls the bound `Local` provider, encodes. Built for linux/amd64 and darwin/arm64; copied into the snapshot (`Box`) or by the first attach (`MacBox`), its version checked at attach (a mismatch is `EnvironmentGone{Reason: "atlas-env version"}`, never a silent run).
- `modules/atlas/instabox` and `modules/atlas/ssh`: the home providers, each `implements fs.Files, fs.Writes, exec.Runner` over an `envwire` client on the started session; a lost stream settles every pending id `Failed` (section 8).

Pipelining: calls carry ids, so the `Direct` loop's parallel read batches (`tasks.Transform` in `ExecuteToolCalls`) travel as one burst on the one stream; no connection per call.

**Prior art.**
- *Cloudflare Durable Objects*: the object's identity and storage are the object's; its bindings (KV, R2, services) are attached by configuration, not by code, and a binding names a resource, never a live connection. Here: `Environment` is the binding as data; the actor (the object) keeps its identity and journal home.
- *Effect's `Layer`*: a service's implementation is provided at the edge (`Layer.provide`), the program names only the tag; a remote implementation is another Layer of the same tag. Here: `with context { fs.Files: … }` is the Layer; `Box` is a Layer of the same three tags, and `Layer`'s typed errors are why the failure question is answered in the declared row (section 8), not by a defect.
- *BEAM*: a process's node is not its capabilities: files on another node are reached through that node's file server (`file:read_file` with a `{Node, Pid}` io device, `rpc:call(Node, file, …)`) and programs through **ports**, each addressed, never ambient. `erl_prim_loader`/`erl_boot_server` load code from a remote file server over one connection: the shape of `atlas-env`.
- *Gleam* reaches a remote node's files only through the host it compiles to: on Erlang, `gleam_erlang` processes and an Erlang node's file server; its type system marks nothing remote, the failure is the callee's `Result` error type (`simplifile.FileError` has `Unknown(String)` as the catch-all a transport loss lands in, as `fs.Failed` here).
- *ReScript* compiles to JavaScript and has no remote file system of its own: a remote environment is a JS binding (Node's `fs` over a mounted path, or an RPC client) whose errors are `Js.Exn`; nothing distinguishes a transport loss from an I/O error.
- *Elixir* uses BEAM's: `File` functions take a path on the local node; a remote node's files are `:rpc.call(node, File, :read, [path])`, whose `{:badrpc, reason}` is a separate, non-additive result shape every caller must match. That is the cost section 8 avoids by mapping onto `Failed`.

## 10. The model M15 and mods' box laws

[models/environment/environment.ergo](models/environment/environment.ergo): a parent and a child; `Box1` attached by the parent, `Box2` by a child that names its own; one daemon restart; `Box1` may be lost. Six `always` laws (`AnsweredOnlyByAttached`, `ChildActsInParents`, `ReleasedExactlyOnce`, `NeverReleasedUnderCall`, `HandleMatchesData`, `CallsSettleOnce`), five witnesses, seven mutants; each law was shown red with its mutant bound as the design before the design passed.

mods `mods/box` at 7252d524 (`BoxPerSubagent.tla`, `BoxTree.tla`, read-only):

| mods invariant | Held by |
| --- | --- |
| `NoBoxlessRun` (a call never runs on the home host; `localFallback`) | **M15** `AnsweredOnlyByAttached` (mutant `LocalFallback`), `HandleMatchesData` (`SilentLocalOnRestart`) |
| `OneBoxOneSubagent` (`reuseBox`: a finished subagent's box reused) | **M15** `ReleasedExactlyOnce` (a released environment has no holder). Sharing by **inheritance** is allowed by design (section 5): a box per subagent is a start that names its own |
| `NoOrphanBox`, `OrphansRemoved` (`noReaper`) | **M15** `ReleasedExactlyOnce` (`LeakOnEnd`) at the actor layer; the reaper's removal of the box is the Box provider's |
| `NoDoubleReap` (BoxTree) | **M15** `ReleasedExactlyOnce` (at most once; `ReleaseOnEveryLeave`) |
| `recordAfterCreate` | section 4 (record before create); checked in the Box provider's unit |
| `CapHolds`, `OrgCapHolds`, `HeldStartsHoldNoBox`, `jumpQueue` | the Box provider's unit (create admission against the provider's list) |
| `RemovedMeansRemoved` (push and check before removal) | the Box provider's unit |
| `DepthHolds`, `LeafStartsNothing`, `LineageNames` | the Box provider's unit (`LineageNames` is section 3's `Name`); depth also M8 `DepthBounded` |
| `SubtreeRemoved`, `LostSubtreeRemoved` | the Box provider's unit; M15 holds only the actor side (a lost box refuses its actors at restart) |
| `HandBackClimbs` | M13 `ChildWaitsForDescendants` |

## Rows

In dependency order; each one Done line.

1. **ENV-LAWS-RUN-ON-A-SECOND-PROVIDER**: the operation-type laws of `fs.Files`, `fs.Writes` and `exec.Runner` are one suite parameterized by provider, with `LostTransportIsFailed` added and std/exec's `Failed` comment widened (section 8). *Done:* the suite passes against `fs.Host`/`exec.Host` (test folder) and against `Memory` (`fstest.Memory`, `exec.Script`), and a mutant provider that answers a cut transport `NotFound` is caught.
2. **ENV-DATA-IN-THE-THREAD-RECORD**: `Environment` (section 4) is a field of `thread.Thread`, stored with the start event; boot reconcile attaches from it through an `Environments` operation type or refuses with `EnvironmentGone`; a child that names none copies its parent's. *Done:* a law over the memory store: a thread started in `Memory{…}`, the daemon restarted, is attached to the same data; with the environment gone it is refused `EnvironmentGone` and never `Local`; a pre-Row-2 record reads as `Local` at its working directory.
3. **ENV-WORKSPACE-PROVIDER-ROOTED-AT-A-LANE**: `Workspace{Origin, Unit}` attaches `unitrun.Workspace.Make(Unit)` as a rooted `Files`/`Writes` (over `fs.OpenRoot`, `Escapes` as `Denied`) and a `Runner` in the lane. *Done:* Row 1's suite passes against it, and a path outside the lane fails `Denied` with nothing read or written.
4. **ENV-BOX-PROVIDER-AND-ITS-IN-BOX-BINARY**: `envwire`, `cmd/atlas-env`, `instabox` and `ssh` providers (section 9), with the mods box invariants M15 leaves to it (section 10). *Done:* Row 1's suite passes against the `envwire` client over an in-process pipe to `atlas-env` serving a test folder, `LostTransportIsFailed` included with the pipe cut at every frame; one run against a real instabox is the land's.
5. **ENV-PROXIED-MODEL-ROUTE**: `Proxied(endpoint)` `llm.Model` with one placeholder Secret, and the `Meta` adapters given its endpoint when their environment is a `Box`; the home endpoint serves both surfaces of section 7: the envelope for a peer with no accounts, and the provider's own wire for a CLI in a box, behind the grant's token. *Done:* law `EachRequestCountedByOnePool` (section 7) passes over a home pool and a `Proxied` provider in memory, and a mutant that also counts at the proxying side is caught.
6. (Later, no row is blocked on it) **EXEC-RUNNING-FROM-A-STREAM**: std/exec gives a provider a way to build a live `Running` over a stream, so `Box.Start` streams. *Done:* `Box.Start` of a program that writes two chunks gives the first before the second is written, against `atlas-env` over a pipe.
