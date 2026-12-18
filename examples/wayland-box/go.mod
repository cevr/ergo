module github.com/cevr/ergo/examples/waylandbox

go 1.27

toolchain go1.27.4

// The Wayland client this binary opens its window with: an Ergo module
// this one requires (grammar.md, Required modules), from its folder in
// this repository.
require github.com/cevr/ergo/modules/wayland v0.0.0

replace github.com/cevr/ergo/modules/wayland => ../../modules/wayland
