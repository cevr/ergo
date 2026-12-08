# cloud

The transport helpers an AWS or Cloudflare client shares, holding no
provider's own protocol.

| Package | Holds |
| --- | --- |
| `wire` | `Label` (a path label's escaped text, `{Key+}` keeping its `/`) and `SameOutcome` (the comparison a repeatable or idempotent law makes of two runs' outcomes), with the `LabelDecodes` and `SameOutcomeChecksEquality` laws. Both provider modules import it. |
