module render-consumer

go 1.27

toolchain go1.27.4

require github.com/cevr/ergo/modules/render v0.0.0

// A project outside this repository has no such line: `ergo get` writes a
// pinned version here and its hash in go.sum (README.md). The examples
// runner reads no network and tests the tree as it is, so it points at it.
replace github.com/cevr/ergo/modules/render => ../../modules/render
