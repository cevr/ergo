# Ember batch 50 (for the Mac): 7 units, on main 544

Base for all: 47f19a6ecba7dcfbff2eaa818f5191103ff6dc3d (origin main 544, landed 2026-12-15T01:05Z). Heads come back as origin ember/<id lowercased>, as batch 49's do.

Cut by planner SWARM-STDX (Carbon, stopped by the root after its first hand-in); each Done screened by the hel root at 84c07273c1 (what main 544 landed): red for its named cause (a missing law). None depends on a head that is not on main. The four std/http units and the std/exec unit each add ONE new file and rows to a shared ledger (std/http/testdata/mutants.json; std/exec/testdata/mutants.json): own rows only, new rows at the END; the root merges the ledgers at intake. The two examples units are alone in their ledgers.

This batch is small because the supply is: the two planners that handed in (rows off Go tests, Go tools with Ergo twins) run on the Linux host's DeepSeek pool, 120 units laned. The next Mac batch comes from planner SWARM-GAP (the native route's refusals by cause; held by the Gemini pool) or from the four specs' implementation units once the specs land.

- STD-HTTP-FETCH-LOCAL-HAS-AN-ERGO-ROW: std/http/fetchlocalnative.ergo implements fetchLocalBody with origin policy, owner-scoped credentials, and redirect following, held by FetchLocalRedirectsAndCredentialsAgreeWithGo (75 min)
- STD-HTTP-FETCH-LOCAL-INTO-HAS-AN-ERGO-ROW: std/http/fetchlocalintonative.ergo implements fetchLocalIntoBody streaming only the final accepted hop, held by FetchLocalIntoStreamsFinalAcceptedBodyAsGo (75 min)
- STD-HTTP-FETCH-REMOTE-HAS-AN-ERGO-ROW: std/http/fetchremotenative.ergo implements fetchRemoteBody with loopback/origin policy and redirect loop over std/net, held by FetchRemotePolicyAndRedirectsAgreeWithGo (85 min)
- STD-HTTP-FETCH-REMOTE-INTO-HAS-AN-ERGO-ROW: std/http/fetchremoteintonative.ergo implements fetchRemoteIntoBody streaming final accepted remote bodies after redirects, held by FetchRemoteIntoStreamsAndRedirectsAsGo (85 min)
- STD-EXEC-MEM-DETACHED-HAS-ERGO-ROWS: std/exec/memdetachednative.ergo implements pure-Ergo in-memory detached process spawn/complete/kill/poll/wait, held by MemDetachedOutcomesAgreeWithGo (65 min)
- EXAMPLES-QUALIFY-S3FAKE-EXHAUSTIVE-FAULT-LISTING-LAW: examples/qualify/s3fake/s3fake.ergo matches Fault exhaustively in list and adds law ListingFaultsLagOrTruncateAsSpecified (45 min)
- EXAMPLES-DOMAIN-SEARCH-ROUTE-EXHAUSTIVE-ORDER-LAW: examples/domain-search/search/route/route.ergo matches Order exhaustively in Print and adds law NonDefaultOrderPrintsCanonicalSortParam (35 min)
