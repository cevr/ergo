# npm

A pure-Ergo npm-style package manager over JSON fixtures: semver ranges
(caret, tilde, comparators, x-ranges, `||` sets and npm's pre-release
rule), a deterministic highest-satisfying resolver with npm-style
nesting when ranges conflict, and a canonical JSON lockfile. No
`import go` anywhere; the laws are `SemverRangeMatchesModel`,
`ResolvedGraphSatisfiesEveryRange` and `LockIsAFixedPoint` in
`npm/`.

```sh
npm resolve --registry-json '{"alpha":[{"version":"1.2.0","integrity":"sha512-a","dependencies":{"beta":"^1.0.0"}}],"beta":[{"version":"1.5.0","integrity":"sha512-b","dependencies":{}}]}' --deps-json '{"alpha":"^1.0.0"}'
```

prints the lock JSON and exits 0. An unsolvable graph or bad input
ends on stderr with exit 1 (`cases/unsolvable`).

## Layout

- `npm/semver.ergo`: `Version`, `ParseVersion`, `CompareVersion`,
  `ParseRange`/`SatisfiesRange` and `BadSemver`.
- `npm/resolve.ergo`: the `Registry` operation, its in-memory
  provider, and `Resolve` returning a `LockGraph`.
- `npm/lock.ergo`: `FormatLock`/`ParseLock` canonical JSON over
  std `json`.
- `cmd/npm/main.ergo`: `npm resolve` over the two JSON flags; it
  chooses the host providers.
