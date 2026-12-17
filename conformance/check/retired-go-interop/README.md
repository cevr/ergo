# retired-go-interop

Fixtures whose rules leave with `import go` (the Go interop is retired; docs/spec/interop.md). They keep their `// want` markers as the record and are not run by the checkers.

- `G9-extern-allowlist.neg.ergo`: an `extern go` name's package binding (S104), the reviewed pure list and host rows (S108), and a binding's refused signature (S109). The rule leaves with `import go`.
