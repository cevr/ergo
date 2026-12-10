Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2RUN-EXITS-THROUGH-OS-EXIT (branch ember/nb2run-exits-through-os-exit, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
compiler/nb2/cmd/nb2run/main.ergo has no `import go` line and no `go.Foreign` in any needs clause: main is `func main() fails os.Exit needs os.Ambient` (the form of compiler/cmd/ergo-nb2/main.ergo:37) and each of the seven goos.Exit(code) calls is a returned or failed `os.Exit{Code: code, Message: ""}`; the mapping from a run's result to its exit code is one pure function with the law ExitCodeOfARunIsTheOldOne.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ExitCodeOfARunIsTheOldOne' -- compiler/nb2/cmd/nb2run/ >/dev/null || { echo 'missing ExitCodeOfARunIsTheOldOne in compiler/nb2/cmd/nb2run/'; exit 1; }; } && { ! git grep -nE '^import go( |$)|go\.Foreign' -- compiler/nb2/cmd/nb2run; } && d=$(mktemp -d /tmp/gf-nb2run.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])ExitCodeOfARunIsTheOldOne\$" ./nb2/cmd/nb2run' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ExitCodeOfARunIsTheOldOne([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go' -- compiler/nb2/cmd` -> `compiler/nb2/cmd/nb2run/main.ergo:33:import go goos os`; `grep -n 'goos\.' compiler/nb2/cmd/nb2run/main.ergo` -> lines 37 (refuse: 1), 42 (fault: 3), 174 (2), 186 (r.V.N & 255), 201 (code, when 1..125 or 129..192), 205 (1), 209 (1).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/cmd/nb2run/main.ergo:30-45 and 165-212 (the seven exits) and compiler/cmd/ergo-nb2/main.ergo:37-50 (a main that fails os.Exit: the runtime ends the process with Exit's Code and prints its Message when it is not empty). 2. New file exit.ergo in the package: `func exitCodeOf(...) int` holding the decisions of lines 170-209 as a pure function of what they read (the failure's kind, the value r.V.N for line 186, the os.Exit code and message for 196-205): 2 where line 174 says 2; r.V.N & 255 at 186; the code itself when it is in 1..125 or 129..192, else 1; 1 otherwise. 3. main.ergo: refuse(why) and fault(why) print as they do today and then fail `os.Exit{Code: 1, Message: ""}` / `{Code: 3, …}` (their callers propagate with try; their needs clauses lose go.Foreign); the end of main returns the Exit built from exitCodeOf. Keep every text printed to stderr byte for byte (the message is printed by nb2run today, so Exit's Message stays empty: do not print it twice). An exit code 0 is main returning normally. 4. Law in exit.ergo: `law ExitCodeOfARunIsTheOldOne(code int, n int, kind int)`: over the kinds, exitCodeOf equals the table of step 2 written out as a second, independent expression (a match on kind with the literal ranges), in particular 126, 127, 128, 193 and 0 from an os.Exit map to 1, and 125 and 129 to themselves. 5. Mutant rows in compiler/nb2/cmd/nb2run/testdata/mutants.json (create it in the shape of compiler/objfmt/testdata/mutants.json if absent) named nb2run-exit-...: (a) the range test accepts 126..128; (b) line 186's mask dropped. 6. Run the Done line and the accept lines (the build line proves the main links on the Go route).

## Read first
compiler/nb2/cmd/nb2run/main.ergo:1-45, 160-212; compiler/cmd/ergo-nb2/main.ergo:37-50; compiler/cmd/ergo/main.ergo:60-80; std/os (grep -n 'type Exit' std/os/*.ergo).

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, compiler packages import no Go package (compiler/nb2/cmd/nb2run: Go's os.Exit, 7 calls). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing ExitCodeOfARunIsTheOldOne in compiler/nb2/cmd/nb2run/); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. A package's testdata/mutants.json and compiler/ergo.cases are shared with other units running now: add your rows and lines, change no other line. Yours to decide (the planner's note): Decide alone. If a refuse or fault call sits where a failure cannot propagate (inside a function value passed to std), restructure that caller to return the code instead; do not keep the Go import.

## Writable
compiler/nb2/cmd/nb2run/main.ergo, compiler/nb2/cmd/nb2run/exit.ergo, compiler/nb2/cmd/nb2run/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/cmd/nb2run && ../bin/ergo fmt --check ./nb2/cmd/nb2run'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/cmd/nb2run'`
3. `sh -c 'cd compiler && ../bin/ergo build -o /tmp/gf-nb2run-bin ./nb2/cmd/nb2run && rm -f /tmp/gf-nb2run-bin'`
4. `go run ./scripts/mutants -check-apply compiler/nb2/cmd/nb2run`
5. `m=$(mktemp /tmp/gf-nb2run-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2run-exit-' compiler/nb2/cmd/nb2run 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes the Go route) and LANG-COMPLETE-1209/planner.md section 6.2/6.3 (milestone M2, Go-free repository: what replaces each Go tool before the deletion).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
