# simd

An Ergo module of this repository (`modules/`): byte scans (U1 SIMD-SCAN; [docs/decisions.md](../../docs/decisions.md), the 2026-11-02 SIMD rule and its 2026-11-18 and 2026-11-19 lines).

| Package | What |
| --- | --- |
| `scan` | `IndexByte`, `IndexAny2`, `IndexOutside`, `CountByte` and `IndexNeedsEscape` over a `[]byte`. Each is a plain byte loop written in Ergo, its body and its specification; `gen_laws.ergo` holds a seeded property that checks the operations against one another. |

The Go vector kernels this module once bound (`extern go` over `simd/archsimd`) left with Go (MODULES-SIMD-SCAN-HAS-NO-GO-KERNELS); a vector body returns when the native backend can emit one.

## Builds

- `ergo test ./scan` runs the laws.
