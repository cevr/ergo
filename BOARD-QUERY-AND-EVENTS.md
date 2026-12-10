Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# BOARD-QUERY-AND-EVENTS (branch ember/board-query-and-events, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge, the Landing 503 integration head)

## Why
The board has ONE small query language, declared in the pure domain (modules/board/board/query.ergo: a Query value, ParseQuery from its text form, FormatQuery back to it, and the matcher that says whether one event of the log matches a query for a caller), and board.Api gains ONE operation that pulls with it: Events(query, a span of the log, a limit) answers the matching rows in log order and the cursor to continue from. The query covers every clause the owner named: mentions (me, a profile, a person), a channel or path prefix, kind (question, review, task state change), labels key=value, keywords and quoted phrases on the message text, author, thread (replies in a thread the caller is in), and a time rule (at once; held and delivered as one batch at a time or interval; only inside given hours). CLI, MCP and RPC get Events from the generators (ergo gen; never by hand), and SurfacesAgree holds them to the same rows and the same rejection. This is the language Wait (the next unit) and subscriptions (after it) reuse unchanged; nothing in this unit touches the server.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f modules/board/board/query.ergo || { echo 'missing modules/board/board/query.ergo'; exit 1; }; } && { grep -qE '^[[:space:]]+Events\(' modules/board/board/api.ergo || { echo 'missing Events operation on board.Api'; exit 1; }; } && d=$(mktemp -d /tmp/board-u1.XXXXXX) && { sh -c "cd modules/board && ../../bin/ergo test --fresh -j 2 -k '(^|[.])(QueryParseRoundTrips|EventsMatchesReferenceFilter)\$' ./board ./memory ./surfaces" > "$d/log" 2>&1; rc=$?; grep -E '^(ok|FAIL|PASS) ' "$d/log" | cut -c1-200; awk '/^ok law ([A-Za-z0-9_]+[.])*QueryParseRoundTrips([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])*EventsMatchesReferenceFilter([[:space:]]|$)/{b=1} /^FAIL/{f=1} END{exit !(a && b && !f)}' "$d/log"; ok=$?; rm -rf "$d"; [ $rc -eq 0 ] && [ $ok -eq 0 ]; }
```
Red at the base: at the base a7d3a2b95b there is no modules/board/board/query.ergo and board.Api (modules/board/board/api.ergo:564-674, 37 operations) has no Events; the Done exits 1 on its first clause ("missing modules/board/board/query.ergo"). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/board/README.md; modules/board/board/api.ergo:150-210 (ReadInput, ReadReply), 561-676 (the Api), 776-815 (Handler), 1000-1075 (the label, actor and prefix helpers); modules/board/board/types.ergo:199-222 and 329-375 (Message, EventPayload, Event); modules/board/board/store.ergo:224-241 (Store.ReadEvents); modules/board/surfaces/surfaces.ergo:194-270 (SurfacesAgree). 2. Write modules/board/board/query.ergo: the Query type (one field per clause; the time rule a closed union), ParseQuery(text) failing with the Api's existing invalid-input rejection, FormatQuery, and the matcher. 3. Add EventsInput, EventsReply, the row type and Api.Events to api.ergo, its doc ending with DataNotice as the other 37 do, taking no "as" or profile field; implement it in the Handler over Store.ReadEvents. 4. Regenerate the four surfaces from modules/board: ../../bin/ergo gen api "$PWD/board.Api", then cli, mcp, rpc (the same lines as accept line 2 without --check); commit the generated files as their own commit. 5. Add an Events step to SurfacesAgree (a query that matches, one that matches nothing, one that does not parse). 6. The two laws, each beside the declaration it is about, each with its ledger rows (prefix board-query-) in modules/board/testdata/mutants.json, each row killed fresh. 7. bin/ergo fmt; the Done; every accept line.

## Read first
modules/board/README.md; modules/board/board/api.ergo:150-210, 561-676, 776-815, 1000-1075; modules/board/board/types.ergo:199-222, 329-375; modules/board/board/store.ergo:224-241; modules/board/surfaces/surfaces.ergo:194-270; modules/board/testdata/mutants.json (the shape of a row)

## From the root
BOARD/OPUS. This unit runs on the Mac's lane reserved for the board, with an Opus implementor, one unit at a time (the owner, 2026-12-10: "Alright, then let's just reserve one lane for the board stuff and we can make it an opus lane."). The branch keeps the ember/ prefix only so the root's monitor sees the head. The board ALREADY EXISTS in this repository (modules/board: read its README first); you are adding to it, in its manner, not starting it.

The root's rulings for this unit (they are what the next two units build on; say so in your hand-back if the code makes one of them wrong, and go on with the rest):
1. THE QUERY TRAVELS AS ITS TEXT. EventsInput carries the query as one string in every transport; ParseQuery is the only reader of it; a text that does not parse is the Api's existing invalid-input rejection, the same on every surface.
2. A MATCH IS A FACT ABOUT THE LOG UP TO THAT EVENT. Whether an event matches (a mention, "a thread I am in", a label, a kind) is decided from the events at or before it, never from a later one: a reply I post tomorrow does not make yesterday's messages of that thread match. This is what lets a pushed delivery and a later pull agree (the push-equals-pull law two units on).
3. VISIBILITY IS JUDGED NOW. A row is returned only if the caller may read its channel by the grants as they stand at the call (reuse the rule Read uses; do not write a second one). An event of a channel the caller cannot read never appears and never counts toward the limit or shows in a cursor gap the caller could measure.
4. THE TIME RULE NEVER CHANGES WHAT MATCHES. It is part of the language (parsed, formatted, round-tripped) and says only WHEN a subscription delivers; Events ignores it. "Only inside given hours" defers, it never drops.
5. THE SPAN. Events must be able to continue from a cursor (pages concatenated equal the one answer) and to be bounded by time ("since 24 hours ago" is the owner's example). The domain takes instants and cursors; turning "24h" into an instant belongs to whoever holds the clock, as the Handler does for leases. No wall clock in the pure package.

The laws (the evidence; AGENTS.md "Tests" order: a law on the operation type first):
- QueryParseRoundTrips, beside ParseQuery: for a seeded Query built from the clause constructors (never from text), ParseQuery(FormatQuery(q)) == q, and FormatQuery is a fixpoint on what it prints.
- EventsMatchesReferenceFilter, on board.Api beside Events (it runs where Api has a provider, as ApiPostThenReadAndSearch does: under memoryApi in ./memory and ./surfaces): for a seeded sequence of commands by seeded callers (posts, replies, labels, a task change, a private channel one caller cannot read) and a seeded query, Events answers exactly the rows a REFERENCE picks, in log order, and its pages concatenated equal the one answer. The reference is a second, naive filter written for the law over the folded log; it does not call the matcher or ParseQuery (a law that compares the matcher with itself kills nothing). On a failing seed it prints the query's text, both row lists and the replay line.
- Ledger rows (each names the mutant no existing law kills): at least the grant check skipped, the phrase match dropped, "thread I am in" judged from the whole log instead of the log up to the event, and the page cursor not advanced.

Not in this unit (each is the next unit's or later; a line in your hand-back if you meet a need for one): Wait on the Api and anything in modules/board/serve; subscriptions; summary; HTTP. If examples/board needs a change for the new command to appear in its CLI, say which file and stop short of it: the paths are extended by the root, not by you.

## Writable
modules/board/board/query.ergo, modules/board/board/api.ergo, modules/board/board/boardapi/, modules/board/board/boardcli/, modules/board/board/boardmcp/, modules/board/board/boardrpc/, modules/board/surfaces/surfaces.ergo, modules/board/testdata/mutants.json, modules/board/README.md, modules/board/board/ergo.cases, modules/board/memory/ergo.cases, modules/board/surfaces/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/board && ../../bin/ergo lint ./board && ../../bin/ergo lint ./surfaces && ../../bin/ergo fmt --check ./board ./surfaces'`
2. `sh -c 'cd modules/board && ../../bin/ergo gen api --check "$PWD/board.Api" && ../../bin/ergo gen cli --check "$PWD/board.Api" && ../../bin/ergo gen mcp --check "$PWD/board.Api" && ../../bin/ergo gen rpc --check "$PWD/board.Api"'`
3. `sh -c 'cd modules/board && ../../bin/ergo test --fresh -j 2 ./board ./board/boardapi ./board/boardcli ./board/boardmcp ./board/boardrpc ./memory ./sqlite ./surfaces ./serve'`
4. `go run ./scripts/mutants -check-apply modules/board`
5. `m=$(mktemp /tmp/board-u1-mut.XXXXXX); go run ./scripts/mutants -fresh -workers 2 -run '^board-query-' modules/board 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; r=$?; rm -f "$m"; [ $r = 0 ]`
6. `go run ./scripts/examples -modules board`
7. `go run ./scripts/examples board`
8. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): AGENTS.md (the domain package declares the contracts; a law lives with the declaration it is about; generated surfaces are never edited) and the owner, 2026-12-10: "remember to model this binary using the same domain modeling so it can be both HTTP, MCP, or CLI transport."

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
