# Ember batch 65: 4 roadmap rows, base the trial tip 8f98ffff61 (origin wf10-keep/trial)

- STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW (mac): On macOS std/os/host lists mounts through a getfsstat c row
- UI-GROUP-ARGS-NB2-INTERP-SLOTS (darwin-or-linux): compiler/nb2/interp models ergo_slots_* and ergo_ui_trace* in both plain and Perceus CheckRC interpreters
- UI-GROUP-ARGS-NB2-EMIT-SLOTS (darwin-or-linux): compiler/nb2/emit lowers ergo_slots_* by-address C calls and maps bare float32 to ergo_desc_float32
- NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO-P3 (linux-light): scripts/land/land.sh, dry.sh, and scripts/land/testdata/mutants.json invoke sh compiler/nativert/prebuilt.sh

Host: a row marked mac runs on the Mac only; darwin-or-linux and linux-light rows go to whichever of the Mac and the exe box has a free lane.
