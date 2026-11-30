# The IR file's binary form (IR-FILE-COLUMNS)

The native route reads an IR file in one of two forms: the JSON form (`ergoir.json`, which the Go IR builder writes; it goes away with Go at `NB-7`) and the binary form described here. In the binary form, the rows' columns are packed little-endian words and the texts sit in one string table. Reading it copies each column once and checks it. No text is scanned, and nothing is interned.

- **Writer:** `compiler/ir`'s `WriteBinary(file, head)`. It takes the program as `ReadProgram` gives it: the file's functions, then the head's bodies, each with its formals. A producer that builds rows with `ir.Builder` (the Ergo-written lowering front, once it replaces the Go builder) calls it directly, with no JSON in between. `irpack pack IN OUT` (`compiler/cmd/irpack`) is its first caller: it writes the binary form of an IR file of either form.
- **Reader:**
  - `ReadBinary(text, extra, extraSigs)` is `ReadProgram` for this form.
  - `ReadBinaryHead(text)` is `ReadHead` for it.
  - `ir.Open(text)` picks the form, and it is the one place that does: a text that starts with the magic is the binary form, anything else the JSON form. `ir.ProgramOf` then reads the program from the opened file.
  - `compiler/nativelower`'s `unitOf` opens each IR file once and reads its head and program from that one opening. Every `nativeagree` path (`ir`, `ops`, `forms`) therefore reads either form.
- **Input:** the reader takes the file's text as a string. That is what `IRSource.Text` already is. Its strings are substrings of that text, so no string is copied.

## Layout (version 1)

All words are little-endian.

**Header** (32 bytes):

| Bytes | Field |
| --- | --- |
| 0-7 | magic `ERGOIRCF` |
| 8-11 | byte-order mark `0x01020304` (on disk `04 03 02 01`) |
| 12-15 | version, 1 (`BinaryVersion`) |
| 16-19 | the file's size in bytes |
| 20-23 | the column count, 37 |
| 24-27 | CRC-32 (IEEE) of the columns (bytes from the end of the directory to the end of the file) |
| 28-31 | CRC-32 of bytes 0-27 and the directory |

**Directory:** 3 words per column: its byte offset, its count and its width (1, 2 or 4 bytes). The columns follow the directory in order and are contiguous. Each column starts where the one before it ends, and the last one ends at the file's size.

**Columns:** two blocks of 17 columns each. Block 0 is the program's `File`; block 1 is the head's `Bodies`. After the blocks come three more columns: `ends`, `blob` and `head`. A word column is written at the width of its largest word.

| # in block | Column | Words |
| --- | --- | --- |
| 0 | meta | V's low and high words, FilesNil, FuncsNil, the count of Strs, identity |
| 1, 2 | files, shared | string-table ids |
| 3 | strs | string-table ids of Strs (empty when identity: Strs are the table's first entries) |
| 4 | fname | each function's name (a Strs index) |
| 5 | fpos | each function's Pos and End, 6 words |
| 6 | fcount | each function's formals, locals, rows, extra words, Roots: 5 words |
| 7, 8 | segbase, segbits | for each function, for each of the 8 segmented columns: its base and its width in bits |
| 9-16 | kind, a, b, file, line, col, extra, locals | segmented: bytes |

**Segmented columns:** each function's words in a segmented column form one segment. A segment has its own base (its least word) and width in bits (0 to 32: the bits of its largest word minus the base). Each word is stored as the word minus the base, packed least significant bit first into `(count * bits + 7) / 8` bytes. With this layout:

- one function with large words widens only its own segment, never the file;
- a column that holds one value across a function costs no bytes (its rows' `file`);
- a function's 3 MB of extra pool (offsets above 2^16) take 18 bits a word, not 32.

`locals` holds 5 words per formal and local, in function order: name, type, file, line, col.

**String table:** `ends` holds n+1 end offsets (the first is 0) into `blob`, which is the texts' bytes. Block 0's Strs are the table's first entries, in their order. Every other text (Files, Shared, block 1's Strs, the head's texts) is interned after them.

**Head** (`head`, words): the counts and string ids of the head's fields, in `headWords`' order:

1. imports;
2. types: each one's name, kind, params, fields, methods, of and text;
3. funcs, as signatures: name, recv, params, results;
4. vars;
5. task, scope and entry: each is 0, or 1 followed by its words.

## How a reader refuses a file

A refused file is never read. The reader never crashes on it either. The checks run in this order:

1. The text is shorter than the magic and is a prefix of it: `Truncated`. It is not a prefix of the magic, or its first 8 bytes are not the magic: `NotBinary`.
2. The text is shorter than 32 bytes: `Truncated`.
3. The mark is `01 02 03 04`: `WrongEndian`. Any other wrong mark: `Corrupt`.
4. The version is not 1: `WrongVersion`. Nothing else of the layout is read first, so a later version is always named as one.
5. The size field is larger than the text: `Truncated`. Smaller (trailing bytes): `Corrupt`.
6. The column count is not 37, or the header checksum fails: `Corrupt`. The directory reaches past the text: `Truncated`.
7. A column does not start where the one before it ends, or its width is not 1, 2 or 4: `Corrupt`. A column ends past the size: `Truncated`.
8. The payload checksum fails: `Corrupt`.
9. Every word is checked against what it refers to, as it is copied (`bodyFault`, which `WriteBinary` also runs before it writes). A failure is `Corrupt`. The checks are:
   - a kind is in the table;
   - a text id is below Strs' count;
   - a row id is at most the function's rows;
   - a position or list lies inside the extra pool, and a list's elements are rows or texts;
   - a wide kind's slots lie inside the extra pool;
   - each segment and each function's counts lie inside their columns;
   - no column has bytes or rows that no function holds.

   So a file that passes the checksums but was written wrong is still refused before a consumer indexes past a column.

`ir.Open` turns each of these failures into `Malformed`, which names it, so that the native route's existing refusal (`nativeplan.Refuse("ir", …)`) reports it.

`ReadBinary` refuses an added signature (`extraSigs`) that names a function the file holds with other formals (`Malformed`). The binary form fixed those formals when it was written. No reader adds such a signature: the native route adds only the task's poll, which no IR function is named after.

## Laws (`compiler/ir/binary.ergo`, `head.ergo`)

- `ReadUndoesWriteBinary` covers seeded programs, built by the Builder or read from the JSON form. These hold every kind, every slot kind, nil and empty lists, negative and wide words, formals, and a head with bodies. Reading the binary form back gives the program word for word, and writing it again gives the same bytes.
- `BinaryAgreesWithJSON`: the JSON form read back and the binary form read back are equal, with and without an added function and signature (a role's poll). `Open` and `ProgramOf` give the same result for either form. `irpack agree JSON BIN` checks the same equality over real IR files.
- `BinaryRefusesDamage` checks three kinds of damage, and each is refused with a typed failure:
  - every header and directory word changed: a big-endian mark gives `WrongEndian`, a changed version gives `WrongVersion`;
  - a cut at every boundary of the header, the directory and each column gives `Truncated`;
  - a seeded byte flip anywhere in the file is refused.
- `OpenScansOnce`: an opened JSON file is scanned once, and its head is `ReadHead`'s.

## Measured (2026-11-30, `perf stat -e instructions:u`, `/usr/bin/time` maxrss)

The receipt is in IR-FILE-COLUMNS' request. Summary:

- **Size:** 10.0 to 13.6 bytes per row on disk, against 48 to 80 bytes for the JSON form.
- **Read cost:** 25 to 33 times fewer instructions to read. For example, 702 instructions per row against 19,970.
- **Peak memory:** the read's peak is the process's own, 10.9 MB, against 30 MB to 1.0 GB for the JSON read.

## Differs from Go on purpose

None. This is a file format. The Go route neither reads nor writes it.
