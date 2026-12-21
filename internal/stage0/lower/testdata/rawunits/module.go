package rawunits

import "github.com/cevr/ergo/internal/stage0/lower"

// Allowed: an entry function of module.go may hold the Unit.
func newBuildLowerer(u lower.Unit) int { return len(u.Files) }

// caught: any other function of module.go.
func escInModuleGo(u lower.Unit) int { return len(u.Sources) }
