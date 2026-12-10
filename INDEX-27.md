# Ember batch 27, 2026-12-10T15:56:36Z: FOR THE MAC (10 units; planner D's rest: the class 3 and 4 backlog)

Every unit: base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 (origin wf10/g503-merge), branch ember/<id in lower case>. None depends on another (units that do are held here until their parent is accepted). They run beside the ledger re-anchor units, after batches 23, 24 and 26.

1. WS8-STORE-LIVE-HEADS-AND-BUDGETS.md: Evict store entries in compiler/evict by workspace/branch live-head manifests, 2 GiB per-repo budgets, and idle shrinkage under 10 GiB cap About 70 min.
2. FLEET-LEASE-WATCHDOG.md: Self-fence fleet route.Renewer when a write-lock waiter stalls past bound or observed store clock skew exceeds owner.Config.Skew About 65 min.
3. FLEET-SUPERVISE-STRATEGY-SURVIVES-TAKEOVER.md: Add models/fleet/supervise.ergo proving StrategySurvivesTakeover, MonitorFollowsOnlyOnReregister, and EachMonitorNotifiedOnce About 50 min.
4. V-RIFF-EVAL-REPLAYS-STORED-CASES.md: (a BUMP) Replay stored law cases from ergo.cases in compiler/eval, compiler/testexec, and compiler/cmd/ergo instead of refusing the package About 55 min.
5. RENDER-MP4-MULTI-FRAME-CLIP.md: Widen modules/render/mp4.Clip to multi-frame video sequences with Fps and 96 kHz FLAC audio About 65 min.
6. RENDER-FRAME-NEXT-DUE-AND-REASONS.md: Add demand-driven frame pacing (NextDue: Idle | EveryFrame | At) and counted frame reasons in modules/render/pace About 60 min.
7. RENDER-DEFERRED-WORK-COUNTED-QUEUE.md: Add deterministic counted deferred-work queue ordered by (expiryFrame, id) in modules/render/deferq with UrgentFirst and DeferredNeverStarves laws About 50 min.
8. NB2-MIR-INSTRUCTION-CARRIES-ITS-POSITION.md: Carry per-instruction source positions through compiler/nb2/{mir,fromcheck,emit} and tighten DWARF .debug_line law to statement lines About 65 min.
9. ATLAS-KERNEL-LUAU-RESTART-REPLAYS-THE-LOG.md: Replay recorded State.History on Luau kernel worker restart in modules/atlas/kernel so data globals survive worker crashes without host re-calls About 60 min.
10. W-FLEET-SIM-N-NODES-ONE-PROCESS.md: Add modules/fleet/sim running N fleet nodes under one seeded event scheduler and fault injector in one process, wired into examples/fleet About 70 min.
