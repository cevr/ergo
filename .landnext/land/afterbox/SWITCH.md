# Switch: the after-landing run goes to boxes (afterbox, AFTER-LANDING-RUN-RUNS-IN-BOXES, 2026-12-18)

Owner, 2026-12-18: "there should be little to no load in this box at all"; "they should all just be verified in their own vm quickly".
`afterbox/after.sh N MAIN BASE` does what mq.sh's `after()` did (the keep refs, the table of v5/async5.sh into land/async/N.tsv and
N-logs/, the agreement run into mq/agreeN.log, the gap run into /tmp/opencode/gapN/gap.log, the TABLE, AGREE, CRITICAL and GAP lines)
with nothing but git and instabox on hel. Nothing here is switched; the root switches.

## The change (one line)

In /tmp/opencode/mq.sh, the lines of `after()` (saved as they are in `afterbox/mq-after.orig.txt`) become one:

    after() { N=$1; M=$2; B=$3; ( sh $LD/afterbox/after.sh $N $M $B > $Q/after$N.out 2>&1 ) & }

and the loop's guard `! pgrep -f "land/async4.sh" > /dev/null && ! pgrep -f "nb2agree.sh /tmp/opencode/agree" > /dev/null` names
`afterbox/after.sh` instead (`! pgrep -f "afterbox/after.sh" > /dev/null`): one after-run at a time, at most 24 boxes. The three watchers
(after-watch2.sh, agree-watch.sh, gap-watch.sh) keep their stop files: they would start the same runs on hel.
mq.sh is read once when it starts: restart it (touch mq/stop, wait for "QUEUE STOPPED", rm mq/stop, start it as before).

## The root checks

Before: the snapshot ergo-main-<MAIN 10> (or an ancestor) is READY (`instabox snapshot ls`; /tmp/opencode/box-snap.log); `instabox ls` names
no row-ab-*; `git ls-remote origin 'refs/heads/hel/after-*'` is empty; the stop files of the three watchers are there.
After a landing: mq/results.txt gains "TABLE N", "AGREE N" (and "CRITICAL" when not 0) and "GAP N"; the record land/async/N.tsv has one row
per line of `ASYNC_LIST_ONLY=1 async5.sh N MAIN BASE 1`; mq/afterN.out ends "AFTERBOX N done: … boxes made B, removed B"; `instabox ls`
names no row-ab-N-*; no hel/after-* ref is left; hel's load shows no go build or go test of the after-run (`pgrep -af "async-N-s|agree-N|gap-N"`).
The TABLE line names each red as LINE(EXIT) and its first failing name (a "--- FAIL", the mutant runner's first INVALID/TIMEOUT/SURVIVED
row or its summary, else the log's last line), all of them in land/async/N-reds.txt (the line is cut at 600 characters). A line that tees
its output to a file of hel's (the mutant-judge lines, rows-*.log) has that file's text in its own K.log too, and the file beside it.
The AGREE line in a box is GREEN BUT FOR FIVE until the repo row that stops the record tier pinning hel's host lands: agree-line.sh
excuses only the rows of agree-host-pinned.txt (numcpu, osself, fsclone, fsentries, fsownership), names them in the line, names any of
them that is no longer red ("remove it"), and any other red keeps exit 1 and CRITICAL. That row's Done deletes the file.
The GAP line names the refused functions new and gone since the newest earlier /tmp/opencode/gapK/gap.log; the lists are
/tmp/opencode/gapN/refused.txt ("NAME<TAB>cause", from gap.log; mq/gappedN is only gap-watch's marker).
A "125<TAB>0" row (and ", U not run (box failures)" in the TABLE line, "NOT RUN" in AGREE or GAP) is a box failure, not a red: its log
names the two failures. A TABLE line "NOT RUN … no lines derived" means no box could derive the list (its cause follows).

## The way back

Put the lines of afterbox/mq-after.orig.txt back in place of the one line (and the old guard), restart mq.sh; or remove the stop
files of the watchers (mq/after-watch.stop, mq/agree-watch.stop, mq/gap-watch.stop) and start them as before. Nothing else changed:
after.sh writes the same files the hel run wrote, and a land/async/N.tsv it wrote is read the same way.
