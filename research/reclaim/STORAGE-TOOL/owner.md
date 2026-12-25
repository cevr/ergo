# STORAGE-TOOL (owner, 2026-11-21, verbatim)

"https://github.com/govijr/fix-storage let's make this that we can use for ourselves because we often do this in dot files and in here in the workbox, try to fix storage. And yeah, let's make a port lower than the floor."

Not started (Sabbath). At resume: (1) read https://github.com/govijr/fix-storage from source (language, what it scans, what it removes, safety model, licence; do not describe from memory); (2) census of what we do by hand today: the dotfiles `reclaim` skill (Mac), workbox reclaims in ledger P (lane removal, work gc, fstrim, /tmp, go caches, transcripts), `work` storage actions; (3) plan page page.md: an Ergo CLI, neutral name, Go layout (domain package with operation types + laws: survey never deletes; remove only what a survey listed and the user approved; never-touch list is a law), providers per platform (darwin, linux/btrfs), runs on Mac and workbox; (4) "lower than the floor": measure the original and a hand-Go walk on the same tree first, then levers (parallel directory walk, getdents/getattrlistbulk batch reads, no per-entry allocation, owned buffers); receipts by counted work + instructions, no wall-clock claims without measurement; gaps in std fs/os become units. Dry run is the default; deletes need approval.

q292 (owner, 2026-11-21): "Its own repo under cevr" -> STORAGE-TOOL lives in its own repo under cevr (like the other CLI ports, q247/q249), NOT under examples/. Consequences: repo creation + first push are external actions (ask for the name/visibility when the plan page exists); it builds against a released/pinned Ergo, so gaps it finds in std fs/os still become units in Ergo; a small neutral-named example in Ergo may cover the fast directory walk if the language needs a worked example, decided on the page.

q294 (owner, 2026-11-21): "Yes: cevr/reclaim, public" -> created https://github.com/cevr/reclaim (public, MIT licence file only). NOTICE crediting the adapted rule lists is added by the unit that adapts them. No clone on the workbox yet.

- 2026-11-23 (verbatim, relayed by the dotfiles session): "Let's make sure Reclaim also touches processes, servers, you know, anything that takes CPU, RAM, and memory, the storage tool that Ergo is building. Maybe you can communicate with Ergo"


## 2026-11-26T03:03:14Z (verbatim, this session)

"Let's, um, let's put a lane up for the reclaim binary we were making to, um, kind of reclaim storage, CPU RAM."

"https://github.com/tw93/Mole Here's another interesting prior art for that."
