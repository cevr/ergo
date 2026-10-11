// Hand-emitted JavaScript for issue #108: what an overflow-checked i64 +, -
// and * costs against today's wrap. Measurement only.
//
// The wrap kernel copies the emitter's per-operation normalization,
// `BigInt.asIntN(64, (a op b))` (internal/compiler/emit.go, the "binary"
// case). Option values are the emitter's tagged objects, matched by a switch
// on `_tag`; a pure defect is `throw new Error(...)`. The iteration is a
// stand-in: the kernels index a host array of records, while the emitter
// turns self tail recursion into `while (true)` over parameters, and its
// immediately invoked closures and temp locals are left out.

const MAX = 9223372036854775807n;
const MIN = -9223372036854775808n;
const OVERFLOW = "i64 overflow";
const NONE = "template:effra/data:module:Option.None";
const SOME = "template:effra/data:module:Option.Some";

// Shared with kernels_test.go: the runner compares the two targets.
export const accountingItems = 1024;
export const accountingSeed = 108n;
export const hashItems = 1024;
export const hashSeed = 81n;

function lcg(seed) {
  let state = seed;
  return () => {
    state = BigInt.asUintN(64, state * 6364136223846793005n + 1442695040888963407n);
    return state >> 33n;
  };
}

// Records are plain objects, as Effra records are emitted.
export function makeItems(n, seed) {
  const next = lcg(seed);
  const items = new Array(n);
  for (let i = 0; i < n; i++) {
    const qty = 1n + (next() % 1000n);
    const price = 1n + (next() % 1000000000n);
    const discount = next() % ((qty * price) / 10n + 1n);
    items[i] = { qty, price, discount };
  }
  return items;
}

export function makeHashInputs(n, seed) {
  const next = lcg(seed);
  const xs = new Array(n);
  for (let i = 0; i < n; i++) xs[i] = next();
  return xs;
}

// ---- variant 2: check then defect, the #108 form ----------------------------
// `r === BigInt.asIntN(64, r) ? r : fail()`: the normalization emitted JS
// already pays, compared against the unnormalized result.

const overflow = () => {
  throw new Error(OVERFLOW);
};

export const addDefect = (a, b) => {
  const r = a + b;
  return r === BigInt.asIntN(64, r) ? r : overflow();
};
export const subDefect = (a, b) => {
  const r = a - b;
  return r === BigInt.asIntN(64, r) ? r : overflow();
};
export const mulDefect = (a, b) => {
  const r = a * b;
  return r === BigInt.asIntN(64, r) ? r : overflow();
};

// Candidate check: a range comparison instead of asIntN.
export const addDefectRange = (a, b) => {
  const r = a + b;
  return r > MAX || r < MIN ? overflow() : r;
};
export const subDefectRange = (a, b) => {
  const r = a - b;
  return r > MAX || r < MIN ? overflow() : r;
};
export const mulDefectRange = (a, b) => {
  const r = a * b;
  return r > MAX || r < MIN ? overflow() : r;
};

// ---- variant 3: check then explicit absence (Effra's Option) ----------------

export const addOption = (a, b) => {
  const r = a + b;
  return r === BigInt.asIntN(64, r) ? { _tag: SOME, ["value"]: r } : { _tag: NONE };
};
export const subOption = (a, b) => {
  const r = a - b;
  return r === BigInt.asIntN(64, r) ? { _tag: SOME, ["value"]: r } : { _tag: NONE };
};
export const mulOption = (a, b) => {
  const r = a * b;
  return r === BigInt.asIntN(64, r) ? { _tag: SOME, ["value"]: r } : { _tag: NONE };
};

// ---- kernel 1: accounting sum (the cost measurement) ------------------------

export const accountingWrap = (items) => {
  let acc = 0n;
  for (let i = 0; i < items.length; i++) {
    const x = items[i];
    acc = BigInt.asIntN(64, (acc + BigInt.asIntN(64, (BigInt.asIntN(64, (x.qty * x.price)) - x.discount))));
  }
  return acc;
};

export const accountingDefect = (items) => {
  let acc = 0n;
  for (let i = 0; i < items.length; i++) {
    const x = items[i];
    acc = addDefect(acc, subDefect(mulDefect(x.qty, x.price), x.discount));
  }
  return acc;
};

export const accountingDefectRange = (items) => {
  let acc = 0n;
  for (let i = 0; i < items.length; i++) {
    const x = items[i];
    acc = addDefectRange(acc, subDefectRange(mulDefectRange(x.qty, x.price), x.discount));
  }
  return acc;
};

export const accountingOption = (items) => {
  let acc = 0n;
  for (let i = 0; i < items.length; i++) {
    const x = items[i];
    let product;
    const m = mulOption(x.qty, x.price);
    switch (m._tag) {
      case NONE:
        return { _tag: NONE };
      case SOME:
        product = m["value"];
        break;
      default:
        throw new Error("unreachable non-exhaustive match");
    }
    let line;
    const s = subOption(product, x.discount);
    switch (s._tag) {
      case NONE:
        return { _tag: NONE };
      case SOME:
        line = s["value"];
        break;
      default:
        throw new Error("unreachable non-exhaustive match");
    }
    const a = addOption(acc, line);
    switch (a._tag) {
      case NONE:
        return { _tag: NONE };
      case SOME:
        acc = a["value"];
        break;
      default:
        throw new Error("unreachable non-exhaustive match");
    }
  }
  return { _tag: SOME, ["value"]: acc };
};

// ---- kernel 2: hash mix that relies on wrap (the policy comparison) ---------

const hashBasis = -3750763034362895579n;
const hashPrime = 1099511628211n;

export const hashWrap = (xs) => {
  let h = hashBasis;
  for (let i = 0; i < xs.length; i++) {
    h = BigInt.asIntN(64, (BigInt.asIntN(64, (h * hashPrime)) + xs[i]));
  }
  return h;
};

export const hashDefect = (xs) => {
  let h = hashBasis;
  for (let i = 0; i < xs.length; i++) h = addDefect(mulDefect(h, hashPrime), xs[i]);
  return h;
};

export const hashOption = (xs) => {
  let h = hashBasis;
  for (let i = 0; i < xs.length; i++) {
    const m = mulOption(h, hashPrime);
    if (m._tag === NONE) return { _tag: NONE };
    const a = addOption(m["value"], xs[i]);
    if (a._tag === NONE) return { _tag: NONE };
    h = a["value"];
  }
  return { _tag: SOME, ["value"]: h };
};

// ---- variant registry -------------------------------------------------------

export const optionValue = (o) => (o._tag === SOME ? o["value"] : undefined);

// Each accounting variant returns a bigint or undefined (absence).
export const accountingVariants = {
  wrap: accountingWrap,
  defect: accountingDefect,
  option: (items) => optionValue(accountingOption(items)),
  "defect-range": accountingDefectRange,
};

// The timed functions: the option variant is timed on the raw kernel so the
// harness adds no unwrapping.
export const timedVariants = {
  wrap: accountingWrap,
  defect: accountingDefect,
  option: accountingOption,
  "defect-range": accountingDefectRange,
};

export const opVariants = {
  "+": { wrap: (a, b) => BigInt.asIntN(64, (a + b)), defect: addDefect, "defect-range": addDefectRange, option: addOption },
  "-": { wrap: (a, b) => BigInt.asIntN(64, (a - b)), defect: subDefect, "defect-range": subDefectRange, option: subOption },
  "*": { wrap: (a, b) => BigInt.asIntN(64, (a * b)), defect: mulDefect, "defect-range": mulDefectRange, option: mulOption },
};

export const OVERFLOW_MESSAGE = OVERFLOW;
