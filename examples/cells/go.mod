module github.com/cevr/ergo/examples/cells

go 1.27

toolchain go1.27.4

// The four GUI examples whose views and scene scripts the cell host plays
// (package scenes, cmd/cells and the four *-tui binaries): Ergo modules this
// one requires (grammar.md, Required modules), from their folders in this
// repository.
require (
	github.com/cevr/ergo/examples/countergui v0.0.0
	github.com/cevr/ergo/examples/dashgui v0.0.0
	github.com/cevr/ergo/examples/starsgui v0.0.0
	github.com/cevr/ergo/examples/todogui v0.0.0
	github.com/cevr/ergo/modules/cells v0.0.0
)

replace github.com/cevr/ergo/examples/countergui => ../counter-gui

replace github.com/cevr/ergo/examples/dashgui => ../dash-gui

replace github.com/cevr/ergo/examples/starsgui => ../stars-gui

replace github.com/cevr/ergo/examples/todogui => ../todo-gui

replace github.com/cevr/ergo/modules/cells => ../../modules/cells
