# Prior art: retrieval programs written at the time of the question (Hatchery, 23 Dec 2026)

Source: https://hatchery.build/blog/generating-retrieval-algorithms-at-test-time (a vendor's essay; one benchmark, 15 tasks, 45 trials per arm; its prompt told the model the strategy).

## What it claims
- An agent that searches raw logs by tool calls loads the search results into its own window. One that runs code in a stateful REPL, with the log queryable (SQL, full-text, vectors) and a cheap model callable from that code, puts 20 to 40% fewer memory tokens in its window while working over 2 to 36 times more text outside it (median 327K tokens held in REPL state, 23 sub-model calls per task).
- Pass rate on Letta's Frontier Memory rose 6.7 to 15.6 points for three models at about the same cost per task; the small model with the REPL beat the large one without it at a tenth of the cost.
- Compression is deferred: nothing is summarised when it is stored. The raw log is kept, and the model writes the retrieval for the task once it knows what the task is.
- The winning strategies were not designed: one searched by the user's phrasing style after noticing where he states rules; one split past sessions into accepted and rejected and compared their last steps.

## What OpenCode mods already has
- The kernel is the stateful REPL: bindings persist, tools are functions, calls run in parallel, output to the window is capped.
- sessions_search and sessions_read over the verbatim log; checkpoints that point back to the turns they replaced.

## What it lacks (Atlas should have these from the start)
1. A cheap model call from a cell: infer(prompt, { schema, model }) -> a typed value, synchronous, no session, safe to run 20 at once. Today the only model call from a cell is a subagent: a whole session whose report arrives as a later message.
2. The log as a table: read-only SQL over turns and parts (session, step, role, text, time, tool, exit), with full-text search, from a cell. sessions_search answers snippets into the window; it cannot be filtered, joined or counted.
3. Run state as tables too: ledger, queue, commitments, receipts, findings files. The riff, a cold resume and a root after a compaction all ask "what happened to X" and today read files into the window.
4. Kept retrieval programs: a query that worked is saved by name with what it answers, so memory holds how to find, not a one-line conclusion.

## Where it would pay first (measured pains of ours)
- A root reading a verifier's findings and a worker's report: the full text enters the window; a cell could extract { verdict, findings[], head, checks[] } by schema and keep the rest in a binding.
- Cold resume from a fold: a verifier noted the checkpoint can drop the file path, decision and failing test a worker needs; with the log queryable the worker fetches them when it needs them.
- Memory notes: eager one-line compression; the essay's result says keep the note as an index entry and the turn as the truth.
- The daily riff: its measurements are already SQL over opencode.db; its reading of sessions is not.

## Cautions
- Not our measurement. Before building beyond the two primitives: take 20 real questions from our own logs (owner preferences, "why did unit X fail", "what did the owner say about Y"), answer each with today's tools and with SQL + infer, and count correct answers and window tokens.
- Sub-model calls cost money and quota: the pool must meter infer as it meters starts.
- A schema-typed answer from a small model can be wrong: keep the source turn's reference beside every extracted fact.
