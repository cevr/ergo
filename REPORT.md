implementor examples-confparse-config-place-law r1: already killed by examples/confparse/config:FailuresNameTheirPlace (and examples/confparse/cmd/confparse:CheckTellsWhereItIsWrong)
Digest: The mutant confparse-place-swaps-line-and-column (problem.ergo:52 "\(f.At.Line):\(f.At.Column)" -> "\(f.At.Column):\(f.At.Line)") is already killed by two existing tests, so per the brief's step 2 and AGENTS.md Tests (no law without a mutant only it kills) nothing was added: no law, no ledger file.
Head: f38eab57ee96c47cbc69001e621e896e04b76dc9 (= base; no commits)
Checks:
- Done line at base (exit 1): "missing law or test PlaceOfAFileOriginIsFileLineColumn in examples/confparse/config". Not run at head: head is the base.
- Mutant applied, `ergo test --fresh -j 4 ./...` in examples/confparse (exit 1):
  FAIL FailuresNameTheirPlace: assert failed at tests.ergo:56:2: problem("name = 'x'\n\n[listen]\nhost = 'h'", none()) == "f:3:1: port is required in [listen]": left "f:1:3: port is required in [listen]
  FAIL CheckTellsWhereItIsWrong: assert failed at main.ergo:206:2: try ran([]string{"check", "typo.toml"}, none()) == "exit 1: typo.toml:3:1: unknown key prot in [listen]\n": left "exit 1: typo.toml:1:3
  The mutant was then reverted by hand; the tree is clean at base.
- Also-green 1-5: not run; nothing changed.
Ledger row: none created (the brief's step 2 says to stop here). If the root wants the row recorded anyway, its killers would be "examples/confparse/config:FailuresNameTheirPlace" and "examples/confparse/cmd/confparse:CheckTellsWhereItIsWrong".
Assumed: the brief's "position type of this package" is toml.Pos (config's InFile is { At toml.Pos }, decode.ergo:12); this did not matter in the end. problem.ergo:52 was as the brief said.
Left: none.
