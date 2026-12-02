# native-rtlink

A small CLI program exercising `strings`, `Map[string, int]`, `fs.Files.ReadFile`, `os.Process.Args`, and `io.Stdout.Print` through `ergo-nb2 build` with no `cc` and no intermediate files (unit NB2-RTLINK).

```sh
ergo-nb2 build -o /tmp/native-rtlink examples/native-rtlink/cmd/native-rtlink
/tmp/native-rtlink examples/native-rtlink/testdata/items.txt
```

Package `tally` parses `key=value` lines and sums values per key in insertion order; `cmd/native-rtlink` reads the file named on the command line (or `items.txt` by default) and prints the summary.
