# Receipt: examples ledger rows that name a law while a killer is the recorded cases

Read-only census over `examples/*/testdata/mutants.json` at head `18001567797219be60f17d8fd49b8cbae4ba0948` (the trial tip, 1800156779). No ledger is edited here: each ledger below becomes the edits of the `EXAMPLES-…-ITS-LEDGER-IS-KILLED-BY-ITS-LAWS` family.

A row is counted when its `rule` contains the name of a law declared under that example (matched as a whole identifier, so `WireAgreesWithOrigin` does not match law `Agrees`) and at least one entry of its `killers` begins `examples:` (the recorded cases). Of the counted rows, 415 have the recorded cases as their only killer; 8 also name another killer (listed at the end).

ledgers read: 117
rows whose rule names a law and whose killer is the recorded cases: 423

Heads that hold each ledger today: every ledger below is held at base head `18001567797219be60f17d8fd49b8cbae4ba0948`, except `examples/domain-search`, whose running unit holds it at head `1a6642838dd36f941b641f1501e807803d097816` (listed by reading at the base, not judged). `examples/lease-sync` has no root ledger among the 117: its ledger is split by head `7d02b550ab0b2fb7e584e566d3db7ec7a0573646` into `replica/`, `replica/server/` and `replica/page/`.

## Table

### examples/address-routes (17 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk8-print-search-unescaped` | ParsePrintRoundTrips | examples:address-routes |
| `fk8-empty-segments-kept` | PrintParseRoundTrips, SearchGoesToItsAddress | examples:address-routes |
| `fk8-files-rest-drops-tail` | ParsePrintRoundTrips | examples:address-routes |
| `fk8-unknown-is-home` | UnknownPathIsNotFound | examples:address-routes |
| `fk8-search-names-only` | SearchMatchesNameOrRole | examples:address-routes |
| `fk8-search-case-sensitive` | SearchMatchesNameOrRole | examples:address-routes |
| `fk8-history-keeps-six` | HistoryKeepsTheNewestDistinct | examples:address-routes |
| `fk8-history-keeps-repeats` | HistoryKeepsTheNewestDistinct | examples:address-routes |
| `fk8-empty-search-recorded` | HistoryKeepsTheNewestDistinct | examples:address-routes |
| `fk8-other-route-restarts` | NavigationSetsTheRoute | examples:address-routes |
| `fk8-people-keeps-field` | NavigationSetsTheRoute | examples:address-routes |
| `fk8-gn-goes-to-files` | ShortcutsNavigate | examples:address-routes |
| `fk8-typing-records` | TypingOnlyEdits | examples:address-routes |
| `fk8-empty-search-has-a-query` | SearchGoesToItsAddress | examples:address-routes |
| `fk8b-link-goes-home` | BackRestoresRoute | examples:address-routes |
| `fk8b-home-link-nested` | BackRestoresRoute | examples:address-routes |
| `ugb22-openat-not-opened` | BackRestoresRoute | examples:address-routes |

### examples/adventure (1 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `game-drop-keeps-carried` | AdventureModelTemporal, PathsAgree | examples/adventure/game:law:AdventurePaths.PathsAgree, examples/adventure/game:law:AdventureModelTemporal, examples:adventure |

### examples/canvas-scenes (14 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk12-ball-leaves-the-canvas` | BallsStayInBounds | examples:canvas-scenes |
| `fk12-drop-reuses-the-stream` | DropsDrawFromTheStream | examples:canvas-scenes |
| `fk12-clear-renumbers` | DropsDrawFromTheStream | examples:canvas-scenes |
| `fk12-unit-past-one` | DropsDrawFromTheStream | examples:canvas-scenes |
| `fk12-trail-one-too-long` | AFrameKeepsTheCrowd | examples:canvas-scenes |
| `fk12-four-births-a-frame` | AFrameKeepsTheCrowd | examples:canvas-scenes |
| `fk12-burst-half-circle` | ABurstFansOut | examples:canvas-scenes |
| `fk12-slider-rounds-down` | SlidersKeepTheirSteps | examples:canvas-scenes |
| `fk12-paused-flow-moves` | PausedTickIsIdentity | examples:canvas-scenes |
| `fk12-switch-to-paused-balls` | ActsReachTheShownScene | examples:canvas-scenes |
| `fk12-switch-restarts-the-stream` | SeedReplays | examples:canvas-scenes |
| `fk12b-frame-is-time-since-start` | FramesAreTheTimeBetween | examples:canvas-scenes |
| `fk12b-paused-frames-count` | APauseStopsTheCount | examples:canvas-scenes |
| `fk12b-pause-keeps-the-count` | APauseStopsTheCount | examples:canvas-scenes |

### examples/catalog (2 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `catalog-draft-not-retirable` | AlwaysRetirable | examples:catalog |
| `catalog-feed-too-shallow` | ReadsBack | examples:catalog |

### examples/counter-gui (3 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `x-gui-dec-below-zero` | NeverNegative | examples:counter-gui |
| `x-gui-step-above-100-taken` | BadStepIgnored | examples:counter-gui |
| `x-gui-reset-forgets-the-step` | ResetKeepsTheStep | examples:counter-gui |

### examples/counter-list (5 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk2-at-steps-every-row` | RowSignalTouchesOnlyItsRow | examples:counter-list |
| `fk2-remove-drops-the-rest` | RemoveKeepsTheOthers | examples:counter-list |
| `fk2-key-reused` | KeysAreUnique | examples:counter-list |
| `fk2-next-not-advanced` | KeysAreUnique | examples:counter-list |
| `fk2-counter-decrement-adds` | UndoesItself | examples:counter-list |

### examples/dash-gui (2 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `dash-play-skips-the-edge` | PlayPacesEachFrame | examples:dash-gui |
| `dash-play-never-holds` | PlayPacesEachFrame | examples:dash-gui |

### examples/deploys (1 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `dp-respond-not-json` | EveryRequestHasAStatus | examples:deploys, examples/deploys/api:EachFailureHasItsStatus |

### examples/domain-search (28 rows; held by running unit head 1a6642838dd36f941b641f1501e807803d097816; read at base head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fd1-offset-twice` | PageIsSliceOfWhole | examples:domain-search |
| `fd2-cache-cut-drops-settled` | CacheFollowsModel | examples:domain-search |
| `fd2-cache-cap-plus-one` | AtMostCapSettled | examples:domain-search |
| `fd2-cache-fresh-at-the-edge` | FreshInsideTheWindow | examples:domain-search |
| `fd2-cache-hit-renews-freshness` | HitKeepsFreshness | examples:domain-search |
| `fd2-cache-pending-evicted` | PendingNeverEvicted | examples:domain-search |
| `fd2-cache-hit-keeps-recency` | EvictsLeastRecent | examples:domain-search |
| `fd2-cache-late-settle-taken` | LateSettleRejected | examples:domain-search |
| `fd2-cache-cut-reuses-gen` | CutThenBeginIsNewGeneration | examples:domain-search |
| `fd2-route-length-not-printed` | ParsePrintRoundTrips | examples:domain-search |
| `fd2-route-available-dropped` | PrintParseIsCanonical | examples:domain-search |
| `fd2-route-invalid-tld-kept` | InvalidParamIsDefault | examples:domain-search |
| `fd2-route-unknown-path-lands` | UnknownPathIsNotFound | examples:domain-search |
| `fd2-window-short-of-viewport` | WindowCoversViewport | examples:domain-search |
| `fd2-window-grows-with-count` | StepWorkIsFlat, WindowIsBounded | examples:domain-search |
| `fd2-window-spacer-short` | SpacersSumToTotal | examples:domain-search |
| `fd2-window-overscan-wobbles` | WindowIsMonotone | examples:domain-search |
| `fd2-plan-ranges-overlap` | RangesNeverOverlap | examples:domain-search |
| `fd2-plan-stops-at-half` | PlanCoversWindow | examples:domain-search |
| `fd2-plan-top-five` | FirstIsFourThenFiftySix | examples:domain-search |
| `fd2-plan-price-pages` | PriceOrderLoadsWhole | examples:domain-search |
| `fd2-plan-asks-loaded-again` | PlanEnds | examples:domain-search |
| `fd2-plan-steps-grow` | StepWorkIsFlat | examples:domain-search |
| `fd3-nodebounce` | BurstMakesOneSearch | examples:domain-search |
| `fd3-index-on-scroll` | ScrollKeepsIndex | examples:domain-search |
| `api-explore-transport-drops-field` | ExploreRegistryTransports | examples:domain-search |
| `api-explore-handler-commits-before-validate` | ExploreRegistryTransports | examples:domain-search |
| `domain-search-route-print-omits-alphabetical-sort` | NonDefaultOrderPrintsCanonicalSortParam | examples:domain-search |

### examples/echo-chat (9 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk14-broken-takes-a-late-open` | ReconnectIsAFreshEntry | examples:echo-chat |
| `fk14-blank-sent` | SendOnlyWhenOnline | examples:echo-chat |
| `fk14-untrimmed-send` | SendOnlyWhenOnline | examples:echo-chat |
| `fk14-close-is-a-failure` | DisconnectReleasesTheConnection | examples:echo-chat |
| `fk14-failure-reason-changed` | DisconnectReleasesTheConnection | examples:echo-chat |
| `fk14-received-as-mine` | ConversationKeepsOrder | examples:echo-chat |
| `fk14-echo-release-keeps-the-line` | ClosedLineTakesNoSend | examples:echo-chat |
| `fk14b-timeout-keeps-the-line` | DisconnectReleasesTheConnection | examples:echo-chat |
| `fk14b-timeout-online` | DisconnectReleasesTheConnection | examples:echo-chat |

### examples/events (3 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `events-bytes-keeps-last` | AddIsOrderFree | examples:events |
| `events-closed-uncounted` | AddCountsEach | examples:events |
| `events-open-ignores-failed` | GeneratedIsBalanced | examples:events |

### examples/fetchpool (6 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `x8-fetchpool-admit-reads-then-writes` | AdmissionSpendsOne | examples/fetchpool/cmd/fetchpool:TwoWorkersShareTheBudget, examples:fetchpool |
| `X-L8 read changes on a repeated lend` | ReadIsRepeatable | examples:fetchpool |
| `X-L8 admission spends no permit` | AdmissionSpendsOne | examples:fetchpool |
| `X-L8 machine start changes identity` | StartKeepsNumber | examples:fetchpool |
| `X-L8 provider returns wrong connection` | KeepsNumber | examples:fetchpool |
| `fetchpool-retry-forgets-last-error` | OpenWithRetryReturnsLastErrorUnderFaulty | examples:fetchpool |

### examples/fieldnotes (7 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fieldnotes-feed-title-unescaped` | FeedIsWellFormed | examples:fieldnotes |
| `fieldnotes-feed-not-listed` | EveryPageIsListed | examples:fieldnotes |
| `fieldnotes-feed-other-host` | HrefParses | examples:fieldnotes |
| `fieldnotes-slug-keeps-case` | SlugIsItsOwn | examples:fieldnotes |
| `fieldnotes-paragraph-line-dropped` | FormatThenRead | examples:fieldnotes |
| `fieldnotes-memory-read-other` | ListedEntriesRead | examples:fieldnotes |
| `fieldnotes-memory-unordered` | ListIsNewestFirst | examples:fieldnotes |

### examples/gallery (13 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk9-reload-while-loading` | CatalogueLoadsOncePerVisit | examples:gallery |
| `fk9-gallery-stay-loads` | CatalogueLoadsOncePerVisit | examples:gallery |
| `fk9-stay-always-refetches` | StayRefetchesOnlyOnIdChange | examples:gallery |
| `fk9-stale-answer-taken` | AStaleAnswerForAnotherIdIsIgnored | examples:gallery |
| `fk9-log-unbounded` | LogKeepsTheLastTwenty | examples:gallery |
| `fk9-studio-parses-home` | RoutesRoundTrip | examples:gallery |
| `fk9c-short-draft-unsaved` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-no-exit` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-save-outside-studio` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-save-empty-draft` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-key-is-enter` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-studio-restay-enters` | LeavingStudioAlwaysSaves | examples:gallery |
| `fk9g1-click-is-emit` | LeavingStudioAlwaysSaves | examples:gallery |

### examples/gent (33 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `gent-e1-results-out-of-order` | InterruptReturnsToIdle | examples:gent |
| `gent-e1-interrupt-drops-a-result` | InterruptReturnsToIdle | examples:gent |
| `gent-e1-retry-with-draft` | NoRetryAfterFirstDelta | examples:gent |
| `gent-e1-scripted-cut-is-a-turn` | TruncatedIsNotATurn | examples:gent |
| `gent-e1-replay-loses-limits` | ReplayIsTheRun | examples:gent |
| `gent-e1-tree-lets-dotdot-out` | LeavingEscapes | examples:gent |
| `gent-e1-frame-too-tall` | FrameFitsWindow | examples:gent |
| `gent-e1-esc-ignored-while-waiting` | EveryStateShowsItsExit | examples:gent |
| `gent-e1-reply-marked-as-user` | KindsLookDifferent | examples:gent |
| `gent-e1-stream-doubles-a-piece` | StreamJoinsToComplete | examples:gent |
| `gent-e1-tree-dir-without-slash` | ListedIsThere | examples:gent |
| `gent-e1-frame-shows-the-head` | TailIsVisible | examples:gent |
| `gent-e1-one-step-too-many` | StepsAreBounded | examples:gent |
| `gent-e1-result-names-no-call` | TranscriptIsWellFormed | examples:gent |
| `gent-e1-never-retries` | RetriesWait | examples:gent |
| `gent-e2-gate-allows-shell` | ShellRunsOnlyApproved | examples:gent |
| `gent-e2-decline-runs` | DenyIsToldNotRun | examples:gent |
| `gent-e2-schema-key-renamed` | ParseReadsWhatSchemaNames | examples:gent |
| `gent-e2-bound-cuts-a-rune` | ResultsAreBounded | examples:gent |
| `gent-e2-workdir-trusts-the-root` | LeavingEscapes | examples:gent |
| `gent-e2-unknown-is-the-first-tool` | UnknownNameIsTyped | examples:gent |
| `gent-home-goes-to-the-end` | HomeThenTypeIsFirst | examples:gent |
| `gent-end-ignored` | EndThenTypeIsLast | examples:gent |
| `gent-right-runs-off-the-text` | CursorStaysOnTheText | examples:gent |
| `harness-e4-wrap-drops-the-break` | WrapLosesNothing | examples:gent |
| `harness-e4-scroll-past-the-first-line` | ScrollStaysInRange | examples:gent |
| `harness-e4-output-pulls-a-scrolled-view` | ScrolledUpStays | examples:gent |
| `harness-e4-backspace-at-the-start-deletes` | TypeThenBackspaceIsNoChange | examples:gent |
| `harness-e4-changes-skip-a-shrunk-line` | ChangedLinesRedrawTheFrame | examples:gent |
| `harness-e4-resume-reenters-running` | ResumeRunsNothingTwice | examples:gent |
| `harness-e4-paste-keeps-line-feeds` | PasteIsTyping | examples:gent |
| `harness-e4b-spin-off-the-clock` | SpinIsTheClock | examples:gent |
| `gent-chat-began-always-overwrites-since` | BeganResetsSinceOnlyWhenEnteringWork | examples:gent |

### examples/jsonparse (23 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `jsonparse-pointer-escapes-slash-first` | PointersReachTheirPlaces | examples:jsonparse |
| `jsonparse-pointer-tilde-one-is-tilde` | PointersReachTheirPlaces | examples:jsonparse |
| `jsonparse-quote-keeps-backslash` | PrintParsesBack | examples:jsonparse |
| `jsonparse-escape-b-is-form-feed` | PrintParsesBack | examples:jsonparse |
| `jsonparse-zero-takes-digits` | ZeroEndsItsInteger | examples:jsonparse |
| `jsonparse-exponent-takes-no-sign` | ExponentTakesASign | examples:jsonparse |
| `jsonparse-zero-takes-no-fraction` | FractionFollowsZero | examples:jsonparse |
| `jsonparse-workload-raw-tab` | DocumentIsJSON | examples:jsonparse |
| `flattree-flat-span-keeps-escape` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-intern-forgets` | KeysAreInterned | examples:jsonparse |
| `flattree-flat-array-depth-short` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-keys-counted-twice` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-object-keeps-last-member` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-array-keeps-last-item` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-false-is-true` | ViewRoundTrips | examples:jsonparse |
| `flattree-flat-number-short` | FlatEqualsTree | examples:jsonparse |
| `flattree-flat-view-number-len-is-offset` | ViewRoundTrips | examples:jsonparse |
| `flattree-flat-pointer-first-member-only` | PointersReachTheTreesPlaces | examples:jsonparse |
| `flattree-flat-root-is-first` | ChildrenStayInside | examples:jsonparse |
| `flattree-tree-stats-bools-twice` | FlatEqualsTree | examples:jsonparse, examples/jsonparse/flat:law:FlatEqualsTree |
| `flat-return-is-no-space` | GeneratedDocumentsReadAsBuilt | examples:jsonparse, examples/jsonparse/agree:law:GeneratedDocumentsReadAsBuilt |
| `flat-index-one-past-the-end` | GeneratedDocumentsReadAsBuilt | examples:jsonparse, examples/jsonparse/agree:law:MissingPointersAgreeAcrossBothTrees, examples/jsonparse/agree:law:GeneratedDocumentsReadAsBuilt |
| `jsonparse-agree-object-missing-pointer-ignored` | MissingPointersAgreeAcrossBothTrees | examples:jsonparse |

### examples/kvstore (1 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `kvstore-concurrent-lost-update` | TableConcurrentLinearizableLaw | examples:kvstore |

### examples/limiter (1 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `hcu-rpc-drops-retry-after` | RetryAfterIsExact | examples:limiter |

### examples/mdhtml (16 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `mdhtml-escape-keeps-lt` | EscapeHasNoMarkup | examples:mdhtml |
| `mdhtml-unescape-keeps-amp` | EscapeRoundTrip | examples:mdhtml |
| `mdhtml-href-lets-javascript-through` | HrefIsSafe | examples:mdhtml |
| `mdhtml-escapable-skips-the-first-range` | EscapedPunctuationIsText | examples:mdhtml |
| `mdhtml-code-span-strips-one-side` | CodeSpanKeepsText | examples:mdhtml |
| `mdhtml-emphasis-never-strong` | EmphasisNests | examples:mdhtml |
| `mdhtml-list-items-never-loosen` | TightListsHaveNoParagraphs | examples:mdhtml |
| `mdhtml-labels-do-not-fold` | DefinitionsAnywhere | examples:mdhtml |
| `mdhtml-bad-reference-is-its-number` | EntitiesAreTheirText | examples:mdhtml |
| `mdhtml-keywords-drop-a-space` | KeywordsMarkEachKeyword | examples:mdhtml |
| `mdhtml-keyword-class` | KeywordsMarkEachKeyword | examples:mdhtml |
| `mdhtml-tag-block-keeps-the-blank` | TagsEndAtABlankLine | examples:mdhtml |
| `mdhtml-marker-ends-before` | MarkersEndWithTheLine | examples:mdhtml |
| `mdhtml-tag-block-ends-at-any-line` | NoMarkerStays | examples:mdhtml |
| `mdhtml-workload-has-no-quote` | DocumentHasEveryBlock | examples:mdhtml |
| `mdhtml-safe-mode-keeps-data-text` | HrefIsSafe | examples:mdhtml |

### examples/permit-wizard (16 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk7-day-trip-packs` | DayTripsSkipSupplies | examples:permit-wizard |
| `fk7-day-trip-back-to-supplies` | DayTripsSkipSupplies | examples:permit-wizard |
| `fk7-file-without-leader` | ReviewGatesFile | examples:permit-wizard |
| `fk7-filing-drops-allowance` | ReviewGatesFile | examples:permit-wizard |
| `fk7-cancel-misses-review` | CancelFromEveryOpenStep | examples:permit-wizard |
| `fk7-cancel-forgets-kind` | CancelFromEveryOpenStep | examples:permit-wizard |
| `fk7-edit-clears-grant` | EditClearsOnlyARefusal | examples:permit-wizard |
| `fk7-code-case-sensitive` | CodesIgnoreCaseAndSpace | examples:permit-wizard |
| `fk7-code-untrimmed` | CodesIgnoreCaseAndSpace | examples:permit-wizard |
| `fk7-filing-quick` | FilingTakesASecond | examples:permit-wizard |
| `fk7-filing-never-answered` | Confirms | examples:permit-wizard |
| `fk7-confirm-wrong-id` | FilingTakesASecond | examples:permit-wizard |
| `fk7-log-keeps-one-more` | LogKeepsTheNewest | examples:permit-wizard |
| `fk7-ignored-ends-the-entry` | IgnoredIsAStay | examples:permit-wizard |
| `fk7b-review-back-files` | ScreenOffersOnlyTransitions | examples:permit-wizard |
| `fk7b-file-enabled-unagreed` | ScreenOffersOnlyTransitions | examples:permit-wizard |

### examples/pipeline (31 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `px1-decide-cancels-closed` | ClosedIsFinal | examples:pipeline |
| `px1-evolve-drops-pass` | StagesPassInOrder | examples:pipeline |
| `px1-board-two-columns` | BoardIsFoldOfEvents | examples:pipeline |
| `px1-board-keeps-retried` | BoardIsFoldOfEvents | examples:pipeline |
| `px1-retry-gives-up-early` | GivesUpAfterAttempts | examples:pipeline |
| `px1-retry-order-number` | GivesUpAfterAttempts, WaitsItsBackoff | examples:pipeline |
| `px1-retry-timer-half` | WaitsItsBackoff | examples:pipeline |
| `px1-notify-failed-stage` | OneNoticePerEnd | examples:pipeline |
| `px1-flaky-counts-calls` | Repeatable | examples:pipeline |
| `px1-handle-keeps-state` | HandleFoldsItsEvents | examples:pipeline |
| `px1-offline-passes` | SceneAgreesWithStory | examples:pipeline |
| `px1-desk-last-first` | SceneAgreesWithStory | examples:pipeline |
| `px2-server-maps-rejection` | Agrees, SurfacesAgree | examples:pipeline |
| `px2-cli-drops-flag` | Agrees, ArgsRoundTrip, SurfacesAgree | examples:pipeline |
| `px3-cancel-sends-retry` | SurfacesAgree | examples:pipeline |
| `px3-rejection-not-shown` | ReplyIsShown | examples:pipeline |
| `px3-stale-board` | HeldTryShowsRunningThenPassed, SurfacesAgree | examples:pipeline |
| `px3-running-not-shown` | HeldTryShowsRunningThenPassed | examples:pipeline |
| `px3-busy-not-shown` | HeldAskShowsSendingThenReceipt | examples:pipeline |
| `pxlog-board-skips-record` | BoardFollowsTheLog | examples:pipeline |
| `dk5-keep-loses-receipt` | CommandKeepsTheWait | examples:pipeline |
| `dk5-hosted-stay-commits` | CommandKeepsTheWait | examples:pipeline |
| `dk5-evolve-retry-same-try` | RecoverAgrees, RestartMidStage | examples:pipeline |
| `dk5-evolve-failure-keeps-busy` | RecoverAgrees | examples:pipeline |
| `dk5-evolve-stop-keeps-job` | RecoverAgrees | examples:pipeline |
| `px6-stack-reuses-id` | StackConverges | examples:pipeline |
| `px6-server-port-not-given` | ServerListensOnTheOutputsPort | examples:pipeline |
| `pc-close-leaves-the-actor` | CloseStopsTheActor | examples:pipeline |
| `pc-id-field-adds-newline` | HeldAskShowsSendingThenReceipt | examples:pipeline |
| `pl-late-view` | SurfacesAgree | examples:pipeline |
| `pipeline-run-forward-queued-resubmits` | ForwardAdvancesToTerminalAndThenFailsClosed | examples:pipeline |

### examples/query-table (16 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk10-descending-encoded-ascending` | EncodeDecodeRoundTrips | examples:query-table |
| `fk10-period-not-encoded` | EncodeDecodeRoundTrips | examples:query-table |
| `fk10-bad-direction-keeps-column` | InvalidParamBecomesDefault | examples:query-table |
| `fk10-sorting-extra-parts` | InvalidParamBecomesDefault | examples:query-table |
| `fk10-any-path-is-the-table` | OnlyTheRootIsTheTable | examples:query-table |
| `fk10-last-param-counts` | EncodeDecodeRoundTrips | examples:query-table |
| `fk10-click-other-keeps-direction` | ClicksCycleTheSorting | examples:query-table |
| `fk10-descending-click-sticks` | ClicksCycleTheSorting | examples:query-table |
| `fk10-diet-filter-ignored` | RowsAreTheMatches | examples:query-table |
| `fk10-descending-unstable` | RowsAreTheMatches | examples:query-table |
| `fk10-lost-controls-kept` | UrlIsAFunctionOfTheControls | examples:query-table |
| `fk10b-pick-keeps-open` | AListChoiceIsTheTableChoice, OnlyAPickSelects | examples:query-table |
| `fk10b-escape-selects` | OnlyAPickSelects | examples:query-table |
| `fk10b-active-past-the-end` | ActiveStaysInTheList | examples:query-table |
| `fk10b-no-focus-back` | AListChoiceIsTheTableChoice | examples:query-table |
| `fk10b-period-off-by-one` | AListChoiceIsTheTableChoice | examples:query-table |

### examples/regex (19 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `RC1-priority-reversed` | CapturesAgree | examples:regex |
| `RC1-history-last-only` | CapturesAgree | examples:regex |
| `RC1-find-first-accept` | CapturesAgree | examples:regex |
| `RC1-find-keeps-lower` | CapturesAgree | examples:regex |
| `RC1-closure-dedup` | TagWorkIsBounded | examples:regex |
| `RC1-reference-optional-required` | CapturesAgree | examples/regex/nfa:law:CapturesAgree, examples:regex |
| `RC1-occurrences-last-only` | CapturesAgree | examples:regex |
| `RC1-duplicate-equal-admitted` | CapturesAgree | examples:regex |
| `RC1-groups-read-copies` | CapturesAgree | examples:regex |
| `RC1-parallel-admitted` | CapturesAgree | examples:regex |
| `RC1-outer-descends` | CapturesAgree | examples:regex |
| `RC1-digit-literal` | RoundTrip | examples:regex |
| `RC1-count-extra-copy` | RoundTrip | examples:regex |
| `R2-whole-iterator-value` | LinesAgree | examples:regex |
| `R2-stale-frontier` | WorkspaceAgreesWithReferences | examples:regex |
| `R2-reallocate` | WorkspaceReusesStorage | examples:regex |
| `R2-yield-stop` | LinesStop | examples:regex |
| `R1-rescan` | SearchTransitionsAreLinear | examples:regex |
| `nou-regex-empty-class-witness` | EmptyClassHasNoWitness | examples:regex |

### examples/respd (6 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `resp-parse-accepts-short-bulk` | BulkTakesItsLength, SplitAnywhereParsesTheSame | examples:respd |
| `lease-release-ignores-token` | ReleaseNeedsTheToken | examples:respd |
| `lease-token-reset-on-expiry` | TokensRise | examples:respd |
| `memory-expiry-holds-at-its-time` | ExpiredIsMissing | examples:respd |
| `decimal-accepts-leading-zero` | DecimalReadsItsText | examples:respd |
| `respd-command-bulks-ignores-non-bulk-item` | NonBulkArrayFramesParseAsProtocolInvalid | examples:respd |

### examples/router (1 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `mq-router-told-emits` | HostSeesItsEntry | examples:router |

### examples/runtime-faults (24 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk13-patch-run-kept` | EachWorkloadWarnsItsPhase, StepFollowsTheModel | examples:runtime-faults |
| `fk13-clear-unmounts` | StepFollowsTheModel | examples:runtime-faults |
| `fk13-clear-keeps-busy` | StepFollowsTheModel | examples:runtime-faults |
| `fk13-warning-keeps-busy` | StepFollowsTheModel | examples:runtime-faults |
| `fk13-id-kept` | EachWorkloadWarnsItsPhase, StepFollowsTheModel | examples:runtime-faults |
| `fk13-log-uncut` | StepFollowsTheModel | examples:runtime-faults |
| `fk13-ops-is-view` | EachWorkloadWarnsItsPhase, StepFollowsTheModel | examples:runtime-faults |
| `fk13-other-counter-logged` | StepFollowsTheModel | examples:runtime-faults |
| `fk13-trigger-lost` | EachWorkloadWarnsItsPhase, StepFollowsTheModel | examples:runtime-faults |
| `fk13-view-bound-high` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-patch-bound-high` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-burst-short` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-written-unbounded` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-view-work-commits` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-half-the-dependencies` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-rows-never-again` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-empty-log-silent` | EachWorkloadWarnsItsPhase | examples:runtime-faults |
| `fk13-step-calm` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13-no-reload` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13-report-silent` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13b-reason-not-shown` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13b-report-wrong-signal` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13b-report-no-reason` | CrashShowsTheCrashView | examples:runtime-faults |
| `fk13b-view-bound-under-the-rows` | EachWorkloadWarnsItsPhase | examples:runtime-faults |

### examples/scoped-engine (8 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk6-stop-stays` | ReleasesEqualAcquires | examples:scoped-engine |
| `fk6-started-enters` | ReleasesEqualAcquires | examples:scoped-engine |
| `fk6-ready-reboots` | OneBootPerStart | examples:scoped-engine |
| `fk6-square-of-the-old-count` | ComputeNeedsAnEngine | examples:scoped-engine |
| `fk6-lease-not-held` | ReleasesEqualAcquires | examples:scoped-engine |
| `fk6-pool-one-id` | HeldEnginesAreDistinct | examples:scoped-engine |
| `fk6-release-uncounted` | ReleasesEqualAcquires | examples:scoped-engine |
| `fk6b-start-labelled-stop` | ScreenIsTheLivePanel | examples:scoped-engine |

### examples/signup-form (12 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk5-name-edit-enters` | StaleCheckIsDropped | examples:signup-form |
| `fk5-email-edit-stays` | StaleCheckIsDropped | examples:signup-form |
| `fk5-note-edit-clears-name` | EditClearsThatFieldsError | examples:signup-form |
| `fk5-note-edit-resets-stage` | EditClearsThatFieldsError | examples:signup-form |
| `fk5-edit-while-sending` | EditClearsThatFieldsError | examples:signup-form |
| `fk5-submit-while-checking` | SubmitOnlyWhenAllValid | examples:signup-form |
| `fk5-submit-while-sending` | SubmitOnlyWhenAllValid | examples:signup-form |
| `fk5-name-required` | SubmitOnlyWhenAllValid | examples:signup-form |
| `fk5-memory-admin-case` | TakenIgnoresCase | examples:signup-form |
| `fkre-email-ascii-space` | EmailIsThePattern | examples:signup-form |
| `fkre-domain-any-rune-for-dot` | EmailIsThePattern | examples:signup-form |
| `signup-form-checked-overwrites-invalid-email` | StaleCheckedSignalIsIgnoredWhenNotChecking | examples:signup-form |

### examples/stopwatch (6 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk1-start-while-running-reenters` | ShownIsClockElapsed | examples:stopwatch |
| `fk1-format-minutes-wrap` | FormatReadsBack | examples:stopwatch |
| `fkg1g5-start-click-forgets-the-time` | ClickThenWorkIsThePress | examples:stopwatch |
| `fkg1g5-starting-reads-a-stop` | ClickThenWorkIsThePress | examples:stopwatch |
| `fkg1g5-stopping-has-no-work` | ClickThenWorkIsThePress | examples:stopwatch |
| `fkg1g5-stop-keeps-the-last-tick` | ClickThenWorkIsThePress | examples:stopwatch |

### examples/tally-board (5 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `tally-count-past-limit` | Explored | examples:tally-board |
| `tally-load-never-settles` | Explored | examples:tally-board |
| `tally-duplicate-button-name` | Explored | examples:tally-board |
| `tally-back-after-delete-defect` | Explored | examples:tally-board |
| `tally-board-add-allows-past-max-items` | AddItemCapsAtMaxItemsAndAllocatesUniqueIDs | examples:tally-board |

### examples/task-board (16 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk11-key-not-between` | BetweenIsStrictlyBetween | examples:task-board |
| `fk11-insert-key-ignores-next` | SortKeysStrictlyIncrease | examples:task-board |
| `fk11-past-the-end-lands-on-top` | ReorderIsAPermutation | examples:task-board |
| `fk11-move-to-no-column-drops-the-card` | ReorderIsAPermutation | examples:task-board |
| `fk11-threshold-inclusive` | DragStartsPastTheThreshold | examples:task-board |
| `fk11-blank-title-added` | NewCardFollowsTheForm | examples:task-board |
| `fk11-form-stays-open` | NewCardFollowsTheForm | examples:task-board |
| `fk11-drop-not-saved` | KeyboardDropEqualsPointerDrop | examples:task-board |
| `fk11-shelf-forgets` | LoadGivesTheLastSave | examples:task-board |
| `fkw-board-malformed-unnamed` | ACutFileIsNamed | examples:task-board |
| `fk11b-lower-half-ignored` | PointerDropLandsWhereShown | examples:task-board |
| `fk11b-no-placeholder` | PointerDropLandsWhereShown | examples:task-board |
| `fk11b-placeholder-counts-the-held-card` | PointerDropLandsWhereShown | examples:task-board |
| `fk11b-release-ignored` | PointerDropLandsWhereShown | examples:task-board |
| `fk11b-silent-live-region` | PointerDropLandsWhereShown | examples:task-board |
| `fk11b-card-runs-every-pass` | AMoveRunsNoCard | examples:task-board |

### examples/timetable (7 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `T6 a skipped wall time leaves before the gap` | LeavesOnItsDay | examples:timetable |
| `T6 a wall time shown twice leaves the second time` | LeavesOnItsDay | examples:timetable |
| `T6 departures miss the trains of two days before` | EveryCallIsListed | examples:timetable |
| `T6 departures out of time order` | DeparturesAreOnTheDay | examples:timetable |
| `T6 a delay on the way moves nothing` | DelayMovesTheRest | examples:timetable |
| `T6 a running train is cancelled` | CancelOnlyBeforeLeaving, NeverGoesBack | examples:timetable |
| `T6 the picker shows a week too many` | WeeksFollowOneAnother | examples:timetable |

### examples/todo-gui (4 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `x-gui-flip-keeps-the-count` | LeftCountsOpenItems | examples:todo-gui |
| `x-gui-remove-keeps-the-count` | AddThenRemoveRestores | examples:todo-gui |
| `x-gui-clear-keeps-done` | ClearDoneKeepsOpen | examples:todo-gui |
| `x-gui-blank-added` | BlankAddsNothing | examples:todo-gui |

### examples/toktree (5 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `toktree-start-after-scan` | StartsAdvance | examples:toktree |
| `toktree-close-is-punct` | BracketsAreTheirOwnTokens, GroupsAreOpens | examples:toktree |
| `toktree-group-keeps-stack` | OneParentRootLast | examples:toktree |
| `toktree-comment-is-leaf` | GroupsAreOpens | examples:toktree |
| `toktree-unclosed-group-dropped` | GroupsAreOpens | examples:toktree |

### examples/tomlparse (6 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `tomlparse-set-twice-is-a-clash` | RedefinedKeysFail, SetOnlyOnce | examples:tomlparse |
| `tomlparse-pass-ignores-the-last-table` | PrintParsesBack | examples:tomlparse |
| `tomlparse-escape-b-is-form-feed` | PrintParsesBack | examples:tomlparse |
| `tomlparse-2000-is-no-leap-year` | PrintParsesBack | examples:tomlparse |
| `tomlparse-keys-never-quoted` | PrintParsesBack | examples:tomlparse |
| `tomlparse-keys-not-indexed` | PrintParsesBack, RedefinedKeysFail | examples:tomlparse |

### examples/transfers (7 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk4-restart-from-sent` | RestartOnlyFromCancelled | examples:transfers |
| `fk4-timer-one-mb-late` | ArrivesAfterTheWholeFile | examples:transfers |
| `fk4b-registry-tie` | ShapesAgree | examples:transfers |
| `fk4b-view-latest-first` | ShapesAgree | examples:transfers |
| `fk4b-view-restart-labelled-cancel` | ShapesAgree | examples:transfers |
| `fk4c-same-key-drops-state` | ShapesAgree | examples:transfers |
| `transfers-registry-wait-completes-strictly-before-now` | WaitCompletesDueJobsInDeadlineThenStartOrder | examples:transfers |

### examples/triage (2 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `triage-severity-no-tiebreak` | LineBreaksTies | examples:triage |
| `triage-severity-ascending` | MoreSevereFirst | examples:triage |

### examples/twig (8 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `twig-infix-binds-right` | PrintParsesBack | examples:twig |
| `twig-end-token-at-line-start` | TokensStandInOrder | examples:twig |
| `twig-backslash-never-escapes` | EscapesReturn | examples:twig |
| `twig-plain-byte-changed` | PlainBytesAreThemselves | examples:twig |
| `twig-escaped-quote-stays-escaped` | EscapedQuoteStaysOpen | examples:twig |
| `twig-slots-never-advance` | SlotsFitTheirFrames | examples:twig |
| `twig-every-name-declared-twice` | ResolvesSome | examples:twig |
| `twig-remainder-subtracts` | ArithmeticAgreesWithModel | examples:twig |

### examples/vt (29 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `vtgap-csi-run-last-param` | FastPathMatchesStep | examples:vt |
| `vtgap-csi-run-keeps-too-many` | FastPathMatchesStep | examples:vt |
| `vtgap-csi-run-no-clamp` | FastPathMatchesStep | examples:vt |
| `dt1-csi-param-colon` | StepMatchesTable | examples:vt |
| `dt1-class-sub-not-cancel` | StepMatchesTable | examples:vt |
| `dt1-params-unbounded` | ParamsStayBounded | examples:vt |
| `dt1-params-limit-low` | ParamsReachTheLimit | examples:vt |
| `dt1-intermediates-limit-low` | IntermediatesReachTheLimit | examples:vt |
| `dt1-fast-text-takes-backspace` | FastPathMatchesStep | examples:vt |
| `dt1-fast-osc-takes-bel` | FastPathMatchesStep | examples:vt |
| `dt1-utf8-reset-per-piece` | SplitDoesNotMatter | examples:vt |
| `dt2-style-never-freed` | StylesAreCounted | examples:vt |
| `dt2-pen-not-counted` | ScreenMatchesPlain | examples:vt |
| `dt2-styled-flag-missing` | StylesAreCounted | examples:vt |
| `dt2-clear-skips-release` | StylesAreCounted | examples:vt |
| `dt2-history-limit-early` | ScreenMatchesPlain | examples:vt |
| `dt2-ring-spare-pages` | ScrollbackIsBounded | examples:vt |
| `dt2-grow-every-push` | ScrollbackIsBounded | examples:vt |
| `dt2-print-pending-always` | ScreenMatchesPlain | examples:vt |
| `dt2-split-misses-head` | ScreenMatchesPlain | examples:vt |
| `dt2-shift-down-skips-top` | ScreenMatchesPlain | examples:vt |
| `dt2-free-id-stale-style` | ScreenMatchesPlain | examples:vt |
| `dt2-reset-keeps-pen` | ScreenMatchesPlain | examples:vt |
| `dt2-ich-keeps-orphans` | ScreenMatchesPlain | examples:vt |
| `dt2-cell-part-overlaps` | CellFieldsRoundTrip | examples:vt |
| `dt2-width-first-wide` | WidthTableMatchesRanges | examples:vt |
| `dt2-history-two-pages` | HistoryDropsOldestPage | examples:vt |
| `dt2-dch-keeps-orphans` | ScreenMatchesPlain | examples:vt |
| `dt2-erase-no-split` | ScreenMatchesPlain | examples:vt |

### examples/weather (10 rows; head 18001567797219be60f17d8fd49b8cbae4ba0948)

| row | law named in rule | killer(s) |
| --- | --- | --- |
| `fk3-edit-reenters` | EditOnlyChangesTheDraft | examples:weather |
| `fk3-submit-while-loading-reasks` | ReadyShowsLatestAsk | examples:weather |
| `fk3-memory-notfound-zip` | NotFoundNamesTheZip | examples:weather |
| `fk3-web-asks-no-name` | FetchGivesTheReport | examples:weather, examples/weather/web:law:FetchGivesTheReport |
| `fk3-web-round-down` | FetchGivesTheReport | examples:weather |
| `fk3-web-404-unavailable` | HTTPFailureFails | examples:weather |
| `fk3-web-no-results-loses-zip` | NotFoundNamesTheZip | examples:weather |
| `fk3-web-search-at-forecast` | FetchGivesTheReport | examples:weather |
| `fk3b-matched-loading-text` | BoundaryIsTheMatch | examples:weather |
| `weather-openmeteo-empty-results-returns-unavailable` | OpenMeteoMapsGeocodingAndForecastResponses | examples:weather |

## The 8 rows that also name another killer

These rows' killer list contains `examples:<program>` beside a law or test; they are included by the screen above and marked here so the family can decide whether the named law is already their killer.

- `examples/adventure` `game-drop-keeps-carried`: examples/adventure/game:law:AdventurePaths.PathsAgree, examples/adventure/game:law:AdventureModelTemporal, examples:adventure (law named in rule: AdventureModelTemporal, PathsAgree)
- `examples/deploys` `dp-respond-not-json`: examples:deploys, examples/deploys/api:EachFailureHasItsStatus (law named in rule: EveryRequestHasAStatus)
- `examples/fetchpool` `x8-fetchpool-admit-reads-then-writes`: examples/fetchpool/cmd/fetchpool:TwoWorkersShareTheBudget, examples:fetchpool (law named in rule: AdmissionSpendsOne)
- `examples/jsonparse` `flattree-tree-stats-bools-twice`: examples:jsonparse, examples/jsonparse/flat:law:FlatEqualsTree (law named in rule: FlatEqualsTree)
- `examples/jsonparse` `flat-return-is-no-space`: examples:jsonparse, examples/jsonparse/agree:law:GeneratedDocumentsReadAsBuilt (law named in rule: GeneratedDocumentsReadAsBuilt)
- `examples/jsonparse` `flat-index-one-past-the-end`: examples:jsonparse, examples/jsonparse/agree:law:MissingPointersAgreeAcrossBothTrees, examples/jsonparse/agree:law:GeneratedDocumentsReadAsBuilt (law named in rule: GeneratedDocumentsReadAsBuilt)
- `examples/regex` `RC1-reference-optional-required`: examples/regex/nfa:law:CapturesAgree, examples:regex (law named in rule: CapturesAgree)
- `examples/weather` `fk3-web-asks-no-name`: examples:weather, examples/weather/web:law:FetchGivesTheReport (law named in rule: FetchGivesTheReport)
