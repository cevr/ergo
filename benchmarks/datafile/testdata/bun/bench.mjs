// Bun rival runner for benchmarks/datafile: reads the exact same generated
// fixture files with Bun's built-in Rust/C++ readers (JSON.parse,
// Bun.JSON5.parse, Bun.TOML.parse, Bun.YAML.parse, node:util.parseEnv,
// Bun.markdown.html).
//
// Usage:
//   bun benchmarks/datafile/testdata/bun/bench.mjs FORMAT PATH N [WARMUP]

import { readFileSync } from "node:fs";
import { parseEnv } from "node:util";
import { heapStats } from "bun:jsc";

function stripFrontmatter(text) {
  const nl = text.indexOf("\n");
  if (nl < 0) return { meta: "", body: text };
  const first = text.slice(0, nl).replace(/\r$/, "");
  if (first !== "---") return { meta: "", body: text };
  let pos = nl + 1;
  while (pos < text.length) {
    let end = text.indexOf("\n", pos);
    const next = end < 0 ? text.length : end + 1;
    if (end < 0) end = text.length;
    const line = text.slice(pos, end).replace(/\r$/, "");
    if (line === "---" || line === "...") {
      return { meta: text.slice(nl + 1, pos), body: text.slice(next) };
    }
    pos = next;
  }
  return { meta: "", body: text };
}

function runFormat(format, text) {
  switch (format) {
    case "json": {
      const v = JSON.parse(text);
      return v.items.length;
    }
    case "json5": {
      const v = Bun.JSON5.parse(text);
      return v.items.length;
    }
    case "toml": {
      const v = Bun.TOML.parse(text);
      return v.items.length;
    }
    case "yaml": {
      const v = Bun.YAML.parse(text);
      return v.items.length;
    }
    case "env": {
      const v = parseEnv(text);
      return Object.keys(v).length;
    }
    case "markdown": {
      const { meta, body } = stripFrontmatter(text);
      const html = Bun.markdown.html(body);
      return meta.length + html.length;
    }
    default:
      throw new Error("unsupported format: " + format);
  }
}

const [, , format, path, nStr, warmStr] = process.argv;
if (!format || !path || !nStr) {
  console.error("usage: bun bench.mjs FORMAT PATH N [WARMUP]");
  process.exit(2);
}
const n = Number(nStr);
const warmup = warmStr ? Number(warmStr) : 0;
if (!Number.isInteger(n) || n <= 0) {
  console.error("N must be a positive integer");
  process.exit(2);
}

const text = readFileSync(path, "utf8");
for (let i = 0; i < warmup; i++) {
  runFormat(format, text);
}

Bun.gc(true);
const h0 = heapStats();
const t0 = Bun.nanoseconds();
let total = 0;
for (let i = 0; i < n; i++) {
  total += runFormat(format, text);
}
const elapsed = Bun.nanoseconds() - t0;
const h1 = heapStats();
const nsPerOp = Math.round(elapsed / n);
const mem = process.memoryUsage();
const objDelta = Math.max(0, Math.round((h1.objectCount - h0.objectCount) / n));
console.log(
  format +
    "\tbytes=" +
    Buffer.byteLength(text, "utf8") +
    "\titers=" +
    n +
    "\tchecksum=" +
    total +
    "\tobj_delta=" +
    objDelta +
    "\trss_bytes=" +
    mem.rss +
    "\tns_per_op=" +
    nsPerOp,
);
