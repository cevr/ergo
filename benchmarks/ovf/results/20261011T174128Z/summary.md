# #108 checked-overflow measurement 20261011T174128Z

Head 29a472bb3bd03d89196b000c2453b55db828ad38; AMD EPYC 9554P 64-Core Processor, 16 logical CPUs; Linux 6.12.93 x86_64.
go version go1.27.0 linux/amd64 (amd64 linux v1); node v24.11.1 v8 13.6.233.10-node.28; bun 1.4.3 webkit 0c06faadf65bf8e8c8ad3a5a8aca83e1e9ed653f.
Accounting total on every variant and both targets: 240337387745002. Samples per cell: 10. Max load admitted: 4.

## Go, -count=10

| Variant | Median ns/op | Min | Max | Median vs wrap | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| wrap | 766.6 | 645.3 | 1,045.0 | 1.00x | 0 | 0 |
| defect | 2,096.0 | 1,981.0 | 2,188.0 | 2.73x | 0 | 0 |
| option | 5,107.0 | 4,387.0 | 6,268.0 | 6.66x | 8 | 1 |
| commaok | 2,134.5 | 1,881.0 | 2,236.0 | 2.78x | 0 | 0 |
| defect-xor | 1,943.0 | 1,864.0 | 1,980.0 | 2.53x | 0 | 0 |
| defect-div | 2,870.0 | 2,558.0 | 3,131.0 | 3.74x | 0 | 0 |

## Go, interleaved (one process per sample, rotated order)

| Variant | Median ns/op | Min | Max | Median vs wrap | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| wrap | 711.8 | 616.3 | 1,058.0 | 1.00x | 0 | 0 |
| defect | 2,196.5 | 1,983.0 | 2,480.0 | 3.09x | 0 | 0 |
| option | 4,567.5 | 4,339.0 | 5,616.0 | 6.42x | 8 | 1 |
| commaok | 2,083.5 | 1,961.0 | 2,375.0 | 2.93x | 0 | 0 |
| defect-xor | 1,937.5 | 1,753.0 | 2,392.0 | 2.72x | 0 | 0 |
| defect-div | 3,129.0 | 2,749.0 | 4,104.0 | 4.40x | 0 | 0 |

## node cold (first call in a fresh process, µs)

| Variant | Median | Min | Max | Median vs wrap |
| --- | ---: | ---: | ---: | ---: |
| wrap | 366.6 | 309.5 | 520.0 | 1.00x |
| defect | 499.7 | 413.9 | 640.9 | 1.36x |
| option | 2,034.4 | 1,617.5 | 5,945.7 | 5.55x |
| defect-range | 426.4 | 351.2 | 631.3 | 1.16x |

## node warm (node v24.11.1, 40960 calls per sample, µs per call)

| Variant | Median | Min | Max | Median vs wrap |
| --- | ---: | ---: | ---: | ---: |
| wrap | 7.65 | 7.17 | 12.12 | 1.00x |
| defect | 11.23 | 9.99 | 18.93 | 1.47x |
| option | 11.55 | 10.11 | 13.95 | 1.51x |
| defect-range | 24.16 | 19.56 | 32.93 | 3.16x |

## bun cold (first call in a fresh process, µs)

| Variant | Median | Min | Max | Median vs wrap |
| --- | ---: | ---: | ---: | ---: |
| wrap | 466.0 | 348.6 | 684.9 | 1.00x |
| defect | 725.8 | 545.1 | 1,022.5 | 1.56x |
| option | 1,093.1 | 787.2 | 1,592.8 | 2.35x |
| defect-range | 812.3 | 432.8 | 1,359.0 | 1.74x |

## bun warm (bun 1.4.3, 5120 calls per sample, µs per call)

| Variant | Median | Min | Max | Median vs wrap |
| --- | ---: | ---: | ---: | ---: |
| wrap | 85.18 | 75.58 | 113.57 | 1.00x |
| defect | 92.15 | 78.18 | 101.15 | 1.08x |
| option | 84.56 | 78.45 | 95.71 | 0.99x |
| defect-range | 63.25 | 55.12 | 78.99 | 0.74x |

## Host load

One-minute load at the start of timed phases: median 3.47, max 3.92; at their end: median 3.47, max 5.45. Total wait for admission: 735 s. Every reading is in loads.json.
