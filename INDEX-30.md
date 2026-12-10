# Batch 30, 2026-12-10T17:19:00Z: BOARD/OPUS, FOR THE MAC'S RESERVED BOARD LANE (1 unit; an Opus implementor, not Ember)

The owner, 2026-12-10: "Alright, then let's just reserve one lane for the board stuff and we can make it an opus lane." ONE unit at a time on that lane. The board already exists in this repository (modules/board, examples/board); these units add what it lacks against the plan's additions of 2026-12-10. Each next unit is published when the one before is accepted, on its accepted head.

1. BOARD-QUERY-AND-EVENTS.md: board.Api gains Events(query): one query language, parsed and matched in the pure domain, projected to CLI, MCP and RPC by the generators. Base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 (origin wf10/g503-merge), branch ember/board-query-and-events (the ember/ prefix only so the root's monitor sees the head). About 80 min.

The chain after it (not yet briefs): Wait on the Api with the same query -> the subscriptions design model -> subscriptions (operations, stores, delivery) with the push-equals-pull law -> summary -> the HTTP generator -> identity groups, the shared law suite and OIDC -> the stdio proxy and the pilot smoke.
