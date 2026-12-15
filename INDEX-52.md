# Ember batch 52 (for the Mac): 10 units, on main 546

Base for all: d79bf1a0595d6d3942b71346d5793eb66c25ab92 (origin main 546, landed 2026-12-15T03:26Z). Heads come back as origin ember/<id lowercased>.

Cut by planner SWARM-STDX: each adds ONE exhaustive law to one example (the law beside the declaration it is about) and one or two rows to that example's own ledger; no two share a file. NOT screened by the hel root this time (the Linux host is at load 50 and both of your hosts were idle): run each Done at the base first; green at the base = stop and say so. Known at this base, not yours: scripts/examples, TestCompilerCheckAgrees, TestSelfHostedLintHoldsCeilings; and `cd modules/cells && ergo test ./...` (five S108 lines; its fix is verified here and lands with 548).

- EXAMPLES-CHAT-SERVER-EXHAUSTIVE-SIGNAL-OWNERSHIP-LAW: examples/chat/server/server.ergo matches room.Signal exhaustively in owns and adds law OwnsAllowsJoinAndRefusesImpersonatedSignals (40 min)
- EXAMPLES-EXTRACT-READER-EXHAUSTIVE-FIX-LAW: examples/extract/reader/reader.ergo matches json.Fix exhaustively in onlyFences and adds law ProseFixesAcceptOnlySurroundedAndFenced (40 min)
- EXAMPLES-PIPELINE-RUN-EXHAUSTIVE-DECISION-FORWARD-LAW: examples/pipeline/run/run.ergo matches machines.Decision exhaustively and adds law ForwardAdvancesToTerminalAndThenFailsClosed (45 min)
- EXAMPLES-DOWNLOADS-FETCH-EXHAUSTIVE-DECISION-AND-END-LAW: examples/downloads/fetch replaces closed End and Decision rest arms with exhaustive matches and adds law QueuedIgnoresWorkSignalsUntilBegin (50 min)
- EXAMPLES-REGEX-NFA-EXHAUSTIVE-INST-CLOSURE-LAW: examples/regex/nfa matches Inst exhaustively across machine and workspace and adds law WorkspaceClosureAgreesWithPureClosure (45 min)
- EXAMPLES-RESPD-COMMAND-EXHAUSTIVE-RESP-VALUE-LAW: examples/respd/command/command.ergo matches resp.Value exhaustively in Parse and bulks and adds law NonBulkArrayFramesParseAsProtocolInvalid (40 min)
- EXAMPLES-JOBS-EXHAUSTIVE-DECISION-APPLY-LAW: examples/jobs/jobs/job.ergo matches machines.Decision exhaustively and adds law ApplySettlesTimerAndRefusesEndedStates (45 min)
- EXAMPLES-PAIRING-EXHAUSTIVE-FLOW-AND-TIMEOUT-LAW: examples/pairing matches Flow and Decision exhaustively in pair/flow.ergo and adds law FailedTimeoutReturnsToSettledStart (45 min)
- EXAMPLES-EVENTS-CLI-EXHAUSTIVE-MODE-AND-TALLY-LAW: examples/events/cmd/events/main.ergo matches Mode exhaustively and adds law ParseModesAndStreamingTalliesAgree (40 min)
- EXAMPLES-ROUTER-ROUTE-EXHAUSTIVE-ANSWER-AND-DECISION-LAW: examples/router/route replaces closed Answer/Router/Signal/Decision rest arms with exhaustive matches and adds law UnroutedUnknownTopicPreservesTable (50 min)
