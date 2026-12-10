Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-NATIVE-GREEN-ARE-HELD-EQUAL-TO-THE-GO-ROUTE (HOST: the Linux exe box; branch ember/examples-native-green-are-held-equal-to-the-go-route, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
scripts/examples/native-green.txt lists, one row per run, an example, its command, its arguments and its standard input file (TAB-separated; # a comment); scripts/examples/native-green.sh builds ergo-nb2 once with the tree's bin/ergo, builds each listed example natively, runs each row natively and on the Go route (bin/ergo run), and prints `ok EXAMPLE ARGS` when standard output, standard error and the exit code are equal, `FAIL EXAMPLE ARGS: <what differs>` otherwise, exiting 1 on any FAIL; `native-green.sh --self-test` proves the comparison (a stub that prints the right output with exit code 3 must FAIL; a stub that prints one byte less must FAIL). The seven examples each have at least two rows: no arguments, and a real input from the example's README or testdata.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'native-hello' -- scripts/examples/native-green.txt >/dev/null || { echo 'missing the row native-hello in scripts/examples/native-green.txt'; exit 1; }; } && sh -n scripts/examples/native-green.sh && sh scripts/examples/native-green.sh --self-test && o=$(mktemp -d /tmp/gf-exgreen.XXXXXX) && { sh scripts/examples/native-green.sh "$o"/work > "$o"/log 2>&1; rc=$?; tail -n 20 "$o"/log; awk '/^ok /{ok++} /^FAIL /{f++} END{exit !(ok >= 1 && f == 0)}' "$o"/log && [ $rc -eq 0 ]; r=$?; rm -rf "$o"; [ $r -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): each of examples/{calc,kmeans,logstat,native-hello,raytrace,regex,sudoku} builds natively (`cd examples/E && ERGO_STD=$PWD/../../std a scratch directory/gofree-plan/ergo-nb2 build -o BIN ./cmd/E`: no refusal for the program; logs a scratch directory/gofree-plan/ex/E.E.log) and, run with no arguments and empty standard input, gives byte for byte the Go route's output and exit code (`cmp` of the two outputs: SAME for all seven; exit codes 0, 2, 0, 0, 2, 2, 0). Nothing in the tree runs them: `ls scripts/examples/native-green.sh` -> No such file; `git grep -n 'ergo-nb2 build' -- scripts` -> nothing. The other 19 example commands stop on a refusal (planner.md, section 5), each a unit of this plan or of a running one: when one lands, its example joins the list.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/nb2agree.sh:1-75 and 245-260 (how a script of this tree builds a tool with the tree's bin/ergo, takes an OUT directory, and compares the native tier with the Go route: copy its conventions: `set -eu`, OUT made absolute, nothing written outside OUT, no `mkdir` used as a lock, no `$$`). 2. native-green.sh OUT: (a) `(cd compiler && "$root/bin/ergo" build -o "$out/ergo-nb2" ./cmd/ergo-nb2)` (about 4 minutes); (b) for each distinct (example, command) of the list: `(cd examples/E && ERGO_STD="$root/std" "$out/ergo-nb2" build -o "$out/E.C" ./cmd/C)`; a build that fails prints `FAIL E: native build: <first line>`; (c) for each row: run `"$out/E.C" ARGS < STDIN` and `"$root/bin/ergo" run ./cmd/C -- ARGS < STDIN` from the example's folder (read `bin/ergo run --help` for the argument separator), each under `timeout 60`, capture stdout, stderr and the exit code of each, compare the three; (d) exit 1 if any FAIL. A row's stdin file is a path under scripts/examples/testdata/native-green/ or `-` for empty. 3. --self-test: no build; the comparison function is fed, through two tiny stub scripts it writes into a mktemp directory and removes, (i) equal output and codes: ok; (ii) equal output, native exit 3 against 0: FAIL; (iii) native stdout one byte shorter: FAIL; (iv) stderr differing: FAIL; it exits 0 only if all four come out so. These four are the script's mutant rows: name them in its header comment (the comparison ignoring the exit code; ignoring stderr; comparing lengths only). 4. The list: for each of the seven examples one row with no arguments and at least one real row: read the example's README.md and cmd/<name>/main.ergo for what it takes (calc: an expression argument or stdin lines; logstat: a log on stdin; sudoku: a puzzle; regex: a pattern and text; kmeans, raytrace: their size arguments, kept small so a run takes under 10 seconds; native-hello: none, so its second row is a repeat with an ignored argument only if the Go route accepts one: else one row and the awk accept line's rule is met by adding it under a second command line that the example documents). If a real row DISAGREES between the routes, do not list it: put it in the report with both outputs (it is a found bug the root files), and list another row that agrees. 5. Run the Done line (about 10 minutes) and the accept lines.

## Read first
compiler/nb2/nb2agree.sh:1-75, 245-260; examples/native-hello/cmd/native-hello/main.ergo; the README.md and cmd/<name>/main.ergo of the seven examples; scripts/examples/fast-tier.txt (the shape of a list in that folder).

## From the root
This unit is for the LINUX exe box (x86-64), not the Mac: its Done executes native Linux binaries. One unattended turn; decide from the files and say what you assumed. Run every heavy command under a memory limit of 8 GiB (24 GiB for a test under internal/selfhostcheck or a native agreement or gap script) if the box offers one.

## Writable
scripts/examples/native-green.sh, scripts/examples/native-green.txt, scripts/examples/testdata/native-green/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh scripts/examples/native-green.sh --self-test`
2. `awk -F'\t' '!/^#/ && NF { n[$1]++ } END { for (e in n) if (n[e] < 2) { print "fewer than two rows: " e; bad = 1 } exit bad }' scripts/examples/native-green.txt`
3. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:53 (the Go route is the differential reference only until NB-7b) and docs/decisions.md:55 (NB-7b: Go leaves the tree); LANG-COMPLETE-1209/planner.md section 6.1 (milestone M1, Go-free toolchain).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
