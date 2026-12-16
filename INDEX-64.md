# Ember batch 64: 1 roadmap row, MAC ONLY, stacked

- NATIVEABI-DARWIN-PROLOGUE-READS-THREAD-BLOCK: STACKED on the head of ember/ergo-build-on-a-mac-runs-hello (same lane and worker). compiler/nativeabi, objfmt and nb2/emit read ErgoThreadBlock.sched on darwin/arm64 through _ergo_tb_cur's TLV descriptor over TPIDRRO_EL0. The root's ruling on the mechanism (a pthread TSD slot read directly over TPIDRRO_EL0, as Go does; probe first) is in its brief under "From the root" and replaces the TLV descriptor form of its Why.
