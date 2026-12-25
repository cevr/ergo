# The costs of five Ergo ports, ranked

Ranked by what a fix gives across the five programs. M is 10^6 instructions. "After" is a measured number, or "not tried" where no fix was built; an expected value is in the fix and is inferred from the profile. Every line is also in ledger.jsonl.

## All costs

| # | id | class | route | metric | before | after | what and where | fix |
|---|---|---|---|---|---|---|---|---|
| 1 | ytt-instructions-1 | compiler | native | instructions, M: ytt work only: 20,000 cues to JSON | 29,877 | 1,445 | A string slice copies its bytes: _ergo_str_sub allocates, clears and copies the whole tail for strings.Index(xml[i:], …), so transcript.Parse is quadratic (28,565 M, 95.6%). After: the port scans by index; same output digest. Smallest: programs/string-tail | A string value that shares its parent (base, offset, length, one reference). Until then a lint that names `Index(s[at:], …)` in a loop, and std searches that take a start. |
| 2 | reclaim-instructions-1 | std | native | instructions, M: reclaim survey of 200,400 files | 15,306 | 9,806 | fs.TallyTree builds filepath.Join(dir, name) for every child and uses it only for folders, multi-link files and a stop. After: the join is written at its three uses (measured, same output digest). Smallest: programs/path-join | Build the path where it is used. The compiler could sink a pure value into the one branch that uses it, which makes this the default. |
| 3 | reclaim-syscalls-1 | std | native | system calls, calls: reclaim survey of 200,400 files | 352,979 | not tried | ergo_fs_dir_page calls fstatat for each entry (6,615 M, 43%) and opens each folder once per page. In C the same tree takes 204,146 calls with stat and 5,606 with getattrlistbulk; instructions 4,181 to 9,728 M against 1,974 to 2,546 M. Smallest: programs/dir-scan.c | nativert ergo_fs_dir_page on darwin: getattrlistbulk, and keep the folder open between pages. |
| 4 | linear-instructions-1 | compiler | native | instructions, M: linear issue list of 250 --json | 254 | 129 | s.f = g(s.f, …) keeps the field's reference while the callee runs, so each append copies the whole buffer and the JSON writer is quadratic. After: json.ergo empties the field first (measured, same output digest). Smallest: programs/append-through-field, programs/json-encode-list | Move the field out for the call when the same statement assigns it again. |
| 5 | linear-instructions-2 | compiler | native | instructions, M: linear api graphql, 60,000 rows (5 MB) | 2,183 | not tried | A mut record given to a function has each reference field counted up and down on every call, and small functions are not inlined: answer.Scan.step runs once a byte. One byte costs 956 instructions with a record, 157 with scalars, 16 on the Go route. Smallest: programs/state-machine-bytes, programs/state-machine-scalars | Borrow mut parameters: no count on fields the callee does not store. Then inline small leaf functions. |
| 6 | all-instructions-1 | compiler | native | instructions per byte, instructions: all every loop over bytes or numbers | 119 | not tried | arm64 code keeps each value in a stack slot, keeps bounds checks and calls small functions. count-bytes takes 119 instructions a byte against 16 on the Go route, sum-ints 60 an item against 9. Smallest: programs/count-bytes, programs/sum-ints | Register allocation, inlining of leaf functions, one bounds check for a counted loop. |
| 7 | manna-instructions-1 | program | go | instructions, M: manna find faith without works is dead | 7,134 | not tried | Each run decodes the 20 MB tokenizer JSON into a list and two maps (embed.ParseTokenizer, 2,741 M, 38%; 88 MB in one list, 56 MB in map growth, 690,000 small strings). Smallest: (the port) | Ship the tokenizer as a sorted binary table that is mapped and searched, made once by the data build. Expected about 4,400 M. |
| 8 | manna-instructions-2 | program | go | instructions, M: manna find faith without works is dead | 7,134 | not tried | onnxruntime builds its session on each run (1,937 M, 27%), of which packing the weights is 1,131 M. Smallest: (the port) | Save the model already optimised with packed weights, or keep one process that answers. |
| 9 | okra-bytes-1 | program | go | bytes allocated, bytes: okra repo list, 2,000 packages | 596,000,000 | not tried | repo.SortLike inserts by rebuilding the list for each item: 590 MB and 354 of 489 M instructions. The pattern alone, 2,000 items on the native route: 1,017 M against 38.5 M for slices.SortFunc. Smallest: programs/sort-by-rebuild, programs/sort-std | slices.SortFunc. A lint: a list built again inside a loop over itself. Expected about 6 MB and 140 M. |
| 10 | all-instructions-2 | std | native | instructions per call, instructions: all every case-blind compare (http headers) | 12,550 | not tried | strings.equalFold slices both texts for each letter: 22 allocations and 12,550 instructions for "Content-Type" against about 10 on the Go route. Smallest: programs/fold-table | Compare ASCII bytes by index first; go to runes only at a byte above 127. |
| 11 | reclaim-instructions-2 | std | native | instructions, M: reclaim apply --plan ID --force --dry-run | 105.8 | not tried | json.Decode of the plan is 64.7 M of 105.8. A small row costs 75,000 instructions and 48 allocations against 4,500 instructions on the Go route; json.swarLoad cuts an 8-byte string to read one word. Smallest: programs/json-decode-list | Read the word from the text by index; cut a string only for the value that is kept. |
| 12 | all-instructions-3 | std | native | instructions per call, instructions: all every path join | 11,100 | not tried | filepath.Join is a list, a joined text and a clean that appends byte by byte: 5 allocations and 11,100 instructions a call against 1,630 on the Go route. A plain "\(dir)/\(name)" takes 830. Smallest: programs/path-join, programs/path-concat | Return the plain join when both parts are already clean, found by one scan. |
| 13 | all-allocations-1 | compiler | native | allocations per call, allocations: all a record built before a branch that seldom uses it | 3 | not tried | A record made before the branch is allocated on every call: 3 allocations and 1,080 instructions against 66 and none on the Go route. Smallest: programs/record-before-branch | Sink the allocation into the branch, or keep a record that does not escape on the stack. |
| 14 | all-instructions-4 | compiler | native | instructions per byte, instructions: all Builder.WriteByte | 636 | not tried | Each WriteByte passes the builder as a mut record (see linear-instructions-2) and checks for one owner. Smallest: programs/builder-write-byte | The same borrow, and an inlined fast path when there is room. |
| 15 | all-bytes-1 | compiler | native | binary size, bytes: all a program that imports http and never uses it | 960,162 | 170,258 | An import that nothing calls stays in the image: http, url, net, strings, strconv and their literals (after: the same program without the import). Smallest: bench/floor/ergo (httpunused, empty) | Drop functions, tables and initialisers that main does not reach. |
| 16 | linear-bytes-1 | compiler | native | binary size, bytes: linear the binary | 4,755,058 | not tried | Literals 748 KB, codec 409 KB, C runtime 392 KB, strconv 240 KB, json 231 KB. Smallest: bench/sizes.json | Share equal literals, one table-driven decoder in place of code for each type, and link only the C functions used. |
| 17 | okra-syscalls-1 | program | go | system calls, calls: okra skills add, 50 skills of 10 files | 17,189 | not tried | 34 system calls and 3.5 opens for each file: open is 37%, mkdir 15%, stat 7%, write 6%, rename 5% of 1,641 M. Smallest: (the port) | Make each folder once, ask no stat before a create, and clone a whole skill folder in one call where the source is local. The gain is not measured. |
| 18 | okra-syscalls-2 | program | go | instructions, M: okra repo clean --days 30, 300 of 600 | 1,706 | not tried | Each checkout is renamed, then unlinked on its own: rmdir 371 M, rename 370 M, unlink 300 M, open 214 M, lstat 153 M. Smallest: (the port) | Move all stale checkouts under one folder and delete that once. The gain is not measured. |
| 19 | manna-bytes-1 | program | go | bytes allocated, bytes: manna ties Daniel 8:14 | 61,000,000 | not tried | ties.folded turns each text into a list of UTF-16 units (16 MB) and clones it (5 MB); ExcerptOf and best clone 8 MB more. Smallest: (the port) | Fold and compare on the bytes; keep an index in place of a clone. |
| 20 | ytt-instructions-2 | program | native | instructions, M: ytt work only: 20,000 cues to JSON | 1,445 | not tried | What is left after ytt-instructions-1: decodeEntities 307 M (one ReplaceAll pass for each entity), milliseconds and FormatFloat 494 M, UTF-8 check byte by byte 108 M, writeQuoted 76 M. Smallest: programs/count-bytes | One pass that looks for & first; the rest is the loop code of all-instructions-1. |
| 21 | okra-instructions-1 | lint | go | allocations, allocations: okra skills add, 50 skills of 10 files | 46,667 | not tried | skills.Before turns both names into UTF-16 lists on every comparison of the sort: 8,000 allocations. Smallest: (the port) | A lint: an allocation inside a comparison given to a sort. Compute the keys once. |
| 22 | linear-instructions-3 | std | native | instructions, M: linear --version | 18.4 | not tried | std strings fills its fold table (a map) at start, 2.1 M, also when nothing folds. Smallest: programs/fold-table | A constant sorted table in the image. |
| 23 | linear-build-1 | compiler | native | commands that run, commands: linear every command against the real API | 0 | not tried | Native http has no TLS: https answers RequestFailed. ytt has the same gap. Smallest: programs/blocked-https | TLS on darwin (Network.framework or a TLS library). |
| 24 | manna-build-1 | compiler | native | commands that run, commands: manna every command | 0 | not tried | A native.externs C binding does not link on darwin: "emit hosted: hosted is Linux's form". SQLite and onnxruntime both need it. Smallest: programs-sqlite/store | Bind C libraries through dyld in the Mach-O image. |
| 25 | okra-build-1 | compiler | native | commands that run, commands: okra every command | 0 | not tried | tasks.Race of blocks with a failure row of more than one type is refused ("is not in the fails row"); fs.ClosedShmRefusesEachOperation then refuses its coerce. ytt's web server has the same gap. Smallest: programs/blocked-race | Rows in raceBody, and the closed-memory coerce. |
| 26 | okra-build-2 | compiler | native | commands that run, commands: okra every command | 0 | not tried | 19 exec PTY, pipe and session externs have no native body, and they are refused though okra opens no PTY. Smallest: (okra; exec.Run alone builds, see programs/blocked-exec) | Native bodies, and no refusal for a function that is not reached. |
| 27 | ytt-build-1 | compiler | native | commands that run, commands: ytt every command | 0 | not tried | import go stops the native tool (S109): os/signal for SIGPIPE in ytt and manna, unicode/norm in manna. Smallest: programs/blocked-import-go | std: ignore SIGPIPE, and normalise text (NFC, NFD). |
| 28 | all-tool-1 | compiler | native | named functions, functions: all profiling | 0 | 7,383 | A darwin image has no function symbols, so no profiler can name a cost (after: reclaim built by a scratch compiler with a two-file change). Smallest: bench/build-named.sh | Write the local symbols, or keep them beside the image. |

Tried, no gain: linear-instructions-4 (The JSON writer fix does not touch this command); all-instructions-5 (--release gives the same code and size); all-start-1 (CoreFoundation is half of the start on the Go route once http is imported; the native route does not load it, so nothing is gained there); all-start-2 (A constant list costs nothing at start); all-bytes-2 (The native route already reads a file in one copy; the second copy is the Go route's). Loading libc++ is not a start cost either (0.1 M).

## The largest costs of each program

Shares are of the command's instructions.

**ytt** (native, 20,000 cues to JSON, 29,877 M; Go 217 M)
1. String slices that copy: 28,565 M, transcript.Parse and attribute. compiler
2. decodeEntities: 307 M. program
3. Number parsing: 202 M, milliseconds. compiler (loop code)
4. Number printing: 292 M, strconv.FormatFloat. compiler (loop code)
5. UTF-8 check: 108 M, transcript.utf8Valid. compiler (loop code)

Its second command, the same cues to text, has costs 1, 2, 3 and 5. Start: 16.8 M natively, 39 M on the Go route, of which CoreFoundation is about half.

**linear** (native, api graphql, 2,183 M; Go 370 M)
1. answer.Scan.step, one call a byte: 325 M own. compiler
2. Counting references up and down: about 520 M in _ergo_rc_drop, _ergo_desc_drop and _ergo_rc_dup. compiler
3. answer.plain: 250 M. compiler (loop code)
4. answer.mark and Builder.WriteByte: 233 M. compiler
5. Copies: 107 M in memmove.

Second command, issue list of 250 --json: 254 M, of which 125 M is the quadratic JSON writer. Start: 18.4 M, of which dyld is 11 M and the fold table 2.1 M.

**okra** (Go route only)
1. repo list: SortLike, 354 of 489 M and 590 of 596 MB. program
2. skills add: open, 608 of 1,641 M. program
3. skills add: mkdir, 253 M; stat, 116 M; rename, 76 M. program
4. repo clean: rmdir 371 M, rename 370 M, unlink 300 M of 1,706 M. program
5. repo list: Entry.dateOrder reads the date again on each comparison, 29 M. lint

Start: 42 M, of which CoreFoundation is 28 M (Go route only).

**manna** (Go route only)
1. find: tokenizer JSON, 2,741 of 7,134 M. program
2. find: the onnxruntime session, 1,937 M. program
3. find: onnxruntime's worker threads, 848 M. program
4. ties: folding texts, 57 of 385 M, and picking the best, 55 M. program
5. ties: reading references through SQLite, 90 M, of which preparing the same statements is 26 M. program

Start: 29 M, of which dyld is 13 M.

**reclaim** (native, survey, 15,268 M; Go 5,595 M)
1. fstatat for each entry: 6,615 M. std
2. getdirentries: 2,558 M; getattrlistbulk does both jobs. std
3. A path for each child: 2,737 M inside filepath.Join, 5,500 M less in all when it is moved. std
4. Opening folders, again for each page: 1,519 M over 6,459 opens. std
5. apply --dry-run: json.Decode of the plan, 64.7 of 105.8 M. std

Start: 16.0 M natively.

## The 100x question

The floor is the empty native Ergo program: 2.3 ms, 12.9 M instructions, 1.33 MB peak, 170 KB. An empty C program is 2.0 ms and 8.2 M, so no program on this Mac starts much faster.

| metric | today, Go route | today, native | TypeScript | most that is possible |
|---|---|---|---|---|
| start, ms | 4.4 to 12.3 | 2.4 to 5.3 | 45 to 126 | 2x to 5x from Go, 20x to 54x from TypeScript. **100x is below the floor** |
| start, M | 29 to 42 | 16 to 18 | 374 to 1,641 | 2.3x to 3.3x from Go, 1.4x from native, 29x to 127x from TypeScript |
| peak memory, heavy command, MB | 29 to 588 | 5.5 to 23 | 17 to 1,385 | 22x (ytt), 34x (linear), 43x (okra), 42x (reclaim) from Go. Only manna find has 100x of room (442x) |
| binary, MB | 7.6 to 10.9 | 2.5 to 4.8 | 90 to 94 | 45x to 64x from Go, 15x to 28x from native, over 500x from TypeScript |

Heavy commands, instructions. The floor column is inferred, except reclaim's, which is measured in C.

| program and command | Go, M | native, M | with the measured fixes, M | floor of the work, M | 10x | 100x |
|---|---|---|---|---|---|---|
| ytt, 20,000 cues to JSON | 217 | 29,877 | 1,445 (21x) | about 40 | reached, from native | Yes from native, with the loop code and one entity pass. From Go at most about 5x |
| linear, api graphql 5 MB | 370 | 2,183 | none yet | about 50 | borrowed mut records and inlining (scalars alone give 6x a byte) | No: about 44x from native, 7x from Go |
| linear, issue list of 250 | 50.9 | 254 | 129 (2x) | about 16 | the JSON writer and the loop code | No: about 16x from native, 3x from Go |
| okra, repo list | 489 | blocked | not tried | about 25 | a real sort gives about 3.5x; the index read by a tight decoder gives the rest | No: about 20x |
| okra, skills add | 1,641 | blocked | not tried | about 500, creating 500 files | only by cloning whole folders | No |
| manna, find | 7,134 | blocked | not tried | about 1,600, running the model | a mapped tokenizer and packed weights give about 3x; 10x needs a process that stays | Only when the process stays and holds the model |
| manna, verse | 35 to 42 | blocked | not tried | about 14 | No: 3x is the floor | No |
| reclaim, survey | 5,595 | 15,268 | 9,806 (1.6x) | 1,974 to 2,546 | No while it reads every folder: about 6x to 8x | Only when it does not walk: keep sizes and follow FSEvents |

So 100x across the board is not there on start, or on size from the Go route: those are 2x to 5x and 45x to 64x at the floor. It is there against TypeScript on size, in ytt's native work, and in manna's find memory.

What each route needs:
- **Go route**: its runtime package alone is 2.9 to 4.1 MB, type data 0.6 to 1.1 MB, and TLS with http/2 about 0.4 MB. An empty Ergo program is 1.64 MB there, 10x the native one, so size and start cannot get near the floor on it.
- **Native route, to run all five**: TLS, C libraries on darwin (SQLite, onnxruntime), tasks.Race with failure rows, exec's PTY and pipe bodies, SIGPIPE and text normalisation in std. TLS and SQLite will add to the size: SQLite is 1.8 MB of manna today.
- **Native route, for speed**: ranks 1, 4, 5 and 6 are the compiler's and hit every program; ranks 2, 3, 10, 11 and 12 are std's. These make the fast way the default without any change in a port.
- **Native route, for size**: dead code (790 KB for one unused import), literals, one decoder for each type, and a C runtime linked whole (157 KB empty, 392 KB in linear).
