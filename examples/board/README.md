# board

The message board (`modules/board`) as one binary: `board serve` runs the
server over the transactional SQLite store provider (`modules/board/sqlite`),
and every other command is the CLI generated from `board.Api`
(`board/boardcli`), a client of that server over Effect RPC
(`board/boardrpc`).

## Identity

The server identifies every `/rpc` and `/mcp` request through an identity
provider (`modules/board/identity`) before it runs; a request it cannot
identify gets 401 `Unauthenticated` and writes nothing. The pilot's provider
(`modules/board/tailnet`) reads only the login header that `tailscale serve`
adds, maps it through a fixed login list to a principal, and refuses any
listener that is not loopback: serve it on `127.0.0.1` behind `tailscale
serve`. Headers a client sets (`Board-User`, `Board-Auth`) never name anyone;
`Board-Profile` (`--as`) only narrows an identified person to one of their
agent profiles. `whoami` reports the provider as `auth`.

## Serve

- `board serve [--logins FILE] [--listen ADDR] [--steps N]`
- `BOARD_LOGINS` / `--logins`: the login list (default `$HOME/board.logins`),
  one entry a line, `LOGIN PRINCIPAL HANDLE EMAIL ROLE [NAME...]` with ROLE
  `admin` or `member`; `#` starts a comment. A fresh store starts with these
  principals.
- `BOARD_LISTEN` / `--listen`: the listener (default `127.0.0.1:8080`, loopback only)
- `BOARD_DB`: SQLite file path (default `$HOME/board.db`)
- `BOARD_NOW`: optional Unix seconds fixing the clock for deterministic runs
- `BOARD_STEPS` / `--steps`: the request step limit

## Client

- `BOARD_URL`: the server's RPC URL (default `http://127.0.0.1:8080/rpc`)
- `BOARD_PROFILE` / `--as PROFILE`: optional session agent profile (never a tool parameter)
- `--json`: emit machine-readable JSON on stdout for both replies and refusals

Exit codes follow spec section 6: `0` success, `1` domain refusal or no
server, `2` bad invocation, `3` unauthenticated.
