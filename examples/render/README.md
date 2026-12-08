# render

The command line of `modules/render`, for an agent: it draws a scene to a PNG and answers which node paints a pixel, as JSON. A scene is data (the canonical JSON of `scene.Scene`), so an agent writes, diffs and checks it without a GUI.

```sh
ergo run cmd/render -- frame --demo --size 16x16 --out out.png     # the frame as PNG, nothing on stdout
ergo run cmd/render -- query --demo --size 16x16 --at 6,6          # {"id":"button","shown":[4,4,12,12]}
ergo run cmd/render -- query --scene scene.json --size 8x8 --at 1,1
```

## What it shows

- **One renderer, proved.** `raster.Renderer`'s laws run at its provider `CpuRef`, which paints through std/ui's CPU rasterizer; `query.HitAgreesWithPaint` proves the geometric answer of `query` is the node the pixels show (`cases/query-clipped`: the button is cut by its card's clip).
- **Typed failures that say what to pass.** A bad size, flag or scene ends with exit 2 or 1 and a sentence naming the fix (`cases/bad-size`, `cases/bad-scene`), never a crash.

## Layout

- `cmd/render/main.ergo`: parses the arguments into `Command = Frame | Ask` and binds the host's files and the renderer `CpuRef`; the only place that chooses providers.
