# Projections: every operation of every module's Api against its command line, MCP and RPC surfaces

A facts table, extracted from the committed files at `66c4112154` on 2026-12-24 by a script that is not kept. It is a snapshot: no check keeps it current. The rule it measures is [domain, section 5](../domain.md#5-the-api-declared-once): a module with a hub has its `cli`, `mcp` and `rpc` projections.

## Result

- 10 modules have a generated hub, with 213 operations. Each operation is in all four surfaces: 213 of 213 in the command line, the MCP tools, the RPC server and the RPC client. None is left out, so no line needs a reason.
- In each module the `ergo.gen` markers of the hub, `cli`, `mcp` and `rpc` name the same subject and the same contract digest.
- A generated surface is not always hosted: no program under `examples/` or `modules/` serves the MCP tools of clientgen and tn1, or the RPC server of clientgen, image, infra and tn1 ([below](#which-program-hosts-each-surface)). The files read give no reason. The rule asks for the projection, not for a host.
- 17 modules have no hub, so they have nothing to project.

## What "yes" means

Each cell is read from the generated file, not from the generator:

| Column | File | Yes when |
| --- | --- | --- |
| CLI | `<stem>cli/cli.ergo` | `command<Op>` is declared and used in the command list |
| MCP | `<stem>mcp/mcp.ergo` | the wire name is in `Names`, `Call` builds `<Op>Request`, `Input` gives the operation's schema and `<Op>Reply` is handled |
| RPC server | `<stem>rpc/server.ergo` | `<Op>Reply` is encoded in the handler, which decodes any `Request` and calls the hub |
| RPC client | `<stem>rpc/client.ergo` | both `<Op>` and `<Op>Checked` are declared over `Client` |

The operations are the members of the type the hub's `ergo.gen` names as its subject. In each module their number equals the number of variants of the hub's `Request` and of the MCP `Names`. The wire name is the hub's `Name`, which the command line and the MCP tools use. Presence is what is audited here; that the surfaces answer alike is the business of each module's laws.

## The table

| Module | Hub | Operation | Wire name | CLI | MCP | RPC server | RPC client | Left out, and why |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| atlas | `apiapi` | `ThreadCreate` | `thread-create` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `ThreadGet` | `thread-get` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `ThreadList` | `thread-list` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `ThreadArchive` | `thread-archive` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `DriverSwitch` | `driver-switch` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PromptEnqueue` | `prompt-enqueue` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PromptDequeue` | `prompt-dequeue` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `TurnStart` | `turn-start` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `TurnStep` | `turn-step` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentTreeInit` | `subagent-tree-init` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentSpawn` | `subagent-spawn` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentControlHandle` | `subagent-control-handle` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentSettleHandle` | `subagent-settle-handle` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentHandBack` | `subagent-hand-back` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `SubagentTreeGet` | `subagent-tree-get` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HandleOpen` | `handle-open` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HandleSettle` | `handle-settle` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HandleList` | `handle-list` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `OwnerCallsRetire` | `owner-calls-retire` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `QuestionAsk` | `question-ask` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `QuestionAnswer` | `question-answer` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `QuestionWithdraw` | `question-withdraw` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `QuestionList` | `question-list` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PoolAccountUpsert` | `pool-account-upsert` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PoolHoldOpen` | `pool-hold-open` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PoolHoldTransition` | `pool-hold-transition` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `StartSteer` | `start-steer` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `UnitSteer` | `unit-steer` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `UnitNext` | `unit-next` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `NoticeTake` | `notice-take` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `NoticeAck` | `notice-ack` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `UnitRun` | `unit-run` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PlanRun` | `plan-run` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PlanStatus` | `plan-status` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `Login` | `login` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HoldDown` | `hold-down` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HoldRelease` | `hold-release` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `ContextMeter` | `context-meter` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `PoolView` | `pool-view` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `KernelSnapshotSave` | `kernel-snapshot-save` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `KernelCutRecord` | `kernel-cut-record` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `KernelView` | `kernel-view` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `LeaseAcquire` | `lease-acquire` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `BootReconcile` | `boot-reconcile` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `BootStatus` | `boot-status` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `HostCapacityGet` | `host-capacity-get` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `WellnessReportGet` | `wellness-report-get` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `McpTokenMint` | `mcp-token-mint` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `McpTokenRevoke` | `mcp-token-revoke` | yes | yes | yes | yes | — |
| atlas | `apiapi` | `McpTokenList` | `mcp-token-list` | yes | yes | yes | yes | — |
| board | `boardapi` | `Whoami` | `whoami` | yes | yes | yes | yes | — |
| board | `boardapi` | `Boards` | `boards` | yes | yes | yes | yes | — |
| board | `boardapi` | `Channels` | `channels` | yes | yes | yes | yes | — |
| board | `boardapi` | `ChannelCreate` | `channel-create` | yes | yes | yes | yes | — |
| board | `boardapi` | `Actors` | `actors` | yes | yes | yes | yes | — |
| board | `boardapi` | `Read` | `read` | yes | yes | yes | yes | — |
| board | `boardapi` | `Search` | `search` | yes | yes | yes | yes | — |
| board | `boardapi` | `Events` | `events` | yes | yes | yes | yes | — |
| board | `boardapi` | `Wait` | `wait` | yes | yes | yes | yes | — |
| board | `boardapi` | `Post` | `post` | yes | yes | yes | yes | — |
| board | `boardapi` | `ThreadReply` | `thread-reply` | yes | yes | yes | yes | — |
| board | `boardapi` | `Edit` | `edit` | yes | yes | yes | yes | — |
| board | `boardapi` | `Delete` | `delete` | yes | yes | yes | yes | — |
| board | `boardapi` | `React` | `react` | yes | yes | yes | yes | — |
| board | `boardapi` | `Label` | `label` | yes | yes | yes | yes | — |
| board | `boardapi` | `Ask` | `ask` | yes | yes | yes | yes | — |
| board | `boardapi` | `AskWithdraw` | `ask-withdraw` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksList` | `tasks-list` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksCreate` | `tasks-create` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksPlan` | `tasks-plan` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksClaim` | `tasks-claim` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksRenew` | `tasks-renew` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksRelease` | `tasks-release` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksComplete` | `tasks-complete` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksFail` | `tasks-fail` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksBlock` | `tasks-block` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksUnblock` | `tasks-unblock` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksReopen` | `tasks-reopen` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksAssign` | `tasks-assign` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksNeeds` | `tasks-needs` | yes | yes | yes | yes | — |
| board | `boardapi` | `TasksCancel` | `tasks-cancel` | yes | yes | yes | yes | — |
| board | `boardapi` | `Grants` | `grants` | yes | yes | yes | yes | — |
| board | `boardapi` | `GrantExplain` | `grant-explain` | yes | yes | yes | yes | — |
| board | `boardapi` | `GrantCreate` | `grant-create` | yes | yes | yes | yes | — |
| board | `boardapi` | `GrantRevoke` | `grant-revoke` | yes | yes | yes | yes | — |
| board | `boardapi` | `BoardCreate` | `board-create` | yes | yes | yes | yes | — |
| board | `boardapi` | `BoardRename` | `board-rename` | yes | yes | yes | yes | — |
| board | `boardapi` | `BoardArchive` | `board-archive` | yes | yes | yes | yes | — |
| board | `boardapi` | `TrustUpdate` | `trust-update` | yes | yes | yes | yes | — |
| clientgen | `apiapi` | `Slice` | `slice` | yes | yes | yes | yes | — |
| clientgen | `apiapi` | `Emit` | `emit` | yes | yes | yes | yes | — |
| image | `apiapi` | `Facts` | `facts` | yes | yes | yes | yes | — |
| image | `apiapi` | `Scale` | `scale` | yes | yes | yes | yes | — |
| image | `apiapi` | `Turn` | `turn` | yes | yes | yes | yes | — |
| image | `apiapi` | `Crop` | `crop` | yes | yes | yes | yes | — |
| infra | `apiapi` | `Plan` | `plan` | yes | yes | yes | yes | — |
| infra | `apiapi` | `Refresh` | `refresh` | yes | yes | yes | yes | — |
| infra | `apiapi` | `Apply` | `apply` | yes | yes | yes | yes | — |
| infra | `apiapi` | `Destroy` | `destroy` | yes | yes | yes | yes | — |
| infra | `apiapi` | `State` | `state` | yes | yes | yes | yes | — |
| infra | `apiapi` | `Unlock` | `unlock` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitOpen` | `unit-open` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ReceiptRecord` | `receipt-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitState` | `unit-state` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitAccept` | `unit-accept` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitLand` | `unit-land` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitClose` | `unit-close` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `PlanningOpen` | `planning-open` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `Dock` | `dock` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `VerifyRecord` | `verify-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `HandBackRecord` | `hand-back-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `HandBackRoute` | `hand-back-route` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `StartRecord` | `start-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ReviewSet` | `review-set` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `RunClose` | `run-close` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LaneReport` | `lane-report` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LaneList` | `lane-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `Leftover` | `leftover` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `RunReceipt` | `run-receipt` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitResult` | `unit-result` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentAdd` | `commitment-add` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentAssign` | `commitment-assign` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentLand` | `commitment-land` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentDecide` | `commitment-decide` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentSet` | `commitment-set` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentRelease` | `commitment-release` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentReopen` | `commitment-reopen` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `CommitmentList` | `commitment-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ProjectSet` | `project-set` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnknownRows` | `unknown-rows` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ProjectList` | `project-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ProjectResolve` | `project-resolve` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `DocPut` | `doc-put` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `DocGet` | `doc-get` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `DocList` | `doc-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandQueueAdd` | `land-queue-add` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandQueueList` | `land-queue-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandQueueSet` | `land-queue-set` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QueueUpsert` | `queue-upsert` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QueueRemove` | `queue-remove` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QueueList` | `queue-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QueueReplace` | `queue-replace` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QueueGet` | `queue-get` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QuestionAsk` | `question-ask` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QuestionAnswer` | `question-answer` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `QuestionList` | `question-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitTransfer` | `unit-transfer` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandingBegin` | `landing-begin` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandingEnd` | `landing-end` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `RunSummary` | `run-summary` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitList` | `unit-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `DecisionRecord` | `decision-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `DecisionList` | `decision-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandingRecord` | `landing-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `LandingList` | `landing-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EventRecord` | `event-record` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EventLog` | `event-log` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `ImportPlan` | `import-plan` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `HostStatus` | `host-status` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `HostProcesses` | `host-processes` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `HostReadiness` | `host-readiness` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EventsSince` | `events-since` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `Query` | `query` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `SessionReport` | `session-report` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitPlan` | `unit-plan` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `RunSet` | `run-set` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `RunPlan` | `run-plan` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EdgeAdd` | `edge-add` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EdgeMeet` | `edge-meet` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `EdgeList` | `edge-list` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `UnitLandedObserved` | `unit-landed-observed` | yes | yes | yes | yes | — |
| orchestrate | `orchestrateapi` | `Reconcile` | `reconcile` | yes | yes | yes | yes | — |
| qualify | `qualifyapi` | `Qualify` | `qualify` | yes | yes | yes | yes | — |
| render | `apiapi` | `Frame` | `frame` | yes | yes | yes | yes | — |
| render | `apiapi` | `HitTest` | `hit-test` | yes | yes | yes | yes | — |
| render | `apiapi` | `Tree` | `tree` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Control` | `control` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `ControlStop` | `control-stop` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Seeded` | `seeded` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Id` | `id` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Run` | `run` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Vectors` | `vectors` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Score` | `score` | yes | yes | yes | yes | — |
| tn1 | `apiapi` | `Probe` | `probe` | yes | yes | yes | yes | — |
| work | `workapi` | `Version` | `version` | yes | yes | yes | yes | — |
| work | `workapi` | `Init` | `init` | yes | yes | yes | yes | — |
| work | `workapi` | `New` | `new` | yes | yes | yes | yes | — |
| work | `workapi` | `Adopt` | `adopt` | yes | yes | yes | yes | — |
| work | `workapi` | `AdoptRift` | `adopt-rift` | yes | yes | yes | yes | — |
| work | `workapi` | `List` | `list` | yes | yes | yes | yes | — |
| work | `workapi` | `Rm` | `rm` | yes | yes | yes | yes | — |
| work | `workapi` | `Gc` | `gc` | yes | yes | yes | yes | — |
| work | `workapi` | `Pin` | `pin` | yes | yes | yes | yes | — |
| work | `workapi` | `Unpin` | `unpin` | yes | yes | yes | yes | — |
| work | `workapi` | `Du` | `du` | yes | yes | yes | yes | — |
| work | `workapi` | `Ready` | `ready` | yes | yes | yes | yes | — |
| work | `workapi` | `Record` | `record` | yes | yes | yes | yes | — |
| work | `workapi` | `Sync` | `sync` | yes | yes | yes | yes | — |
| work | `workapi` | `Env` | `env` | yes | yes | yes | yes | — |
| work | `workapi` | `MergeFile` | `merge-file` | yes | yes | yes | yes | — |
| work | `workapi` | `MergeFolders` | `merge-folders` | yes | yes | yes | yes | — |
| work | `workapi` | `Derive` | `derive` | yes | yes | yes | yes | — |
| work | `workapi` | `Deps` | `deps` | yes | yes | yes | yes | — |
| work | `workapi` | `Trust` | `trust` | yes | yes | yes | yes | — |
| work | `workapi` | `Doctor` | `doctor` | yes | yes | yes | yes | — |
| work | `workapi` | `PluginTest` | `plugin-test` | yes | yes | yes | yes | — |
| work | `workapi` | `Refresh` | `refresh` | yes | yes | yes | yes | — |
| work | `workapi` | `Clone` | `clone` | yes | yes | yes | yes | — |
| work | `workapi` | `Bases` | `bases` | yes | yes | yes | yes | — |
| work | `workapi` | `ForgetBase` | `forget-base` | yes | yes | yes | yes | — |
| work | `workapi` | `PruneBases` | `prune-bases` | yes | yes | yes | yes | — |
| work | `workapi` | `ShellInit` | `shell-init` | yes | yes | yes | yes | — |
| work | `workapi` | `ImportRift` | `import-rift` | yes | yes | yes | yes | — |

## Which program hosts each surface

A program hosts a surface when it, or a package it imports, runs the generated `Run`, `Parse`, `Tools` or `Handle`. Every MCP host found passes the whole of `Tools()`: atlas wraps each tool with its authorization check and orchestrate adds arguments to each tool, and neither drops one. "None" is a surface that is generated and that no program in this repository serves.

| Module | Operations | Subject | CLI | MCP | RPC server |
| --- | --- | --- | --- | --- | --- |
| atlas | 50 | `github.com/cevr/ergo/modules/atlas/api.Api` | `examples/atlas/cmd/atlas` (`pool.ergo`) | `modules/atlas/api/serve`, hosted by `examples/atlas/cmd/atlas` | `modules/atlas/api/serve`, hosted by `examples/atlas/cmd/atlas` |
| board | 39 | `github.com/cevr/ergo/modules/board/board.Api` | `examples/board/cmd/board` | `modules/board/serve`, hosted by `examples/board/cmd/board` | `modules/board/serve`, hosted by `examples/board/cmd/board` |
| clientgen | 2 | `github.com/cevr/ergo/modules/clientgen/api.Api` | `examples/clientgen/cmd/clientgen` | none | none |
| image | 4 | `github.com/cevr/ergo/modules/image/api.Api` | `examples/image/cmd/image` | `examples/image/cmd/image-mcp` | none |
| infra | 6 | `github.com/cevr/ergo/modules/infra/api.Api` | `examples/infra/cmd/infra` | `examples/infra/cmd/infra-mcp` | none |
| orchestrate | 71 | `github.com/cevr/ergo/modules/orchestrate/orchestrate.Api` | `examples/orchestrate/cmd/orchestrate` | `examples/orchestrate/cmd/orchestrate`, `examples/orchestrate/server` | `examples/orchestrate/cmd/orchestrate-server` |
| qualify | 1 | `github.com/cevr/ergo/modules/qualify/qualify.Qualifier` | `examples/qualify/cmd/qualify` | `examples/qualify/cmd/qualify` (`qualify mcp`) | `examples/qualify/cmd/qualify-server` |
| render | 3 | `github.com/cevr/ergo/modules/render/api.Api` | `examples/render/cmd/render` | `examples/render/cmd/render-mcp` | `examples/render/cmd/render-server` |
| tn1 | 8 | `ergo.dev/tn1/api.Api` | `examples/tn1/cmd/tn1` | none | none |
| work | 29 | `github.com/cevr/ergo/modules/work/work.Api` | `examples/work/cmd/work` | `examples/work/cmd/work-mcp` | `examples/work/cmd/work-server` |

## Modules with no hub

No `*api/ergo.gen` is committed under 17 modules, so they have no generated surface.

| Module | Why it has no Api |
| --- | --- |
| `cells` | "five demonstration binaries of a UI host; the owner decides libraries case by case (2026-12-21)" (`compiler/hygiene/testdata/module-surfaces-allow.txt`) |
| `fleet` | "its command line is written by hand; no Api is declared yet" (the same list) |
| `objstore` | "its command line is written by hand; no Api is declared yet" (the same list) |
| `aws`, `cloud`, `cloudflare`, `desktop`, `domain`, `fluid`, `git`, `infra-local`, `simd`, `sqlite`, `sqlmap`, `stm`, `wayland`, `web` | A library with no binary of its own owes no Api ([domain, section 5](../domain.md#5-the-api-declared-once)) |
