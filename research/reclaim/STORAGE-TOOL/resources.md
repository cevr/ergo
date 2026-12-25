# Second half: host resources (holder v1 and admission)

Received 2026-11-23T02:23:18Z from the dotfiles session (design summary, verbatim in that session's message; owner decisions q169 there: storage reclaim and memory/CPU reclaim are different operations, both plan-first, apply only with --yes, no automatic class). Ergo's answers to its four decisions are in ledger P at 2026-11-23T02:23:18Z.

2026-11-23T02:25:13Z settled with the dotfiles session: (a) paths stay in a scanner-local side table (path to a scanner-minted objectRef), never in the shared journal; the plan is rendered locally with paths; workspace rows use Work's id once WORK-HOLDER-ABI lands. (b) lastUseAtMs null from a scanner; it only proposes. (c) a shared cache is one resource: one controller row, one borrower row per lane, bytes charged once, eligible only by the controller. Interim width rule: charge width squared or hold until cpu.max lands.
