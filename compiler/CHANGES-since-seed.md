# Changes since the seed

The seed (`toolchain/seed.lock`) is the last Go-built `ergo`. From S1c until RULESET v1, its `ergo fmt` was the formatter's oracle: `TestFormatAgreesWithSeed` (`internal/selfhostcheck`) formatted the same inputs with the seed and with the tree and failed on a difference not listed here. RULESET v1 replaced the layout (last row), and the test is deleted: the formatter's oracle is its laws (OneLayoutPerTree, Idempotent, TreePreserved and one fixture per rule in `compiler/format`; `TestSelfhostFormatLaws` on every input). A seed cut after RULESET v1 would only show that the seed formats like itself, so no test compares with it. The rows record the layout and diagnostic changes made since the seed.

| Text | Change | Since |
| --- | --- | --- |
| (every layout) | RULESET v1 ([ruleset](../docs/specs/formatting.md)): one layout per tree, width 100, groups break as Prettier's do, a selector chain never breaks, imports sorted, redundant parentheses removed. The seed's layout kept the source's line breaks. | FORMAT-RULESET-BUILD |

Earlier rows, from the seed comparison:

| Text | Change | Since |
| --- | --- | --- |
| `a composite literal mixes keyed and positional elements` | The Ergo parser reports this error at the element that mixes the two kinds. The Go parser reported it only when the literal closed, so it could stop at a later error first. | S2b (`compiler/syntax`) |
| `clear, delete, min, max` | An extern target may name Go's builtin `delete`, so the list in the error names it. | OPT7 (abb541786) |
| `unexpected character '~'` | `~` is a token since type sets (a constraint's `~T` member), so a stray `~` is a parse error at the same place (`expected …, found "~"`) where the seed's lexer refused the character. | CN ROW-PARAM r3 (e0878beb2) |
| `catch { case ` | A `catch` with one arm of at most one statement, written on one line, stays on that line; the seed broke it into the block form ([tooling.md, Formatter](../docs/tooling.md#formatter)). | RSI-MUT-SLICE-AND-PATTERNS item 6 |
| `the alternatives of a case are separated by commas` | `\|` separates a case's top-level alternatives as a comma does and gives the same pattern list ([grammar.md](../docs/spec/grammar.md), Nested alternatives), so the seed's S001 at `case A \| B:` is gone. | RSI-MUT-SLICE-AND-PATTERNS item 1 |
