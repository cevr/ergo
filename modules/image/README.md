# modules/image

Images in Ergo, in the spirit of sharp and `Bun.Image`: decode, scale, turn and encode, with every bound a typed failure. Design and rounds: the MOD-IMAGE design (PNG and resizing first; JPEG, WebP, GIF and a fused pipeline later).

## Packages

- `raster/`: `Image` (one flat `[]byte`, a `Layout` of `Gray | GrayAlpha | RGB | RGBA` and a `Depth` of `Bits8 | Bits16`, straight alpha, 16-bit samples big-endian), `Make` (fails `BadBuffer`), `Limits` and `Admit` (fails `TooLarge`; `DefaultLimits` is sharp's 268402689 pixels), `Sniff`, and the `Geometry` operation type (`Crop`, `Rotate`, `Flip`, `Flop`) with its group laws.
- `png/`: `ReadInfo` (the IHDR alone), `Read` (every colour type and bit depth, Adam7, PLTE and tRNS; each chunk's CRC and the zlib Adler-32 checked; the header checked against `Limits` before a pixel is allocated, and the inflater bounded by the size the header declares) and `Write` (any layout and depth, the filter and zlib level of `Options`). The `Codec` operation type's laws: `RoundTrips`, `InfoReadsTheHeader`, `DecodesEveryFormOfTheFile` (PngSuite's basn and basi families, generated, against a pixel-at-a-time reference), `EveryCutFails`, `EveryFlippedByteFails`, `HugeHeaderIsTooLarge`.
- `resize/`: `Resize` and `Region` (a rectangle of the source) by `Nearest`, `Bilinear` (tent) or `CatmullRom`, premultiplied, each kernel widened by the scale when it shrinks, as golang.org/x/image/draw's scalers. The `Resizer` operation type's laws: `SameSizeIsIdentity`, `ReadsOnlyTheRectangle` (scaling a rectangle is scaling its crop, so no filter reads outside it), `ConstantStaysConstant`, `RefusesBadRequests`.
- `oracle/`: the `Reference` operation type, whose laws hold `png` and `resize` to Go's image/png and x/image/draw (`goimage/`, this module's own Go) while Go is the backend: `DecodeAgrees`, `ReadsWhatTheReferenceWrites`, `AcceptsOnlyWhatTheReferenceAccepts` (a changed byte with its chunk's CRC made right decodes only when Go decodes it, to the same pixels) and `ScaleAgrees` (Nearest exactly; Bilinear and CatmullRom within two 8-bit levels or six 16-bit units, premultiplied). They run natively under `ergo test ./oracle`.

```sh
cd modules/image && ergo test ./raster ./png ./resize ./oracle
```

`examples/thumbnail` uses the module: a PNG in, a PNG scaled into a box out.
