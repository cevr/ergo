// Bun.build takes esbuild's plugins as they are (setup, onLoad and its
// filter), so it bundles print.mjs through the plugin with no esbuild installed.
import ergo from "./ts/esbuild.mjs"

const built = await Bun.build({ entrypoints: ["./print.mjs"], outdir: "esbuild-out", plugins: [ergo()] })
if (!built.success) throw new AggregateError(built.logs, "esbuild plugin")
await import(built.outputs.find((o) => o.kind === "entry-point").path)
