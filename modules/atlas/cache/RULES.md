| Rule | Law | File |
| --- | --- | --- |
| A text is derived at every boundary from the rows, the cursor and the budget; no earlier text is an input | CacheIsDerivedNeverCopied | cache.ergo |
| The same rows in any order give the same bytes | DeriveIsDeterministic | cache.ergo |
| Every line cites a live event at or before the cursor, and a row citing the future or seq 0 never shows | EveryLineCitesALiveEvent | cache.ergo |
| The boundary that follows a fact's superseding or retracting event shows the new value, never the stale one or the retracted key | NoSupersededLine | cache.ergo |
| The text fits the budget, keeps whole lines newest-cited first in the scope order session, thread, project, host, and when it drops lines ends with one "N more: cursor C" line naming the dropped count and the cursor; a budget too small for that line gives the empty text | WithinBudget | cache.ergo |
| A larger budget keeps every line a smaller budget keeps, in the same order | LargerBudgetKeepsTheSmaller | cache.ergo |
| A live row says to re-read its source, never its value | LiveFactsSayReRead | cache.ergo |
| An open question names the seq it was asked at, its age in events, and says re-ask exactly from ReAskAfter events on | OpenQuestionsCarryTheirAge | cache.ergo |
