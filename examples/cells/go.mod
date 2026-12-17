module github.com/cevr/ergo/examples/cells

go 1.27

toolchain go1.27.4

// The two GUI examples whose views and scene scripts the cell host plays
// (package scenes, cmd/cells): Ergo modules this one requires (grammar.md,
// Required modules), from their folders in this repository.
require (
	github.com/cevr/ergo/examples/countergui v0.0.0
	github.com/cevr/ergo/examples/todogui v0.0.0
	github.com/cevr/ergo/modules/cells v0.0.0
)

replace github.com/cevr/ergo/examples/countergui => ../counter-gui

replace github.com/cevr/ergo/examples/todogui => ../todo-gui

replace github.com/cevr/ergo/modules/cells => ../../modules/cells
