# render

An engine that draws scenes for agents: a scene is data with one canonical JSON text, a frame is a pure function of the scene and its size, and every answer about a frame is proved against its pixels.

- `scene`: `Scene`, nodes in paint order, each a `Fill` of a rectangle or a `Clip` group; `Encode` and `Decode` with the law `RoundTrip`.
- `raster`: the `Renderer` contract with the laws `PureDeterministic` and `RejectsNonPositiveSize`, and its reference provider `CpuRef`, which lowers a scene to std/ui's paint list and paints it with std/ui's CPU rasterizer. Rectangles reach std/ui on whole pixels inside the frame, so coverage is 0 or 1 and every pixel is integer blending: the same bytes on every host.
- `query`: `HitTest`, the node that paints a pixel, from the geometry alone, with the law `HitAgreesWithPaint`.

- `api`: `Api`, the engine as one operation type an agent calls: `Frame` (a frame's pixels and size), `HitTest` (the node that paints a pixel) and `Tree` (every node in paint order with its kind, depth and shown bounds), with the laws `FrameIsTheSize` and `HitIsTheTreesLastFill`; `Engine` is its provider over the `Renderer` in force where `New` ran. Its hub `apiapi` and command line `apicli` are generated (`ergo gen api`, `ergo gen cli`); the MCP tools and the Effect RPC server (`ergo gen mcp`, `ergo gen rpc`) wait on two generator fixes (GEN-IMPORT-NAME-CLASH, GEN-HUB-SCHEMA-BYTE-WIRE-CODEC).

`examples/render` is its command line.
