# atlas

Control-plane runtime, SQLite persistence, Streamable HTTP `/mcp` server with
SHA-256-hashed per-thread bearer auth (D11-D13), non-blocking host telemetry
(`HostCapacity`), and non-spawning periodic `WellnessReport` checks (q210)
projected from `modules/atlas/api.Api` (`ergo gen api|rpc|cli|mcp`).

    atlas [--store PATH|:memory:] [--http ADDR] [--json] COMMAND ...
    atlas commands

`atlas commands` prints every command's usage and what it does. Each command
is declared in its own file under `cmd/atlas` as `func <name>Command()
Command` (its name, usage, help and run); `scripts/atlascmds` derives the
list `cmd/atlas/commands_gen.ergo` from them (`ergo task gen`, checked by
`ergo task gen --check`), so adding a command edits only its own file. A
first word no command names goes to the CLI generated from the Api
(`atlas --help`).

The store defaults to `$XDG_STATE_HOME/atlas/state.db` (or
`~/.local/state/atlas/state.db`). Passing `--store :memory:` uses an isolated
in-memory SQLite store for process lifetime without writing disk files.

Environment overrides for deterministic cases:
- `ATLAS_NOW`: fixed Unix millisecond timestamp
- `ATLAS_HOST_STATIC`: JSON `host.Status` (or `{"status": host.Status}`)
  snapshot backing `api.NewStaticHostCapacity`

HTTP endpoints (`serve`):
- `GET /healthz`, `GET /wellness`: non-spawning `WellnessReport` JSON
- `GET /host/capacity`: non-blocking `HostCapacityReport` JSON
- `POST /rpc/<Operation>`: generated `apirpc` dispatch
- `GET|POST|DELETE /threads/<threadID>/mcp`, `/mcp`: per-thread `/mcp`
  endpoint enforcing SHA-256 bearer auth (`hmac.Equal`), 24h turn-only idle
  expiry, close/rotate revocation, and D13 outside-audience handler refusals

Each folder under `cases/` is one case (its args, env and expected output);
`go run ./scripts/examples atlas` runs them all.

## Run one unit on a live provider

One unit (a DeepSeek implementor and a verifier of another maker, both on
OpenCode Go) run to ready by the daemon, from the checkout's root (`$A` is
the atlas binary, `$D` a fresh folder; the full script is the receipt's
`commands.txt` under `tmp/orchestrate/wf10/units/ATLAS-SERVE-RUNS-ONE-LIVE-UNIT-THROUGH-OPENCODE-GO/live`):

    (cd examples/atlas && ../../bin/ergo build -o "$A" ./cmd/atlas)
    "$A" --store "$D/state.db" login opencode-go --from-opencode
    # $D/repo: a git repository; $D/b.json: the brief (implementor deepseek-v4.1-flash, verifier claude-haiku-5-5, no script, "spend":{"input":300000,"output":30000})
    ATLAS_TAP="$D/tap" "$A" --store "$D/state.db" serve --http 127.0.0.1:0 --control "$D/ctl.sock" > "$D/serve.log" 2>&1 &
    "$A" --store :memory: remote "http://<addr from serve.log>/rpc" unit-run --brief "$D/b.json"
    # wait for "work: unit-greet handed back" in serve.log, then ask again to read the steps
    "$A" --store :memory: remote "http://<addr>/rpc" unit-run --brief "$D/b.json"

`login --from-opencode` reads OpenCode's own `opencode-go` credential (its
database, read in place and left unchanged) and stores the key in
`$D/state.db.keys` (owner-only); it never prints the key, and the daemon
uses it from its next start. A thread with no script runs live, so the brief
needs a spend bound on input and output tokens for the whole unit; a turn
that reaches it ends the run as spend-bound-reached. `ATLAS_TAP=DIR` keeps
each live exchange in DIR (`N-request.txt`: method, path and body, never a
header; `N-reply.txt`: status and the stream as it arrived): that is the
run's transcript. The steps `unit-run` prints name each turn's model and
its tokens in and out.
