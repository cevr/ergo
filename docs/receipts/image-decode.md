# Image decode: PNG at Go's floor

Measured on the Linux workbox, 2026-11-29, by IMAGE-MODULE round 2. The
measure is user-mode instructions (`perf stat -e instructions:u`) for the
whole process, so each count includes its program's start-up and file
read. Load average was about 20 (1 / 5 / 15 minutes: 20.29 / 19.69 /
19.04); instruction counts do not depend on it. No time is measured.

## Input and control

The input is a 1000x1000 RGBA 8-bit PNG (one megapixel, 1,245,440 bytes)
of gradients and seeded noise, written by Go's `png.Encode` at its default
level: `pngdecode -write rx.png`. The control, `pngdecode rx.png`, decodes
it with Go's `image/png` (`benchmarks/rivals/go/image/control/main.go`). The
Ergo side is `thumbnail info rx.png` (`examples/thumbnail`), which reads the
file and decodes it with `modules/image/png`.

```
cd benchmarks/rivals/go/image/control && go build -o /tmp/opencode/thumb/godecode .
cd /tmp/opencode/thumb && ./godecode -write rx.png
cd examples/thumbnail && ergo build -o /tmp/opencode/thumb/thumb ./cmd/thumbnail
perf stat -x, -e instructions:u -- ./godecode rx.png
perf stat -x, -e instructions:u -- ./thumb info rx.png
```

## Result

Three runs each, interleaved:

| Build | instructions:u per run | Ratio to Go |
| --- | --- | ---: |
| Go image/png (control) | 285,887,298 / 285,963,462 / 286,054,321 | 1.00 |
| Ergo, base 51795ed1b | 113,721,495,575 / 104,433,696,885 / 105,379,490,785 | about 370 |
| Ergo, head (IMAGE-MODULE r2) | 291,766,842 / 291,717,991 / 291,884,689 | 1.02 |

The run's script is `/tmp/opencode/measure.sh`, outside the repository.

## What changed

At base, std zlib's inflate passed its bit reader (which holds the
compressed input) and its Huffman tables by value. Each per-symbol call
(`refillBits`, `readBits`, `decodeSymbol`) copied them deep; `ergo inspect
copies` named 21 copy sites in inflate (V1, V2, V5). perf put about 60% of
the run in `runtime.memmove`. Inflate now takes the reader, the tables and
the output by `mut` borrow. The fixed tables are built once per stream. The
report names no copy site in inflate's decode functions, and std zlib's
`InflateBorrowsItsTables` test holds it by counting Inflate's allocations
over slow-path symbols: a table passed by value deep-copies per symbol and
the heap counter reads thousands where the borrow reads a dozen.

Once the copies were gone, the run took 403 M instructions. 79% of that was
the PNG Paeth unfilter, which called the scalar predictor once per byte.
`unfilterInto` now walks each channel along the row, carrying `a` and `c`
and taking branch-free absolute values, as Go's `image/png` does. That
brought the run to 292 M.
