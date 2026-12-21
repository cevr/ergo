# thumbnail

A thumbnail maker over `modules/image`: it reads a PNG, scales it into a box and writes a PNG, the job `sharp(input).resize(w, h, { fit: "inside" }).png()` does in Node and `Bun.Image` in Bun.

```sh
ergo run cmd/thumbnail -- info photo.png                          # "photo.png: 48x32 RGBA 8-bit"
ergo run cmd/thumbnail -- resize photo.png thumb.png 20 20        # CatmullRom, fit inside: 20x13
ergo run cmd/thumbnail -- resize photo.png wide.png 100 10 nearest fill
```

## What it shows

- **Typed failures, matched exhaustively.** `png.Read` fails with a closed union (`NotPNG`, `BadHeader`, `BadChunk`, `BadCRC`, `MissingChunk`, `BadPalette`, `BadFilter`, `BadData`, `Short`, `raster.TooLarge`); `decoded` turns each into its own message, and a new failure kind in the module is a compile error here, not a missed case. A damaged file (`cases/truncated`) or a file that is not a PNG (`cases/not-png`) ends with exit 1 and a sentence, never a crash.
- **Limits before allocation.** `raster.DefaultLimits()` (sharp's 268402689 pixels) is checked against the IHDR before any pixel is allocated, and the inflater is bounded by the exact size the header declares.
- **Laws.** `thumb.InsideFitsAndKeepsTheAspect` holds `Target` to the box and the aspect ratio; the module's laws (`png.Codec`, `resize.Resizer`, `oracle.Reference` against Go's image/png and x/image/draw) run with `ergo test` in `modules/image`.
- **Closed unions for options.** `resize.Filter` and `thumb.Fit` are unions, so a misspelt kernel is a usage failure at the edge (`FilterNamed`), never a string compared deep inside.

## Layout

- `thumb/`: the domain: `Fit = Fill | Inside`, `Size`, `Target` with its law, and the names the command line takes (`FilterNamed`, `FitNamed`, failing `UnknownFilter`, `UnknownFit`).
- `cmd/thumbnail/main.ergo`: parses the arguments into `Command = Info | Resize`, and binds the host's files; the only place that chooses providers.
- `testdata/photo.png` was written by Go's image/png (48x32 RGBA, with a transparent left edge); `truncated.png` is its first 300 bytes.
