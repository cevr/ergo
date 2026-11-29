package schemata

// SpecEnv names a mutant schemata spec: a mutant runner (scripts/mutants)
// sets it for the tests it runs on its schemata tree when a row edits
// .ergo source that a Go test compiles while it runs. Every ergo build of
// a program that reads a spec's file then links the program with each of
// those mutants folded in behind SwitchEnv (internal/sketchfront,
// schemata.go), and writes what it folded into NotesDir(spec).
const SpecEnv = "ERGO_SCHEMATA"

// Spec is the file SpecEnv names: the mutants, each a whole .ergo file
// as the mutant writes it, at its absolute path.
type Spec struct {
	Variants []SpecVariant `json:"variants"`
}

// SpecVariant is one mutant of a spec: its switch id and name, as a
// Variant's, and its file.
type SpecVariant struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	File   string `json:"file"`
	Source string `json:"source"`
}

// Note is what one folded build wrote into its spec's notes folder: the
// program, the mutants it folded and those it left out, each with why.
type Note struct {
	Program  string         `json:"program"`
	Mode     string         `json:"mode"`
	Folded   []int          `json:"folded"`
	Isolated map[int]string `json:"isolated,omitempty"`
}

// NotesDir is the folder of the notes of the builds of the spec at spec.
func NotesDir(spec string) string { return spec + ".notes" }
