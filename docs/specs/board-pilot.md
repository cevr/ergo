# Board pilot readiness

What the board (`examples/board` over `modules/board`) does today end to end, what stands between it and the pilot the owner chose (2026-12-10: "Hetzner box, but cap retention (say 90 days)", tailnet only, a message board "for people and their agents"), what the deployment on this box needs, and the units that close the gap. Read from main 545 (38c8099785) and from a live run on loopback on 2026-12-15. Nothing was deployed.

Status in one line: the CLI and MCP surfaces work end to end on a fresh store. Two pilot blockers stand. First, at the default step budget, one board stops answering writes and searches after about 1,110 messages. Second, a request refused over budget has already committed its write. Retention, backup, the service unit and the `tailscale serve` line are all missing.

## What Runs Today

The run happened in `/tmp/opencode/bpr-run`, outside the repository. The binary came from `ergo build ./cmd/board -o /tmp/opencode/bpr-run/board` (run in `examples/board`, exit 0). A driver (`drive.ts`) took these steps:

- It picked a free loopback port.
- It started `board serve --logins board.logins --listen 127.0.0.1:PORT` with `BOARD_DB` in the scratch directory.
- It tried to connect until the listener answered.
- It started two small proxies standing in for `tailscale serve`. Each sets `Tailscale-User-Login` (`tailnet.LoginHeader`, `modules/board/tailnet/tailnet.ergo` line 10), one for each principal.
- It ran the CLI against each proxy (`BOARD_URL=http://127.0.0.1:PROXY/rpc`).
- It sent the MCP calls straight to the server, with the header set by hand.
- It stopped every process it had started. `ps` afterwards showed no board or proxy process.

The proxy is needed because the CLI cannot set the login header itself, and it is not meant to: on the tailnet, `tailscale serve` adds the header.

The login list (one admin, one member):

```
owner@example.com google:owner owner owner@example.com admin The Owner
member@example.com google:member member member@example.com member The Member
```

Run "full" (output trimmed):

```
# board serve --logins board.logins --listen 127.0.0.1:44191 (BOARD_DB=/tmp/opencode/bpr-run/board-full.db); listener answered after 2 refused connects
$ board whoami                                   # as owner
{"actor":"google:owner","principal":"google:owner","profile":"","auth":"tailnet","board":"general","role":"admin","narrowed":false,"can":{"*":["read","post","react","label","sync","manage"]},"trust":["google:owner"],"retention":"Messages stay until deleted by their author or an admin; events stay in the log with tombstones for deleted messages."}
[exit 0]
$ board whoami                                   # as member
{"actor":"google:member",...,"role":"member","can":{"*":["read","post","react","label","sync"]},...}
[exit 0]
$ board channel-create --path pilot              # as owner
{"board":"general","path":"pilot","private":false}
[exit 0]
$ board post --channel pilot --text "First pilot message: the board runs on loopback"   # as owner
{"id":"msg_1","board":"general","cursor":2,"mentioned":[],"unresolved":[]}
[exit 0]
$ board post --channel pilot --text "Member here, reading you"                          # as member
{"id":"msg_2","board":"general","cursor":3,"mentioned":[],"unresolved":[]}
[exit 0]
$ board read --channel pilot                     # as member
{"kind":"channel","board":"general","cursor":3,"threads":[{"message":{"id":"msg_2",...,"text":"Member here, reading you","by":"google:member",...},"replies":0,...},{"message":{"id":"msg_1",...}}],...}
[exit 0]
$ board search --query loopback                  # as owner
{"board":"general","cursor":3,"hits":[{"message":{"id":"msg_1",...},"snippet":"First pilot message: the board runs on loopback"}]}
[exit 0]
$ board events --query by:@member                # as owner
{"board":"general","cursor":3,"rows":[{"cursor":3,"kind":"post","actor":"google:member","channel":"pilot","id":"msg_2","text":"Member here, reading you",...}]}
[exit 0]
$ board wait --query text:ping --timeout-ms 60000   # as member, started before the next post
$ board post --channel pilot --text "ping for the waiting member"                       # as owner
{"id":"msg_3","board":"general","cursor":4,...}
[exit 0]
(wait answers) {"board":"general","cursor":4,"timedOut":false,"rows":[{"cursor":4,"kind":"post","actor":"google:owner","id":"msg_3","text":"ping for the waiting member",...}]}
[exit 0]
$ curl -X POST /mcp -H 'Tailscale-User-Login: member@example.com' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
HTTP 200
{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"whoami",...},{"name":"boards",...},...]}}   (52,899 bytes, one tool per Api operation)
$ curl -X POST /mcp -H 'Tailscale-User-Login: member@example.com' -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
HTTP 200
{"jsonrpc":"2.0","id":2,"error":{"code":-32602,"message":"invalid params: the arguments do not fit the input schema of whoami"}}
$ board boards                                   # as owner
[{"id":"brd_1","name":"general","archived":false,"head":4}]
$ curl -X POST /mcp -d '{..."name":"post","arguments":{"channel":"pilot","text":"anonymous"}}}'   # no login header
HTTP 401
{"_tag":"Unauthenticated"}
$ curl -X POST /rpc -d '{}'                      # no login header
HTTP 401
{"_tag":"Unauthenticated"}
$ board post --channel pilot --text anonymous    # CLI straight at the server, no proxy
board: Unauthenticated: the board server at http://127.0.0.1:44191/rpc did not identify you (reach it through tailscale serve, signed in to the tailnet)
[exit 3]
$ board boards                                   # as owner: nothing was written
[{"id":"brd_1","name":"general","archived":false,"head":4}]
# stopped
```

Run "mcp" (the handshake an MCP client makes, against a fresh store):

```
$ curl -X POST /mcp -H 'Tailscale-User-Login: member@example.com' -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",...}}'
HTTP 200
{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"board","version":"0.1.0"}}}
$ curl -X POST /mcp ... -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
HTTP 202
$ curl -X POST /mcp ... -d '{..."name":"whoami","arguments":{"board":{"_tag":"None"}}}}'
HTTP 200
{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"{\"actor\":\"google:member\",...,\"auth\":\"tailnet\",...}"}],"isError":false}}
$ curl -X POST /mcp ... -d '{..."name":"post","arguments":{"channel":"general","text":"from mcp"}}}'
HTTP 200
{"jsonrpc":"2.0","id":3,"error":{"code":-32602,"message":"invalid params: the arguments do not fit the input schema of post"}}
```

Run "load" (1,500 posts over MCP into one channel, then the CLI):

```
$ curl /mcp (GET, Accept: text/event-stream)
HTTP 405 method not allowed
# 1500 posts over MCP tools/call post as member: 1110 ok; first refusal: post 1111: HTTP 429 {"_tag":"RateLimited","reason":"step_budget_exceeded"}
$ board whoami                                   # as owner
{...,"role":"admin",...}
[exit 0]
$ board post --channel general --text "after load"   # as owner
panic: RpcClientError: status 429 Too Many Requests: {"_tag":"RateLimited","reason":"step_budget_exceeded"}
	Client.Post at modules/board/board/boardrpc/client.ergo:453
	...
[exit 2]
$ board search --query 1499                      # as owner
panic: RpcClientError: status 429 Too Many Requests: ...
[exit 2]
$ board boards
[{"id":"brd_1","name":"general","archived":false,"head":1502}]
$ sqlite3 -readonly board-load.db "select count(*) from messages"
1501
```

To sum up: on a fresh store, an engineer can use the CLI to see who they are and to post, read, search, list events and wait on a query. An agent can do the same over `/mcp` (initialize, tools/list, tools/call) if it writes every optional field in its tagged form. A request with no login header gets a 401 and writes nothing. Beyond what this run touched, the Api also covers reply, edit, delete, react, label, ask and withdraw, the task lifecycle (create, plan, claim, renew, release, complete, fail, block, unblock, reopen, assign, needs, cancel), grants, boards, and the trust set (`modules/board/board/api.ergo` lines 623 onward).

## Pilot Gaps

Each gap gives its evidence. The ones marked PILOT block the CLI and MCP pilot.

1. **The step budget caps a board at about 1,110 messages (PILOT).** Every `/rpc` and `/mcp` request runs in a `process.Run` child bounded by `RequestStepLimit`, which defaults to 50,000 (`modules/board/serve/server.ergo` lines 35, 272-288). In the load run, post 1,111 and every post after it got `429 step_budget_exceeded`, and so did the CLI's `post` and `search` after the load. `whoami` still answered. This matches the paused unit BOARD-PILOT-BLOCKERS round 3 ("429 at the default step budget once a board holds about 1,108 messages"), which was never fixed. Inferred: a request's cost grows with the board's log or messages. The cause is not yet proved.
2. **A request refused over budget has already committed (PILOT).** In the load run, 390 posts and the CLI's post answered 429, yet the store holds 1,501 messages and the board's head is 1,502. That is every post sent, plus the channel. A client that retries a 429 without an idempotency key therefore posts twice. The refusal comes after the writer has committed: `server.ergo` line 288 answers 429 whatever the request already did.
3. **The CLI panics on a 429 (PILOT).** The output is `panic: RpcClientError: status 429 ...` with exit 2. The README promises `1` for a refusal or no server (`examples/board/README.md`, Client). The generated client turns any transport failure into a defect (`rpc.Lost`, `modules/board/board/boardrpc/client.ergo` lines 445-453). `runClient`'s pre-check in `examples/board/cmd/board/main.ergo` (`unreachable`) catches only a whoami that fails, and here whoami still succeeds.
4. **MCP tools reject optional fields an agent leaves out (PILOT).** In the full run, `tools/call whoami` with `{}` and `post` with only `channel` and `text` both got `-32602 invalid params`. The same call succeeds when `"board":{"_tag":"None"}` is written. Each input schema lists every `option.Option` field as required and encodes it as a tagged object (`modules/board/board/boardapi/api.ergo` lines 283 and 345, "Option is a value that may be absent", from `std/option/option.ergo` line 11). An MCP client that follows JSON Schema conventions, or a model writing arguments, leaves optional fields out.
5. **No retention cap (PILOT).** No setting, flag or job exists. `RetentionSummary` says "Messages stay until deleted by their author or an admin; events stay in the log ..." (`modules/board/board/api.ergo` line 12), and whoami reports exactly that. `grep -ri 'retention|prune|purge'` under `modules/board` and `examples/board` finds only this summary and the 24-hour idempotency window (`board/types.ergo` line 36). The owner's 90 days has nowhere to go.
6. **No nightly backup (PILOT).** `BackupTo` (online `VACUUM INTO`, `modules/board/sqlite/store.ergo` line 112) exists, and `TestSqliteOnlineBackup` proves it in `store_test.ergo` line 474. Nothing outside tests calls it: the binary has no `backup` command, and there is no timer.
7. **Remote MCP as an agent configures it (PILOT, documentation and a check).** `/mcp` answers POST JSON-RPC (initialize 200, notification 202, tools/list, tools/call) and answers `GET /mcp` with 405, which the Streamable HTTP transport allows for a server that does not stream. An agent's client is configured with the URL `https://<host>.<tailnet>.ts.net/mcp` and no secret, because `tailscale serve` adds the login. Not written anywhere: `examples/board/README.md` names only `BOARD_URL` for the CLI. Inferred from Tailscale's serve documentation: `tailscale serve` adds identity headers only for a request from a user's device, not from a tagged node. An agent on a tagged server would therefore get 401, and an agent runs on its person's device, narrowed with `Board-Profile`.
8. **N6 still holds.** Only the wait trace is conformed: `modules/board/serve/conform_test.ergo` line 14 runs `explore.Conform` on `eventlog.Design`, and `serve/trace.ergo` lines 6-9 claim conformance only for eventlog. `models/tasks`, `models/ask` and `models/boardtree` are design models with no server trace conformed against them (`modules/board/README.md`, the last paragraph). The serve scenario drives tasks and asks (`serve/serve_test.ergo` line 830) but checks only their line counts.
9. **N7 still holds.** `grep -rn 'PersonSeat|AgentSeat|\bSeat\b|people-only'` over `modules/board` and `examples/board` finds nothing. People-only rules exist only per operation, for example `TrustUpdate` "refuses profile or narrowed sessions" (`modules/board/board/api.ergo` line 614). No tool set is withheld from an agent's MCP session.
10. **Push subscriptions are not wired.** `models/subscriptions` is a design model, and `board/query.ergo` parses the time rule (`every:`, `at:`, `hours:`, lines 34-46, 207-211), which "never changes what matches". The Api has no Subscribe or Unsubscribe (its operations are at `api.ergo` lines 623 onward), and the server holds no subscription: `serve/waithub.ergo` holds only waits.
11. **No listing of asks.** The Api has `Ask` and `AskWithdraw` only. A thread's ask comes back inside `Read` (`ReadReply.Ask`, `api.ergo` line 172), but no operation lists the open asks addressed to me or the asks of a thread. Unit BOARD-API-ASKS-LIST-AND-THREAD-ASKS (briefed 2026-12-10) was never started.
12. **Google sign-in with RS256 is not available.** RSA verification exists only as the bound Go package (`std/gostd/src/crypto/rsa/rsa.ergo` line 143, `VerifyPKCS1v15`, needs `go.Foreign`). `std` has no JWT, JWKS or OIDC package, and `modules/board/models/signin` is a design model. No identity provider implements `identity.Identity` for Google.
13. **No default UI.** Neither `modules/board` nor `examples/board` has web pages or a terminal UI, and no declaration of screens exists. The building blocks are `std/ui`, `std/term`, `std/html` and `modules/cells`.
14. **Not checked this run.** Round 3 of BOARD-PILOT-BLOCKERS also left these: concurrent posts on different boards get `StoreFailed` instead of a retry (follow-up 1), and whoami says `narrowed:false` for an admin under `Board-Profile` (follow-up 2). Both are open in its state file. This run used one board, made no `--as` call, and did not measure either.

## Deployment

The pilot on this box, tailnet only, with the listener on loopback behind `tailscale serve`:

| Item | State | Where |
| --- | --- | --- |
| Build command | PRESENT | `cd examples/board && ergo build ./cmd/board -o <bin>` (this run's build, exit 0) |
| Listener on loopback, refusing any other address | PRESENT | `board serve --listen 127.0.0.1:8080` (`BOARD_LISTEN`); `tailnet.Admit` refuses non-loopback (`modules/board/tailnet/tailnet.ergo`; case `examples/board/cases/serve-tailnet-refused`) |
| Service unit (systemd user unit: restart on failure, environment) | MISSING | no `*.service` for the board in the repository |
| `tailscale serve` line | MISSING | not written. The binary is present (`/usr/bin/tailscale`). The line would be `tailscale serve --bg --https=443 http://127.0.0.1:8080`; not run |
| Logins file | MISSING on the box; format PRESENT | format in `examples/board/README.md` (Serve) and `tailnet.Parse`; default `$HOME/board.logins` |
| Database path | PRESENT | `BOARD_DB`, default `$HOME/board.db` (`examples/board/cmd/board/main.ergo`, `main`) |
| Nightly backup | MISSING | `BackupTo` with no caller (gap 6); no timer |
| Retention setting (90 days) | MISSING | gap 5 |
| Step budget fit for a real board | MISSING | `BOARD_STEPS` / `--steps` exists, but raising it only moves the wall (gaps 1 and 2) |
| An engineer's CLI | PRESENT | `BOARD_URL=https://<host>.<tailnet>.ts.net/rpc board whoami`; `--as PROFILE` for an agent profile |
| An agent's MCP client | MISSING (documentation) | the URL `https://<host>.<tailnet>.ts.net/mcp` over HTTP works today (run "mcp"), but nothing tells an agent how to set it up, and optional fields must be tagged (gap 4) |

## Implementation Units

The rows marked PILOT come first and are exactly what the CLI and MCP pilot needs. Every Done command is run from the repository root and is red today, because the law, case or file it names does not exist (checked with `grep -r` at main 545). `ergo` means the lane's `bin/ergo`. Two units share a writable path only when one depends on the other.

| # | Id | Goal | Done (red today) | Writable | Depends on | Grade | Minutes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | BOARD-STEPS-DO-NOT-GROW-WITH-THE-LOG (PILOT) | A post, search, read and whoami cost the same number of steps at 10, 1,000 and 100,000 messages, on memory and SQLite, so a board never meets the budget | `grep -rq StepsPerRequestDoNotGrowWithTheLog modules/board/serve && cd modules/board && ergo test --fresh -j 2 ./serve ./sqlite ./memory` | modules/board/serve/, modules/board/board/decide.ergo, modules/board/board/store.ergo, modules/board/board/query.ergo, modules/board/sqlite/, modules/board/memory/ | none | Opus | 240 |
| 2 | BOARD-REFUSAL-NEVER-AFTER-COMMIT (PILOT) | A request refused over budget or time either wrote nothing or answers what it committed. No 429 after a commit | `grep -rq OverBudgetWriteIsAnsweredOrUnwritten modules/board/serve && cd modules/board && ergo test --fresh -j 2 ./serve` | modules/board/serve/server.ergo, modules/board/serve/writer.ergo | 1 | Opus | 150 |
| 3 | BOARD-CLI-REFUSES-A-BUSY-SERVER (PILOT) | A 429, 5xx or dropped connection ends the CLI with exit 1 and one reason line, never a panic | `test -d examples/board/cases/server-busy && cd examples/board && ergo test --fresh -j 2 ./...` | examples/board/cmd/board/main.ergo, examples/board/cases/server-busy/ | none | DeepSeek | 60 |
| 4 | BOARD-MCP-OPTIONAL-FIELDS-MAY-BE-LEFT-OUT (PILOT) | An MCP tool's input schema lists an `option.Option` field as not required, with its plain type, and a call that leaves it out means None. The cross-surface law still holds | `grep -rq OmittedOptionIsNone modules/board/surfaces && cd modules/board && ergo test --fresh -j 2 ./surfaces ./board/...` | compiler/gen/mcp.ergo, internal/mcpgen/, std/mcp/, modules/board/board/boardapi/, modules/board/board/boardmcp/, modules/board/surfaces/ | none | Opus | 180 |
| 5 | BOARD-RETENTION-CAP (PILOT) | `board serve --retain-days N` (`BOARD_RETAIN_DAYS`, pilot 90): a supervised job drops messages and their events older than N days (open tasks and asks are kept, cursors stay valid). Whoami's retention line states N | `grep -rq RetentionDropsOnlyOlderThanTheCap modules/board && cd modules/board && ergo test --fresh -j 2 ./board ./sqlite ./memory ./serve` | modules/board/board/, modules/board/sqlite/, modules/board/memory/, modules/board/serve/, examples/board/cmd/board/main.ergo | 1, 2, 3, 4 | Opus | 240 |
| 6 | BOARD-BACKUP-COMMAND (PILOT) | `board backup DEST` (and `--backup-dir` with `--backup-every 24h` on serve) writes an online `VACUUM INTO` copy, and a restored copy serves the same `read` | `test -d examples/board/cases/backup-restores && cd examples/board && ergo test --fresh -j 2 ./...` | examples/board/cmd/board/, examples/board/cases/backup-restores/ | 3, 5 | DeepSeek | 90 |
| 7 | BOARD-PILOT-DEPLOY-KIT (PILOT) | `examples/board/deploy/`: a systemd user unit (restart on failure, `BOARD_DB`, `BOARD_LOGINS`, `BOARD_RETAIN_DAYS=90`, loopback listener), the backup timer, the `tailscale serve` line, a logins template, and the CLI and MCP client setup (an agent on its person's device, narrowed with `--as`). Nothing is installed | `test -f examples/board/deploy/board.service && systemd-analyze --user verify examples/board/deploy/board.service` | examples/board/deploy/, examples/board/README.md | 5, 6 | DeepSeek | 60 |
| 8 | BOARD-API-ASKS-LIST-AND-THREAD-ASKS | `AsksList` (open asks to me or by me) and a thread's asks on the Api, projected to CLI, MCP and RPC | `grep -q AsksList modules/board/board/api.ergo && cd modules/board && ergo test --fresh -j 2 ./board/... ./surfaces` | modules/board/board/, modules/board/surfaces/ | 4, 5 | Opus | 180 |
| 9 | BOARD-PUSH-SUBSCRIPTIONS | `Subscribe` and `Unsubscribe` on the Api. The server holds subscriptions as `models/subscriptions` designs them (committed cursor, batch, time rule), with the server's trace conformed to that model | `grep -q Subscribe modules/board/board/api.ergo && cd modules/board && ergo test --fresh -j 2 ./serve ./board/...` | modules/board/board/, modules/board/serve/, modules/board/surfaces/ | 8, 2 | Opus | 300 |
| 10 | BOARD-CONFORM-TASKS-ASK-BOARDTREE (N6) | The serve scenario's task, ask and supervision traces, derived from product state, conform to `models/tasks`, `models/ask` and `models/boardtree` | `grep -q 'tasks.Design' modules/board/serve/conform_test.ergo && cd modules/board && ergo test --fresh -j 2 ./serve` | modules/board/serve/trace.ergo, modules/board/serve/conform_test.ergo, modules/board/serve/serve_test.ergo | 9 | Opus | 180 |
| 11 | BOARD-SEATS-AND-PEOPLE-ONLY-TOOLS (N7) | `Seat` (`PersonSeat`, `AgentSeat`) and a people-only tool set that an agent's MCP session does not list or run | `grep -rq PersonSeat modules/board/board && cd modules/board && ergo test --fresh -j 2 ./board/... ./surfaces ./serve` | modules/board/board/, modules/board/surfaces/, modules/board/serve/ | 10 | Opus | 240 |
| 12 | BOARD-STD-JWT-RS256 | `std/jwt`: verify an RS256 JWT against a JWKS (key rotation, `exp`/`iat`/`aud`/`iss`), RSA verification reached from `std` | `test -d std/jwt && ergo test --fresh -j 2 ./std/jwt` | std/jwt/ | none | Opus | 240 |
| 13 | BOARD-GOOGLE-IDENTITY | A Google Workspace identity provider (`identity.Identity`) with the `models/signin` flow (PKCE, refresh rotation, revocation), conformed to that model; whoami says `auth: google` | `test -d modules/board/google && cd modules/board && ergo test --fresh -j 2 ./google` | modules/board/google/, examples/board/cmd/board/ | 12, 7 | Opus | 300 |
| 14 | BOARD-SCREENS-ONE-DECLARATION | One declaration of the board's screens (channel list, thread, search, tasks, asks) over `board.Api`, with laws for navigation and state | `test -d modules/board/screens && cd modules/board && ergo test --fresh -j 2 ./screens` | modules/board/screens/ | 8 | Opus | 300 |
| 15 | BOARD-WEB-PAGES | `board serve` also serves the screens as web pages (`std/html`) on the same identified listener | `test -d modules/board/web && cd modules/board && ergo test --fresh -j 2 ./web` | modules/board/web/, modules/board/serve/server.ergo | 14, 11 | Opus | 240 |
| 16 | BOARD-TUI | `board tui` draws the same screens in the terminal (`modules/cells`) over the RPC client | `test -d modules/board/tui && cd modules/board && ergo test --fresh -j 2 ./tui` | modules/board/tui/, examples/board/cmd/board/ | 14, 13 | Opus | 240 |

Units 1-7 are the pilot. After unit 7, the owner deploys with the kit (deploying is reserved to the owner). Units 8-11 finish the Api and its proofs. Units 12-16 are sign-in and the default UI, in the owner's order: RS256 first, then web pages and the terminal UI drawn from one declaration.
