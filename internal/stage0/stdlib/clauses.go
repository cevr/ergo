package stdlib

// ArgClause is the reviewed fact of one parameter of a std declaration
// whose body is Go: what the callee does with a function or resource
// argument (docs/spec/types.md, Function values 2; resources.md R17;
// ESC1). The signature declares the clause and the checker holds every
// caller to it, but no checker reads a Go body, so each clause that trusts
// the body is reviewed against it here. TestExternArgumentClauses fails
// when a declaration's clause differs from its entry, or a parameter has
// no entry, so a new one cannot be added unexamined.
type ArgClause struct {
	// Func is pkg.Name for a function, pkg.Type.Op for an operation.
	Func  string
	Param string
	// Clause is the signature's: "non-escaping" (runs only before the call
	// returns, on the calling task, one run at a time; kept by no
	// one), "escaping" (anything else), "lent" (a resource used only
	// before the call returns, kept by no one) or "takes" (owned by the
	// callee).
	Clause string
	// Reason is the body fact that makes the clause true, with the Go body.
	Reason string
}

// ArgClauses is the inventory, in package order.
var ArgClauses = []ArgClause{
	// actor: the runner (MachineSupervise, MachineChild) keeps every
	// function of the machine and calls it on the actor's task, after
	// start or child returned, while the caller runs on.
	{"actor.start", "fresh", "escaping", "MachineSupervise keeps it and calls it on the actor's task at each restart, after start returned"},
	{"actor.start", "decide", "escaping", "MachineSupervise keeps it and calls it on the actor's task after a crash, after start returned"},
	{"actor.start", "step", "escaping", "MachineSupervise keeps it and calls it on the actor's task for each signal, after start returned"},
	{"actor.start", "fire", "escaping", "MachineSupervise keeps it and calls it on the actor's task for each timer, after start returned"},
	{"actor.start", "delay", "escaping", "MachineSupervise keeps it and calls it on the actor's task at each entry, after start returned"},
	{"actor.start", "workOf", "escaping", "MachineSupervise keeps it and calls it on the actor's task at each entry, after start returned"},
	{"actor.start", "hasWork", "escaping", "MachineSupervise keeps it and calls it on the actor's task at each entry, after start returned"},
	{"actor.start", "work", "escaping", "MachineSupervise keeps it and runs it on a work task of the entry, after start returned"},
	{"actor.start", "hasExit", "escaping", "MachineSupervise keeps it and calls it on the actor's task at each end of an entry, after start returned"},
	{"actor.start", "leave", "escaping", "MachineSupervise keeps it and runs it, masked, on the actor's task at each end of an entry whose state has an exit action, after start returned"},
	{"actor.start", "kind", "escaping", "MachineSupervise keeps it and calls it on the actor's task for each decision, after start returned"},
	{"actor.start", "next", "escaping", "MachineSupervise keeps it and calls it on the actor's task for each decision, after start returned"},
	{"actor.start", "out", "escaping", "MachineSupervise keeps it and calls it on the actor's task for each decision, after start returned: StartMachine's sink runs there (lang audit B, F1, probe sink)"},
	{"actor.recovering", "recover", "non-escaping", "ActorRecovering calls recover once, through recoverWith, on the task it was given (the caller's), before it calls start and returns; it keeps nothing"},
	{"actor.recovering", "start", "non-escaping", "ActorRecovering calls start once, on the task it was given (the caller's), after recover returned and before it returns; it keeps nothing"},
	{"actor.keep", "save", "non-escaping", "ActorKeep calls save once, on the task it was given (the step's), and returns after it; it keeps nothing"},
	{"actor.child", "step", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "fire", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "delay", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "workOf", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "hasWork", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "work", "escaping", "MachineChild keeps it and runs it on a work task of the child, after child returned"},
	{"actor.child", "hasExit", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "leave", "escaping", "MachineChild keeps it and runs it, masked, on the child's task, after child returned"},
	{"actor.child", "kind", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.OnEnd", "f", "escaping", "ActorOnEnd keeps f on a (onEnd), and a's runner runs it once, masked, on a's task when a ends, after OnEnd returned"},
	{"actor.child", "next", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.child", "out", "escaping", "MachineChild keeps it and calls it on the child's task, after child returned"},
	{"actor.changesOf", "changed", "escaping", "ActorChanges keeps it in the Seq it returns and calls it on the iterating task for each state, after changesOf returned"},
	{"actor.changesOf", "overflowed", "escaping", "ActorChanges keeps it in the Seq it returns and calls it on the iterating task before a state an overflow dropped others for, after changesOf returned"},
	{"actor.feed", "run", "escaping", "ActorFeed admits it as a source that the actor's runner starts on a task of its own, after feed returned"},
	// actor's reply hold: gated runs a durable step under ActorHeld, and
	// pin arms one reply's gate with ActorHoldPin. The step's hold is bound
	// to the step's task and inherited by the task it started, and the
	// step's end on the step's task releases or refuses the pins.
	{"actor.gated", "body", "non-escaping", "ActorHeld calls body(t) once, on the task it was given (the caller's), before it ends the hold by defer and returns; it keeps nothing"},
	{"actor.pin", "mark", "escaping", "ActorHoldPin runs mark(t) under the hold's lock on the calling task before it returns and keeps nothing, but the hold's lock is shared by the step's end and by pins from tasks the step started, so a mark can run while the step's body runs on the actor's task"},
	{"actor.pin", "release", "escaping", "ActorHoldPin keeps release in the hold's pins, and ActorHeld's defer runs it on the step's task after body returned, including a pin a task the step started took"},
	{"actor.pin", "refuse", "escaping", "ActorHoldPin keeps refuse in the hold's pins, and ActorHeld's defer runs it on the step's task after body returned when the step failed, raised or its save failed, including a pin a task the step started took"},
	// allocs: the heap's one counter (std testing/allocs); std testing,
	// std slices and std json count through it.
	{"allocs.Allocs.PerRun", "f", "non-escaping", "its one provider, Counter, hands f to allocsPerRun, whose Go body AllocsPerRun calls f runs+1 times on the task it was given (the caller's), one call at a time, before it returns; it keeps nothing"},
	{"allocs.allocsPerRun", "f", "non-escaping", "AllocsPerRun calls f runs+1 times on the task it was given (the caller's), one call at a time, before it returns; it keeps nothing"},
	// api: Transport is an operation type with no Go body; its providers
	// are generated Ergo (each transport package's Wire). The clause is the
	// declaration's own: a transport may hand answer to a server it starts
	// (an Effect RPC loopback serves it on a task of its own).
	{"api.Transport.Carry", "answer", "escaping", "no Go body: a provider is Ergo the checker reads; answer is own, so a transport may keep it for a server it starts, as rpc's Loopback runs its handle on a task below the caller"},
	// collections: constraint-only container contracts with no Go body;
	// every provider is Ergo the checker reads, and Map/Then/Fold invoke
	// their callback synchronously during the call and never retain it.
	{"collections.Mappable.Map", "f", "non-escaping", "no Go body: a provider is Ergo the checker reads; Map invokes f synchronously during the call and never retains it"},
	{"collections.Chainable.Map", "f", "non-escaping", "no Go body: included from Mappable; Map invokes f synchronously during the call and never retains it"},
	{"collections.Chainable.Then", "f", "non-escaping", "no Go body: a provider is Ergo the checker reads; Then invokes f synchronously during the call and never retains it"},
	{"collections.Foldable.Fold", "f", "non-escaping", "no Go body: a provider is Ergo the checker reads; Fold invokes f synchronously during the call and never retains it"},
	{"collections.MapFold.Map", "f", "non-escaping", "no Go body: included from Mappable; Map invokes f synchronously during the call and never retains it"},
	{"collections.MapFold.Fold", "f", "non-escaping", "no Go body: included from Foldable; Fold invokes f synchronously during the call and never retains it"},
	{"csv.scan", "each", "non-escaping", "CSVScan calls each in a loop over Go's csv.Reader on the caller's goroutine, one record at a time, and keeps nothing"},
	{"exec.waitFor", "p", "lent", "ExecWaitFor calls p's Wait on the caller's task, or through After on a child that After stops and joins on every exit before it returns; Wait waits on channels and finish runs once, so the child's Wait is sound while the caller owns p; it keeps nothing and never releases p"},
	{"exec.rawReader", "r", "lent", "ExecHostRunningReader gives r back as its view (RunningReader, the same Running): Lines's and Chunks's sequences keep the view, as Running.Chunks's iterator kept its receiver; the view owns nothing and releases nothing, and once r's owner releases r (Wait, Stop, Close) it reads no chunk"},
	{"exec.rawWriteStdin", "r", "lent", "ExecHostRunningWriteStdin calls r.WriteStdin(data) on the caller's task and reads r's name before it returns; it keeps nothing"},
	{"exec.rawCloseStdin", "r", "lent", "ExecHostRunningCloseStdin calls r.CloseStdin() on the caller's task and reads r's name before it returns; it keeps nothing"},
	{"exec.hostRunningDetach", "r", "lent", "ExecHostRunningDetach calls r.Detach() on the caller's task and returns the durable identity, buffered bytes and duplicated raw pipe descriptors before it returns; it keeps no pointer to r"},
	{"exec.ptynativeGoStartWithPTY", "p", "lent", "ExecStartWithPTY checks p's state, acquires p's slave path or handle and releases the parent slave handle on the caller's task before returning; it keeps no pointer to p"},
	{"exec.ptynativeGoSpawnWithPTY", "p", "lent", "ExecSpawnWithPTY checks p's state, acquires p's slave path or handle and releases the parent slave handle on the caller's task before returning; it keeps no pointer to p"},
	{"exec.Sessions.StartWithPTY", "p", "lent", "an operation: Host.StartWithPTY delegates to hostStartWithPTY and MemorySessions.StartWithPTY reads p's ID without retaining p past the return"},
	{"exec.Sessions.SpawnWithPTY", "p", "lent", "an operation: Host.SpawnWithPTY delegates to hostSpawnWithPTY and MemorySessions.SpawnWithPTY reads p's ID without retaining p past the return"},
	// fs: SameAs reads only the identity m kept when it was mapped.
	{"fs.rawMappedID", "m", "lent", "FSHostMappedID reads m's kept device and inode (m.known, m.dev, m.ino) on the caller's goroutine and keeps nothing; it never unmaps m"},
	{"fs.hostSameAs", "m", "lent", "FSSameAs reads m's kept device and inode (m.known, m.dev, m.ino) on the caller's goroutine to compare them with os.Stat's, and keeps nothing; it never unmaps m"},
	{"fs.Folder.Move", "other", "lent", "an operation: MemoryFolder.Move calls other.Key() once on the caller's task and reads the number it gives before the step that moves the entry; it keeps neither other nor its key and never closes other"},
	{"filepath.nativeAllocs.nativePerRun", "f", "non-escaping", "its one provider, nativeAllocCounter, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"json.counted.perRun", "f", "non-escaping", "its one provider, counter, hands f to allocs.PerRun (allocs.Allocs.PerRun's row): AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"json.nativeWordAllocs.nativeWordPerRun", "f", "non-escaping", "its one provider, nativeWordAllocCounter, hands f to allocs.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"mapped.Maps.SameAs", "m", "lent", "no Go body: Host's SameAs is fs.SameAs over its fs.Host, whose body FSSameAs only reads m's kept identity and keeps nothing; an implementation reads m before it returns and never releases it"},
	// http: a streamed client body (httpStreamURL) is read by a goroutine
	// of its own, which hands each part over an unbuffered channel to the
	// caller's task, where accepts and put run; the goroutine is joined
	// before the call returns and never holds either.
	{"http.sendInto", "accepts", "non-escaping", "HTTPDoInto's httpStreamURL calls accepts on the caller's task, once per response head, before it returns; it keeps nothing"},
	{"http.sendInto", "put", "non-escaping", "HTTPDoInto's httpStreamURL calls put on the caller's task, one part at a time, in order, and joins its reader goroutine before it returns; it keeps nothing"},
	{"http.serve", "l", "lent", "HTTPServe serves on l from a goroutine (srv.Serve) that every exit joins (<-served) before it returns, and closes l (Listener.Close is idempotent, so the caller's own release stays sound); it keeps nothing"},
	{"http.serve", "handle", "escaping", "HTTPServe runs handle on a child task per request, many at once, while its own loop runs (lang audit B, F1: as tasks.Transform)"},
	{"http.IntoFile", "fetch", "non-escaping", "HTTPIntoFile calls fetch once, on the caller's task, before it renames or removes the file and returns; it keeps nothing"},
	{"http.fetchInto", "accepts", "non-escaping", "HTTPFetchInto calls accepts through httpStreamURL on the caller's task, once per hop's head, before it returns; it keeps nothing"},
	{"http.fetchInto", "put", "non-escaping", "HTTPFetchInto calls put through httpStreamURL on the caller's task, one part at a time, and joins the reader before it returns; it keeps nothing"},
	{"http.fetchLocal", "handle", "non-escaping", "HTTPFetchLocal calls handle through httpLocalExchange on the caller's task, once per hop, before it returns; it keeps nothing"},
	{"http.fetchLocalInto", "accepts", "non-escaping", "HTTPFetchLocalInto calls accepts on the caller's task, once per final answer, before it returns; it keeps nothing"},
	{"http.fetchLocalInto", "put", "non-escaping", "HTTPFetchLocalInto calls put on the caller's task, at most once, before it returns; it keeps nothing"},
	{"http.fetchLocalInto", "handle", "non-escaping", "HTTPFetchLocalInto calls handle through httpLocalExchange on the caller's task, once per hop, before it returns; it keeps nothing"},
	{"http.routerAllocs.routerPerRun", "f", "non-escaping", "its one provider, routerAllocHost, hands f to allocs.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"http.Net.SendInto", "put", "non-escaping", "an operation: its std providers are Ergo bodies the checker holds to the clause (Client.SendInto through sendInto, reviewed above; InMemory's Handler.SendInto); a user's provider is checked the same way"},
	{"http.Network.SendURLInto", "put", "non-escaping", "an operation: its std provider Remote.SendURLInto is an Ergo body the checker holds to the clause, through fetchInto (reviewed above); a user's provider is checked the same way"},
	{"http.loopbackNetwork.SendURLInto", "put", "non-escaping", "an operation of the law-only type loopbackNetwork (..Network): its one provider is Remote, whose SendURLInto is the Ergo body the checker holds to the clause (Network.SendURLInto above)"},
	{"http.wireHeadAllocs.wireHeadPerRun", "f", "non-escaping", "its one provider, wireHeadAllocHost, hands f to allocs.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	// llm: Model is an operation type with no Go body anywhere in std.
	{"llm.Model.Stream", "put", "non-escaping", "an operation: its std providers (llm/memory's Scripted, Sequence and Held, llm/recorded's Recorded, and the Retry, Fallback and Metered policies) are Ergo bodies the checker holds to the clause, each calling put on the caller's task, one delta at a time, before it returns the turn; a user's provider is checked the same way"},
	{"llm.Model.StreamEach", "put", "non-escaping", "an operation: its std providers (llm/memory's Scripted, Sequence, ScriptedModel and Held, llm/recorded's Record and Replay, the Retry, Fallback and Metered policies, and ObservedModel) are Ergo bodies the checker holds to the clause, each calling put on the caller's task before it returns the turn; a user's provider is checked the same way"},
	// net: UnixConn's body reads each FD, never keeps it.
	{"net.UnixConn.SendFDs", "fds", "lent", "UnixConn.SendFDs reads each FD under its lock on the caller's task: the host path sends dups it closes before it returns (osUnixConnSendFDs), the pipe path retains the pipe's handle of each FD, not the FD (pipeConnEnd.sendFDs); it never closes an FD or keeps one, so the caller still owns fds"},
	{"net.UnixConn.SendMsg", "fds", "lent", "UnixConn.SendMsg reads each FD on the caller's task: the host path duplicates each FD and closes the duplicate before it returns, and the pipe path retains the pipe's handle of each FD, not the FD (pipeConnEnd.sendMsg); it never closes an FD or keeps one, so the caller still owns fds"},
	// prelude: the Task law's provider binds task.Go's body (liveTaskForLaws).
	{"prelude.startLawTask", "body", "escaping", "v1.Go, task.Go's body: it starts body on a task of its own that runs after the call returned, until Wait, Stop or Close"},
	// rpc: rpcCalls starts each Request's handle on a child task of its
	// own, all at once, and the caller's task takes their ends.
	{"rpc.exits", "handle", "escaping", "RPCExits runs handle on a child task per Request, many at once (rpcCalls), while the caller's task collects their ends"},
	{"rpc.exitLines", "handle", "escaping", "RPCExitLines runs handle on a child task per Request, many at once (rpcCalls), while the caller's task collects their ends"},
	{"rpc.exitLines", "emit", "non-escaping", "RPCExitLines calls emit only on the caller's task (rpcCalls' each, in its select loop), one line at a time, before it returns; it keeps nothing"},
	{"scope.OnExit", "body", "non-escaping", "OnExit registers body on the caller's frame, which runs it masked when that frame ends, on the same task, before the frame returns (runtime.md, Exit actions); the checker's frame rules (frames.go, withown.go) hold its captures to that frame"},
	{"sha256.nativeAllocs.nativePerRun", "f", "non-escaping", "its one provider, nativeAllocCounter, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"slices.SortFunc", "compare", "non-escaping", "SlicesSortFunc calls Go's slices.SortFunc on the caller's goroutine, which calls compare only during the call (v1.GoSyncCallbacks lists it)"},
	{"slices.SortStableFunc", "compare", "non-escaping", "SlicesSortStableFunc calls Go's slices.SortStableFunc on the caller's goroutine, which calls compare only during the call (v1.GoSyncCallbacks lists it)"},
	{"slices.counted.perRun", "f", "non-escaping", "its one provider, counter, hands f to allocs.PerRun (allocs.Allocs.PerRun's row): AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"strconv.nativeUnquoteAllocs.nativeUnquotePerRun", "f", "non-escaping", "its one provider, nativeUnquoteAllocHost, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"strings.nativeAllocs.nativePerRun", "f", "non-escaping", "its one provider, nativeAllocCounter, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"strings.nativeContainsFoldAllocs.nativeContainsFoldPerRun", "f", "non-escaping", "its one provider, nativeContainsFoldAllocCounter, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"sync.Modify", "f", "non-escaping", "RefModify calls f once, under r's lock, on the caller's goroutine, and keeps nothing"},
	{"sync.Ref.Update", "f", "non-escaping", "Ref.Update (and RefUpdateOwned) call f once, under the Ref's lock, on the caller's goroutine, and keep nothing"},
	{"sync.syncCounted.syncPerRun", "f", "non-escaping", "its one provider, syncCounter, hands f to allocs.Counter.PerRun (allocs.Allocs.PerRun's row) and does nothing else with it: AllocsPerRun calls f runs+1 times on the caller's task, one call at a time, before it returns; it keeps nothing"},
	{"task.Go", "body", "escaping", "Go starts body on a task of its own that runs after Go returned, until Wait, Stop or Close"},
	{"task.exitOf", "t", "lent", "TaskExit joins t on the caller's task (rt.Handle.WaitBy) and consumes the handle, so a later Wait, Stop or exitOf cannot consume it again; it writes the defect's text into t (why) for exitReason and keeps nothing; the value stays in t (out) for exitValue"},
	{"task.StopAfter", "t", "lent", "TaskStopAfter reads t's rt task on the caller's goroutine and arms an alarm that may Interrupt that rt task later; it never waits for t, takes its value, consumes it or releases it, so t's owner keeps t whole. The alarm keeps only the rt task's identity: an Interrupt after the task ended stops nothing, and a task.Go handle's rt task is never reused (law AlarmOutlivesItsTask)"},
	{"task.exitReason", "t", "takes", "TaskReason reads the defect text TaskExit left in t (why), on the caller's goroutine, and keeps nothing; the handle was consumed by exitOf and holds no value on the paths that call it (ExitOf calls it only when exitOf failed or gave 2 or 3), so its owner's release drains nothing after it, and the call is ExitOf's last use of t"},
	{"task.exitValue", "t", "takes", "TaskValue moves the value out of t (out) and clears it, so the caller owns the value; t was consumed by exitOf (used), so its owner's release drains nothing after it, and the call is ExitOf's last use of t"},
	{"task.exitDefect", "t", "takes", "TaskDefect reads the defect TaskExit captured in t (defect, else why) on the caller's goroutine and returns it, keeping nothing; t was consumed by exitOf, so its owner's release drains nothing after it, as for exitReason"},
	{"tasks.newSetPolicy", "decide", "escaping", "TasksNewSetPolicy keeps it in the Set and calls it on a member's task after a defect, after newSetPolicy returned"},
	{"supervise.newSupervisedSet", "decide", "escaping", "TasksNewSupervisedSet keeps it in the Set and calls it on a member's task after a defect, after newSupervisedSet returned"},
	{"supervise.supervisedSetPolicy", "decide", "escaping", "TasksNewSetPolicy keeps it in the Set and calls it on a member's task after a defect, after supervisedSetPolicy returned"},
	{"tasks.Transform", "f", "escaping", "TasksTransform calls f on child tasks, up to limit of them at once (lang audit B, F1, probes race and race2); it waits for every call before it returns, but the calls run at the same time"},
	{"tasks.Go", "set", "lent", "TasksGo adds a member to set under its lock and keeps set only in that member's task, which set's own Wait, Stop or Close drains (v1.DrainsLends) before set is released"},
	{"tasks.Go", "body", "escaping", "TasksGo runs body as a member of set, on a task of its own, after Go returned"},
	{"testing.At", "f", "escaping", "HookAt keeps f in the process's table of armed points after At returns, and the next task to reach Point(name) runs it on that task (RT-HOOK); a stall of the caller's domain while it is armed stops the run; only a test build calls it"},
	{"time.timeAsleep", "t", "lent", "TimeAsleep reads t's task pointer to compare it with the clock's sleepers, under the clock's lock, on the caller's goroutine, and keeps nothing (FK4-g2-g1)"},
	{"timeout.After", "f", "escaping", "After runs f on a child task (rt.AfterSpan); joining it orders the runs but does not make a caller-owned resource's task-affine operations safe on that child"},
	{"workflow.Store.Commit", "c", "lent", "an operation of workflow.Store, whose providers are Ergo (workflow/memory, workflow/file), no Go body: Commit reads c's grant and keeps nothing, and the checker holds each provider to the clause"},
	{"workflow.Store.Settle", "c", "takes", "an operation of workflow.Store, whose providers are Ergo, no Go body: Settle takes c, the one-shot token of a claim, so a second Settle of it does not check (DUR-W1); Claimed's Close does nothing, so a provider that drops it releases nothing"},
}
