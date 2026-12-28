- 2026-12-21 memory-block-roots-only (b5b7b663): the memory start block was paid on every subagent request (86% of requests) though subagents cannot save notes; a session with a parent now gets none and searches instead. Lesson: inject per role, not per session.

## 2026-12-22 (night): four lessons from the mods side

- **A check that reports but does not block goes red and stays red.** The deep run was red for three to four weeks (19 real causes dated Nov 25 to Dec 21) because its result was "reported, not a block" and each land's check judged only what the change touched (debt "since the base", tests "affected"). Atlas: every law has an owner and a red one opens a unit by itself; a whole-tree run is on a schedule whose red is a blocking item, not a notice.
- **A report that arrives can still be lost at the compaction.** A child's report delivered inside a digest of several results was not named in the parent's checkpoint, and the checkpoint's log-reading sections came back unread in 33 of 33 compactions of a long session (the read started from the first turn and ran out of its time). Atlas: what a root owes and has received lives in typed rows the checkpoint reads in constant time, never in a re-read of the transcript.
- **"Still waiting" must not settle a task.** A child that ended a turn while its own detached shell ran was treated as finished, so its real answer went to no one (three proven losses). Atlas: a task settles on a hand-back call, and an answer its parent never received is delivered again.
- **Run state read from prose rots.** 98 regular expressions read role, unit, round, verdict and heads out of descriptions, final messages and documents; the units meant to delete them never ran, and 61 new ones appeared in three weeks. The owner's ruling: replace each with a tool call or a typed row; no fallback reader. Atlas already has hand-back-record: use it from the first day.
- **Small:** a folder watch on a loaded Mac can miss a change made just after it starts (133 of 200 lost at load 37): use a kernel lock, not a watched lock folder. macOS rejects the memory ulimit the mutant runner sets: a mutant run needs another bound on darwin.


- **Server memory, measured after the retention fix (Dec 22):** one server over six hours of a very busy night held 1.7 to 3.9 GiB, 2.6 GiB at 5 h 45, with no upward trend; before the fix it was 18 GiB at 2 h. Keep a sampler that survives restarts: the first six-hour reading was lost to an install's restart.

## 2026-12-22 (afternoon)
- A second user on one host: the server's own port is fixed per release channel, and the digest page and mail listener bind fixed ports and one name per host. A harness that may run twice on a host takes its ports and names from per-user data, never constants; the health probe must follow the same data.
- A status store that moves a unit at every session end fights any design where only an explicit hand-back call moves it: an implementor that ends a turn to wait on a shell was read as "waiting" and dropped out of the idle nudge. In-memory test ledgers must carry the real store's rules, or a test against the real binary must exist.
- A waiting child (its turn ended, its own shell still runs) is a third state, not "done": the verifier found the dock, the list, the handle and keep-warm all read it as finished, and a hand-back line in its first words moved its unit early.
- Date formatters: building an Intl.DateTimeFormat per call cost 0.069 ms against 0.0004 ms for a kept one. One transcript row built ten; 100 rows cost 137 ms in the TUI; a digest view of 8,000 events built 16,442 formatters (619 ms). Found with a native sampling profile (19% of a server's samples in ICU date-format construction); the JS caller needed a counting wrapper to find.
- Notices must name only tools the reader has: a progress notice told a root to call two tools it lacks.

## Lessons of Dec 22-23 (mods; added by the Mac root)

- **Measure a UI event's cost against the family's size.** One streamed token made the TUI work out the whole family of children; a root with 2,600 children paid from the first minute. The law that caught it counts work per event at 100 and at 3,000 children and demands the same number.
- **A per-row function must never walk the transcript.** Drawing a row looked up, for each answered question, the call that asked it by decoding every part of every loaded message. Cost = letters x parts x a schema decode, per measurement: it grew with the session's age and fell at a restart ("slower over hours"). With 25 letters and 2,000 parts: 8.57 s of CPU per 10 s against about 1.0 s after keeping an index updated as parts arrive. Law: a row, a notice and a token pass decode zero parts at 200, 2,000 and 20,000 parts.
- **Scheduled server work must read what changed, not every session.** Timers that re-read ended children and closed question sheets cost a quiet server about 181,000 statements a minute at 3,000 ended children; about 190 after. Law: reads per quiet minute are the same at 100 and 3,000 ended.
- **A registry of settled things is its own load.** 7,817 stored handles, one open; a start walked them all (a 26 s stall). Track what is live; history belongs in the transcript.
- **Compare servers at equal age.** A restarted server runs near a core for 40 minutes; a rollback judged against an old server looks like a regression. Take readings at 10 min, 1 h, 3 h on both.
- **Effect's generators cut the stack at each resume**, so a CPU profile names the read and not the timer that started it. A per-fiber trace that records who set a call off (see prior-art-pinpoint.md) is the missing tool; without it an implementor finds callers by reading.
- **A CPU budget that is not scaled on a busy host fails good code.** Two simulation files run within 1-5% of their budget; the calibration saw the host 16-38% slower than the reference but pinned its factor to 1 because the host was busy. Bisecting across four heads showed the installed head equally red: look at the budget's rule before blaming the change.
- **A check the merge gate does not run goes red on main.** A docs check (every world suite listed in a feature file) is only in the deep run; a unit added a suite and landed green.
- **A document keyed by repository can be read empty from another directory.** A verifier read an empty findings document (the same name under another repository's ledger) and rebuilt its rig. One document per run, or no empty mirror.
- **The handle design clashed with the kernel**: see kernel.md, "A cell outlives its turn". A 9 s call cut a cell and cost three turns; the code after a slow call never ran.
- **Two halves built against stand-ins need one run together before a verifier.** The kernel and registry halves of the cell design were each green alone; merged, typecheck and 1,201 tests were run once before anything stacked on them.

## Lessons of Dec 24 (mods)

- **"Only if none is running" drops a request.** A resume asked for while an earlier one was failing was discarded, and a parked cell was stranded in 24 of 80 runs. Record the request and look again when the running one ends.
- **Two units that each passed alone doubled a letter when joined.** The outgoing plugin took an answer meant for the incoming one. An answer belongs to the instance that asked.
- **A copied workspace kept its source's id,** so its removal was refused. A copy needs its own identity.
- **A quota reading must be shared by the hosts that use it.** One host refused a start on a reading 102 minutes old while another held one 10 minutes old with room to spare.
- **A cost test on a single CPU sample fails good code.** One such test made two of the day's four red merge checks, once on a quiet host. Take the least of several samples.

## Lessons of Dec 25 (mods)

- **A list that stops at its limit must say so.** A root moved all its workers to a new model from a list of 100 rows, reported it done, and found seven more later. The answer should give the total beside the rows.
- **A fix can be proven by the first event it was made for.** The marker fix was installed at 08:14Z; at 08:37Z a request with 119 letters read its whole prefix. Name that event before the install, so that someone looks for it.

## Lessons of Dec 26 (mods)

- **A list must name its scope.** A root listed its alarms, did not see one that another session had set, recorded that none existed and started the same work twice. The answer should say "this session's only".
- **One definition, one place.** The code ended the rest 15 minutes after sunset and a brief said 30, so a session started by the first rule stopped by the second. A brief should call the definition, not restate it.
- **A fix that must not change who is admitted needs that as its law from the start.** One such fix failed its verifier twice, each time by changing admission.

## Lessons of Dec 27 (mods)

- **A Done line must say which cases are outside it.** A quiet-time change met its main promise in round 1; rounds 2 to 5 were about order in rarer and rarer cases.
- **Before handing back one small hole, compare the fix with the brief.** The orchestrator's own small fix replaced a round of 733 requests.
