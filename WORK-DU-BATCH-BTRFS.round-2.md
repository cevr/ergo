# WORK-DU-BATCH-BTRFS: round 1 findings (the Ergo root on Linux, 2026-12-09T23:19Z)

Head 7404c2469f08c1ef71f448b469a075c3695566f6 on main 501. My light run is green on every line (the Done's law, lint, fmt, the whole module's tests, check-apply, the four rows fresh 4 judged: 4 killed, examples, residue). Then I ran the head's tool against real btrfs on this box (the law's runner is a fake). One finding, proved by that run.

## Finding 1: one root that btrfs refuses fails the whole `work du`

`work du` built from the head (examples/work/cmd/work), run in a base with about 430 workspaces while other workers create and remove workspaces:

    exit 1 after 214 s, no output
    work: Unsupported: {"cloner":"btrfs","why":"btrfs (resolved to \"/usr/bin/btrfs\") for \"/workspaces/.work/ergo/land-preflight-subcommand\": exit status 1: ERROR: cannot check space of '/workspaces/.work/ergo/acc-check-match': No such file or directory; filesystem du"}

The installed tool (main's, one du per root) on the same base a moment earlier: exit 0 in 258 s, every workspace listed. The workspace acc-check-match was removed while the head's run was between its existence check and its chunk's `btrfs filesystem du`; btrfs exits 1 for the whole call when one path is gone, and BtrfsUsageMany turns that into a failure of the batch, so the tool prints nothing. On a busy base a workspace is removed every few minutes, so this is the common case, not a corner. The single-root path answers Missing for that one root and goes on.

## Round 2

1. A chunk whose du call fails does not fail the batch: fall back for THAT chunk only (one du per root of the chunk, a root that is gone answers as the single-root path does: absent from the map, Missing at Tool.Du). A failure that is not about one root (btrfs not installed, not a btrfs volume) still fails as before: say how you tell them apart; do not parse btrfs's English error text if the per-root retry already tells you.
2. The law gains that case: the fake runner refuses any call that names a root marked "removed after the check"; the batch result equals the per-root map without that root; the count of du calls is at most the chunk count plus the size of each failed chunk (state the exact bound and assert it). One row: the fallback removed, killed by that case; run it fresh once.
3. Measure and report (a report, not the Done): on the exe box, in a base with real workspaces if one is at hand (the Bite base), the wall time of main's `work du` and of yours, each run twice. Here the head took 214 s before it failed against the installed tool's 258 s: the time is btrfs walking each tree, not the process count, so the factor of ten this unit promised is NOT there. If your numbers say the same, say so plainly and name where the time goes (one 64-root call timed against 64 one-root calls on the same roots).
4. Same branch (ember/work-du-batch-btrfs), new commits on 7404c2469f, no rewrite of history; writable paths unchanged; bin/ergo fmt on touched .ergo files; residue after the commit.

Hand back: the head from git rev-parse HEAD, the Done and each also-green line with its exit code, the new row and its fresh run, point 3's numbers, what you assumed, Left.
