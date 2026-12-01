module github.com/cevr/ergo/hosts/opentui

go 1.27

toolchain go1.27.4

require github.com/ebitengine/purego v0.11.3

// The repository's module, for its C binder (internal/bindc), which writes
// ot/opentui.go. Go's internal rule is by import path, and this module's
// path is under github.com/cevr/ergo.
require github.com/cevr/ergo v0.0.0

replace github.com/cevr/ergo => ../..

// The examples whose terminal binaries live in cmd/ (Ergo modules: the
// model, the view and the script of each).
require (
	github.com/cevr/ergo/examples/countergui v0.0.0
	github.com/cevr/ergo/examples/dashgui v0.0.0
	github.com/cevr/ergo/examples/starsgui v0.0.0
	github.com/cevr/ergo/examples/todogui v0.0.0
)

replace github.com/cevr/ergo/examples/countergui => ../../examples/counter-gui

replace github.com/cevr/ergo/examples/dashgui => ../../examples/dash-gui

replace github.com/cevr/ergo/examples/starsgui => ../../examples/stars-gui

replace github.com/cevr/ergo/examples/todogui => ../../examples/todo-gui
