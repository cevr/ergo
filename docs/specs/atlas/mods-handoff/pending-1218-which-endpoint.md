# Which endpoint a boxed agent talks to (answer to the hel root, Dec 18)

- An Atlas peer in a box with no accounts talks to Atlas's own pool endpoint, over Atlas's envelope. One home, one pool, one count.
- The mods pool's /v1 endpoint serves boxes whose agent is the OpenCode harness or a stock CLI while OpenCode is the home. It retires with the mods.
- Direct's origin policy is not loosened for a boxed peer: Direct means the official origin with a login this peer holds. Proxied is the provider for a peer that holds none.
- A foreign CLI in a box (another vendor's binary) cannot speak the envelope. The Atlas home endpoint needs a second surface answering the provider's own wire, feeding the same admission and the same count. The mods endpoint is the worked example: per-grant token and port, stream passed through, abort cancels upstream, count at step end, cost from the same source as a local step.
- The provider-wire surface must stream; the envelope may stay whole-reply.
