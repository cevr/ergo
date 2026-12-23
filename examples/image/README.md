# image

The command line and the MCP server of `modules/image`'s Api: the facts of a PNG file, and a scaled, turned or cropped copy of it. Both are generated from the one contract `api.Api` (`ergo gen cli`, `ergo gen mcp`), so a command, a tool and a call in a program answer alike.

```sh
ergo run cmd/image -- facts photo.png                                                           # {"width":48,"height":32,"layout":{"_tag":"RGBA"},…}
ergo run cmd/image -- scale --width 24 --height 16 --filter catmull-rom photo.png small.png     # small.png's facts
ergo run cmd/image -- turn --turn right photo.png turned.png
ergo run cmd/image -- crop --x 8 --y 0 --width 32 --height 32 photo.png square.png
```

A failure is typed: a side of 0 ends with status 1 and `BadSize: {"_tag":"BadSize","width":0,"height":16}`, and nothing is written.

## Layout

- `cmd/image/main.ergo`: the generated command line under its default policy, over the host's files.
- `cmd/image-mcp/main.ergo`: the generated MCP tools on stdin and stdout, with the law `ToolsAnswerAsTheApi`. A tool reads and writes what the process may.
- `testdata/photo.png`: `examples/thumbnail`'s photo.

A program that holds an image in memory imports `modules/image`'s `png`, `resize` and `raster` instead, as `examples/thumbnail` does.
