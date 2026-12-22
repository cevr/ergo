// The part of Vite's build the plugin sees: load is asked for the module's id
// with its query, and a module no plugin loads is read as it is.
import { readFileSync, writeFileSync } from "node:fs"
import { resolve } from "node:path"
import ergo from "./ts/vite.mjs"

const id = resolve("contract.ergo")
const loaded = ergo().load(id + "?import")
writeFileSync("vite-out.mjs", loaded ? loaded.code : readFileSync(id, "utf8"))
console.log(JSON.stringify({ ...await import("./vite-out.mjs") }))
