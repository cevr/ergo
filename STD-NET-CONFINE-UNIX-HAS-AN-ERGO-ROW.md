Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-NET-CONFINE-UNIX-HAS-AN-ERGO-ROW (HOST: the Linux exe box; branch ember/std-net-confine-unix-has-an-ergo-row, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
runtime/v1/net.NetConfineUnix (rejecting '@' abstract names and NUL bytes with Denied{Addr: path}, returning "" for "", else v1.FSConfineLast or Denied{Addr: path}) has an Ergo body confineUnixBody in std/net/confine.ergo over raw primitive ergo_fs_confine_last, its rows in std/native.externs, its line in std/native.laws, and law ConfineUnixAgreesWithGo, removing `no native.externs row for github.com/cevr/ergo/runtime/v1/net.NetConfineUnix` from nb2gap.sh.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ConfineUnixAgreesWithGo' -- std/net/ >/dev/null || { echo 'missing ConfineUnixAgreesWithGo in std/net/'; exit 1; }; } && { git grep -F 'runtime/v1/net.NetConfineUnix' -- std/native.externs >/dev/null || { echo 'no row for NetConfineUnix in std/native.externs'; exit 1; }; } && { git grep -F 'runtime/v1/net.NetConfineUnix' -- std/native.laws >/dev/null || { echo 'no law line for NetConfineUnix in std/native.laws'; exit 1; }; } && d=$(mktemp -d /tmp/gf-netconf.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])ConfineUnixAgreesWithGo\$" ./net' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ConfineUnixAgreesWithGo([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; } && go test -count=1 -run '^TestNativeExternRowsResolve$' ./std && g=$(mktemp -d /tmp/gf-netconf-gap.XXXXXX) && { sh compiler/nb2/nb2gap.sh "$g" -v > "$g/gap.log" 2> "$g/gap.err" && grep -E '^loaded: packages [0-9]+' "$g/gap.log" && ! grep -F 'NetConfineUnix' "$g/gap.log"; rc=$?; rm -rf "$g"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): a scratch directory/gofree-plan2/gap.log: `net.confineUnix<TAB>extern: no native.externs row for github.com/cevr/ergo/runtime/v1/net.NetConfineUnix`. READ: std/net/unix.ergo:520 `extern go github.com/cevr/ergo/runtime/v1/net.NetConfineUnix func confineUnix(root string, path string) string fails Denied`; runtime/v1/net/unix.go:65-77.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read runtime/v1/net/unix.go:60-78 (`NetConfineUnix`), std/net/unix.ergo:515-525 (`confineUnix`, `Denied`), std/exec/hostrun.ergo:420-470 (`confineBody` / `confineSinkBody` and how `rawConfine` binds `FSHostConfine` / `FSHostConfineLast`), and std/fs/hostwrites.ergo:1-60 (`FSHostConfineLast` Go extern declaration + `c` row `ergo_fs_confine_last`). 2. In std/net/confine.ergo, declare the Go primitive binding `extern go github.com/cevr/ergo/runtime/v1.FSHostConfineLast func rawConfineLast(root string, path string) (string, bool)` (check exact symbol signature in `runtime/v1/host.go` and `std/native.externs`: `github.com/cevr/ergo/runtime/v1.FSHostConfineLast<TAB>c<TAB>ergo_fs_confine_last<TAB>string,string<TAB>string,bool` already exists in `std/native.externs`, so do NOT duplicate that `c` row!). Implement `func confineUnixBody(root string, path string) string fails Denied`: if `strings.HasPrefix(path, "@") || strings.IndexByte(path, byte(0)) >= 0`, fail `Denied{Addr: path}`; if `path == ""`, return `""`; call `let (resolved, ok) = rawConfineLast(root, path)`; if `!ok`, fail `Denied{Addr: path}`; return `resolved`. 3. Add `github.com/cevr/ergo/runtime/v1/net.NetConfineUnix<TAB>net<TAB>confineUnixBody` to std/native.externs next to the `runtime/v1/net.` rows, and `github.com/cevr/ergo/runtime/v1/net.NetConfineUnix<TAB>net.ConfineUnixAgreesWithGo` to std/native.laws. 4. Write `law ConfineUnixAgreesWithGo(k int)` creating a scratch folder under `/tmp` (removed before return!) with an inner subfolder and symlink-out/relative paths, comparing `confineUnixBody` and `confineUnix` (Go oracle) on `""`, `"@abstract"`, `"sock\x00bad"`, `"inner/s.sock"`, `"../escape.sock"`, and absolute paths inside and outside `root`. 5. Add mutant rows `net-confine-unix-abstract-allowed`, `net-confine-unix-nul-allowed`, and `net-confine-unix-empty-denied` in std/net/testdata/mutants.json, killed by `std/net:law:ConfineUnixAgreesWithGo`. Run Done and accept lines (derived files regenerate at landing).

## Read first
runtime/v1/net/unix.go:60-78; std/net/unix.ergo:515-525; std/exec/hostrun.ergo:1-40, 420-470; std/native.externs:1-20, 220-250; std/native.laws:1-25.

## From the root
This unit is for the LINUX exe box (x86-64), not the Mac: its Done executes native Linux binaries. One unattended turn; decide from the files and say what you assumed. Run every heavy command under a memory limit of 8 GiB (24 GiB for a test under internal/selfhostcheck or a native agreement or gap script) if the box offers one.

## Writable
std/net/confine.ergo, std/net/testdata/mutants.json, std/native.externs, std/native.laws. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./net && ../bin/ergo fmt --check ./net'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./net'`
3. `go run ./scripts/mutants -check-apply std/net`
4. `m=$(mktemp /tmp/gf-netconf-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^net-confine-unix-' std/net 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/specs/native-backend/std-externs.md (every Go-bound extern of std gets a native.externs row and a native.laws law) and docs/decisions.md:55 (NB-7a).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
