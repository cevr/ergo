------------------------------ MODULE FsExclSync ------------------------------
(*
 * FS-EXCL-SYNC (design: tmp/orchestrate/wf10/roadmap/W1214D/FS-EXCL-SYNC/
 * design.md, section d.3; spec: docs/spec/stdlib.md, fs rules 27 to 29).
 *
 * One directory holds three names: "target" (inode 1, holding "old"),
 * "lock" and "tmp". Two protocols run over it, interleaved:
 *
 *   Lock file    each contender: CreateNew("lock") -> Write(holder) -> Sync
 *                -> (SyncDir) -> Release (remove "lock").
 *   Replace      WriteDurable("target", "new"): create "tmp" -> write ->
 *                sync the file -> rename "tmp" over "target" -> sync the
 *                directory -> report durable to the caller.
 *
 * The file system has two domains, after Pillai et al.'s Abstract
 * Persistence Model (OSDI 2014): the live directory and page cache
 * (liveDir, liveData) and what is on the disk (durableDir, durableData).
 * File.Sync copies an inode's live bytes to the disk, SyncDir the live
 * directory. Crash is enabled at every step (up to MaxCrashes): each
 * unsynced directory entry and each unsynced inode independently either
 * reached the disk or did not, and every process restarts; only what the
 * replace reported durable to its caller (ackedDurable) is outside it.
 *
 * Each Bug constant brings back one error; each FsExclSyncBug*.cfg sets
 * one and the checker must find the violation (exit 12):
 *   BugNonAtomicExcl  CreateNew is Lstat then WriteFile, not O_EXCL:
 *                     two contenders hold the lock (AtMostOneHolder).
 *   BugNoFileSync     the replace renames a temp file it never synced:
 *                     a crash publishes an empty or torn target
 *                     (TargetOldOrNewNeverMixed).
 *   BugNoDirSync      the replace reports durable without syncing the
 *                     directory: a crash brings "old" back
 *                     (ReportedDurableSurvives).
 *
 * Check: bunx everystate@0.4.6 -json -config FsExclSync.cfg FsExclSync.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  Contenders,        \* the lock contenders (two)
  MaxInode,          \* Inodes == 1..MaxInode; inode 1 is the first "target"
  MaxCrashes,        \* crashes in a behaviour
  BugNonAtomicExcl, BugNoFileSync, BugNoDirSync

VARIABLES
  liveDir,      \* [Names -> Inodes \cup {0}]: the directory in memory (0: absent)
  durableDir,   \* [Names -> Inodes \cup {0}]: the directory on the disk
  liveData,     \* [Inodes -> Data]: each inode's bytes in the page cache
  durableData,  \* [Inodes -> Data]: each inode's bytes on the disk
  nextIno,      \* the next free inode
  lockState,    \* [Contenders -> LockStates]
  lockIno,      \* [Contenders -> Inodes \cup {0}]: the inode a contender has open
  repState,     \* the replace's program counter
  repIno,       \* the inode the replace has open as "tmp"
  ackedDurable, \* the replace reported durable to its caller (no crash undoes it)
  crashes       \* crashes so far

vars == <<liveDir, durableDir, liveData, durableData, nextIno, lockState, lockIno,
          repState, repIno, ackedDurable, crashes>>

Names == {"target", "lock", "tmp"}
Inodes == 1..MaxInode
Data == {"empty", "partial", "old", "new"} \cup Contenders
LockStates == {"idle", "checked_free", "held", "written", "synced", "done"}
RepStates == {"idle", "tmp_open", "tmp_partial", "tmp_written", "tmp_synced",
              "renamed", "dir_synced", "acked"}
Holding == {"held", "written", "synced"}

TypeOK ==
  /\ liveDir \in [Names -> Inodes \cup {0}]
  /\ durableDir \in [Names -> Inodes \cup {0}]
  /\ liveData \in [Inodes -> Data]
  /\ durableData \in [Inodes -> Data]
  /\ nextIno \in 2..(MaxInode + 1)
  /\ lockState \in [Contenders -> LockStates]
  /\ lockIno \in [Contenders -> Inodes \cup {0}]
  /\ repState \in RepStates
  /\ repIno \in Inodes \cup {0}
  /\ ackedDurable \in BOOLEAN
  /\ crashes \in 0..MaxCrashes

Init ==
  /\ liveDir = [k \in Names |-> IF k = "target" THEN 1 ELSE 0]
  /\ durableDir = liveDir
  /\ liveData = [i \in Inodes |-> IF i = 1 THEN "old" ELSE "empty"]
  /\ durableData = liveData
  /\ nextIno = 2
  /\ lockState = [c \in Contenders |-> "idle"]
  /\ lockIno = [c \in Contenders |-> 0]
  /\ repState = "idle"
  /\ repIno = 0
  /\ ackedDurable = FALSE
  /\ crashes = 0

\* A new inode, made empty in both domains, entered at name k.
Allocate(k) ==
  /\ nextIno <= MaxInode
  /\ liveDir' = [liveDir EXCEPT ![k] = nextIno]
  /\ liveData' = [liveData EXCEPT ![nextIno] = "empty"]
  /\ durableData' = [durableData EXCEPT ![nextIno] = "empty"]
  /\ nextIno' = nextIno + 1

---------------------------------------------------------------------------------
\* Lock file protocol.

\* CreateNew("lock"): O_CREAT|O_EXCL checks and creates in one step.
LockCreateAtomic(c) ==
  /\ ~BugNonAtomicExcl
  /\ lockState[c] = "idle"
  /\ liveDir["lock"] = 0
  /\ Allocate("lock")
  /\ lockIno' = [lockIno EXCEPT ![c] = nextIno]
  /\ lockState' = [lockState EXCEPT ![c] = "held"]
  /\ UNCHANGED <<durableDir, repState, repIno, ackedDurable, crashes>>

\* Bug: Lstat sees no lock ...
LockCheckNonAtomic(c) ==
  /\ BugNonAtomicExcl
  /\ lockState[c] = "idle"
  /\ liveDir["lock"] = 0
  /\ lockState' = [lockState EXCEPT ![c] = "checked_free"]
  /\ UNCHANGED <<liveDir, durableDir, liveData, durableData, nextIno, lockIno,
                 repState, repIno, ackedDurable, crashes>>

\* ... and WriteFile then makes (or replaces) it.
LockCreateAfterCheck(c) ==
  /\ BugNonAtomicExcl
  /\ lockState[c] = "checked_free"
  /\ Allocate("lock")
  /\ lockIno' = [lockIno EXCEPT ![c] = nextIno]
  /\ lockState' = [lockState EXCEPT ![c] = "held"]
  /\ UNCHANGED <<durableDir, repState, repIno, ackedDurable, crashes>>

LockWritePartial(c) ==
  /\ lockState[c] = "held"
  /\ liveData[lockIno[c]] = "empty"
  /\ liveData' = [liveData EXCEPT ![lockIno[c]] = "partial"]
  /\ UNCHANGED <<liveDir, durableDir, durableData, nextIno, lockState, lockIno,
                 repState, repIno, ackedDurable, crashes>>

LockWriteComplete(c) ==
  /\ lockState[c] = "held"
  /\ liveData' = [liveData EXCEPT ![lockIno[c]] = c]
  /\ lockState' = [lockState EXCEPT ![c] = "written"]
  /\ UNCHANGED <<liveDir, durableDir, durableData, nextIno, lockIno,
                 repState, repIno, ackedDurable, crashes>>

LockSync(c) ==
  /\ lockState[c] = "written"
  /\ durableData' = [durableData EXCEPT ![lockIno[c]] = liveData[lockIno[c]]]
  /\ lockState' = [lockState EXCEPT ![c] = "synced"]
  /\ UNCHANGED <<liveDir, durableDir, liveData, nextIno, lockIno,
                 repState, repIno, ackedDurable, crashes>>

LockSyncDir(c) ==
  /\ lockState[c] = "synced"
  /\ durableDir' = liveDir
  /\ UNCHANGED <<liveDir, liveData, durableData, nextIno, lockState, lockIno,
                 repState, repIno, ackedDurable, crashes>>

LockRelease(c) ==
  /\ lockState[c] \in Holding
  /\ liveDir["lock"] = lockIno[c]
  /\ liveDir' = [liveDir EXCEPT !["lock"] = 0]
  /\ lockIno' = [lockIno EXCEPT ![c] = 0]
  /\ lockState' = [lockState EXCEPT ![c] = "done"]
  /\ UNCHANGED <<durableDir, liveData, durableData, nextIno,
                 repState, repIno, ackedDurable, crashes>>

---------------------------------------------------------------------------------
\* Atomic durable replace (WriteDurable("target", "new")).

RepCreateTemp ==
  /\ repState = "idle"
  /\ liveDir["tmp"] = 0
  /\ Allocate("tmp")
  /\ repIno' = nextIno
  /\ repState' = "tmp_open"
  /\ UNCHANGED <<durableDir, lockState, lockIno, ackedDurable, crashes>>

RepWritePartial ==
  /\ repState = "tmp_open"
  /\ liveData' = [liveData EXCEPT ![repIno] = "partial"]
  /\ repState' = "tmp_partial"
  /\ UNCHANGED <<liveDir, durableDir, durableData, nextIno, lockState, lockIno,
                 repIno, ackedDurable, crashes>>

RepWriteFull ==
  /\ repState \in {"tmp_open", "tmp_partial"}
  /\ liveData' = [liveData EXCEPT ![repIno] = "new"]
  /\ repState' = "tmp_written"
  /\ UNCHANGED <<liveDir, durableDir, durableData, nextIno, lockState, lockIno,
                 repIno, ackedDurable, crashes>>

RepSyncTemp ==
  /\ repState = "tmp_written"
  /\ durableData' = IF BugNoFileSync THEN durableData
                     ELSE [durableData EXCEPT ![repIno] = liveData[repIno]]
  /\ repState' = "tmp_synced"
  /\ UNCHANGED <<liveDir, durableDir, liveData, nextIno, lockState, lockIno,
                 repIno, ackedDurable, crashes>>

RepRename ==
  /\ repState = "tmp_synced"
  /\ liveDir["tmp"] = repIno
  /\ liveDir' = [liveDir EXCEPT !["target"] = liveDir["tmp"], !["tmp"] = 0]
  /\ repIno' = 0
  /\ repState' = "renamed"
  /\ UNCHANGED <<durableDir, liveData, durableData, nextIno, lockState, lockIno,
                 ackedDurable, crashes>>

RepSyncDir ==
  /\ repState = "renamed"
  /\ durableDir' = IF BugNoDirSync THEN durableDir ELSE liveDir
  /\ repState' = "dir_synced"
  /\ UNCHANGED <<liveDir, liveData, durableData, nextIno, lockState, lockIno,
                 repIno, ackedDurable, crashes>>

RepAckDurable ==
  /\ repState = "dir_synced"
  /\ ackedDurable' = TRUE
  /\ repState' = "acked"
  /\ UNCHANGED <<liveDir, durableDir, liveData, durableData, nextIno, lockState,
                 lockIno, repIno, crashes>>

---------------------------------------------------------------------------------
\* Power loss. Each name in dirSub and each inode in dataSub had its unsynced
\* change written back before the crash; every other one is what the disk
\* holds. After the reboot the disk is the state. Every process restarts;
\* the caller's record of an acknowledged replace survives.
Crash ==
  /\ crashes < MaxCrashes
  /\ \E dirSub \in SUBSET Names, dataSub \in SUBSET (1..(nextIno - 1)) :
       LET d == [k \in Names |-> IF k \in dirSub THEN liveDir[k] ELSE durableDir[k]]
           v == [i \in Inodes |-> IF i \in dataSub THEN liveData[i] ELSE durableData[i]]
       IN /\ liveDir' = d
          /\ durableDir' = d
          /\ liveData' = v
          /\ durableData' = v
  /\ lockState' = [c \in Contenders |-> "idle"]
  /\ lockIno' = [c \in Contenders |-> 0]
  /\ repState' = IF ackedDurable THEN "acked" ELSE "idle"
  /\ repIno' = 0
  /\ crashes' = crashes + 1
  /\ UNCHANGED <<nextIno, ackedDurable>>

Next ==
  \/ \E c \in Contenders :
       \/ LockCreateAtomic(c) \/ LockCheckNonAtomic(c) \/ LockCreateAfterCheck(c)
       \/ LockWritePartial(c) \/ LockWriteComplete(c) \/ LockSync(c)
       \/ LockSyncDir(c) \/ LockRelease(c)
  \/ RepCreateTemp \/ RepWritePartial \/ RepWriteFull \/ RepSyncTemp
  \/ RepRename \/ RepSyncDir \/ RepAckDurable
  \/ Crash

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

\* CreateNew admits one holder of the lock at a time.
AtMostOneHolder ==
  Cardinality({c \in Contenders : lockState[c] \in Holding}) <= 1

\* Before and after every crash, "target" names a whole file: the old one
\* or the new one, never an empty or torn one.
TargetOldOrNewNeverMixed ==
  /\ liveDir["target"] # 0
  /\ liveData[liveDir["target"]] \in {"old", "new"}

\* Once the replace reported durable, no crash brings the old target back.
ReportedDurableSurvives ==
  ackedDurable => (liveDir["target"] # 0 /\ liveData[liveDir["target"]] = "new")

=================================================================================
