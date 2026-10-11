// Timing harness for the JS accounting kernels.
//
//   bench.mjs cold <variant> <expected-total>
//     One fresh process per sample: build the inputs (untimed), time the
//     first call, verify its result, then print the sample.
//   bench.mjs warm <expected-total> <samples>
//     Check agreement first, warm every variant, then take interleaved
//     samples with the variant order rotated per sample.
import { accountingItems, accountingSeed, accountingVariants, makeItems, timedVariants } from "./kernels.mjs";

const engine = typeof Bun !== "undefined" ? `bun ${Bun.version}` : `node ${process.version}`;
const now = () => process.hrtime.bigint();
let sink;

const [mode, ...args] = process.argv.slice(2);
const items = makeItems(accountingItems, accountingSeed);

if (mode === "cold") {
  const [variant, expectedText] = args;
  const f = timedVariants[variant];
  if (!f) throw new Error(`unknown variant ${variant}`);
  const t0 = now();
  sink = f(items);
  const t1 = now();
  const value = typeof sink === "object" ? sink["value"] : sink;
  if (String(value) !== expectedText) {
    console.error(`cold ${variant}: ${value} != expected ${expectedText}; sample discarded`);
    process.exit(1);
  }
  console.log(JSON.stringify({ engine, mode, variant, ns: Number(t1 - t0) }));
} else if (mode === "warm") {
  const [expectedText, samplesText] = args;
  const samples = Number(samplesText);
  const names = Object.keys(timedVariants);
  for (const name of names) {
    const got = accountingVariants[name](items);
    if (String(got) !== expectedText) {
      console.error(`warm ${name}: ${got} != expected ${expectedText}; no timing recorded`);
      process.exit(1);
    }
  }
  // Warm each variant for about 500 ms, interleaved in 50 ms slices.
  for (let round = 0; round < 10; round++) {
    for (const name of names) {
      const f = timedVariants[name];
      const until = now() + 50_000_000n;
      while (now() < until) sink = f(items);
    }
  }
  // Calibrate repetitions so one wrap sample takes about 200 ms.
  let reps = 1;
  for (;;) {
    const t0 = now();
    for (let i = 0; i < reps; i++) sink = timedVariants.wrap(items);
    if (now() - t0 > 20_000_000n) break;
    reps *= 2;
  }
  reps *= 10;
  const out = Object.fromEntries(names.map((n) => [n, []]));
  for (let s = 0; s < samples; s++) {
    for (let k = 0; k < names.length; k++) {
      const name = names[(s + k) % names.length];
      const f = timedVariants[name];
      const t0 = now();
      for (let i = 0; i < reps; i++) sink = f(items);
      const t1 = now();
      out[name].push(Number(t1 - t0) / reps);
    }
  }
  console.log(JSON.stringify({ engine, mode, reps, nsPerCall: out }));
} else {
  console.error("usage: bench.mjs cold <variant> <expected> | warm <expected> <samples>");
  process.exit(2);
}
