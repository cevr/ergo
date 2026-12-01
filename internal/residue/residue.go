// Package residue holds the rules of the tracked tree: what a document, a
// list, a spelling or a file's place must be. A renamed construct or an
// old spelling may survive in any tracked file, so a rule reads the tree
// and matches what it finds against a list in testdata.
//
// The rules run outside go test, as one command, go run ./scripts/residue
// (Run): it keeps each rule's answer, and a rule's work on each file, in
// Ergo's store by the bytes it read and by the code that made it
// (codekey.go), so after an edit it reruns only what the edit reaches; an
// unchanged tree is answered from its watch (watch.go) without git. The
// command builds scripts/residue/check into bin/ once per state of its
// sources and refuses to run outside the repository it belongs to. With
// -fix it rewrites what a tool can fix (a stale row, a derived list) and
// prints each finding left as one line, "residue: unfixed: RULE: text";
// without it, it writes no file. The package's own
// tests are the pins of the rules' helpers and the store's law
// (TestMemoKeepsWhatARuleReads), whose input is the whole tree by
// declaration (internal/closure).
package residue
