# render

An engine that draws scenes for agents: a scene is data with one canonical JSON text, a frame is a pure function of the scene and its size, and every answer about a frame is proved against its pixels.

- `scene`: `Scene`, nodes in paint order, each a `Fill` of a rectangle or a `Clip` group; `Encode` and `Decode` with the law `RoundTrip`.
- `raster`: the `Renderer` contract with the laws `PureDeterministic` and `RejectsNonPositiveSize`, and its reference provider `CpuRef`, which lowers a scene to std/ui's paint list and paints it with std/ui's CPU rasterizer. Rectangles reach std/ui on whole pixels inside the frame, so coverage is 0 or 1 and every pixel is integer blending: the same bytes on every host.
- `query`: `HitTest`, the node that paints a pixel, from the geometry alone, with the law `HitAgreesWithPaint`.

`examples/render` is its command line.
