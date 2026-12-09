# The Luau column of the kernel worker contract suite

`luau-column.patch` is the Luau worker's column of the dotfiles root's worker contract suite (cevr/mods, `mods/kernel/contract/engines.ts`), made against cevr/mods commit 64fda88fd. It touches only the engines table. Run the suite on a worker built by `native/build_worker.sh OUT` with `KERNEL_WORKER='["OUT/atlas-kernel"]' KERNEL_WORKER_ENGINE=luau bun test mods/kernel/contract/conformance.test.ts`.
