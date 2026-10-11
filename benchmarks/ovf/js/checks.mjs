// Correctness checks run before any JS timing: accounting agreement, the
// overflow control table, exact-arithmetic agreement on random pairs, and
// the hash policy record. Prints one JSON object; exits 1 on any failure.
import {
  accountingItems,
  accountingSeed,
  accountingVariants,
  hashDefect,
  hashItems,
  hashOption,
  hashSeed,
  hashWrap,
  makeHashInputs,
  makeItems,
  opVariants,
  optionValue,
  OVERFLOW_MESSAGE,
} from "./kernels.mjs";

const MAX = 9223372036854775807n;
const MIN = -9223372036854775808n;
const failures = [];
const fail = (message) => failures.push(message);

const outcome = (f) => {
  try {
    const v = f();
    if (v === undefined) return { kind: "none" };
    if (typeof v === "object") return v._tag.endsWith(".None") ? { kind: "none" } : { kind: "value", value: String(optionValue(v)) };
    return { kind: "value", value: String(v) };
  } catch (error) {
    return { kind: "throw", value: error.message };
  }
};

const exact = (op, a, b) => (op === "+" ? a + b : op === "-" ? a - b : a * b);
const fits = (v) => v >= MIN && v <= MAX;

function checkPair(op, a, b) {
  const e = exact(op, a, b);
  const overflow = !fits(e);
  const v = opVariants[op];
  const wrap = v.wrap(a, b);
  if (wrap !== BigInt.asIntN(64, e)) fail(`${a} ${op} ${b}: wrap ${wrap}`);
  for (const name of ["defect", "defect-range"]) {
    const got = outcome(() => v[name](a, b));
    if (overflow ? got.kind !== "throw" || got.value !== OVERFLOW_MESSAGE : got.value !== String(e)) fail(`${a} ${op} ${b}: ${name} ${JSON.stringify(got)}`);
  }
  const got = outcome(() => v.option(a, b));
  if (overflow ? got.kind !== "none" : got.value !== String(e)) fail(`${a} ${op} ${b}: option ${JSON.stringify(got)}`);
}

// 1. Accounting agreement.
const items = makeItems(accountingItems, accountingSeed);
const totals = Object.fromEntries(Object.entries(accountingVariants).map(([name, f]) => [name, f(items)]));
for (const [name, total] of Object.entries(totals)) {
  if (total !== totals.wrap) fail(`accounting ${name} = ${total}, wrap = ${totals.wrap}`);
}
if (!(totals.wrap > 0n && totals.wrap < MAX / 1024n)) fail(`accounting total ${totals.wrap} is not well inside the i64 range`);

// 2. Overflow controls (the same table as kernels_test.go).
const controls = [
  ["+", MAX, 1n],
  ["+", MAX, 0n],
  ["+", MIN, -1n],
  ["-", MIN, 1n],
  ["-", -1n, MAX],
  ["-", 0n, MIN],
  ["*", MAX, 2n],
  ["*", MIN, -1n],
  ["*", -1n, MAX],
  ["*", 1n << 32n, 1n << 31n],
  ["*", -(1n << 32n), 1n << 31n],
  ["*", 3037000499n, 3037000499n],
  ["*", 3037000500n, 3037000500n],
];
const controlRows = controls.map(([op, a, b]) => {
  checkPair(op, a, b);
  const v = opVariants[op];
  return {
    op,
    a: String(a),
    b: String(b),
    overflow: !fits(exact(op, a, b)),
    variants: Object.fromEntries(["wrap", "defect", "defect-range", "option"].map((name) => [name, outcome(() => v[name](a, b))])),
  };
});

// 3. Random pairs biased toward the boundary.
let seed = 0x9e3779b97f4a7c15n;
const rnd = () => {
  seed = BigInt.asUintN(64, seed * 6364136223846793005n + 1442695040888963407n);
  return seed;
};
const edges = [0n, 1n, -1n, 2n, -2n, MAX, MIN, MAX - 1n, MIN + 1n, 1n << 31n, -(1n << 31n), 1n << 32n, -(1n << 32n), 3037000499n, -3037000499n, 3037000500n, -3037000500n];
const pick = () => {
  const r = rnd();
  switch (Number(r & 3n)) {
    case 0:
      return edges[Number((r >> 8n) % BigInt(edges.length))];
    case 1:
      return BigInt.asIntN(64, rnd());
    case 2:
      return BigInt.asIntN(64, rnd() >> (r >> 58n));
    default:
      return BigInt.asIntN(64, -(rnd() >> (r >> 58n)));
  }
};
for (const a of edges) for (const b of edges) for (const op of ["+", "-", "*"]) checkPair(op, a, b);
for (let i = 0; i < 50000; i++) {
  const a = pick();
  const b = pick();
  for (const op of ["+", "-", "*"]) checkPair(op, a, b);
}

// 4. Hash policy: excluded from agreement; the checking variants must fail.
const xs = makeHashInputs(hashItems, hashSeed);
let firstOverflowStep = -1;
{
  let h = -3750763034362895579n;
  for (let i = 0; i < xs.length; i++) {
    const exactNext = h * 1099511628211n;
    if (!fits(exactNext) || !fits(BigInt.asIntN(64, exactNext) + xs[i])) {
      firstOverflowStep = i;
      break;
    }
    h = exactNext + xs[i];
  }
}
const hash = {
  firstOverflowStep,
  wrap: outcome(() => hashWrap(xs)),
  defect: outcome(() => hashDefect(xs)),
  option: outcome(() => hashOption(xs)),
};
if (firstOverflowStep < 0) fail("hash control did not overflow");
if (hash.defect.kind !== "throw" || hash.defect.value !== OVERFLOW_MESSAGE) fail(`hash defect ${JSON.stringify(hash.defect)}`);
if (hash.option.kind !== "none") fail(`hash option ${JSON.stringify(hash.option)}`);

const engine = typeof Bun !== "undefined" ? `bun ${Bun.version}` : `node ${process.version}`;
console.log(
  JSON.stringify({
    engine,
    v8: typeof Bun !== "undefined" ? null : process.versions.v8,
    jsc: process.versions.webkit ?? null,
    accountingTotal: String(totals.wrap),
    controls: controlRows,
    hashPolicy: hash,
    failures: failures.slice(0, 20),
  }),
);
process.exit(failures.length === 0 ? 0 : 1);
