# Atlas's command line, modelled on OpenCode's

`atlas` with no command opens the TUI, as `opencode` does (owner, 2026-12-23: "atlas should open yhe tui, model after ooencode cli"). The OpenCode column quotes `opencode --help` and `opencode <subcommand> --help` for run, serve, service, session and mini, read on 2026-12-24. The decision is about `atlas [flags] [directory]` and Atlas's commands (`atlas commands` and `atlas --help` list them).

## Form by form

| OpenCode | Atlas before this page | Decision |
|---|---|---|
| `opencode <subcommand> [flags] [<directory>]`; "Directory to start OpenCode in (optional)" | no command printed the generated CLI's help, exit 0 | The same form now: no command opens the TUI. The directory is where the TUI's daemon runs. |
| `--server string`: "Connect to a server URL instead of the background service" | `atlas tui --server URL` | The same form now: `atlas --server URL`. `atlas tui --server URL` stays. |
| `--standalone`: "Run with a private server instead of the background service" | nothing | The same form now. It is also what no flag means, until Atlas finds a background service. |
| `--continue, -c`: "Continue the last session" | nothing | Later, in the row that gives the TUI a thread to open. Refused by name, exit 2. |
| `--session, -s string`: "Session ID to continue, or to create if it does not exist" | nothing | Later, in the same row. Refused by name, exit 2. |
| `--prompt, -p string`: "Prompt to use" | nothing | Later, in the row that gives the TUI a prompt. Refused by name, exit 2. |
| `--auto`: "Auto-approve permissions that are not explicitly denied" | nothing | Later, in the row that gives the TUI permission prompts. Refused by name, exit 2. |
| `run [flags] [<message...>]`: "Run OpenCode with a message" | `unit-run --brief FILE` runs a unit; `turn-start` starts a turn of a thread | Later, in the row of the TUI's prompt: a message needs the same thread and prompt. |
| `serve [flags]`: "Start the v2 API and web server" (`--hostname`, `--port`, `--cors`, `--service`, `--stdio`) | `atlas serve [--http ADDR] [--control CONTROL …]` | Atlas's own form stays: `--http ADDR` is the host and the port in one, and `--control` is the cutover OpenCode does not have. |
| `service <subcommand>`: "Manage the background server" (start, restart, status, stop, get, set, unset) | nothing | Later, in the next row (the TUI finds the daemon that serves its store). |
| `session <subcommand>`: "Manage sessions" (list, delete, export, import) | `thread-list`, `thread-get`, `thread-archive` | Not Atlas's: its session is a thread, and the generated CLI has one command per operation of the API. |
| `mini [flags]`: "Start the minimal interactive interface" | nothing | Not Atlas's: it has one TUI, whose dock already draws small (ui.md). |
| The help page's sections: DESCRIPTION, USAGE, ARGUMENTS, FLAGS, GLOBAL FLAGS, SUBCOMMANDS | `atlas --help` lists the generated commands; `atlas commands` lists Atlas's own | `atlas commands` begins with the TUI's two forms now. One page with OpenCode's sections is later, in a help row: the generated CLI prints `--help`. |
| `--version, -v`: "Show version information" | `unknown command "--version"`, exit 2 | Later, in the help row: no build puts a version in the binary yet. |

## What no command does

- `atlas [--store PATH] [--standalone] [DIRECTORY]` starts `atlas serve` on a free loopback port and draws its dock once the daemon says it serves. The store is `--store`, or the default one. Atlas has no store per directory.
- `atlas --server URL` draws the dock of the daemon at URL. `--standalone`, `--store` and a directory are about a daemon to start, so beside `--server` they are refused.
- A command's name comes first and wins over a directory of the same name; `./name` is the directory. A command after a flag of the TUI is refused.
- An argument list the TUI does not take is refused with exit 2 and the argument's name. With no terminal it ends with exit 1. [m] law `NoSubcommandOpensTheTui`

## The TUI's own daemon

- The daemon ends when its standard input does (`serve --until-stdin-ends`), and the TUI holds that input. At its end the TUI stops the daemon (SIGTERM) and waits until it is gone. When the TUI is killed the kernel closes it. [m] case `bare-tui`
- Its control socket is `STORE.tui.sock`, removed at its end. One left by a killed daemon is removed by the next. A Unix socket's path is at most about 100 bytes, so a longer store path is refused with the socket's error.

## One marked daemon for a store

- A daemon with `--control` or `--take-over` holds the kernel's lock on `STORE.serving.lock` for its life. The text of `STORE.serving` is the daemon's URL alone, on one line. They are two files because a write puts a new file at its path, and a lock stays with the old one.
- The lock is the truth and the text is only its holder's address. After a `kill -9` the text stays and the lock is free, so the next daemon takes it and writes its own URL. The files stay when no daemon runs.
- When two bare `atlas` start on one store at once, the lock decides. The loser ends with exit 3 and `atlas: the store X is served at URL; draw it with: atlas --server URL`.
- `STORE.serving.next` is locked while the holder changes: from a daemon's claim until its URL is written, and from before a successor commits until it holds the store's lock. A daemon that finds it locked waits for it, so it reads only a written URL, and no third daemon can start between a predecessor and its successor. The wait ends after 60 s for a holder that hangs; the loser is then told that another daemon is starting.
- Only the TUI's own daemon refuses. A plain `atlas serve --control` on a served store runs unmarked, as it did: the lease's epoch decides who writes. `atlas serve` without `--control` takes no lock, so a bare `atlas` does not see it.
- [m] law `AStoreHasOneMarkedDaemonAndItsUrlIsLive`; case `bare-tui`

## How OpenCode finds its service

From its help text: without `--server` or `--standalone` the TUI uses "the background service", and `opencode service` starts, restarts, stops and shows it, and gets and sets its configuration. The help text does not say where the service writes its address. The next row reads Atlas's from `STORE.serving`.
