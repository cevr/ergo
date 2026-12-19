module github.com/cevr/ergo/examples/waylandbox

go 1.27

toolchain go1.27.4

// The Wayland client this binary opens its window with and the desktop
// driver contract it implements: Ergo modules this one requires
// (grammar.md, Required modules), from their folders in this repository.
require (
	github.com/cevr/ergo/modules/desktop v0.0.0
	github.com/cevr/ergo/modules/wayland v0.0.0
)

replace github.com/cevr/ergo/modules/desktop => ../../modules/desktop

replace github.com/cevr/ergo/modules/wayland => ../../modules/wayland
