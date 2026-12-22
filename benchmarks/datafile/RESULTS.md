# Datafile Readers Cost vs Bun 1.5.0 and Go

Measured 2026-12-20 on Ergo native backend (`bin/ergo-self build`, statically linked ELF64 at base `f87be72d51`), Bun 1.5.0 (installed in the lane VM only; never on hel), Bun 1.4.4 (already installed on hel and in the VM as the hardware-counter bridge), and Go `go1.27.4` (`encoding/json` and `encoding/csv`).

No optimizations were made in this row: every number below measures the unmodified `std` readers on identical deterministically generated inputs and identifies the top 3 hot sites per format for follow-up Neon optimization rows.

## Summary Table

All six ~1 MB formats are ~1.00 MiB (1,046–1,052 KB); `.env` is exactly 2,000 distinct names (99,830 bytes). Every rival reads the exact same files written by `datafile gen`.

- **Instructions** are user-mode hardware counts (`perf stat -e instructions:u`, `GOMAXPROCS=1`, mean of 2 slope runs `(count(N2) - count(N1)) / (N2 - N1)` so startup, file I/O, and warmup cancel) measured on **hel** (AMD Ryzen 9 7950X3D). Because Bun 1.5.0 is restricted to the lane VM (which exposes no PMU / `perf`), the hel instruction column for Bun uses hel's installed **Bun 1.4.4**; the lane VM wall-time columns compare **Ergo native**, **Bun 1.5.0**, **Bun 1.4.4**, and **Go 1.27.4** side-by-side on the same AMD EPYC VM so the 1.4.4 → 1.5.0 delta is explicit (0.94×–1.27× across all six formats).
- **Ergo allocs** are exact native `ergo_alloc_stats().allocs` per parse (`datafile allocs`). **Go allocs** are `runtime.MemStats.Mallocs` per parse.

| Format | Bytes | Ergo Native (M insns) | Bun 1.4.4 hel (M insns) | Go 1.27.4 (M insns) | Ergo / Bun (insns) | Ergo / Go (insns) | Ergo VM (ms/op) | Bun 1.5.0 VM (ms/op) | Ergo / Bun 1.5.0 (wall) | Go VM (ms/op) | Ergo / Go (wall) | Ergo Allocs/op | Go Allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| JSON | 1,049,490 | 1,832.3 | 35.4 | 318.8 | 51.8× | 5.75× | 131.74 | 1.93 | 68.1× | 23.91 | 5.51× | 1,209,082 | 215,266 |
| JSON5 | 1,048,421 | 1,052.8 | 153.0 | — | 6.9× | — | 85.78 | 13.29 | 6.5× | — | — | 947,335 | — |
| TOML | 1,051,746 | 1,964.2 | 151.4 | — | 13.0× | — | 219.24 | 13.50 | 16.2× | — | — | 1,106,365 | — |
| YAML | 1,049,405 | 2,100.4 | 203.6 | — | 10.3× | — | 199.27 | 14.99 | 13.3× | — | — | 385,866 | — |
| CSV | 1,050,278 | 439.1 | — | 58.4 | — | 7.52× | 33.65 | — | — | 3.70 | 9.09× | 819,051 | 23,537 |
| env | 99,830 | 7,294.6 | 5.2 | — | 1,391.0× | — | 385.01 | 0.45 | 854.4× | — | — | 12,814 | — |
| Markdown | 1,046,393 | 7,079.6 | 117.0 | — | 60.5× | — | 2,883.69 | 8.07 | 357.5× | — | — | 403,953 | — |

### Supplemental Measurements & Scope Notes

1. **JSON streaming control (Go `encoding/json.NewDecoder.Token` walk)**: 111.8 M insns/op (106.5 insns/byte), 6.46 ms/op in VM, 201,427 allocs/op (2.52 MB allocated). Against `NewDecoder`, Ergo's `json.Open` + walk is **16.4×** in instructions and **20.4×** in wall time. Against `json.Unmarshal` into `any` + walk (318.8 M insns, 23.91 ms, 215,266 allocs / 6.48 MB), Ergo is **5.75×** in instructions and **5.51×** in wall time.
2. **Markdown parse-only vs parse+HTML**: Ergo's row above measures `markdown.SplitFrontmatter` + `markdown.Parse(..., markdown.GFM())` (7,079.6 M insns, 2,883.69 ms, 403,953 allocs). Running `markdown.SplitFrontmatter` + `markdown.HTML(..., markdown.GFM())` — which produces the exact same HTML length (`2,258,890` bytes including frontmatter) as Bun's `stripFrontmatter` + `Bun.markdown.html(body)` — costs **7,492.6 M insns** (64.0× Bun 1.4.4), **2,889.81 ms** (358.3× Bun 1.5.0), and **496,471 allocs**. Rendering HTML adds only 413 M insns (~6 ms); almost the entire cost is inside `markdown.Parse`.
3. **JSON5 and TOML output shape**: Ergo's `json.ParseJSON5` and `toml.Parse` emit canonical JSON text (without yet decoding into a value tree), whereas `Bun.JSON5.parse` and `Bun.TOML.parse` materialize JS object/array trees. Ergo is nonetheless 6.5×–16.2× slower.
4. **YAML reader**: Ergo runs `yaml.Decode` into `json.Value` (untyped dynamic tree matching `Bun.YAML.parse`'s untyped JS object graph).
5. **CSV**: Bun 1.5.0 ships no built-in CSV parser, so Go's `encoding/csv` is the floor (7.52× instructions, 9.09× wall time, 34.8× allocations).
6. **Bun 1.4.4 → Bun 1.5.0 bridge in the lane VM (median of 3 rounds)**:
   - JSON: 2.46 ms → 1.93 ms (1.27× faster in 1.5.0)
   - JSON5: 13.29 ms → 13.29 ms (1.00×)
   - TOML: 12.71 ms → 13.50 ms (0.94×)
   - YAML: 18.67 ms → 14.99 ms (1.25× faster in 1.5.0)
   - env (`node:util.parseEnv`): 0.46 ms → 0.45 ms (1.03×)
   - Markdown (`Bun.markdown.html`): 8.89 ms → 8.07 ms (1.10× faster in 1.5.0)
   - Bun 1.5.0 JSC `heapStats()` object delta / RSS (VM): JSON +9,236 objs / 34.8 MB RSS; JSON5 +9,520 / 63.7 MB; TOML +8,408 / 65.5 MB; YAML +14,546 / 55.8 MB; env 0 / 27.2 MB; Markdown +28 / 44.0 MB.
7. **Microarchitectural counters on hel (`perf stat` 1-parse run, Ergo native)**:

| Format | insns/byte | cycles:u (M) | IPC | LLC cache-misses:u | page-faults | user (ms) | sys (ms) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| JSON | 1,745.9 | 499.4 | 3.69 | 15,424 | 345 | 99.5 | 2.0 |
| JSON5 | 1,004.2 | 308.9 | 3.41 | 33,207 | 1,928 | 62.7 | 4.0 |
| TOML | 1,867.5 | 666.9 | 2.95 | 205,206 | 30,676 | 138.9 | 57.8 |
| YAML | 2,001.5 | 708.8 | 2.96 | 120,734 | 8,538 | 141.2 | 14.0 |
| CSV | 418.1 | 132.3 | 3.32 | 66,210 | 1,947 | 26.6 | 4.9 |
| env | 73,070.7 | 1,379.5 | 5.29 | 23,412 | 226 | 275.1 | 1.0 |
| Markdown | 6,765.7 | 5,082.6 | 1.39 | 44,055,502 | 1,663,470 | 987.3 | 1,943.6 |

Notice Markdown's **1,663,470 page faults (~6.8 GB of fresh zero-filled pages)**, **44.1 M LLC cache misses**, **1.39 IPC**, and **1.94 s of kernel `sys` time** (66% of total wall time) — explained directly by the `perf record -e page-faults` profile below.

---

## Profile Sites & Candidate Neon Rows

Every format exceeds 2× Bun's instructions (and CSV is 7.5× Go's). All percentages come from `perf record -e instructions:u -c 500000 -g` (plus `perf record -e page-faults` for Markdown and TOML) on the unstripped native ELF64 binary `datafile-native`.

### 1. env — 7,294.6 M insns (1,391× Bun 1.4.4 insns; 854× Bun 1.5.0 wall; 12,814 allocs)

1. **`config.envfilePosition` (`std/config/envfile.ergo:76,330`) — 87.95% self instructions (~6,416 M insns)**
   - **Cause**: Called once per entry to populate `EnvEntry.Line`; rescans `text[0..nameStart]` from offset 0 counting newlines (`O(N²)`, ~100 M bytes scanned for a 99.8 KB file).
   - **Candidate row**: `NEON-ENV-INCREMENTAL-LINE-COUNTER` — track `mut line = 1` incrementally as `ParseEnvFile` advances across lines and inside multi-line quoted strings, keeping `envfilePosition` only for error paths.
   - **Expected gain**: **-88% instructions (~8.3× speedup)**, dropping total cost from 7,295 M → ~879 M insns.
2. **`config.envfileSeen` + `ergo_desc_drop` / `ergo_rc_dup` (`std/config/envfile.ergo:73,320`) — 10.30% combined (~751 M insns: 3.23% self + 4.23% `ergo_desc_drop` + 2.84% `ergo_rc_dup`/`drop`)**
   - **Cause**: Linear `O(N²)` scan over all prior `entries` on every entry (2,000,000 comparisons for 2,000 names), copying `EnvEntry` structs and ref-counting their two strings per iteration.
   - **Candidate row**: `NEON-ENV-SEEN-MAP` — replace `envfileSeen(entries, name)` with a `Map[string, bool]` lookup (or index-only duplicate check) and avoid cloning `EnvEntry` during scanning.
   - **Expected gain**: **-10.0% of current total (~9.5× additional speedup after site 1)**; combined with site 1, drops total cost from 7,295 M → ~130 M insns (**~56× total speedup**).
3. **Un-presized `entries` growth & per-entry string slicing/trimming (`std/config/envfile.ergo:22,197-220`) — ~1.7% of current total (~125 M insns; ~95% of remaining cost after sites 1–2)**
   - **Cause**: Byte-at-a-time loops in `envfileLineEnd`/`envfileCommentAt`/`envfileTrim`, `text.Slice(p, p+6) == "export"` allocation on every line, and `entries = entries.Append(...)` growing from capacity 0. (Bun's `src/dotenv/env_loader.rs` reuses one scratch `value_buffer`, scans newlines via SIMD `index_of_any`, and borrows slices directly.)
   - **Candidate row**: `NEON-ENV-SINGLE-PASS-SCANNER` — inline ASCII checks without slicing for `"export"`, reuse one scratch byte buffer for quoted escapes, and use `strings.IndexByte` for line ends.
   - **Expected gain**: **-70–85% of post-quadratic residual** (~125 M → ~20–35 M insns, within 4–7× of Bun's 5.2 M insns).

### 2. Markdown — 7,079.6 M insns (60.5× Bun 1.4.4 insns; 357.5× Bun 1.5.0 wall; 403,953 allocs; 1,663,470 page faults; 1.94 s sys)

1. **`markdown.appendUnescaped` + `markdown.appendNormalizedURI` CoW reallocation storm (`std/markdown/chars.ergo:196,232`, called from `std/markdown/inline.ergo:614,619`) — 96.3% of all 1.66 M page faults (48.5% + 47.9%), 100% of 1.94 s kernel `sys` time, 18.7% of `cycles:u` (`memset` 10.8% + `memcpy` 7.9%)**
   - **Cause**: `p.t = appendUnescaped(p.t, from, to)` followed immediately by `p.t = appendNormalizedURI(p.t, at, mid)` passes the 1.3 MB `p.t` buffer **by value** while `p.t` still holds a live reference (`rc == 2`). Every single link in the document (2,500 links) forces TWO copy-on-write reallocations of the entire 1.3 MB `p.t` buffer (`ergo_rc_alloc` → `mmap` → `memset` → `memcpy` → `munmap`), touching ~6.5 GB of fresh pages! In addition, clean URIs with no escapes or unsafe bytes still allocate instead of returning `(from, to - from)`.
   - **Candidate row**: `NEON-MARKDOWN-INPLACE-TEXT-APPEND` — take `p mut parser` (mutating `p.t` in place at `rc == 1`) or append decoded URIs to a dedicated scratch/decoded buffer, and short-circuit clean URIs when `!needsUnescape && !needsPercentEncode`.
   - **Expected gain**: **-96% page faults, -99% kernel `sys` time (~1.94 s eliminated → ~3× wall speedup immediately)**, plus ~15–20% fewer user cycles and ~20% fewer allocations.
2. **`markdown.parseString` + `markdown.specialByte` (`std/markdown/inline.ergo:129,184`) — 23.5% of user instructions (15.02% inclusive `parseString`, 8.51% self `specialByte`)**
   - **Cause**: Scans inline text one byte at a time calling `specialByte(p, c)` (11 sequential comparisons per byte) AND increments `p.work = p.work + 1` on every single byte of input. (Bun's `src/md/parser.rs` uses a 256-byte `MarkCharMap` lookup table to skip ordinary text runs in bulk.)
   - **Candidate row**: `NEON-MARKDOWN-MARK-LUT-SCAN` — replace `specialByte` with a 256-byte table lookup (and move `p.work` accounting from per-byte to per-span).
   - **Expected gain**: **-15–20% user instructions** (~1.1–1.4 B insns saved).
3. **`markdown.node` / `ergo_slice_append` + `markdown.peek` / `advanceOffset` (`std/markdown/inline.ergo:3`, `block.ergo:191`) — 17.6% + 12.7% user instructions (`ergo_slice_append` 9.34% self, `node` 2.43% self, `peek` 6.71% self, `advanceOffset` 3.13% self)**
   - **Cause**: `node()` appends to 8 separate parallel slices (`ik, inext, iprev, isub, ia, ib, ic, id`) per inline node (and `newBlock` appends to 17 separate parallel slices!), all calling `ergo_slice_append` individually; `advanceOffset` calls out-of-line `peek(p, p.offset)` twice per byte in a loop.
   - **Candidate row**: `NEON-MARKDOWN-PACKED-ARENAS-AND-INLINE-PEEK` — pack inline node fields into one struct slice (1 append instead of 8, pre-sized) and replace per-byte `peek`/`advanceOffset` loops with direct `p.src` slice scans.
   - **Expected gain**: **-25–35% user instructions** (~1.8–2.5 B insns saved).

### 3. JSON — 1,832.3 M insns (51.8× Bun 1.4.4 insns; 68.1× Bun 1.5.0 wall; 5.75× Go `Unmarshal`; 16.4× Go `NewDecoder`; 1,209,082 allocs)

1. **Boxed `nativeCursor` RC & `ergo_ref` churn (`std/json/native.ergo:441,1184`, `std/json/json.ergo:423-565`) — ~50% combined (`ergo_rc_dup` 22.66% + `ergo_rc_release` 18.55% + `ergo_ref_get` 6.44% + `ergo_ref_set` 3.06% + `ergo_rc_drop` 2.75% + `ergo_desc_drop` 2.17% + `ergo_desc_share` 1.91%)**
   - **Cause**: `json.Reader` holds a boxed `nativeCursor` behind an `ergo_ref`. Every single `Peek`, `More`, `Key`, `String`, `Number`, `Bool`, `BeginObject`, `End`, and trailing `Wrong()` call loads/clones the entire `nativeCursor` struct (dupping `c.s`, `c.frames`, and every frame's `key` string), mutates the copy, writes it back via `ergo_ref_set`, and drops the previous snapshot — causing **1.21 M heap allocations** and half of all instructions!
   - **Candidate row**: `NEON-JSON-MUTABLE-CURSOR-AND-NO-DOUBLE-WRONG` — mutate `nativeCursor` in place behind a non-cloning native handle (no full-struct copy on `ergo_ref_get/set`), eliminate the separate `r.c.Wrong()` round-trip by returning `(val, ok)` directly, and avoid storing/copying `f.key` in `c.frames` on the fast path.
   - **Expected gain**: **-45–55% instructions (~850–1,000 M insns saved) and -80%+ allocations**.
2. **`json.swarLoad` substring slicing & eager SWAR in `wsWordEnd` (`std/json/native.ergo:144,195,240`) — ~16% combined (`swarLoad` 4.94% + `swarEqMask` 2.41% + `strInteriorWordEnd` 2.15% + `wsWordEnd` 2.12% + `swarZeroMask` 1.96% + substring RC traffic)**
   - **Cause**: `swarLoad(s, i)` creates an 8-byte substring `let b = s.Slice(i, i+8)` on every 8-byte word load and assembles a `uint64` byte-by-byte; `wsWordEnd` invokes `swarLoad` + 4 `swarEqMask` calls at every token boundary even on compact JSON with zero whitespace.
   - **Candidate row**: `NEON-JSON-UNALIGNED-LOAD64-AND-FAST-WS` — index `s[i..i+7]` directly (or lower a native unaligned 64-bit load) with zero slicing, and add a single-byte fast check `if c > ' '` at the entry of `wsWordEnd`/`cWs`.
   - **Expected gain**: **-15–20% instructions (~275–365 M insns saved)**.
3. **Two-pass `json.Open` full validation before reader walk (`std/json/native.ergo:527,571,652`) — ~22% combined (`vContainer` 14.94% inclusive, `vValue` 11.16% inclusive, `vStr` 7.37% inclusive)**
   - **Cause**: `json.Open` validates the entire 1 MB JSON text in pass 1 (`vContainer`/`vValue`/`vStr`), discarding all token boundaries, then the walk re-lexes every string, number, and structural byte in pass 2. (Bun's `src/parsers/json_index.rs` builds a compact structural tape in pass 1 with SIMD so stage 2 jumps straight to token offsets.)
   - **Candidate row**: `NEON-JSON-SINGLE-PASS-OR-TAPE` — record token/string-end spans (or validate inline via `openChecked` when walking once) so clean JSON is lexed once instead of twice.
   - **Expected gain**: **-20–25% instructions** (and when combined with sites 1–2, targets <300 M insns, matching/beating Go's `json.Unmarshal`).

### 4. TOML — 1,964.2 M insns (13.0× Bun 1.4.4 insns; 16.2× Bun 1.5.0 wall; 1,106,365 allocs; 30,676 page faults; 57.8 ms sys)

1. **`toml.peek(p tomlParser)` by-value struct copy (`std/toml/native.ergo:51`) — 17.71% inclusive (8.72% self + 6.78% `ergo_rc_drop`/`release` + caller `ergo_rc_dup`)**
   - **Cause**: `peek` takes `p tomlParser` **by value** (not `p mut tomlParser`). Every `peek(*p)` copies the entire `tomlParser` struct, duping and dropping RC headers for `p.text`, `p.key`, and `p.nodes` on every single peeked byte!
   - **Candidate row**: `NEON-TOML-BORROWED-PEEK-AND-NEXT` — change `peek` to take `p mut tomlParser` (or index `p.text[p.at]` directly inside tight loops) and track line numbers lazily on `\n`.
   - **Expected gain**: **-22–28% instructions (~450–550 M insns saved)**.
2. **CoW slice/map clones in `toml.table` and `toml.setField` (`std/toml/native.ergo:388,452`) — 68.9% of all 30,676 page faults (~57.8 ms kernel `sys` time) + ~12% RC/alloc churn**
   - **Cause**: `let c2 = p.nodes[child]; p.nodes[child] = tomlNode{..c2, items: c2.items.Append(j)}` holds two live references to `items` (`rc == 2`), causing quadratic copy-on-write reallocations across all 4,450 `[[items]]` tables (~80 MB churn). `setField` has the exact same `rc == 2` pattern on `n.fields.Put(k, child)`.
   - **Candidate row**: `NEON-TOML-UNIQUE-NODE-MUTATION` — swap out the `tomlNode` (or store `items`/`fields` in flat parallel slices / bump-style child lists mutated at `rc == 1`) so `items.Append` and `fields.Put` mutate in place with zero CoW copies.
   - **Expected gain**: **-95% page faults, -55 ms kernel `sys` time (~25% wall speedup)** and **-10–15% instructions**.
3. **Byte-by-byte `toml.quoted` / `toml.atom` / JSON emission (`std/toml/native.ergo:156,485`) — 16.74% inclusive `quoted` (5.67% `ergo_slice_append`), 11.68% total `ergo_slice_append`, 1.11 M allocs**
   - **Cause**: `quoted` allocates a fresh `[]byte{}` per string and appends one byte at a time via `ergo_slice_append`; `scalarAt`/`objectAt`/`arrayAt` allocate empty `Map[string, int]{}` and `[]int{}` on every scalar node!
   - **Candidate row**: `NEON-TOML-RUN-COPY-STRINGS-AND-LEAN-NODES` — slice escape-free string runs directly from `p.text` without a temporary `[]byte`, and avoid allocating empty maps/slices for scalar `tomlNode`s.
   - **Expected gain**: **-25–35% instructions and -70%+ allocations**.

### 5. YAML — 2,100.4 M insns (10.3× Bun 1.4.4 insns; 13.3× Bun 1.5.0 wall; 385,866 allocs)

1. **Per-scalar `[]byte` allocation in `yaml.plain` (`std/yaml/parse.ergo:471,538`) — 13.76% inclusive `scalarNode` (8.08% inclusive `plain`, 3.86% self, plus `ergo_rc_release`/`drop` churn)**
   - **Cause**: Even for single-line plain scalars (the overwhelming majority of YAML keys and values), `plain` allocates `let mut out = []byte{}`, copies `s[segStart:e]` into `out`, and calls `out.Text()` — 2 heap allocations and a `memcpy` per scalar instead of returning `s.Slice(segStart, e)` directly.
   - **Candidate row**: `NEON-YAML-ZERO-COPY-PLAIN-SCALAR` — fast-path single-line plain scalars to return `s.Slice(segStart, e)` without allocating `[]byte`, and fuse `resolvePlain` byte checks onto the slice.
   - **Expected gain**: **-15–20% instructions (~320–420 M insns) and -45%+ allocations**.
2. **6 parallel un-presized slice appends in `yaml.add` + RC churn (`std/yaml/parse.ergo:79`) — 8.57% inclusive `add` (6.38% `ergo_slice_append`; total `ergo_slice_append` 8.42% + RC 15.95%)**
   - **Cause**: Every node calls `ergo_slice_append` 6 separate times (`kind, text, next, at, target, weight`) starting from capacity 0, and stores a ref-counted `string` in `p.text` for every node (even containers and numbers).
   - **Candidate row**: `NEON-YAML-PRESIZED-PACKED-NODES` — pack fixed-width node fields into a single pre-sized struct slice (`cap ≈ src.Len()/8`) and represent unescaped scalar text as `(start, len)` offsets into `p.src`.
   - **Expected gain**: **-15–22% instructions (~315–460 M insns) and -35% allocations**.
3. **Byte-by-byte block scanning & two-phase `codec.Reader` → `json.Value` materialization (`std/yaml/parse.ergo:606`, `std/yaml/reader.ergo:20,71,209`) — ~28% combined (`blockNode` 10.21%, `blockMap` 7.55%, `blockKey` 6.70%, `yaml.node` 8.19%, `yaml.Key` 5.08%, `yaml.Peek` 2.00%, `curEnd` 2.03%)**
   - **Cause**: `blockNode`/`blockMap`/`lineIsKey` re-scan indentation and `byteAt`/`skipInline`/`skipBlank` per token without caching line bounds; then phase 2 walks the flat table through `codec.Reader` methods building a second heap tree (`json.Value`).
   - **Candidate row**: `NEON-YAML-FAST-LINE-SCAN-AND-DIRECT-WALK` — cache current line indent/end on `parser` to eliminate redundant `column()`/`onlySpacesBefore()`/`lineIsKey()` rescans, and expose a direct table-walk API alongside `codec.Decode`.
   - **Expected gain**: **-25–35% instructions (~525–735 M insns)**.

### 6. JSON5 — 1,052.8 M insns (6.9× Bun 1.4.4 insns; 6.5× Bun 1.5.0 wall; 947,335 allocs)

1. **Byte-by-byte `json5Quote` temporary allocation (`std/json/json5.ergo:85`) — 23.81% inclusive (15.41% inside `ergo_slice_append`, 4.24% `memmove`)**
   - **Cause**: Allocates a fresh `[]byte{}` for every key and every string, calls `out = out.Append(c)` one byte at a time, converts to `string`, and then appends that temporary string onto `p.out`.
   - **Candidate row**: `NEON-JSON5-DIRECT-QUOTE-RUNS` — write quoted strings directly into `p.out` using clean-run `AppendString(s.Slice(start, i))` (matching `std/json/native.ergo:appendQuotedBody`), with zero temporary `[]byte` or `string`.
   - **Expected gain**: **-22–28% instructions (~240–300 M insns) and -35% allocations**.
2. **Byte-by-byte `json5Identifier` and `json5String` temporary buffers (`std/json/json5.ergo:249,330`) — 21.6% combined (`ergo_slice_append` 7.83% + 7.54%, plus 3.84% + 2.35% self; total `ergo_slice_append` across JSON5 is 48.80% inclusive!)**
   - **Cause**: Both `json5Identifier` and `json5String` build a fresh `[]byte{}` byte-by-byte via `out = out.Append(c)` even when there are no escapes, and `p.out` itself starts at capacity 0 instead of `MakeSlice[byte](text.Len())`.
   - **Candidate row**: `NEON-JSON5-SLICE-FAST-PATH-AND-PRESIZE` — slice escape-free identifiers and strings directly from `p.src` straight into a pre-sized `p.out` (`MakeSlice[byte](text.Len())`), falling back to unescaping only on `\`.
   - **Expected gain**: **-35–45% instructions (~370–470 M insns) and -60%+ allocations**.
3. **`json5Skip` + `json5SpaceRune` 18-branch check per ASCII byte (`std/json/json5.ergo:157,199`) — 10.26% self (6.80% `json5Skip` + 3.46% `json5SpaceRune`)**
   - **Cause**: Calls `json5SpaceRune(rune(c))` (18 Unicode comparisons) on every byte encountered at token boundaries before checking the common non-whitespace ASCII range `c > ' ' && c != '/'`.
   - **Candidate row**: `NEON-JSON5-FAST-ASCII-SKIP` — short-circuit `if c > ' ' && c < 0x80 && c != '/' { return }` at the top of `json5Skip` and handle ASCII spaces `' ', '\t', '\n', '\r'` inline.
   - **Expected gain**: **-8–10% instructions (~85–105 M insns)**.

### 7. CSV — 439.1 M insns (7.52× Go `encoding/csv` insns; 9.09× Go wall; 819,051 allocs vs Go's 23,537)

1. **Per-row/per-field slice & substring churn in `csv.readRecord` (`std/csv/native.ergo:100-190`) — 43.9% inclusive (15.88% `ergo_slice_append`, 13.24% `ergo_std_append_str`, 9.55% `ergo_str_sub` → `ergo_rc_alloc` + `memcpy`; 819,051 allocs = 34.8× Go)**
   - **Cause**: Allocates 4 fresh slices (`buf`, `ends`, `positions`, `fields`) + 1 string per row, slices `rest = rest.Slice(...)` on every single field (allocating an RC substring header each step), and builds `positions []Position` even though `ReadAll` discards it.
   - **Candidate row**: `NEON-CSV-INDEX-CURSOR-AND-REUSE-ROW-BUFS` — walk `text` with an integer byte index `pos` (zero `rest.Slice` calls!), skip `positions` in `ReadAll`, pre-size `fields` to `per`, and pack all unquoted fields of a row (or the whole file, matching Go's `encoding/csv` single-backing-buffer strategy) cleanly.
   - **Expected gain**: **-40–50% instructions (~180–220 M insns) and -90%+ allocations (819k → ~25–50k)**.
2. **Two out-of-line `strings.IndexByte` calls per short field (`std/strings`: `indexByteFrom` 24.73% inclusive, `load64` 8.65% self, `indexByteFrom` 6.39% self, `indexByteTail` 4.18%)**
   - **Cause**: `readRecord` calls `strings.IndexByte(rest, delim)` and then `strings.IndexByte(field, '"')` on every 5–15 byte unquoted field, paying SWAR setup + `load64` overhead twice per field.
   - **Candidate row**: `NEON-CSV-SINGLE-SCAN-FIELD-LOOP` — scan unquoted fields in one tight byte loop checking `c == delim || c == '"' || c == '\n' || c == '\r'` directly on `text[pos]`.
   - **Expected gain**: **-20–25% instructions (~90–110 M insns)**.
3. **`csv.readLine` unconditional string allocation (`std/csv/native.ergo:22-41`) — 12.10% self**
   - **Cause**: Scans byte-by-byte for `\n`, slices `text.Slice(at, end)`, and allocates a brand-new string `line + "\n"` on every single one of the 11,751 lines even when no `\r` was stripped.
   - **Candidate row**: `NEON-CSV-ZERO-COPY-LINE-SCAN` — eliminate `readLine`'s `line + "\n"` copy by operating directly on `(text, pos)` byte offsets (folded naturally into `NEON-CSV-INDEX-CURSOR-AND-REUSE-ROW-BUFS`).
   - **Expected gain**: **-10–12% instructions (~45–55 M insns)**; combined with sites 1–2, targets <100 M insns (within ~1.5× of Go's 58.4 M insns).

---

## Environment, Versions, and Commands

- **Ergo**: commit base `f87be72d51`, built with Stage-0 `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo`, self-hosted native compiler `(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)`, native benchmark binary `(cd benchmarks/datafile && ../../bin/ergo-self build -o /tmp/datafile-native ./cmd/datafile)` (ELF64 statically linked, unstripped).
- **Go**: `go version go1.27.4 linux/amd64`, control binary `CGO_ENABLED=0 go build -C benchmarks/rivals/go -trimpath -buildvcs=false -o /tmp/datafile-go ./datafile/control`.
- **Bun**: `1.5.0` installed in the lane VM only (`$HOME/bun-1.5.0/bun`); `1.4.4` pre-installed on hel and in the VM.
- **Lane VM (wall time & native allocs)**: `Linux 6.18.60-instabox x86_64`, AMD EPYC (16 vCPU, 8 NUMA0), 16 GB RAM, no hardware PMU counters (`perf` absent).
- **hel (hardware `instructions:u` & `perf record`)**: `Linux 7.0.0-44-generic x86_64`, AMD Ryzen 9 7950X3D 16-Core Processor, `/usr/bin/perf`, run single-threaded (`GOMAXPROCS=1`) on VM-built binaries pulled via `instabox pull`.

### Reproducing

```sh
# 1. Build Ergo native binary and Go control in the lane VM:
(cd benchmarks/datafile && ../../bin/ergo-self build -o /tmp/datafile-native ./cmd/datafile)
CGO_ENABLED=0 go build -C benchmarks/rivals/go -trimpath -buildvcs=false -o /tmp/datafile-go ./datafile/control

# 2. Generate exact deterministic ~1 MB inputs (+ 2,000-name .env):
/tmp/datafile-native gen /tmp/df-inputs

# 3. Native heap allocation counts (ergo_alloc_stats().allocs):
/tmp/datafile-native allocs
/tmp/datafile-native allocs markdown-html

# 4. Wall time in the lane VM (Ergo native, Bun 1.5.0, Go):
/tmp/datafile-native bench-file json /tmp/df-inputs/input.json 5
"$HOME/bun-1.5.0/bun" benchmarks/datafile/testdata/bun/bench.mjs json /tmp/df-inputs/input.json 20 2
GOMAXPROCS=1 /tmp/datafile-go bench-file json /tmp/df-inputs/input.json 10

# 5. Hardware instruction counts (slope N2 - N1) and profiles on a host with perf:
GOMAXPROCS=1 perf stat -x, -e instructions:u -- /tmp/datafile-native bench-file json /tmp/df-inputs/input.json 2
GOMAXPROCS=1 perf stat -x, -e instructions:u -- /tmp/datafile-native bench-file json /tmp/df-inputs/input.json 12
GOMAXPROCS=1 perf record -e instructions:u -c 500000 -g --call-graph dwarf,16384 -- /tmp/datafile-native bench-file json /tmp/df-inputs/input.json 8
perf report --stdio --no-children --percent-limit 1.0
```
