# Baseline of five Ergo ports

Apple M4 Pro, 12 cores, 48 GiB, macOS 27.0.1, darwin/arm64, Ergo 5b4af7e2ab, Dec 24 2026. All medians. Every row is made by `bench/run.sh`.

- **Distance to the floor**: the multiple in brackets is over the empty Ergo program on the native route, the route the ports are to reach. The empty C program is below that by 1.6x in instructions.
- **Units**: M is 10^6, MB is 10^6 bytes. Instructions and peak are the process's own (proc_pid_rusage, the same counters as /usr/bin/time -l). A program's children are in no column.
- **Stable**: (p90 − p10) / median of the instructions, at most 1%.
- **Load**: the machine was busy (load 14 to 34), so wall time is noisy: gate on instructions and allocations.
- **Go heap**: Go bytes leave out the 16.8 MB that Ergo's Go runtime takes once at start. The native allocator reports a count and its peak, not a byte total, and its peak is 0 under one page run (small programs).

## The floor

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| empty | c | 200 | 2.05 (0.9x) | 1.21 (0.8x) | 8.17 (0.6x) | no, 2.2% | 4.24 (0.8x) | 1.28 (1.0x) | 187 (0.9x) | not measured | not measured | 141 (0.9x) | 2 | 0 | 20 | yes |
| empty | go-lang | 200 | 2.61 (1.1x) | 1.83 (1.2x) | 14.0 (1.1x) | no, 2.6% | 6.48 (1.2x) | 2.74 (2.1x) | 335 (1.7x) | not measured | not measured | 320 (2.0x) | 2 | 4 | 20 | yes |
| empty | go | 200 | 2.65 (1.1x) | 1.99 (1.3x) | 16.7 (1.3x) | no, 2.7% | 7.21 (1.3x) | 3.16 (2.4x) | 384 (1.9x) | not measured | not measured | 357 (2.2x) | 3 | 4 | 20 | yes |
| empty | native | 200 | 2.32 (1.0x) | 1.49 (1.0x) | 12.9 (1.0x) | no, 1.6% | 5.35 (1.0x) | 1.33 (1.0x) | 199 (1.0x) | 0.00 | 0.00 MB peak live | 164 (1.0x) | 2 | 0 | 20 | yes |
| print | go | 200 | 3.18 (1.4x) | 2.25 (1.5x) | 16.8 (1.3x) | no, 2.4% | 7.91 (1.5x) | 3.15 (2.4x) | 383 (1.9x) | not measured | not measured | 379 (2.3x) | 3 | 4 | 20 | yes |
| print | native | 200 | 2.40 (1.0x) | 1.53 (1.0x) | 12.9 (1.0x) | no, 1.5% | 5.40 (1.0x) | 1.33 (1.0x) | 199 (1.0x) | not measured | not measured | 167 (1.0x) | 2 | 0 | 20 | yes |
| jsonparse | go | 200 | 3.18 (1.4x) | 2.21 (1.5x) | 16.9 (1.3x) | no, 3.0% | 7.71 (1.4x) | 3.18 (2.4x) | 393 (2.0x) | not measured | not measured | 354 (2.2x) | 3 | 4 | 20 | yes |
| jsonparse | native | 200 | 2.26 (1.0x) | 1.49 (1.0x) | 13.2 (1.0x) | no, 1.5% | 5.34 (1.0x) | 1.44 (1.1x) | 219 (1.1x) | not measured | not measured | 170 (1.0x) | 2 | 0 | 20 | yes |
| httpunused | go | 200 | 6.92 (3.0x) | 4.85 (3.3x) | 36.2 (2.8x) | no, 1.9% | 17.0 (3.2x) | 4.54 (3.4x) | 805 (4.0x) | not measured | not measured | 466 (2.8x) | 10 | 4 | 20 | yes |
| httpunused | native | 200 | 2.13 (0.9x) | 1.44 (1.0x) | 13.8 (1.1x) | no, 1.1% | 5.34 (1.0x) | 1.51 (1.1x) | 226 (1.1x) | not measured | not measured | 171 (1.0x) | 2 | 0 | 19 | yes |
| sqliteunused | go | 200 | 3.27 (1.4x) | 2.55 (1.7x) | 22.1 (1.7x) | no, 2.1% | 9.25 (1.7x) | 4.11 (3.1x) | 526 (2.6x) | not measured | not measured | 441 (2.7x) | 3 | 4 | 19 | the Go driver only; the C library: no, blocked by the C link on darwin (emit hosted) |
| readfile | go | 200 | 2.73 (1.2x) | 2.04 (1.4x) | 17.1 (1.3x) | no, 2.6% | 7.46 (1.4x) | 3.22 (2.4x) | 391 (2.0x) | not measured | not measured | 388 (2.4x) | 4 | 4 | 19 | yes |
| readfile | native | 200 | 2.22 (1.0x) | 1.47 (1.0x) | 13.2 (1.0x) | no, 1.6% | 5.44 (1.0x) | 1.38 (1.0x) | 206 (1.0x) | not measured | not measured | 175 (1.1x) | 3 | 0 | 19 | yes |

## ytt

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| --help | go | 20 | 12.1 (5.2x) | 5.85 (3.9x) | 39.1 (3.0x) | no, 1.2% | 19.2 (3.6x) | 4.75 (3.6x) | 878 (4.4x) | 615 | 0.28 MB in all | 468 (2.9x) | 10 | 4 | 19 | no: blocked by `import go` (SIGPIPE) and tasks.Race with a failure row; yes without those two |
| --help | ts | 20 | 45.2 (19.5x) | 44.1 (29.5x) | 374 (29.0x) | yes, 0.9% | 150 (28.1x) | 17.2 (12.9x) | 1,990 (10.0x) | not measured | not measured | 464 (2.8x) | 3 | 3 | 19 | no: blocked by `import go` (SIGPIPE) and tasks.Race with a failure row; yes without those two |
| one short video as text | go | 20 | 14.1 (6.1x) | 8.27 (5.5x) | 49.5 (3.8x) | no, 4.9% | 26.0 (4.9x) | 5.84 (4.4x) | 1,038 (5.2x) | 2,630 | 0.67 MB in all | 748 (4.6x) | 12 | 4 | 20 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| one short video as text | ts | 20 | 50.3 (21.7x) | 48.5 (32.5x) | 392 (30.4x) | yes, 0.7% | 166 (31.1x) | 18.6 (14.0x) | 2,261 (11.4x) | not measured | not measured | 641 (3.9x) | 3 | 7 | 20 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| 20,000 cues as text | go | 20 | 30.1 (13.0x) | 17.3 (11.6x) | 201 (15.6x) | yes, 0.9% | 59.7 (11.2x) | 19.3 (14.6x) | 1,861 (9.4x) | 28,823 | 14.1 MB in all | 1,034 (6.3x) | 12 | 4 | 20 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| 20,000 cues as text | ts | 20 | 90.0 (38.9x) | 87.9 (58.9x) | 735 (57.1x) | no, 4.3% | 291 (54.3x) | 47.3 (35.6x) | 4,197 (21.1x) | not measured | not measured | 1,242 (7.6x) | 3 | 13 | 20 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| 20,000 cues as JSON | go | 20 | 31.7 (13.7x) | 20.2 (13.5x) | 256 (19.9x) | yes, 0.7% | 71.2 (13.3x) | 29.0 (21.8x) | 2,448 (12.3x) | 68,828 | 23.6 MB in all | 1,095 (6.7x) | 12 | 4 | 19 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| 20,000 cues as JSON | ts | 20 | 93.6 (40.4x) | 112 (75.1x) | 984 (76.4x) | no, 7.4% | 372 (69.6x) | 67.9 (51.1x) | 5,478 (27.5x) | not measured | not measured | 1,111 (6.8x) | 3 | 15 | 19 | no: blocked by no TLS in native http, by `import go` (SIGPIPE) and by tasks.Race with a failure row (web server) |
| --help | native | 20 | 4.59 (2.0x) | 2.10 (1.4x) | 16.8 (1.3x) | no, 10.3% | 7.44 (1.4x) | 1.84 (1.4x) | 286 (1.4x) | 46.0 | 0.00 MB peak live | 197 (1.2x) | 2 | 0 | 34 | no: blocked by `import go` (SIGPIPE) and tasks.Race with a failure row; yes without those two |
| work only: 20,000 cues to text | go | 20 | 12.8 (5.5x) | 11.4 (7.6x) | 164 (12.8x) | yes, 0.6% | 41.5 (7.8x) | 15.0 (11.3x) | 1,114 (5.6x) | not measured | not measured | 605 (3.7x) | 4 | 4 | 28 | yes (driver) |
| work only: 20,000 cues to text | native | 20 | 3,495 (1,509x) | 2,411 (1,615x) | 29,341 (2,280x) | yes, 0.2% | 8,185 (1,531x) | 16.8 (12.6x) | 1,160 (5.8x) | 555,118 | 3.91 MB peak live | 243 (1.5x) | 3 | 0 | 28 | yes (driver) |
| work only: 20,000 cues to JSON | go | 20 | 20.9 (9.0x) | 16.7 (11.2x) | 217 (16.9x) | yes, 0.7% | 55.8 (10.4x) | 24.6 (18.6x) | 1,706 (8.6x) | not measured | not measured | 646 (3.9x) | 4 | 4 | 23 | yes (driver) |
| work only: 20,000 cues to JSON | native | 20 | 3,951 (1,706x) | 2,449 (1,640x) | 29,877 (2,321x) | yes, 0.3% | 8,297 (1,552x) | 23.2 (17.5x) | 1,559 (7.8x) | 679,565 | 6.80 MB peak live | 252 (1.5x) | 3 | 0 | 23 | yes (driver) |

## linear

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| --version | go | 20 | 8.07 (3.5x) | 5.55 (3.7x) | 40.3 (3.1x) | no, 1.7% | 18.5 (3.5x) | 4.87 (3.7x) | 894 (4.5x) | not measured | not measured | 504 (3.1x) | 14 | 4 | 19 | yes |
| --version | native | 20 | 2.87 (1.2x) | 2.05 (1.4x) | 18.3 (1.4x) | no, 1.1% | 7.10 (1.3x) | 2.03 (1.5x) | 325 (1.6x) | 209 | 0.00 MB peak live | 185 (1.1x) | 6 | 0 | 19 | yes |
| --version | ts | 20 | 59.2 (25.6x) | 58.5 (39.2x) | 570 (44.3x) | yes, 0.7% | 207 (38.7x) | 26.3 (19.8x) | 2,680 (13.5x) | not measured | not measured | 487 (3.0x) | 3 | 5 | 19 | yes |
| --help | go | 20 | 7.01 (3.0x) | 5.02 (3.4x) | 40.2 (3.1x) | no, 1.4% | 17.7 (3.3x) | 4.89 (3.7x) | 896 (4.5x) | not measured | not measured | 519 (3.2x) | 14 | 5 | 19 | yes |
| --help | native | 20 | 2.42 (1.0x) | 1.72 (1.2x) | 18.4 (1.4x) | yes, 0.5% | 6.23 (1.2x) | 2.05 (1.5x) | 328 (1.6x) | 304 | 0.00 MB peak live | 186 (1.1x) | 6 | 0 | 18 | yes |
| --help | ts | 20 | 59.4 (25.6x) | 61.3 (41.1x) | 580 (45.0x) | yes, 0.6% | 210 (39.3x) | 26.9 (20.3x) | 2,734 (13.7x) | not measured | not measured | 549 (3.3x) | 3 | 4 | 18 | yes |
| issue list --json | go | 20 | 9.06 (3.9x) | 5.89 (3.9x) | 41.4 (3.2x) | no, 1.7% | 20.0 (3.7x) | 5.21 (3.9x) | 994 (5.0x) | 1,102 | 0.43 MB in all | 586 (3.6x) | 15 | 4 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue list --json | native | 20 | 4.54 (2.0x) | 2.58 (1.7x) | 19.5 (1.5x) | yes, 0.9% | 9.02 (1.7x) | 2.18 (1.6x) | 402 (2.0x) | 1,395 | 0.14 MB peak live | 205 (1.3x) | 7 | 0 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue list --json | ts | 20 | 63.8 (27.5x) | 64.7 (43.4x) | 598 (46.5x) | yes, 0.5% | 229 (42.7x) | 27.2 (20.5x) | 2,846 (14.3x) | not measured | not measured | 725 (4.4x) | 3 | 8 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue view ENG-123, all details | go | 20 | 10.3 (4.5x) | 6.80 (4.6x) | 44.7 (3.5x) | no, 2.3% | 23.7 (4.4x) | 5.93 (4.5x) | 1,053 (5.3x) | 1,936 | 0.71 MB in all | 749 (4.6x) | 20 | 4 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue view ENG-123, all details | native | 20 | 6.26 (2.7x) | 3.46 (2.3x) | 25.8 (2.0x) | yes, 0.9% | 12.3 (2.3x) | 2.25 (1.7x) | 420 (2.1x) | 5,039 | 0.15 MB peak live | 283 (1.7x) | 12 | 0 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue view ENG-123, all details | ts | 20 | 66.0 (28.5x) | 67.4 (45.2x) | 616 (47.8x) | yes, 0.6% | 240 (44.8x) | 27.5 (20.7x) | 2,907 (14.6x) | not measured | not measured | 778 (4.7x) | 3 | 9 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue list of 250 --json | go | 20 | 22.4 (9.7x) | 7.58 (5.1x) | 50.8 (3.9x) | no, 4.8% | 25.8 (4.8x) | 7.05 (5.3x) | 1,106 (5.6x) | 4,422 | 1.90 MB in all | 601 (3.7x) | 15 | 4 | 14 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue list of 250 --json | native | 20 | 31.6 (13.7x) | 26.5 (17.7x) | 255 (19.8x) | yes, 0.5% | 86.3 (16.1x) | 3.80 (2.9x) | 504 (2.5x) | 59,941 | 0.39 MB peak live | 270 (1.6x) | 7 | 0 | 14 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| issue list of 250 --json | ts | 20 | 176 (76.0x) | 142 (94.9x) | 847 (65.8x) | no, 1.2% | 446 (83.3x) | 35.7 (26.9x) | 3,627 (18.2x) | not measured | not measured | 3,719 (22.7x) | 3 | 14 | 14 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| api graphql, 60,000 rows (5 MB) | go | 20 | 25.6 (11.0x) | 27.4 (18.4x) | 370 (28.7x) | no, 1.5% | 95.1 (17.8x) | 45.1 (33.9x) | 3,420 (17.2x) | 123,107 | 39.7 MB in all | 2,542 (15.5x) | 15 | 4 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| api graphql, 60,000 rows (5 MB) | native | 20 | 111 (48.0x) | 106 (71.3x) | 2,183 (170x) | yes, 0.1% | 383 (71.7x) | 14.2 (10.7x) | 1,127 (5.7x) | 483,947 | 7.66 MB peak live | 639 (3.9x) | 7 | 0 | 18 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |
| api graphql, 60,000 rows (5 MB) | ts | 20 | 68.7 (29.7x) | 74.7 (50.0x) | 740 (57.5x) | yes, 0.8% | 266 (49.8x) | 52.0 (39.1x) | 4,448 (22.4x) | not measured | not measured | 1,311 (8.0x) | 3 | 13 | 17 | yes against the fake on http://127.0.0.1; the real API: no, blocked by no TLS |

## okra

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| --help | go | 20 | 6.88 (3.0x) | 5.01 (3.4x) | 42.2 (3.3x) | no, 4.2% | 18.0 (3.4x) | 5.15 (3.9x) | 922 (4.6x) | 801 | 0.31 MB in all | 477 (2.9x) | 10 | 4 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| --help | ts | 20 | 56.3 (24.3x) | 65.3 (43.8x) | 566 (44.0x) | yes, 0.7% | 231 (43.2x) | 25.6 (19.3x) | 2,636 (13.2x) | not measured | not measured | 640 (3.9x) | 7 | 6 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo list, 2,000 packages | go | 20 | 48.1 (20.8x) | 53.7 (36.0x) | 489 (38.0x) | no, 13.5% | 184 (34.4x) | 57.5 (43.3x) | 4,170 (21.0x) | 117,588 | 596 MB in all, 22.1 MB marked | 3,720 (22.7x) | 11 | 7 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo list, 2,000 packages | ts | 20 | 77.9 (33.6x) | 111 (74.1x) | 908 (70.6x) | no, 1.3% | 381 (71.3x) | 41.6 (31.3x) | 3,874 (19.5x) | not measured | not measured | 2,864 (17.5x) | 7 | 14 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo list --json, 2,000 packages | go | 20 | 59.8 (25.8x) | 60.7 (40.7x) | 521 (40.5x) | no, 24.9% | 197 (36.9x) | 57.3 (43.2x) | 4,154 (20.9x) | 141,595 | 599 MB in all, 25.1 MB marked | 3,579 (21.8x) | 11 | 6 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo list --json, 2,000 packages | ts | 20 | 85.2 (36.8x) | 111 (74.4x) | 805 (62.6x) | no, 2.8% | 360 (67.4x) | 35.3 (26.6x) | 3,484 (17.5x) | not measured | not measured | 966 (5.9x) | 7 | 14 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| skills add, 50 skills of 1 file | go | 20 | 54.6 (23.6x) | 99.6 (66.7x) | 571 (44.4x) | no, 1.9% | 335 (62.6x) | 10.7 (8.1x) | 1,338 (6.7x) | 20,003 | 3.58 MB in all | 6,992 (42.6x) | 488 | 10 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| skills add, 50 skills of 1 file | ts | 20 | 142 (61.5x) | 224 (150x) | 1,233 (95.8x) | no, 1.5% | 718 (134x) | 43.1 (32.5x) | 4,008 (20.1x) | not measured | not measured | 4,673 (28.5x) | 7 | 18 | 17 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| skills add, 50 skills of 10 files | go | 20 | 123 (53.0x) | 313 (209x) | 1,641 (127x) | no, 1.1% | 1,049 (196x) | 17.6 (13.3x) | 1,760 (8.8x) | 46,667 | 9.96 MB in all | 17,189 (105x) | 1738 | 11 | 18 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| skills add, 50 skills of 10 files | ts | 20 | 256 (111x) | 498 (333x) | 2,434 (189x) | no, 1.4% | 1,551 (290x) | 47.1 (35.5x) | 4,324 (21.7x) | not measured | not measured | 17,478 (107x) | 7 | 18 | 18 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo clean --days 30, 300 of 600 | go | 20 | 167 (72.2x) | 152 (102x) | 1,706 (133x) | yes, 0.4% | 521 (97.5x) | 13.7 (10.3x) | 1,482 (7.4x) | 84,657 | 8.34 MB in all | 13,188 (80.4x) | 647 | 5 | 18 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |
| repo clean --days 30, 300 of 600 | ts | 20 | 561 (242x) | 618 (414x) | 4,683 (364x) | no, 3.1% | 2,021 (378x) | 75.7 (57.0x) | 6,656 (33.4x) | not measured | not measured | 18,228 (111x) | 7 | 14 | 18 | no: blocked by tasks.Race with a failure row, 19 exec PTY and pipe externs, fs.ClosedShm |

## manna

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| --help | go | 20 | 4.40 (1.9x) | 3.45 (2.3x) | 29.0 (2.3x) | no, 1.6% | 12.0 (2.3x) | 4.76 (3.6x) | 642 (3.2x) | 847 | 0.31 MB in all | 492 (3.0x) | 3 | 5 | 19 | no: blocked by `import go` (os/signal, unicode/norm) |
| --help | ts | 20 | 126 (54.2x) | 179 (120x) | 1,641 (127x) | no, 6.3% | 610 (114x) | 90.4 (68.1x) | 7,016 (35.3x) | not measured | not measured | 1,092 (6.7x) | 7 | 12 | 19 | no: blocked by `import go` (os/signal, unicode/norm) |
| verse john 3:16 | go | 20 | 5.42 (2.3x) | 4.56 (3.1x) | 35.2 (2.7x) | no, 2.0% | 15.2 (2.8x) | 5.26 (4.0x) | 810 (4.1x) | 1,379 | 0.47 MB in all | 506 (3.1x) | 5 | 5 | 18 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| verse john 3:16 | ts | 20 | 116 (50.3x) | 175 (118x) | 1,704 (132x) | no, 2.8% | 623 (116x) | 93.7 (70.6x) | 7,382 (37.1x) | not measured | not measured | 1,274 (7.8x) | 7 | 14 | 18 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| verse kingdom of heaven --limit 100 | go | 20 | 5.22 (2.3x) | 4.70 (3.1x) | 42.3 (3.3x) | no, 3.2% | 16.8 (3.1x) | 6.01 (4.5x) | 928 (4.7x) | 1,508 | 0.46 MB in all | 644 (3.9x) | 5 | 5 | 17 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| verse kingdom of heaven --limit 100 | ts | 20 | 115 (49.7x) | 175 (117x) | 1,722 (134x) | no, 3.9% | 627 (117x) | 91.6 (69.0x) | 7,253 (36.4x) | not measured | not measured | 1,248 (7.6x) | 7 | 14 | 17 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| concordance H157 --json | go | 20 | 6.13 (2.6x) | 5.55 (3.7x) | 51.9 (4.0x) | no, 3.2% | 20.1 (3.8x) | 10.3 (7.8x) | 1,124 (5.6x) | 3,717 | 1.56 MB in all | 1,062 (6.5x) | 5 | 5 | 17 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| concordance H157 --json | ts | 20 | 120 (51.7x) | 180 (121x) | 1,700 (132x) | no, 3.2% | 631 (118x) | 92.3 (69.6x) | 7,370 (37.0x) | not measured | not measured | 1,727 (10.5x) | 7 | 14 | 17 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| notes list --json | go | 20 | 12.5 (5.4x) | 4.55 (3.0x) | 35.6 (2.8x) | no, 4.0% | 16.7 (3.1x) | 5.39 (4.1x) | 1,724 (8.7x) | 1,107 | 0.40 MB in all | 713 (4.3x) | 4 | 8 | 16 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| notes list --json | ts | 20 | 128 (55.3x) | 193 (130x) | 1,827 (142x) | no, 5.2% | 656 (123x) | 93.1 (70.1x) | 8,377 (42.1x) | not measured | not measured | 1,577 (9.6x) | 8 | 14 | 16 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| ties Daniel 8:14 | go | 20 | 29.5 (12.7x) | 35.6 (23.9x) | 385 (29.9x) | no, 4.3% | 127 (23.8x) | 60.4 (45.5x) | 4,258 (21.4x) | 155,733 | 48.0 MB in all, 23.5 MB marked | 6,447 (39.3x) | 8 | 7 | 16 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| ties Daniel 8:14 | ts | 20 | 161 (69.6x) | 274 (183x) | 2,506 (195x) | no, 2.1% | 914 (171x) | 110 (83.0x) | 9,452 (47.5x) | not measured | not measured | 3,159 (19.3x) | 7 | 14 | 16 | no: blocked by `import go` (os/signal, unicode/norm) and by SQLite |
| find faith without works is dead | go | 10 | 607 (262x) | 690 (462x) | 7,134 (554x) | no, 5.6% | 2,326 (435x) | 588 (443x) | 66,924 (336x) | 1,689,714 | 322 MB in all, 89.1 MB marked | 21,247 (130x) | 346 | 13 | 16 | no: blocked by `import go` (os/signal, unicode/norm, onnxruntime) and by SQLite |
| find faith without works is dead | ts | 10 | 2,589 (1,118x) | 1,902 (1,274x) | 13,999 (1,088x) | no, 11.8% | 6,186 (1,157x) | 1,385 (1,043x) | 141,597 (712x) | not measured | not measured | 151,852 (926x) | 340 | 20 | 17 | no: blocked by `import go` (os/signal, unicode/norm, onnxruntime) and by SQLite |

## reclaim

| command | route | runs | wall ms | user+sys ms | instructions M | stable to 1% | cycles M | peak MB | page faults | allocations | heap | system calls | opens | threads started | load | native route here |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| usage (no arguments, exit 2) | go | 20 | 12.3 (5.3x) | 6.39 (4.3x) | 38.7 (3.0x) | no, 1.5% | 19.4 (3.6x) | 4.79 (3.6x) | 851 (4.3x) | 552 | 0.27 MB in all | 448 (2.7x) | 10 | 4 | 17 | yes |
| usage (no arguments, exit 2) | native | 20 | 5.27 (2.3x) | 2.51 (1.7x) | 16.0 (1.2x) | no, 1.5% | 7.44 (1.4x) | 1.74 (1.3x) | 251 (1.3x) | 23.0 | 0.00 MB peak live | 170 (1.0x) | 2 | 0 | 17 | yes |
| survey of an empty home | go | 20 | 17.6 (7.6x) | 8.00 (5.4x) | 44.1 (3.4x) | no, 3.6% | 23.2 (4.3x) | 4.96 (3.7x) | 883 (4.4x) | 1,156 | 0.41 MB in all | 632 (3.9x) | 15 | 4 | 17 | yes |
| survey of an empty home | native | 20 | 10.4 (4.5x) | 3.98 (2.7x) | 22.8 (1.8x) | no, 3.2% | 11.7 (2.2x) | 1.98 (1.5x) | 321 (1.6x) | 586 | 0.04 MB peak live | 307 (1.9x) | 9 | 0 | 17 | yes |
| survey of 200,400 files | go | 10 | 760 (328x) | 691 (463x) | 5,595 (435x) | no, 2.0% | 2,338 (437x) | 56.3 (42.4x) | 4,039 (20.3x) | 581,761 | 197 MB in all, 17.6 MB marked | 15,355 (93.6x) | 2117 | 6 | 17 | yes |
| survey of 200,400 files | native | 10 | 1,152 (497x) | 1,125 (754x) | 15,268 (1,186x) | yes, 0.3% | 4,259 (797x) | 5.33 (4.0x) | 527 (2.6x) | 1,411,420 | 0.44 MB peak live | 352,979 (2,152x) | 6459 | 0 | 18 | yes |
| survey of 200,400 files | ts | 10 | 1,469 (634x) | 132 (88.4x) | 598 (46.4x) | no, 2.2% | 460 (86.0x) | 17.1 (12.9x) | 56,452 (284x) | not measured | not measured | 384 (2.3x) | 8 | 2 | 21 | yes |
| survey --json of 200,400 files | go | 10 | 736 (318x) | 605 (405x) | 4,680 (364x) | no, 1.3% | 2,040 (382x) | 56.8 (42.8x) | 4,072 (20.5x) | 578,889 | 197 MB in all, 18.9 MB marked | 15,460 (94.3x) | 2117 | 6 | 14 | yes |
| survey --json of 200,400 files | native | 10 | 1,669 (720x) | 1,419 (951x) | 15,502 (1,204x) | yes, 0.2% | 4,639 (868x) | 5.52 (4.2x) | 533 (2.7x) | 1,425,119 | 0.44 MB peak live | 352,971 (2,152x) | 6459 | 0 | 15 | yes |
| apply --plan ID --yes --dry-run | go | 10 | 88.9 (38.4x) | 5.31 (3.6x) | 46.3 (3.6x) | no, 4.2% | 20.8 (3.9x) | 5.69 (4.3x) | 926 (4.7x) | 4,203 | 0.98 MB in all | 575 (3.5x) | 13 | 5 | 15 | yes |
| apply --plan ID --yes --dry-run | native | 10 | 7.92 (3.4x) | 6.74 (4.5x) | 106 (8.2x) | yes, 0.6% | 25.9 (4.8x) | 2.59 (2.0x) | 374 (1.9x) | 52,619 | 0.00 MB peak live | 200 (1.2x) | 5 | 0 | 15 | yes |

## Binary size

Bytes in the file. The multiple is over the native empty program, 170,258 bytes.

| binary | bytes | __TEXT | __DATA_CONST | __DATA (in memory) | __LINKEDIT | biggest packages, KB |
|---|---|---|---|---|---|---|
| floor-c | 16,840 (0.1x) | 16,384 | 0.00 | 0.00 | 16,384 | not read |
| floor-go | 1,178,738 (6.9x) | 1,015,808 | 82,568 | 202,000 | 31,858 | not read |
| floor-ergo-empty | 1,642,674 (9.6x) | 1,376,256 | 158,448 | 222,672 | 53,426 | not read |
| floor-native-empty | 170,258 (1.0x) | 147,456 | 0.00 | 11,920 | 6,418 | (C runtime) 153, (literals) 0, main 0, defect 0, floor/cmd/empty 0 |
| floor-ergo-httpunused | 6,448,930 (37.9x) | 5,160,960 | 720,992 | 34,119,920 | 206,626 | not read |
| floor-native-httpunused | 960,162 (5.6x) | 868,352 | 0.00 | 52,320 | 42,658 | (C runtime) 171, http 136, url 133, net 127, strings 125, (literals) 83, strconv 57, os 27 |
| ytt | 7,607,426 (44.7x) | 6,111,232 | 855,576 | 34,178,520 | 251,010 | runtime 2911, _type:* 782, go:func 477, main 326, crypto/tls 220, net/http/internal/http2 188, net/http 182, go:string 176 |
| linear | 8,991,186 (52.8x) | 7,356,416 | 944,312 | 34,201,104 | 274,898 | runtime 3225, _type:* 865, go:func 539, ergo.local/program/pkg/linearport/graphqlhttp 326, ergo.local/program/pkg/linearport/cli 265, crypto/tls 220, ergo.local/program/shared 197, net/http/internal/http2 188 |
| linear-native | 4,755,058 (27.9x) | 4,177,920 | 0.00 | 501,616 | 282,226 | (literals) 731, codec 400, (C runtime) 382, linearport/cli 355, strconv 235, http 232, json 226, linearport/exchange 169 |
| okra | 10,443,250 (61.3x) | 8,454,144 | 1,146,592 | 34,302,104 | 334,322 | runtime 3942, _type:* 1046, go:func 610, go:string 606, ergo.local/program/shared 473, crypto/tls 220, ergo.local/program/pkg/okraport/cli 206, net/http/internal/http2 188 |
| manna | 10,912,290 (64.1x) | 9,322,496 | 679,792 | 34,444,200 | 295,458 | runtime 4049, main 1850, modernc.org/sqlite/lib 1766, go:func 679, _type:* 588, go:string 431, github.com/cevr/ergo/runtime/v1 121, golang.org/x/text/unicode/norm 86 |
| reclaim | 7,652,178 (44.9x) | 6,127,616 | 903,688 | 34,148,024 | 246,610 | runtime 2816, _type:* 824, go:func 453, ergo.local/program/shared 334, ergo.local/program/pkg/github_com/cevr/reclaim/reclaim 270, crypto/tls 217, go:string 150, crypto/internal/fips140/nistec 134 |
| reclaim-native | 2,833,282 (16.6x) | 2,506,752 | 0.00 | 370,160 | 162,690 | (literals) 425, github.com/cevr/reclaim/reclaim 384, (C runtime) 382, strconv 233, codec 198, os/host 196, json 174, github.com/cevr/reclaim/cmd/reclaim 134 |
| ytt-ts | 89,803,874 (527.5x) | 86,228,992 | 1,884,160 | 1,884,160 | 921,600 | not read |
| linear-ts | 91,752,290 (538.9x) | 86,228,992 | 1,884,160 | 1,884,160 | 937,984 | not read |
| okra-ts | 90,530,402 (531.7x) | 86,228,992 | 1,884,160 | 1,884,160 | 929,792 | not read |
| manna-ts | 94,460,258 (554.8x) | 86,228,992 | 1,884,160 | 1,884,160 | 958,464 | not read |

## The cells furthest from the floor

1. ytt work only: 20,000 cues to JSON (native): instructions M 29,877, 2,321x
2. ytt work only: 20,000 cues to text (native): instructions M 29,341, 2,280x
3. reclaim survey of 200,400 files (native): system calls 352,979, 2,152x
4. reclaim survey --json of 200,400 files (native): system calls 352,971, 2,152x
5. ytt work only: 20,000 cues to JSON (native): wall ms 3,951, 1,706x
6. ytt work only: 20,000 cues to JSON (native): CPU ms 2,449, 1,640x
7. ytt work only: 20,000 cues to text (native): CPU ms 2,411, 1,615x
8. ytt work only: 20,000 cues to JSON (native): cycles M 8,297, 1,552x
9. ytt work only: 20,000 cues to text (native): cycles M 8,185, 1,531x
10. ytt work only: 20,000 cues to text (native): wall ms 3,495, 1,509x
11. manna find faith without works is dead (ts): CPU ms 1,902, 1,274x
12. reclaim survey --json of 200,400 files (native): instructions M 15,502, 1,204x
13. reclaim survey of 200,400 files (native): instructions M 15,268, 1,186x
14. manna find faith without works is dead (ts): cycles M 6,186, 1,157x
15. manna find faith without works is dead (ts): wall ms 2,589, 1,118x

## Read with care

- ytt's native rows come from a scratch copy without its SIGPIPE file and with a plain wait in place of tasks.Race. "work only" is a driver (bench/drivers/ytt-work) that parses and renders the recorded cues with no network.
- linear's network commands use its parity build, which accepts the fake's address.
- manna's original is a copy of the built packages/cli/bin/manna, not a fresh build.
- reclaim's comparison is the skill's survey.ts, which starts other programs. Their work is not in its row, so its instructions cannot be compared.
- Opens and system calls of the TypeScript programs are likely too low: Bun makes some calls that the counter does not see.
- reclaim "apply --plan ID --yes --dry-run" was run as `apply --plan ID --force --dry-run`.
- linear --version and --help print different text in TypeScript; every other output is the same on all routes.
- The instructions of commands that work on many files change with the state of the file cache: the same C walk took 9,728 M and then 4,181 M. Gate those on system calls. reclaim's survey is stable to 1% inside one run of the table, but took 1.37x (native) and 1.7x to 2x (Go) the instructions in a second one.
- bench/run.sh was run a second time from nothing, 2 runs a command. Every other row came within 8% in instructions.
- Only the native rows and the TypeScript start rows are mostly stable to 1%. Gate Go rows at 3%, or on allocations.

## Not measured

- okra and manna on the native route: they do not build there.
- The C library SQLite on the native route: the link is refused on darwin.
- Heap of the TypeScript programs, and of the floor programs: no counter was built in.
- Allocated bytes on the native route: its allocator reports counts and the peak only.
- ergo record, ergo query and ergo bench: they refuse on a Mac (perf_event_open), as the Ergo root said; not tried further.
- dtruss, fs_usage and ktrace: they need root. The counts come from proc_pid_rusage and a library put in front of libSystem.
- A cold file cache: emptying it needs root.
