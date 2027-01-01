# Atlas's command line, modelled on OpenCode's

`atlas` with no command opens the TUI, as `opencode` does (owner, 2026-12-23: "atlas should open yhe tui, model after ooencode cli"). The OpenCode column quotes `opencode --help` and `opencode <subcommand> --help` for run, serve, service, session and mini, read on 2026-12-24. The decision is about `atlas [flags] [directory]` and Atlas's commands (`atlas commands` and `atlas --help` list them).

## Form by form

| OpenCode | Atlas before this page | Decision |
|---|---|---|
| `opencode <subcommand> [flags] [<directory>]`; "Directory to start OpenCode in (optional)" | no command printed the generated CLI's help, exit 0 | The same form now: no command opens the TUI. The directory is where the TUI's daemon runs. |
| `--server string`: "Connect to a server URL instead of the background service" | `atlas tui --server URL` | The same form now: `atlas --server URL`. `atlas tui --server URL` stays. |
| `--standalone`: "Run with a private server instead of the background service" | nothing | The same form now: always a daemon of the TUI's own. With no flag that is what happens only when the store has no live service. |
| `--continue, -c`: "Continue the last session" | nothing | The same form now: [Opening on a session](#opening-on-a-session). |
| `--session, -s string`: "Session ID to continue, or to create if it does not exist" | nothing | The same form now, for a session the store holds. An ID it does not hold is refused, exit 1: the TUI has no prompt that could make the session. |
| `run --fork`, `mini --fork`: fork the session, then continue the fork (the TUI's own command line has no such flag) | nothing | Later: a fork needs a session whose turns the TUI shows. |
| `--prompt, -p string`: "Prompt to use" | nothing | Later, in the row that gives the TUI a prompt. Refused by name, exit 2. |
| `--auto`: "Auto-approve permissions that are not explicitly denied" | nothing | Later, in the row that gives the TUI permission prompts. Refused by name, exit 2. |
| `run [flags] [<message...>]`: "Run OpenCode with a message" | `unit-run --brief FILE` runs a unit; `turn-start` starts a turn of a thread | Later, in the row of the TUI's prompt: a message needs the same thread and prompt. |
| `serve [flags]`: "Start the v2 API and web server" (`--hostname`, `--port`, `--cors`, `--service`, `--stdio`) | `atlas serve [--http ADDR] [--control CONTROL …]` | Atlas's own form stays: `--http ADDR` is the host and the port in one, and `--control` is the cutover OpenCode does not have. `--service` is OpenCode's flag (`opencode serve --help`; packages/cli/src/commands/commands.ts at e3fe4c02): the daemon is the background service. `atlas service start` passes it. |
| `service <subcommand>`: "Manage the background server" (start, restart, status, stop, get, set, unset) | nothing | `start`, `restart`, `status` and `stop` now, one service per store (OpenCode has one per user account). `get`, `set` and `unset` are refused by name, exit 2: Atlas's service has no configuration of its own. |
| `session <subcommand>`: "Manage sessions" (list, delete, export, import) | `thread-list`, `thread-get`, `thread-archive` | Not Atlas's: its session is a thread, and the generated CLI has one command per operation of the API. |
| `mini [flags]`: "Start the minimal interactive interface" | nothing | Not Atlas's: it has one TUI, whose dock already draws small (ui.md). |
| The help page's sections: DESCRIPTION, USAGE, ARGUMENTS, FLAGS, GLOBAL FLAGS, SUBCOMMANDS | `atlas --help` lists the generated commands; `atlas commands` lists Atlas's own | `atlas commands` begins with the TUI's two forms now. One page with OpenCode's sections is later, in a help row: the generated CLI prints `--help`. |
| `--version, -v`: "Show version information" | `unknown command "--version"`, exit 2 | Later, in the help row: no build puts a version in the binary yet. |

## What no command does

- `atlas [--store PATH] [DIRECTORY]` draws the dock of the store's background service when one is live, and leaves it running. The directory is then not used: the service runs where it was started. [m] law `ABareAtlasDrawsTheServiceOfItsStoreAndLeavesItRunning`; case `service-tui`
- With no live service, or with `--standalone`, it starts `atlas serve` on a free loopback port and draws its dock once the daemon says it serves. The store is `--store`, or the default one. Atlas has no store per directory.
- `atlas --server URL` draws the dock of the daemon at URL. `--standalone`, `--store` and a directory are about a daemon to start, so beside `--server` they are refused.
- A command's name comes first and wins over a directory of the same name; `./name` is the directory. A command after a flag of the TUI is refused.
- An argument list the TUI does not take is refused with exit 2 and the argument's name. With no terminal it ends with exit 1. [m] law `NoSubcommandOpensTheTui`

## Opening on a session

A session is a thread of the store (`atlas thread-create` makes one, `atlas thread-list` lists them). A TUI opened on a session shows its ID as the first line of every frame ([ui.md](ui.md) §1.5). It shows no more of it yet: the transcript and the composer are later rows, and a unit's row is a run, not a thread, so the rows stay as they are.

| Form | Atlas | OpenCode, read at e3fe4c02 |
|---|---|---|
| `--continue`, `-c` | The last session made in the store that is not archived and has no parent. A store with none opens the TUI on no session, as with no flag. | The session updated last that is not archived, has no parent and is of this directory; with none, the home screen (packages/tui/src/app.tsx; the order is `time_updated`, packages/core/src/session/reads.ts). Atlas's store keeps the order sessions were made in and no time of their last change, and it is not per directory. |
| `--session ID`, `--session=ID`, `-s ID` | That session, archived or a child too. An ID the store does not hold: `atlas: --session ID: the store PATH has no such session` (or `the daemon at URL`), exit 1. | That session; an ID the server does not hold becomes the ID of the session the first prompt makes (packages/cli/src/commands/handlers/default.ts). |
| Both | Refused, exit 2. | `--session` wins (packages/tui/src/app.tsx). |
| Either beside a command | Refused, exit 2, with the flag's and the command's name, before or after the command's name. An operation of the generated CLI after its own name reads its own flags (`context-meter`, `unit-run`), and `remote` hands them to one. | A flag of the TUI is no flag of a subcommand, except `run` and `mini`, which have both. |

- The session is chosen first, from the store the TUI will show: from the daemon at the URL (`--server`, or the store's service), else from the store's file. Only then is a daemon started or a screen drawn. A store that is not there yet is not made by a refused `--session`. [m] law `AtlasOpensTheSessionItIsToldToContinue`; case `continue-tui`

## The TUI's own daemon

- The daemon ends when its standard input does (`serve --until-stdin-ends`), and the TUI holds that input. At its end the TUI stops the daemon (SIGTERM) and waits until it is gone. When the TUI is killed the kernel closes it. [m] case `bare-tui`
- Its control socket is `STORE.tui.sock`, removed at its end. One left by a killed daemon is removed by the next. A Unix socket's path is at most about 100 bytes, so a longer store path is refused with the socket's error.

## The background service

One daemon per store that no TUI ends. It is `atlas serve --http 127.0.0.1:0 --control STORE.service.sock --service`, in a session of its own, so closing the terminal does not end it. It runs in the directory `atlas service start` ran in, and writes its output to `STORE.service.log`, emptied at each start. A store in memory has no service (exit 2).

| Command | Atlas | OpenCode |
|---|---|---|
| `service start` | Starts the service and returns when it serves; prints its URL on one line, exit 0. With a service there it starts nothing and prints that one's URL, exit 0. When the service does not start: its last line, exit 1. | Prints the URL, exit 0; reuses a healthy service. |
| `service status` | The URL, exit 0; `stopped`, exit 1; `served by KIND at URL` for a daemon that is not the service, exit 3. | The URL or `stopped`, exit 0 for both. Atlas's codes let a script ask without reading the text. |
| `service stop` | SIGTERM to the service; returns when it no longer holds the store's lock; `stopped`, exit 0. With none: `no service`, exit 0. One still there after 60 s is named, exit 1. | Prints nothing, exit 0, with none too. It kills a service that does not end; Atlas does not. |
| `service restart` | Stop, then start: the new URL, exit 0. With none it starts one. | The same. It hands its shells to the next server; Atlas's end. |
| `service get`, `set`, `unset` | Refused by name, exit 2. | Read and write its configuration. |
| `service` alone, or another word | Refused with the usage, exit 2. | The help, exit 0; an unknown word, exit 1. |

- `status` answers from the lock, never from the text alone. After a `kill -9` the text stays and the answer is `stopped`. [m] case `service-tui`. A service that holds the lock and does not answer HTTP within 5 s is `stopped` too (any status is an answer: an unhealthy service says 503 and still serves), and the line says which process holds the store. No law or case holds this sentence; run by hand on 2026-12-24.
- A daemon that is not the service (a plain `serve --control`, a TUI's own) is never attached to and never ended by these commands: a bare `atlas`, `start`, `stop` and `restart` name it and its URL and end with exit 3. [m] law `ABareAtlasDrawsTheServiceOfItsStoreAndLeavesItRunning`; case `service-tui`
- `serve --take-over` against a live service works, and its successor is a plain `serve`: the store then has no service, and `service stop` refuses the successor. [m] case `service-tui`. `--service` beside `--take-over` is refused; run by hand on 2026-12-24.
- `service start` on a store a plain `serve --control` holds starts nothing and names it, exit 3. [m] case `service-tui`. `serve --service` there refuses too; run by hand on 2026-12-24.
- A bare `atlas` does not start a service. OpenCode does: "By default, OpenCode discovers or starts one shared background server for your user account" (opencode.ai/docs/cli). Whether Atlas should is the owner's question.
- The service's life is a machine: stopped, starting, serving, stopping. One start spawns one process, and a stop signals only the process that was seen serving. [m] law `AServiceIsSpawnedOnceAndOnlyItsOwnProcessIsSignalled`

What the claim below already orders, for a daemon that outlives its starter:

- Start against start: both spawn, one takes `STORE.serving.lock`, and the other's process refuses the store and ends. Both commands wait until the store has a service, so both print the same URL.
- Stop against a bare `atlas` that is attaching: the `atlas` read a written URL under `STORE.serving.next`. If the service ends after that, the dock keeps its last frame and does not say that it cannot read its daemon.
- Stop against a take-over: the look that follows the signal waits for `STORE.serving.next`, so it sees the store free or the successor's own mark, never the pair half changed.

## One marked daemon for a store

- A daemon with `--control` or `--take-over` holds the kernel's lock on `STORE.serving.lock` for its life. The text of `STORE.serving` is the daemon's URL alone, on one line. The text of `STORE.serving.by` says who that is: `service PID`, `tui PID` or `serve PID`. The lock's file is apart from them because a write puts a new file at its path, and a lock stays with the old one.
- The lock is the truth and the text is only its holder's address. After a `kill -9` the text stays and the lock is free, so the next daemon takes it and writes its own URL. The files stay when no daemon runs.
- When two bare `atlas` start on one store at once, the lock decides. The loser ends with exit 3 and `atlas: the store X is served at URL; draw it with: atlas --server URL`.
- Every daemon that takes the lock writes its own `STORE.serving.by` before its URL, so a plain `serve` that takes the store after a service was killed is not taken for the service. It is believed only while the lock is held.
- `STORE.serving.next` is locked while the holder changes: from a daemon's claim until its texts are written, and from before a successor commits until it holds the store's lock. A daemon that finds it locked waits for it, so it reads only a written URL, and no third daemon can start between a predecessor and its successor. The wait ends after 60 s for a holder that hangs; the loser is then told that another daemon is starting.
- Only the TUI's own daemon and the service refuse a served store. A plain `atlas serve --control` on a served store runs unmarked, as it did: the lease's epoch decides who writes. `atlas serve` without `--control` takes no lock, so a bare `atlas` does not see it.
- One function reads who serves a store. The bare command, `start`, `stop`, `restart` and `status` all ask it.
- [m] law `AStoreHasOneMarkedDaemonAndItsUrlIsLive`; cases `bare-tui` and `service-tui`

## How OpenCode finds its service

Read at e3fe4c02 (packages/client/src/effect/service.ts): the service writes its URL and process id to a registration file, and a client probes the URL in it. Atlas asks the kernel's lock first, so a dead service's file is never believed.
