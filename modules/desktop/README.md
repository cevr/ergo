# desktop

The desktop UI driver in pure Ergo (NATIVE-HOSTS): it turns a `ui` program's scene into pixels on a `Screen` and the screen's input into the program's events, with no `import go`. A window host (`modules/wayland`, a framebuffer, a test) implements `driver.Screen`; this module never names one.

## Layout

| folder | what it holds |
| --- | --- |
| `driver/` | `driver.ergo`: the `Screen` contract and the driver that plays a `ui` program over it; `keep.ergo`: what is kept between frames; `paint.ergo`: scene to pixels with damage; `input.ergo`: screen input to `ui` events. |
| `memory/` | `screen.ergo`: `MemoryScreen`, the in-memory `Screen` the laws and tests run against; it agrees with `ui.TestHost` after a scripted play. |
| `fontasset/` | `noto.ergo`: the default UI typeface, NotoSans-Latin.ttf, embedded. Its licence (SIL OFL 1.1) is in `NOTICE`. |

## Checks

`ergo test ./...` from this folder runs the laws; `testdata/mutants.json` is the module's mutant ledger.
