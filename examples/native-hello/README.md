# native-hello

The first program of Ergo's native backend (NB-4, round 1). Package `hello` is pure: a loop (`Fib`), a call and a branch (`Greeting`) and the entry `Main(argc int) string`, with a law (`FibAdds`). The binary `cmd/native-hello` prints `hello.Main(1)`.

The same package also compiles with no Go toolchain in the path: the direct backend (`compiler/nb2`) lowers it through `compiler/objfmt` and `compiler/nativert` to a static executable whose C-ABI `main` calls `Main` and writes its bytes through `ergo_write`, which makes the `write` system call itself. The agreement check builds this program's pure package on both routes and compares them, so the Go-built program and the native one agree on the same golden.

`Main(argc int) string` is the agreement check's test entry, not a language form: a program's entry is an ordinary `main`.

Tag `cc`: the native leg needs a C compiler, to compile (never link) the runtime's C files.
