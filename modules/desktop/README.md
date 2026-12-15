# desktop

The platform-independent desktop driver of `std/ui` programs (NATIVE-HOSTS), lifted out of `hosts/mygo/desktop` so it outlives the Go host: it steps a view, keeps its `ui/layout` tree across passes, paints damaged `ui/scene` scenes, and routes input, over the `Screen` contract that `modules/wayland` (Linux), `modules/appkit` (macOS) and an in-memory screen implement. No `go.mod`, no `import go`. The spec is [docs/specs/native-window-host.md](../../docs/specs/native-window-host.md); the stdlib text is `docs/spec/stdlib.md`, "UI window host" 3.

## Layout

| folder | what it holds |
| --- | --- |
| `driver/` | `contracts.ergo`: `Input`, `Screen` (`..core.Closer`: `Next`, `Poll`, `Wake`, `Size`, `Frames`, `Present` over `ui/scene`); `Edit`, `Repaint` and `DesktopLayout` with laws `KeptLayoutEqualsFresh`, `DamageSceneEqualsFullScene`, `CountIsLines`, `FitIsBroken` (the last two carried over from `hosts/mygo/desktop/metrics.ergo`). |

The driver itself and `memory.MemoryScreen` come with DESKTOP-DRIVER-PURE-ERGO-OVER-SCREEN, which binds the laws; until then `ergo check` reports each as skipped.
