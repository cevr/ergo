# render

The command line of `modules/render`'s Api, for an agent: it draws a scene, answers which node paints a pixel, and lists the scene's tree, each as JSON. The command line is generated from the Api (`ergo gen cli`, `modules/render/api/apicli`), so its commands are the Api's operations and its flags the fields of their arguments: a scene is its clear colour and its nodes, each the JSON of the field (`--scene.clear-json`, `--scene.nodes-json`).

```sh
N='[{"id":"a","prim":{"_tag":"Fill","bounds":{"x0":0,"y0":0,"x1":4,"y1":4},"color":"#ff0000"}}]'
C='"#000000"'
ergo run cmd/render -- --out out.png frame --scene.clear-json "$C" --scene.nodes-json "$N" --w 16 --h 16   # the frame as PNG
ergo run cmd/render -- frame --scene.clear-json "$C" --scene.nodes-json "$N" --w 2 --h 1                  # {"w":2,"h":1,"pix":[…]}
ergo run cmd/render -- hit-test --scene.clear-json "$C" --scene.nodes-json "$N" --w 8 --h 8 --x 1 --y 1  # {"_tag":"Some","value":{"id":"a","shown":{…}}}
ergo run cmd/render -- tree --scene.clear-json "$C" --scene.nodes-json "$N" --w 8 --h 8                   # every node, its kind, depth and shown bounds
```

## What it shows

- **One Api, its surfaces generated.** `api.Api` declares `Frame`, `HitTest` and `Tree` once; the command line here is generated from it, and the Api's laws (`FrameIsTheSize`, `HitIsTheTreesLastFill`) run at its provider `Engine`.
- **One renderer, proved.** `raster.Renderer`'s laws run at `CpuRef`; `query.HitAgreesWithPaint` proves the hit test names the node the pixels show (`cases/query-clipped`: the button is cut by its card's clip).
- **Typed failures.** A size the renderer does not paint ends with status 2 and the failure's tagged JSON (`cases/bad-size`); a flag that is not the JSON of its field is a usage error, status 2 (`cases/bad-scene`).

## Layout

- `cmd/render/main.ergo`: the binary's policy only: the exit status of each failure, `--out FILE` (a frame's bytes as a PNG file), and the context that binds the `Engine` over `CpuRef`, the only place that chooses it.
- `cmd/render-mcp/main.ergo`: the Api's generated MCP tools (`apimcp`) on stdin and stdout, with the law `ToolsAnswerAsTheApi`.
- `cmd/render-server/main.ergo`: the Api over HTTP, the generated Effect RPC server (`apirpc`) at `/rpc` and `/health`, with the law `RouteServesTheTree`.
