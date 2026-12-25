implementor RECLAIM r3: done (a run, not a build) ~/.cache/baton/wf10/units/RECLAIM/unattended-dry-run.md
Digest: survey + `apply --yes --dry-run` on this host. Nothing was changed except the tool's own plan file. The unattended plan would free only 274 MiB (npm 267 MiB, gopls 5.2 MiB, shaders 0.6 MiB). The Go build caches, about 465 GiB in all, are out of reach: the 357 GiB real ~/.cache/go-build is a symlink into /workspaces, and the 100 GiB lane GOCACHE is under `never /workspaces`. bun's cache is refused whole, by a false positive. 3 findings for a next round.
Head: bb6da585fcd52f4ee52d764c443243549b4e2a94 (cevr/reclaim; built with an ergo from main 486899a1e, which holds the lane's std)
Checks: reclaim survey --json --processes 10 (exit 0, 23m59s, peak RSS 86012 KiB, 0 problems); reclaim apply --plan p88b6daa14bf924d4 --yes --dry-run --json (exit 0)
Left: nothing; the real apply is yours (command below)

## Plan

- Plan id: **p88b6daa14bf924d4**. The file is `~/.local/state/reclaim/plans/p88b6daa14bf924d4.json`.
- Made 2026-11-29 13:01:27 UTC. The clock is read when the survey starts, not when it ends.
- 19,573 items, 111 refusals, 0 unreadable.
- Binary: `/tmp/opencode/reclaim/reclaim`.

## The unattended rules (`--yes`): what the dry run would remove

Measured by the survey. The volume is btrfs, so "exclusive" means FIEMAP exclusive bytes.

| Rule | Path | Exclusive bytes | Allocated bytes | Files | Dry run |
| --- | --- | --- | --- | --- | --- |
| npm | ~/.npm/_cacache | 280,113,152 (267 MiB) | 280,113,152 | 338 | would remove |
| gopls | ~/.cache/gopls | 5,435,392 (5.2 MiB) | 5,435,392 | 1,019 | would remove |
| shaders | ~/.cache/mesa_shader_cache | 630,784 (0.6 MiB) | 630,784 | 45 | would remove |
| bun | ~/.bun/install/cache | — | — | — | **refused**: "holds credentials at …/aws-sdk@2.1692.0@@@1/lib/credentials" (finding 2) |
| go-build | ~/.cache/go-build | — | — | — | **not listed**: the path is a symlink (finding 1) |

Total: 286,179,328 bytes (273 MiB) exclusive.

## What "go-build" covers on this host, and which Go caches are out of reach

The rule names `~/.cache/go-build`. On this host that path is a **symlink** to `/workspaces/.offload/.cache/go-build` (made Oct 15). The survey never follows a link, and the target is under `never /workspaces` in the config. So the rule covers nothing here.

Sizes, measured with `du` in a background job (`du -s --block-size=1` is allocated bytes, `du -sb` apparent bytes):

| Go cache | Allocated | In reach? |
| --- | --- | --- |
| /workspaces/.offload/.cache/go-build (the real ~/.cache/go-build; `GOCACHE` defaults here, and scripts/gate.sh uses `${GOCACHE:-$HOME/.cache/go-build}`) | 384,089,468,928 (357.7 GiB) | no: symlink root, and `never /workspaces` |
| /workspaces/.cache/ergo-gocache (the lanes' GOCACHE) | 107,335,974,912 (100.0 GiB) | no: `never /workspaces` |
| ~/go/pkg/mod (module cache) | 1,569,730,560 (1.5 GiB) | no: built-in never-touch, also in the config |
| ~/.cache/ergo (holds gomod-examples, owner rule #28) | 11,424,157,696 (10.6 GiB) | listed as rule "cache" (costly), so not unattended |
| `~/.cache/go-build TMPDIR=` (a folder whose name ends in a space and `TMPDIR=`) | 315,867,136 (301 MiB) | listed as rule "cache" (costly), so not unattended |
| ~/.cache/gs-gatecache | 80,277,504 (77 MiB) | rule "cache" (costly) |
| /tmp/effra-gate-oom-gocache-r1 | 70,434,816 (67 MiB) | rule "tmp" (costly) |
| /tmp/go-build* (345 Go build temp dirs, largest 3.7 GB) | 26,189,131,776 (24.4 GiB) | rule "tmp" (costly), so not unattended |

So about 465 GiB of Go build cache is unreachable by `--yes`: the 357.7 GiB symlinked cache plus the 100 GiB lane cache.

## Rest of the plan, for scale

Not taken by `--yes`; each item is approved by id.

| Rule | Items | Exclusive bytes |
| --- | --- | --- |
| tmp | 8,949 | 145.1 GB |
| scratch | 10,548 | 30.4 GB |
| cache | 60 | 14.1 GB |
| playwright | 1 | 1.4 GB |

The largest items:

| Path | Size |
| --- | --- |
| /tmp/node-compile-cache | 46.3 GB |
| /tmp/opencode/s4r3 | 5.0 GB exclusive of 5.4 GB allocated |
| /tmp/playwright-transform-cache-0 | 4.1 GB |
| /tmp/.pnpm-store | 4.0 GB |
| /tmp/go-build3713703212 | 3.7 GB |
| ~/.cache/rift-bundles | 3.2 GB |

## Findings (bugs for a next round; none worked around)

1. **A symlinked catalog root is silently skipped.**
   - `surveyTree` returns on a SymlinkEntry root, so `~/.cache/go-build -> /workspaces/.offload/.cache/go-build` (357.7 GiB) is neither listed nor refused.
   - Nothing in the report says the rule's root is a link.
   - Expected: a refusal or a problem line, e.g. "go-build: ~/.cache/go-build is a link to /workspaces/…; the target is never-touch". Then the owner sees why the biggest cache is out of reach.
2. **The protected name "credentials" refuses a whole package cache.**
   - Rule: `protectedNames` matches any path segment equal to `credentials`.
   - Consequence: bun's install cache is refused because aws-sdk ships the source folder `lib/credentials`.
   - Every npm-style package cache that contains an AWS SDK is unreclaimable, under --force too.
   - Expected: inside a Regenerable rule's tree, match credential names only as files a credential store writes, or exempt package caches from the name stop (still never removing a `.git` or `.env`). This needs a domain decision.
3. **A dry run's receipt totals are 0.**
   - `AppliedOf` counts Expected only for "removed" outcomes.
   - So `apply --yes --dry-run` reports `expected 0` and an empty `byRule`, although three items would be removed with 286,179,328 expected bytes.
   - Expected: count "would" items in the dry-run totals and `byRule`, so an agent can read what --yes would free.

Not a bug, but worth the owner's eye: the folder `~/.cache/go-build TMPDIR=` (301 MiB) looks like a shell typo once made it (`GOCACHE=~/.cache/go-build TMPDIR=…` quoted together). /tmp holds 145 GB of costly temp trees, 46 GB of it /tmp/node-compile-cache.

## The command to apply it

```
/tmp/opencode/reclaim/reclaim apply --plan p88b6daa14bf924d4 --yes
```

Add `--json` for the receipt as JSON.

- **Stale rule:** a plan stays good for one day from its survey's start, so this one until 2026-11-30 13:01:27 UTC. It goes stale at once if `~/.config/reclaim/config` or a keep.d file changes. A stale or unknown plan is refused with exit 3, and nothing is removed.
- Items whose size, file count or identity changed since the survey are skipped and listed as stale, never removed. Expect npm to be skipped if any npm install runs before you apply.

## Departs from

- Departs from: "change nothing on the host": the survey wrote its own plan file `~/.local/state/reclaim/plans/p88b6daa14bf924d4.json`. The brief asked for the plan to be saved, and apply needs that file.
