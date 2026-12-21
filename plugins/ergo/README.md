# plugins/ergo

work's Ergo language plugin does not live here. The Splitter is
compiler/worksplit (pure Ergo over compiler/syntax.Parse), and its
command is compiler/cmd/ergo-split/main.ergo, inside module compiler
with the other tools over a compiler package: compiler/ holds no
go.mod, so no Ergo package in another module can require
compiler/worksplit today (S104 names the missing requirement).

Build and run it from the repository root:

    bin/ergo build -o bin/ergo-split ./compiler/cmd/ergo-split
    bin/ergo-split < requests.jsonl

or, unbuilt, \`ergo run ./compiler/cmd/ergo-split\`. work.toml's
[language.ergo] names the command work runs after work trust; work
plugin-test ergo is its admission test on this repository's .ergo
files.
