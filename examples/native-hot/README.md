# native-hot

The profiler's example (NB-PROFILER). Package `hot` is pure and native-route sized, like [native-hello](../native-hello): one hot function (`Spin`, a linear congruential generator run twenty million steps), one cold one (`Settle`, a short sum) and the test entry `Main(argc int) string`. The binary `cmd/native-hot` prints `hot.Main(1)` on the Go route.

```sh
ergo record examples/native-hot        # builds hot natively, runs it under the sampler
ergo query rec_… hotspots              # nativehot/hot.Spin first, by instructions
ergo query rec_… pprof                 # profile.proto in the store, for go tool pprof
```

`ergo record` builds the module's one package with the native entry through `compiler/nativelower` and the in-process linker, compiles `compiler/nativert`'s C runtime once (tag `cc`), and runs the executable with the instruction and cache-miss counters and the instruction sampler of std `profile`. Its samples resolve to Ergo functions by the executable's symbol table and to lines by its line table.
