# go-left shards

`compiler/hygiene/testdata/go-left.txt` (147 rows) and `go-frozen.txt` (2,394 paths) are each one file that every Go-deleting unit edits. Git conflicts on adjacent changed lines, so two units whose rows sit next to each other cannot merge: `std/elementary_tables_test.go` (STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO) is line 140 and `std/embed.go` (STD-GO-FILES-DELETED) line 141. This spec splits both files into shards so that two units never write the same shard, keeps every invariant the go-left rule holds today, and cuts the change into units of at most 90 minutes.

The rule itself is unchanged in purpose: every tracked `.go` file has exactly one retiring unit, and no new `.go` file appears in a frozen folder (rule of 2026-12-11). Go is the oracle the native path must match and then beat; this ledger is how the Go we still carry is counted down to the named controls.

## Readers and Invariants

Every place that names the two files, at 0a1ee262a9 (`git grep -n -e go-left -e go-frozen`, outside `tmp/`):

| Reader | What it does with the files |
| --- | --- |
| `compiler/hygiene/go_left.ergo` `GoLeftFindings` | parses the rows text and the frozen text, judges them against the tracked `.go` list; its messages carry the paths as the constants `rowsPath` and `frozenPath` |
| `compiler/hygiene/go_left.ergo` laws `GoLeftNamesEveryTrackedFile`, `GoLeftRefusesANewFileInAFrozenFolder` and the references `goLeftRefPartition`, `goLeftRefFrozen` | fixed rows and seeded properties whose wanted strings carry the two paths |
| `compiler/cmd/ergo/hygiene_cmd.ergo` (the `ergo verify hygiene` command) | reads both files from the root and passes their text to `GoLeftFindings` |
| `compiler/cmd/ergo/hygiene_cmd.ergo` `hygieneFixture`, `hygienePlanted` test | plants both files in the memory tree; one case plants `go-left.txt` with a stale `scripts/` row and wants `row scripts/ matches no tracked .go file` |
| `compiler/hygiene/testdata/mutants.json` rows `hygiene-go-left-stale-row-dropped`, `hygiene-go-left-two-rows-match-dropped`, `hygiene-go-left-frozen-first-folder-only` | mutants of `GoLeftFindings`, killed by the two laws |

`internal/residue` and `scripts/` do not read either file (the rule has no Go twin); no Go file changes.

The invariants the sharded reader keeps, each judged over the union of all shards (never per shard, so a duplicate across shards is seen):

1. Every row parses as `GLOB ROLE UNIT -- REASON` with a known role and a glob that is a folder prefix ending in `/` or one full `.go` path.
2. Every tracked `.go` file has exactly one owning row (see the owner rule below).
3. Every row owns at least one tracked `.go` file; a row that owns none is stale.
4. A tracked file under a frozen folder (a row whose reason carries `frozen`) has a line in the frozen list; a frozen line that is not tracked, or under no frozen folder, is stale.
5. New: every row and every frozen line sits in the shard its key names (the next section); a misplaced one is a finding.

**Owner rule (a deliberate semantic change).** Today a file two rows match is a finding, so a unit that takes over part of a folder must rewrite the folder's row. With shards that rewrite lands in another unit's shard. The owner of a file becomes its longest matching glob (a full path beats every prefix, `cmd/ergo/draw_gui_test.go` beats `cmd/ergo/`), and invariant 3 counts owned files, not matched ones. Each file still has exactly one retiring unit, and two rows with the same glob are still a finding. So a carve-out adds a row in its own shard and touches no one else's. A parent row whose every file is carved out owns nothing, and invariant 3 names it.

## Shard Key and File Layout

```
compiler/hygiene/testdata/go-left/<top>/<STEM>.txt
compiler/hygiene/testdata/go-frozen/<dir>.txt
```

- **go-left key.** `<top>` is the glob's first path segment (`std`, `cmd`, `scripts`, `hosts`, `docs`, `toolchain`). `<STEM>` is the row's retiring unit: the first word of UNIT with a trailing `:` dropped, so control rows (`NONE: no retiring unit …`) go to `<top>/NONE.txt`. A shard holds only rows of its own top and unit, in path order, with the same row grammar as today (comment and empty rows skipped).
- **go-frozen key.** `<dir>` is the listed file's parent directory: `internal/stage0/lower/emit.go` is a line of `go-frozen/internal/stage0/lower.txt`, and a file directly in `internal/stage0/` is a line of `go-frozen/internal/stage0.txt` (a file and a folder of one name coexist). That gives 58 shards in place of one 2,394-line file, and a unit that deletes a whole package deletes its shard.
- **Discovery.** The shards are found by listing the folders (`hygieneFiles(root, "compiler/hygiene/testdata/go-left", ".txt", false)`), not by a table, so adding a shard is adding a file. Shards are read in path order, so the findings keep one order.

Why the key is (top tree, unit), not the folder alone: a unit deletes its own rows, and two units never share a shard, even inside one folder. The `std` case above becomes `go-left/std/STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO.txt` and `go-left/std/STD-GO-FILES-DELETED.txt`. The top tree keeps one unit's rows findable by tree, and a planner moving a unit's `internal/` rows does not rewrite its `scripts/` rows.

What the units of this screen write after the split:

| Unit | Shards it writes |
| --- | --- |
| STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO | deletes `go-left/std/STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO.txt` |
| ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO | deletes `go-left/scripts/ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO.txt` |
| HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION | deletes `go-left/hosts/HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION.txt` |
| OFF-GO-EXAMPLES-DRAW-GUI, -DASH-GUI, -EDITOR-GUI | none while `cmd/ergo/` keeps other files (`cmd/ergo/*_gui_test.go` is owned by the `cmd/ergo/` row and is in no frozen folder); a carve-out, if one is wanted, is a new `go-left/cmd/OFF-GO-EXAMPLES-<X>-GUI.txt` |
| GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED | deletes or edits `go-left/docs/GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED.txt` |
| a stage0 or runtime deletion | edits or deletes `go-frozen/<dir>.txt` of the packages it deletes, and its own go-left shard |

Rejected: a `merge=union` attribute on the monoliths. Union keeps both sides of a conflicting hunk, so a row one side deletes and the other side edits comes back as a stale twin, and a mistaken merge gives no conflict to notice. One row per file (147 files keyed by glob) also never conflicts, but it scatters one unit's rows over many files and turns a retarget into renames.

## Diagnostic Compatibility

Every finding keeps its wording and its `path:line:` prefix. Only the path changes, from the monolith to the shard that holds the row:

| Finding | Today | After |
| --- | --- | --- |
| malformed row | `compiler/hygiene/testdata/go-left.txt:4: want GLOB ROLE UNIT -- REASON, got …` | `compiler/hygiene/testdata/go-left/std/STD-GO-FILES-DELETED.txt:2: want GLOB ROLE UNIT -- REASON, got …` |
| unnamed file | `x.go: no row in compiler/hygiene/testdata/go-left.txt names it; add a row with its role, retiring unit and reason` | `x.go: no row in compiler/hygiene/testdata/go-left/ names it; add a row to go-left/<top>/<UNIT>.txt with its role, retiring unit and reason` |
| two rows | `x.go: named by 2 rows in …go-left.txt (a/, a/x/); name it by exactly one row` | only for one glob twice: `x.go: named by 2 rows (go-left/a/U1.txt:1, go-left/a/U2.txt:1); name it by exactly one row` |
| stale row | `…go-left.txt:2: row z/ matches no tracked .go file; remove it` | same text at the shard path; a shadowed row reads `row a/ owns no tracked .go file: longer rows own every match; remove it` |
| misplaced row (new) | none | `…go-left/std/U1.txt:3: row cmd/x/ belongs in go-left/cmd/U1.txt; move it` |
| frozen findings | `…go-frozen.txt:4: … remove its line`, `… no line in compiler/hygiene/testdata/go-frozen.txt …` | same texts with `go-frozen/<dir>.txt`, plus `…go-frozen/a.txt:2: a/b/c.go belongs in go-frozen/a/b.txt; move it` |

During the migration a monolith that still exists is read as one more shard under its own path and is exempt from the key check (invariant 5), so its rows report `go-left.txt:N` exactly as today. After the last unit below, the monolith's presence is itself a finding: `compiler/hygiene/testdata/go-left.txt: retired; move its rows to go-left/<top>/<UNIT>.txt (docs/specs/go-left-shards.md)`.

Who matches the texts: the fixed rows of the two laws (rewritten by the reader unit, the same cases at shard paths) and the `hygiene_cmd.ergo` substring `row scripts/ matches no tracked .go file`, which stays true. The three mutant rows keep their names and `decl`. `hygiene-go-left-two-rows-match-dropped` now means "the same glob twice", and the law's fixed doubled case plants one glob in two shards. No residue rule, Go test or script matches these texts.

## Migration Without a Flag Day

Units that edit the monoliths keep landing throughout. No step makes an open branch's edit wrong, and the only manual step is the move a conflict already asks for.

1. **Reader takes both.** `ergo verify hygiene` reads `go-left/**.txt` and `go-frozen/**.txt` and also the monoliths if present, as one row set. With no shard folder this is today's behaviour, byte for byte.
2. **Split.** One commit moves every row to its shard and deletes both monoliths, with nothing else in it, so a rebase sees a pure move. Its check is that the rows are a permutation: `grep -hv '^#' go-left/*/*.txt | sort` equals the old file's sorted rows, and the same holds for go-frozen. A branch opened before the split that edited a monolith gets a modify/delete conflict on rebase. The resolution is to drop the monolith and make the same edit in the shard the key names. If someone resolves by keeping the monolith instead, step 1's reader sees each row twice and names each glob, so nothing passes silently.
3. **Monolith retired.** Once no open lane edits a monolith (`git log --branches --not main -- compiler/hygiene/testdata/go-left.txt compiler/hygiene/testdata/go-frozen.txt` is empty), the reader names a monolith's presence. Until then step 1 stands.

## Implementation Units

Each unit is Ergo only, with no new `.go` file. Run `bin/ergo fmt` on every touched `.ergo` file and `ergo test ./compiler/hygiene`, plus `./compiler/cmd/ergo` where named, then `go run ./scripts/residue`. Each new mutant row is judged fresh once, by `-run`.

| Unit | Writes | Done | New mutant (killed by) |
| --- | --- | --- | --- |
| GO-LEFT-LONGEST-GLOB-OWNS | `compiler/hygiene/go_left.ergo`, its `testdata/mutants.json` rows | the owner rule: longest matching glob owns, stale means owns nothing, same glob twice is the doubled finding; `goLeftRefPartition` becomes the naive longest-match reference; the fixed doubled case becomes one glob twice; monolith paths unchanged | `hygiene-go-left-first-match-owns` (owner is the first matching row, not the longest: the drawn nested globs `a/`, `a/x/`, `a/x/z/` against the reference); `hygiene-go-left-shadowed-row-not-stale` (stale counts matches, not owned files) |
| GO-LEFT-SHARD-READER | `compiler/hygiene/go_left.ergo`, ledger rows | `type GoLeftShard { Path string, Text string }` and `GoLeftShardFindings(tracked []string, left []GoLeftShard, frozen []GoLeftShard) []string`; the key check (invariant 5, the monolith paths exempt); `GoLeftFindings` becomes the one-shard-each call at the monolith paths so the command and its texts are unchanged; the property draws rows into shards, some misplaced, some duplicated across shards | `hygiene-go-left-shards-judged-apart` (per-shard judging misses a glob in two shards); `hygiene-go-left-shard-key-dropped` (a misplaced row passes); `hygiene-go-frozen-dir-key-dropped` |
| GO-LEFT-SHARDS-READ-BY-HYGIENE | `compiler/cmd/ergo/hygiene_cmd.ergo`, `compiler/hygiene/go_left.ergo` (delete `GoLeftFindings` once nothing calls it), ledger rows | the command lists both shard folders and adds a present monolith; the fixture plants `go-left/scripts/U1.txt` in place of the monolith and keeps its stale-row assertion; `ergo test ./compiler/cmd/ergo` green | `hygiene-cmd-go-left-shards-unread` (the command reads only the monolith: the planted shard's stale row goes unseen) |
| GO-LEFT-SHARDS-SPLIT | `compiler/hygiene/testdata/go-left/**`, `go-frozen/**`, deletes both monoliths | the pure-move commit of the migration's step 2; `ergo verify hygiene` names nothing about go-left; the permutation check is quoted in the request | none (data) |
| GO-LEFT-MONOLITH-RETIRED | `compiler/hygiene/go_left.ergo`, `compiler/cmd/ergo/hygiene_cmd.ergo`, ledger row | a present monolith is the retired finding; starts only when the git log line of the migration's step 3 is empty | `hygiene-go-left-monolith-accepted` (a planted monolith passes silently) |

Order: LONGEST-GLOB-OWNS, then SHARD-READER, then READ-BY-HYGIENE, then SPLIT, then MONOLITH-RETIRED. The first two touch only `compiler/hygiene` and can run beside the units that edit the monoliths. READ-BY-HYGIENE is the one that touches the contended `hygiene_cmd.ergo`, in about three lines and one fixture. Each unit is sized for DeepSeek or Ember at 90 minutes or less. None is performance work.

## Prior art

- Gleam keeps its build manifest (`manifest.toml`) as one generated file. A conflict in it is resolved by regenerating it, not by hand.
- ReScript lists source folders in `rescript.json` (`sources` with `subdirs`), and a module name defined in two source folders is a build error. That is the same one-owner rule as invariant 2, judged over the union of folders.
- Elixir's `mix.lock` is one sorted file that Mix rewrites as a whole, and a merge conflict in it is resolved by running `mix deps.get` again. A hand-kept ledger cannot be regenerated, so this design shards by writer instead.
