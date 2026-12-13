# TN1 Layer-2 narration-comment refutation probe

Unit TN1-NARRATION-COMMENT-REFUTATION-PROBE (wf10), at main ef703535ac. The question: can a ternary TN1 network that fits modules/tn1's Budget of 16384 packed bytes flag narration comments (a comment that says what the code under it does and nothing more) on real Ergo code nobody fitted it to, at precision >= 0.800, recall >= 0.350, on_code == 0, and better than a plain token heuristic? If yes, `compiler/lint` may wire a Layer-2 `narration-comment` rule on it; if no, it declines the rule.

## Verdict: REFUTED

Recall on the hold-out is 0.000 (0 of 15 narration comments found), under the bar of 0.350. The calibrated network abstains on every line. Without calibration it finds no narration either: 4 flags, all false. The lexical baseline and the shipped control network do no better (precision 0.000, recall 0.000). On this corpus, nothing that fits in TN1's input (64-bit hashed word sketches, line kinds, starts) generalises from one part of the repository to another. `compiler/lint` should decline a Layer-2 `narration-comment` rule built on TN1.

## Reproduce

From the repository root:

```sh
(cd examples/tn1 && ../../bin/ergo build -o /tmp/tn1 ./cmd/tn1)
cd modules/tn1/testdata
/tmp/tn1 probe narration-train.jsonl narration-calibration.jsonl narration-holdout.jsonl
```

The output at this unit's head:

```
model d0eaf737c03f8bb14c0427a0eab38db9691d2b80aeb62ef59531fcce3755eb7b: 9143 bytes packed, budget 16384
fitted train: TP=0 FP=0 TN=208 FN=12 precision=1.000 recall=0.000 on_code=0/57
fitted calibration: TP=0 FP=0 TN=116 FN=4 precision=1.000 recall=0.000 on_code=0/33
fitted holdout: TP=0 FP=0 TN=125 FN=15 precision=1.000 recall=0.000 on_code=0/61
uncalibrated train: TP=12 FP=3 TN=205 FN=0 precision=0.800 recall=1.000 on_code=0/57
uncalibrated holdout: TP=0 FP=4 TN=121 FN=15 precision=0.000 recall=0.000 on_code=0/61
lexical holdout: TP=0 FP=5 TN=120 FN=15 precision=0.000 recall=0.000 on_code=0/61
control-stop holdout: TP=0 FP=2 TN=123 FN=15 precision=0.000 recall=0.000 on_code=0/61
verdict REFUTED: recall 0.000 < 0.350;
```

The run is deterministic: the fit has no clock and no random draws, and every value is an integer. `ergo test` in modules/tn1 runs `NarrationProbeHoldout`. That test fits the network again from the committed rows and checks four things: the hold-out shares no file with the fit's rows, the packed weights are within Budget (16384 bytes), on_code == 0 on all 61 hold-out code lines, and every comment row is counted.

## Hold-out confusion matrix (the fitted, calibrated network)

| | flagged | not flagged |
| --- | --- | --- |
| narration (15) | TP 0 | FN 15 |
| load-bearing (125) | FP 0 | TN 125 |
| code_line (61) | on_code 0 | 61 |

- precision 1.000 (by definition: nothing flagged), recall 0.000, on_code 0 of 61.
- Packed size: 9143 bytes, within the 16384-byte Budget (shape D=1 F=0 K=1 H=76, `words stop`).
- Lexical baseline: TP 0, FP 5, TN 120, FN 15, so precision 0.000 and recall 0.000. Abstaining "beats" it only because it makes no false flags.
- The control network (`NarrationControlStop`, already in testdata/vectors): TP 0, FP 2, so precision 0.000 and recall 0.000.

## The rows

Three files, one JSON row per line, made with the base's `scripts/tn1record`. Each row has a `label`, which is one of `narration`, `load_bearing` or `code_line`. It also has `source` (FILE:LINE at ef703535ac), the line's `text`, and `window`: the record's L items for lines i-1 to i+2, which is everything a network reads of line i. `at` gives the line's place in that window.

| file | rows | narration | load_bearing | code_line | drawn from |
| --- | --- | --- | --- | --- | --- |
| narration-train.jsonl | 277 | 12 | 208 | 57 | compiler/, modules/ (candidates 0..219) |
| narration-calibration.jsonl | 153 | 4 | 116 | 33 | compiler/, modules/ (candidates 220..339) |
| narration-holdout.jsonl | 201 | 15 | 125 | 61 | std/, examples/ (never read by the fit) |

- Candidates are in-body comments: the first line of a block of `//` lines whose record kind is `comment` (not doc or directive), with a code line directly under the block. Files whose path contains tn1, and `_test.ergo` files, were left out. Of 1260 candidates in compiler/ and modules/, 340 were drawn by a splitmix64 Fisher-Yates shuffle with seed 20261214. Of 494 in std/ and examples/, 140 were drawn the same way with seed 20261213.
- code_line rows come from two places: the code line under each of the first 40 hold-out candidates (20 for train, 10 for calibration), and every code line in the split's files that ends in a trailing comment. Those are the lines most likely to fool a comment rule.
- Disjointness: the hold-out shares no file with train or calibration. It does not even share a top-level tree. `NarrationProbeHoldout` checks this.
- One person labelled every row (the implementing agent), so there is no second rater. The rule: `narration` when everything the comment says can be read off the statement or short block under it, with no reason, contract, invariant, reference or fact the code does not show. Examples are "The cross axis." over `let (clo, chi, …) = if vertical {…}` and "Read a line, skipping the blank ones." over a scanning loop. Everything else is `load_bearing`. That includes test-case claims such as "Step never rejects." and labels that decode an index or magic number.
- Base rate: narration is rare in this repository: 15 of 140 sampled std/examples comments (10.7%) and 16 of 340 compiler/modules comments (4.7%).

## The model (fit.ergo)

The shape is fixed at 76 hidden units, each weight a trit and both scales 1:

- 64 units, one per shared word bit: a comment-only line with no comment above it and a code line under it, where bit w is in both the comment's content words and the code line's words. These are the same units as `narrationControl`.
- The gate unit alone.
- Two vocabulary units (v and -v over the comment's 64 content-word bits). Together they add v · bits.
- 9 units for the node kind the line below starts (branch, loop, call, …).

A comment-only line therefore scores OutBias + a·shared + g·gate + v·bits + t·starts, with 75 trits (a, g, v, t). Fit learns these trits by coordinate descent on the train rows only. The loss is hinge loss with narration rows weighted 3. Each of six passes tries every bias in -6..6, then tries each trit at -1, 0 and +1, keeping a value only when it lowers the loss.

The abstention threshold (OutBias) is chosen on the calibration rows only. It is the bias that flags the most narration rows while keeping calibration precision >= 0.800. If no bias flags any narration row at that precision, the network abstains, using the bias under which no line can score over 0. This is a split-conformal threshold, and here it abstained: no bias flags any of the 4 calibration narration rows at 0.800.

The guard against flagging code: SkipScale is set to one more than the most the vocabulary units can add on a line that is not comment-only (plus a positive bias), and the skip weights are -1 on blank, code, doc and directive lines. So no such line can score over 0, whatever the trits. The law `WeightsFlagOnlyCommentsByTheSum` holds this for drawn trits, biases and records. It also checks that `Run`'s score on a comment-only line equals the fit's sum.

## What the numbers say

- With its own threshold, the fit gets the training split right (precision 0.800, recall 1.000). On the hold-out it gets 0 of 15. It memorised the hashed bits of the training comments' words: with 12 positives and 64 buckets, each bucket is a mix of many words. The calibration split, from the same trees as training, already found nothing (0 of 4), which is why the threshold abstains.
- Word overlap with the next line is not narration in this corpus. The baseline's 5 flags and the control's 2 are all load-bearing comments that name what the line works on because they are about that line. TN1-PERSONAL found the same on the owner's TypeScript (precision 0.04).
- What the bar would need, as an inference not a measurement: a signal the record does not carry. Candidates are the comment's words compared with the identifiers of the statement under it (not 64 hashed buckets), and whether the comment adds a word the code does not have (a reason marker, a reference, a number). The 15 hold-out positives are too few to fit any learned rule and judge it at recall 0.350 with confidence: 6 hits would be needed. A rerun needs a larger labelled narration set first.
