# Changes since the seed

The seed (`toolchain/seed.lock`) is the last Go-built `ergo`. Since S1c, its `ergo fmt` is the formatter's oracle: `TestFormatAgreesWithSeed` (`internal/selfhostcheck`) formats the same inputs with the seed and with the tree, and fails on a difference. Each row below states one layout or diagnostic change made since the seed. Its first cell is a text of the seed's outcome or of the tree's, so the test allows an input whose outcome holds it. Two cases need no row, because they come from syntax the language gained after the seed:

- the seed refuses a source as a syntax error and the tree formats it;
- the seed's syntax error lies before the tree's.

A seed bump empties the table.

| Text | Change | Since |
| --- | --- | --- |
| `a composite literal mixes keyed and positional elements` | The Ergo parser reports this error at the element that mixes the two kinds. The Go parser reported it only when the literal closed, so it could stop at a later error first. | S2b (`compiler/syntax`) |
| `clear, delete, min, max` | An extern target may name Go's builtin `delete`, so the list in the error names it. | OPT7 (abb541786) |
| `unexpected character '~'` | `~` is a token since type sets (a constraint's `~T` member), so a stray `~` is a parse error at the same place (`expected …, found "~"`) where the seed's lexer refused the character. | CN ROW-PARAM r3 (e0878beb2) |
| `catch { case ` | A `catch` with one arm of at most one statement, written on one line, stays on that line; the seed broke it into the block form ([tooling.md, Formatter](../docs/tooling.md#formatter)). | RSI-MUT-SLICE-AND-PATTERNS item 6 |
| `the alternatives of a case are separated by commas` | `\|` separates a case's top-level alternatives as a comma does and gives the same pattern list ([grammar.md](../docs/spec/grammar.md), Nested alternatives), so the seed's S001 at `case A \| B:` is gone. | RSI-MUT-SLICE-AND-PATTERNS item 1 |
| `leadsto` | A machine law may be `leadsto` or `never leadsto`, so the parser's lists of what may follow a law's name or `never` name it. | X-LIVE (ab573b562) |
| `exit or fair` | A machine may declare `exit` and `fair`, so the list of a machine's fields names them. | X-LIVE (ab573b562) |
| `provides is gone` | The keyword `provides` is deleted: a context exposes every entry it binds, and the parser names the removal where the seed parsed the clause or stopped later. | RSI-SURFACE-DIET-KEYWORDS (e090aa5da) |
| `found "provides"` | With `provides` deleted, `context provides` is an error at `provides` (`expected "{" after context`). | RSI-SURFACE-DIET-KEYWORDS (e090aa5da) |
| `takes is gone` | The keyword `takes` is deleted (`own` before a parameter's type or an operation), and the parser names the removal where the seed formatted the source. | RSI-SURFACE-DIET-KEYWORDS (1d50c8ed4) |
