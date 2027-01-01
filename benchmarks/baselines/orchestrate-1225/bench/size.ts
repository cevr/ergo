// size.ts BINARY: a --debug build's symbols by package (go tool nm -size), code + data that is in the file; zero-filled apart.
const p = Bun.spawnSync(["go", "tool", "nm", "-size", process.argv[2]!], {stdout: "pipe"})
const by = new Map<string, number>(), zero = new Map<string, number>(); let total = 0
for (const l of p.stdout.toString().split("\n")) { const m = /^\s*[0-9a-f]+\s+(\d+)\s+(\S)\s+(.*)$/.exec(l); if (m === null || m[2] === "U") continue; const size = Number(m[1]); const s = m[3]!.replace(/^type:.*?(\.eq\.|\.hash\.)?/, "type:")
  const name = m[3]!.startsWith("type:") ? "(type data)" : m[3]!.startsWith("go:") ? "(go: strings, itabs)" : ((/^((?:[^\/([]*\/)*[^.\/([]*)\./.exec(s) ?? [])[1] ?? "(other)")
  const into = /[bB]/.test(m[2]!) ? zero : by; into.set(name, (into.get(name) ?? 0) + size); if (into === by) total += size }
const top = (m: Map<string, number>, n: number) => [...m].sort((a, b) => b[1] - a[1]).slice(0, n)
console.log(JSON.stringify({total, packages: by.size, top: top(by, 24), zero: top(zero, 4)}, null, 0))
