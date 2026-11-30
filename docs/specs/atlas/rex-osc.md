# atlas on Rex's terminal protocols: Program Status (OSC 7501) and Program Resume (OSC 7577)

Owner, 2026-11-30 (relayed verbatim in the unit's `owner.md`): "Also, communicate to Atlas that it should add those two OSC protocols." The two pages are the source of truth; both were fetched on **2026-11-30**:

- <https://www.superlogical.com/rex/docs/build/program-status> (revision 0.4, 2026-10-10)
- <https://www.superlogical.com/rex/docs/build/program-resume> (revision 0.5, 2026-11-25)

Code: `modules/atlas/termstatus` (encoders, the reader, the mapping, the board), `modules/atlas/refusal/watch.ergo` (the desk's watcher), `modules/atlas/unitrun/host/work.ergo` (`WorkPass`), `examples/atlas/cmd/atlas/rex.ergo` and `daemon.ergo` (the daemon's terminal), `examples/atlas/drill/rex.ergo` and the case `examples/atlas/cases/rex-terminal-reports`.

## The grammar implemented, as the pages state it

Program Status:

```
OSC 7501 ; pairs ST        report
OSC 7501 ; ? ST            feature detection

pairs    := pair (":" pair)*
pair     := key "=" value
key      := [a-z]+
value    := [A-Za-z0-9_.,+/=-]*

id      := segment ("/" segment)*
segment := [A-Za-z0-9_.+-]{1,32}
```

with `OSC` = `ESC ]`, `ST` = `ESC \` or `BEL`; states `idle | working | done | blocked | error | clear`; `kind` = `permission | question | auth` "with `blocked` only"; `progress` "integer `0` to `100`", "with `working` or `blocked`"; `app` = `[A-Za-z0-9_.+-]{1,32}`; `title`, `msg` = "standard base64 of UTF-8 text. Padding is optional. The decoded text MUST NOT contain control characters (`U+0000`–`U+001F`, `U+007F`, `U+0080`–`U+009F`), including newline or tab." Limits: whole sequence 4096 bytes; `msg` 2732 encoded / 2048 decoded; `title` 256 / 192; `id` 128 total, 32 per segment, 8 levels.

Program Resume:

```
OSC 7577 ; body ST

body     := pair (":" pair)* ":mac=" hex
pair     := key "=" value
key      := [a-z]+
value    := [A-Za-z0-9_.,+/=-]*
hex      := [0-9a-f]{64}
```

Keys `pid` `[1-9][0-9]*`, `time` `[1-9][0-9]*` (Unix seconds), `argv` "base64 elements joined by `,`", `cwd` base64 absolute path, `clear` `1`, `mac` last. "The `mac` is the SHA-256 hash of these bytes, in this order, written as 64 hexadecimal characters: 1. Every byte of the body before the final `:mac=`, exactly as sent. … 2. One `:`. 3. The token." "The feature is supported if the `OSC7577_TOKEN` environment variable is present." The token "MUST be between 22 and 64 characters of `[A-Za-z0-9_-]`". Total length minimum a terminal takes: 2048 bytes.

## What atlas writes

- **Status** (`termstatus.Status`): `state=` first, then `id`, `kind` (blocked only), `progress` (working/blocked with a percentage, clamped to 0..100), `app`, `title`, `msg`. No other key is ever written. Free text is first made one line (`termstatus.Line`: invalid UTF-8 becomes U+FFFD, each control character a space, cut at 2048 / 192 bytes on a character boundary), then base64 with padding. Ids and apps are written into their sets (`IDOf`, `AppOf`). The terminator is `ESC \`.
- **Records.** The root record (no `id`) is the daemon: `app=atlas`, `idle` "serving epoch=N" at rest, `working` while any of its work goes on. Each plan and unit run the worker drives is a child record under its ledger id (`unit-greet`, a plan's id), titled with it: `working` (msg: its next act; a plan carries `progress` = settled units / units), `blocked` + `question` while it waits on a question only the owner answers (msg: the question's prompt), `blocked` + `permission` while the owner's hold holds it, `done` on a ready hand-back or a plan with nothing stuck, `error` on any other hand-back or a plan with a stuck unit. A start a provider refused and the refusal desk holds is the record `held/<start>`: `blocked` + `auth` when the provider rejected the credential (HTTP 401/403, `authentication_error`, `permission_error`), else `blocked` + `permission` (a steer), titled with its login as atlas prints logins (`session.MaskLogin`); it is cleared (`state=clear:id=held/<start>`) when the start ends.
- **When.** At changes only, as the worker sees them (`host.WorkPass` tells its `see` each piece it takes up, before it acts, and where the piece stood after each act; the worker runs on events: the bell an Api call or a release rings, or a ledger timer). Taking a piece up shows it working (`TakenUp`, law `AnAnsweredWaitWorksAtOnce`) unless nothing changed: it shows working already, the owner's question is still open on it, or a hold or a refusal blocks it. So a run whose question the owner answers is working while the act that follows runs, not only once it ended. Each sight goes through `termstatus.Step`, which shows the record when it changed and then the root (law `EveryStateIsShown`). The board writes a record's report only when it differs from the last one written for that record (`Board`, law `ChangesAreShownOnceInOrder`). The desk's watcher reports a hold before `Answer` returns (so before the turn waits) and its end before the waiter wakes (`refusal` laws `HoldIsToldBeforeItsEnd`, `ARestartTellsTheStartsStillHeld`). No timer, no heartbeat: the page says "There is no heartbeat, and terminals MUST NOT require re-sending to keep a record alive."
- **Only to a terminal.** The board asks once whether standard output is a terminal (`io.Stdout.IsTerminal`); if not (a pipe, a file) it writes nothing ever (law `NotATerminalGetsNothing`). Nothing goes to the ledger. Detection: Status needs no query: "Terminals MUST ignore unknown OSCs, so a program MAY send reports without querying first, for example when it cannot read replies" (atlas reads no reply from its terminal). Resume: on exactly when `OSC7577_TOKEN` is set and well formed (`TokenOf`).
- **Resume** (`termstatus.Resume`): `pid=<the daemon>:time=<now, s>:argv=<exe>,--store,<store>,serve,--http,<its listener's address>,--control,<socket>:cwd=<its directory>:mac=…`. `argv[0]` is the absolute path of atlas's own executable (the page: "A program that depends on which executable a bare name resolves to … SHOULD report an absolute path"), or the bare `atlas` when it cannot be read. A take-over successor reports a plain `serve --control` (its predecessor is gone by the time a terminal resumes it). It is reported at every new serving epoch (a start, a take-over, a rollback): "A program SHOULD report again whenever its resume command changes." `clear=1` is sent when the owner ends the daemon (SIGINT) and when a cutover hands it to a successor; never on SIGTERM or SIGHUP (`termstatus.EndOf` and `AtEnd`, law `AnEndBySignalNeverClears`): "A program MUST NOT send `clear` when it exits because of SIGHUP, SIGTERM, or the loss of its terminal." No environment is sent ("There is no way to send environment variables"). Without a token nothing at all is written (law `NoTokenWritesNothing`). The token is a `config.Redacted` value with no text form: no line, log record or error can print it; `NoToken` carries only a length (law `TheTokenNeverShows`).
- **Exit.** On SIGINT the root reports `idle` ("When the user interrupts or cancels a program, report `idle`"). Work records are not cleared at exit: "When the process attached to the terminal exits … the terminal MUST drop `working` and `blocked` records … `done` and `error` survive". A daemon stopped while a start is held leaves its blocked `held/<start>` record to that rule, and the restarted daemon's desk tells it again (`OpenWatchedDesk`).

## Where the relayed summary differs from the pages (the pages win)

1. The summary writes the report as `state=…:kind=…:app=atlas:msg=<base64>` for every state; the page allows `kind` with `blocked` only ("ignored otherwise"), so atlas writes it only there.
2. The summary does not say free text must be one line; the page refuses a whole report whose decoded `msg`/`title` holds a control character (newline, tab, ESC included). The brief's law "msg and argv elements round-trip for arbitrary bytes including ESC and newlines" is therefore replaced: `;`, `:`, `,`, `=` and every other non-control byte round-trip exactly; a control character in `msg`/`title` becomes a space (law `FreeTextCannotInject`), and an argv or cwd holding one cannot be reported, so atlas sends `clear=1` in its place, as the page asks ("A program whose command changes to one that cannot be reported SHOULD send `clear`").
3. The summary omits the page's limits; atlas cuts `msg` at 2048 and `title` at 192 bytes, writes ids within 8 levels / 128 bytes, and sends `clear=1` for a resume report past 2048 bytes.
4. The summary says argv[0] is "a bare command name or an absolute path"; the page adds that a bare name "cannot start with `-`" and that relative paths are not allowed: such a command is reported as `clear=1`.
5. The summary lists no `cwd`; the page has an optional absolute `cwd`, which atlas sends (its store path may be relative).
6. The summary says `clear=1` "when it should no longer be resumed"; the page forbids it on SIGHUP/SIGTERM/terminal loss, which atlas follows.
7. The summary says "No variable = send nothing"; the page also requires the token's form (22–64 of `[A-Za-z0-9_-]`); atlas treats a malformed token as none.

## What only a real Rex session can confirm (owner, three lines)

1. In a Rex pane, run `atlas --store ~/.local/state/atlas/state.db serve --control /tmp/atlas.sock`, then ask a unit whose implementor asks the owner a question: the tab shows the spinner, then the blocked symbol with the question's text, then done after you answer.
2. Restart Rex (quit and reopen): the pane comes back running the same `atlas … serve --control …` command.
3. Press Ctrl-C in that pane, restart Rex again: the pane comes back to a shell, not atlas.
