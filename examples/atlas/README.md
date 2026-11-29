# atlas

Control-plane runtime, SQLite persistence, Streamable HTTP `/mcp` server with
SHA-256-hashed per-thread bearer auth (D11-D13), non-blocking host telemetry
(`HostCapacity`), and non-spawning periodic `WellnessReport` checks (q210)
projected from `modules/atlas/api.Api` (`ergo gen api|rpc|cli|mcp`).

    atlas [--store PATH|:memory:] mcp
    atlas [--store PATH|:memory:] serve [--http 127.0.0.1:8787]
    atlas --store PATH serve [--http ADDR] --control CONTROL [--pty PROGRAM]
    atlas --store PATH serve --take-over CONTROL [--abort]
    atlas --store PATH serve [--http ADDR] --control CONTROL [--pty PROGRAM] --spoil-image
    atlas --store PATH serve-drill CONTROL [abort|spoil-image]
    atlas refusal-story
    atlas [--store :memory:] pool-daemon | refusal-drill | no-herd
    atlas --store PATH pool-held [admit]
    atlas --store PATH refusal-restart-drill
    atlas remote URL COMMAND ...
    atlas [--store PATH|:memory:] wellness
    atlas [--store PATH] work JOB
    atlas --store PATH restart-drill JOB
    atlas --store PATH cutover-daemon first|next|abort CONTROL
    atlas --store PATH cutover-drill CONTROL [abort]
    atlas image-daemon write|resume IMAGE
    atlas image-drill IMAGE
    atlas [--store PATH|:memory:] [--json] [--yes] COMMAND ...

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

Durable work (`modules/atlas/serve`):
- `work JOB`: one daemon incarnation: `BootReconcile`, the RestForOne
  supervision tree (store-owner, pool-hold-scheduler, handle and turn
  supervisors), then it starts or resumes JOB, prints `working JOB`, and
  finishes it when a `finish` line arrives on stdin; on end of input it shuts
  the tree down and leaves JOB open for the next boot.
- `restart-drill JOB`: starts `work JOB`, kills it with SIGKILL once it is
  mid-work, starts it again (the boot resumes JOB and it finishes), starts it a
  third time (nothing runs twice), and prints how many times JOB was settled.

Live cutover (`modules/atlas/serve`, models/cutover):
- `cutover-daemon first CONTROL`: boots, serves `epoch=N` over HTTP on a
  loopback port and waits on the Unix socket CONTROL for a successor; it hands
  over duplicates of the listening socket and of CONTROL by `SCM_RIGHTS`,
  stops accepting (connections wait in the kernel backlog), exits once the
  successor commits, and shows its old lease is fenced.
- `cutover-daemon next CONTROL`: adopts both sockets, commits the lease at the
  next epoch, acknowledges, and serves on the same port until end of input.
- `cutover-daemon abort CONTROL`: adopts both sockets and exits before the
  commit; the old daemon rolls back to the copy of its listener it kept and
  serves the same address again until end of input.
- `cutover-drill CONTROL [abort]`: runs both and asks the same address before and
  after the cutover.

State image (`modules/atlas/stateimage`):
- `image-daemon write IMAGE`: steps the handover machine until the successor
  holds the listening socket, and writes its state with an open approval
  request (two machine kinds) into the checked image IMAGE.
- `image-daemon resume IMAGE`: maps IMAGE (checked before it is read), reads
  both states in place, and continues the handover to its end.
- `image-drill IMAGE`: runs both as separate processes and prints the state an
  uninterrupted run reaches, which the successor must reach too.

Live cutover of `atlas serve` on SIGUSR1:
- `serve --control CONTROL [--pty PROGRAM]`: serves HTTP, listens on CONTROL,
  and runs PROGRAM on a pseudo-terminal. On SIGUSR1 it waits for a successor on
  CONTROL (SIGINT/SIGTERM or a second SIGUSR1 cancel the wait), and hands over
  the listener, CONTROL and the terminal's master; the program keeps running.
  If the successor ends before the commit, the daemon rolls back and still owns
  the terminal. At the cutover it writes its handover machine's state image to
  CONTROL.image and sends it as one more descriptor; `--spoil-image` flips its
  last byte first.
- `serve --take-over CONTROL [--abort]`: dials CONTROL, adopts the sockets and
  terminals, commits the lease at the next epoch and serves on the same port;
  `--abort` ends before the commit. It maps the state image it was sent and
  resumes the handover machine from it; a refused image makes it decline before
  the commit, and the daemon rolls back. The terminal child's exit is collected
  once, by its owner (`ObservesChildExit`).
- `serve-drill CONTROL [abort|spoil-image]`: runs both, sends the first
  `kill -USR1`, and shows the same address serving and the same shell answering
  on its terminal.

Refusals (`modules/atlas/refusal`, ATLAS-REFUSAL-STEERING):
- `refusal-story`: a start asks for one model, the provider gives another and
  holds it on every account; its session and orchestrator each get one plain
  notice; the orchestrator cancels it from outside (once: a second cancel and
  the hold's end are refused); the owner moves a second start to another model
  and says "not that" to a third; a fourth runs on a substituted model and both
  are told.

- `pool-daemon`: two fake providers on two logins run starts through the pool
  (`StartOnPool`): login L1 refuses one model with a 429 that names an end,
  which holds only that model on L1. L1's other model and login L2 keep
  serving. A start on a client of another model is refused, never run. The
  daemon serves the Api over RPC on a loopback port and waits, on an event,
  for the held start to be steered.
- `remote URL COMMAND ...`: the generated CLI against an Api served over RPC.
- `refusal-drill`: starts `pool-daemon` and cancels its held start from a
  second process (`remote ... start-steer`). A second steer is refused (not
  held).
- `pool-held [admit]`: opens the refusal desk the store keeps and prints its
  holds and held starts; `admit` runs one admit event (two starts at most).
- `refusal-restart-drill`: kills `pool-daemon` with SIGKILL while it holds a
  start, then shows with `pool-held` that the hold and the start survive, that
  an ended hold is not restored, and that one admit event lets the start go.
- `no-herd`: five starts wait on one hold; when it ends they leave two at a
  time, oldest first.

Cases exercise `host-capacity`, `wellness-report`, `thread-turn-cli`,
`cli-not-found`, `mcp-thread-and-wellness`, `restart-kill9-resume`,
`cutover-listener-handover`, `cutover-abort-rollback`,
`serve-usr1-terminal-handover`, `serve-usr1-abort-keeps-terminal`,
`serve-usr1-refused-image-keeps-old`, `refusal-hold-survives-daemon-restart`,
`refusal-hold-end-admits-few-at-a-time`,
`refusal-told-and-cancelled-from-outside`, `pool-refusal-steered-from-second-process`
and `state-image-resume`
deterministically.
