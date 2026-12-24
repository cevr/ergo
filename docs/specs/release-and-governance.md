# Release and governance

How a Go-free `ergo` is built from a seed, released, signed, upgraded and tested in hosted CI, and what Ergo 1.0 promises. Today `bin/ergo` is stage 0, built by Go (`CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo`), and the self-hosted CLI is `compiler/cmd/ergo` built by it (`scripts/build-ergo.sh`). The seed chain in [tooling.md, Bootstrap and release](../tooling.md#bootstrap-and-release) and `toolchain/seed.lock` builds every seed with Go. This document replaces Go as the first step. Its last section lists the units that build it.

Owner, the goal (2026-12-15): "we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine". Owner, the roadmap (2026-12-11): "for now, our goal is get off to native backend, and we can fix the fallout after we're done". Owner, the capstone (2026-11-12): "Ergo builds Ergo". Owner on self-containment (2026-11-29): "how can we make ergo as as self-contained possible and yet as scalable as possible without kind of locking people in to specific back ends".

Each decision below names the owner's words it follows, or is marked **the spec's choice** with its reason. Two are **assumed, awaiting the root's ruling**; each is marked on its own line, so a different ruling is a small edit. Nothing in this document, and nothing in the units it lists, publishes a release, creates a tag on the public repository, or makes a paid call: publishing is reserved to the owner ([tooling.md, Bootstrap and release](../tooling.md#bootstrap-and-release): "A release needs an explicit owner request (publishing)").

## Terms

- **Seed**: a native `ergo` executable, built from `compiler/cmd/ergo`, that builds stage 1 of the tree. It is named by `toolchain/seed.lock` and identified by its sha256 for each platform.
- **Stage k**: the `ergo` that stage k-1 builds from the tree's `compiler/cmd/ergo` with the tree's `std` (`ERGO_STD=<tree>/std`); stage 0 is the seed.
- **Prefix**: an install folder with `bin/ergo` and `share/ergo/std`. `stdroot.Installed` (`compiler/cmd/ergo/stdroot/stdroot.ergo`) looks for std at `<exe dir>/../share/ergo/std`, then `<exe dir>/std`; `scripts/gofree/install.sh` already makes this layout, with `std/gostd` left out.
- **Platform**: one of linux/amd64, linux/arm64, darwin/arm64, the three targets with a prebuilt runtime table (`compiler/nativert/prebuilt_linux_amd64.ergo`, `prebuilt_linux_arm64.ergo`, `prebuilt_darwin_arm64.ergo`).

## Prior art

PRIOR_ART.md, [Bootstrapping a self-hosted compiler](../../PRIOR_ART.md#bootstrapping-a-self-hosted-compiler-2026-11-12), already covers Go's chain from go1.4, Go's reproducible toolchains and Rust's `src/stage0`. Added here:

| Project | How it gets a compiler to a user | What Ergo takes | What Ergo leaves |
| --- | --- | --- | --- |
| Gleam | One Rust-built binary per platform, built and attached to the GitHub release by CI, with a sha256 file per asset; package managers repackage it. | One self-contained binary per platform from CI, digests beside the assets. | The second language: Gleam's binary needs Rust to exist; Ergo's needs only an earlier Ergo. |
| ReScript | Prebuilt binaries per platform inside npm packages (`@rescript/<platform>`), chosen by npm's `os`/`cpu` fields at install. | The per-platform split is decided by the installer, never by the user. | A package manager as the delivery channel: Ergo's install is a tarball and `ergo upgrade`, with no runtime besides the binary. |
| Elixir | Needs Erlang/OTP installed; ships precompiled `.ez`/zip archives of BEAM files per OTP major, and `mix` is upgraded with the language. | Std shipped as files beside the binary, versioned with it. | A required host runtime: the Ergo binary carries its runtime. |
| Go (go1.4 to 1.20, then N-2) | A released binary of an earlier Go builds the toolchain; a self-rebuild follows. | A seed that is a released binary of an earlier Ergo; the compiler uses only what the seed accepts. | A seed frozen for years. |
| Zig | A checked-in `zig1.wasm` plus a C program that translates it to C, compiled by the system C compiler, starts the chain. | A chain that starts from an artifact whose bytes are pinned. | The checked-in blob and the host C compiler. |

**Which shape fits.** Ergo's runtime objects are already prebuilt tables in the source: `scripts/nativert-prebuilt` compiles the C runtime once and writes its object bytes as hex literals into `compiler/nativert/prebuilt_<os>_<arch>.ergo`, which `nb2` writes into `.rodata` and links. A build of `compiler/cmd/ergo` therefore needs no C compiler, no linker and no assembler: an `ergo` executable and the source are the whole input. Zig's shape exists to remove a dependency on a host toolchain; Ergo has none to remove, so a wasm or C seed would add a translator for nothing. Go's and Rust's shape fits: a released binary of an earlier compiler, pinned by digest, builds the tree, and a self-rebuild proves the result. **The spec's choice**, for that reason. The prebuilt tables keep the C sources as their own source of truth; clang regenerates them, and that is a maintainer's step when `compiler/nativert/*.c` changes, never a bootstrap step (`-check` compares the recorded `SourcesSHA256` on a host without clang).

## Native Seed Bootstrap Chain

1. **The seed is a released native `ergo`.** It is `compiler/cmd/ergo` at a seed's source commit, built natively (by the stage that commit's own chain produced), one executable per platform. It is not Go-built and not `bin/ergo`. Follows "Ergo builds Ergo" (owner, 2026-11-12) and the roadmap's milestone R3 (every `ergo` command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O).

2. **Where the seed comes from.**

   Assumed, awaiting the root's ruling: the seed is fetched by sha256 digest from the GitHub Releases of the repository (`https://github.com/cevr/ergo/releases`), the digest pinned in the checked-in `toolchain/seed.lock`; the binary is never checked in.

   This keeps the 2026-11-12 rule that seeds are published as GitHub release assets ([tooling.md](../tooling.md#bootstrap-and-release)). A checked-in binary would put three platforms of a ~multi-megabyte executable into git history at every bump; a digest in the lock gives the same pin.

3. **The lock.** `toolchain/seed.lock` keeps its line format and gains one key; a native lock reads:

       seed seed-<n>
       built-by native
       source <40-hex commit>
       package ./compiler/cmd/ergo
       url https://github.com/cevr/ergo/releases/download/{seed}/ergo-{goos}-{goarch}
       sha256 linux/amd64 <hex>
       sha256 linux/arm64 <hex>
       sha256 darwin/arm64 <hex>

   `built-by native` says the seed is built by `ergo build` in `compiler/` (not by `go build` with a `go` release); a stanza with no `built-by` line is today's Go seed, read by `scripts/bootstrap` as now. `go RELEASE` is absent from a native lock. Every platform has a digest; a platform without one has no Go-free bootstrap.

4. **The driver has no Go.** `scripts/build-ergo.sh --seed` is POSIX `sh` with `curl`, `shasum -a 256` (or `sha256sum`), `tar` and `git`, as `compiler/nb2/nb2fixpoint.sh` is. **The spec's choice**: the driver must run before any `ergo` exists, so it cannot be Ergo, and the riff's rule forbids it being Go. It takes the seed from `<cache>/seed/<sha256>`, else from the file `ERGO_SEED_FILE` names, else downloads the lock's `url` and keeps it only when its digest is the lock's (a different digest is refused with both digests named; it is never replaced, because a published binary that differs from its source is a finding). `<cache>` is the folder `ergo` already uses (`compiler/obs/host`'s `Root`: `ERGO_CACHE`, else `XDG_CACHE_HOME/ergo`, else the user's cache folder), computed the same way in `sh`.

5. **The chain.** From the seed, the driver builds stage 1, stage 2 and stage 3 of `compiler/cmd/ergo`, each in `compiler/` with `ERGO_STD=<tree>/std`, each with the stage before it, and requires stage 2 and stage 3 to be the same bytes. This is `compiler/nb2/nb2fixpoint.sh`'s rule ("stage 2 equals stage 3"), and the driver is that script's generalisation from `./cmd/ergo-nb2` to `./cmd/ergo`: `NB2FIXPOINT_ERGO=<seed> NB2FIXPOINT_PKG=./cmd/ergo` is its first form. Stage 3 is the build's output. The build directory and package are the same for all stages, so no path in an image can differ between them.

6. **A seed reproduces itself.** A seed is the stage 3 of its source commit, and stage 2 equals stage 3, so the seed building its own source gives its own bytes. `build-ergo.sh --verify-seed` checks exactly that: it exports the lock's `source` with `git archive` into two clean folders at different paths, has the seed build `./cmd/ergo` in each (with that export's std), and requires both images to equal the seed's digest. This needs no earlier seed and no Go, and it is the first implementation unit, on linux/amd64. **The spec's choice**: it is the strongest check a single binary allows, and it is cheap.

7. **A seed is verified against its predecessor.** `build-ergo.sh --verify-seed --chain` takes the previous seed (the lock at the parent of the commit that last changed `toolchain/seed.lock`), builds the new seed's source with it to stage 3, and requires the lock's digest. Together with item 6 this ties every seed to the one before it, and the chain of seed tags ends at the last Go-built seed, which `go run ./scripts/bootstrap verify-seed` rebuilt from Go source. That tag, `seed-go-final`, is the anchor: while a Go toolchain exists anywhere, the whole chain can be replayed from source, as Go's chain from go1.4 can. Every seed tag is kept ([tooling.md](../tooling.md#bootstrap-and-release), Seed bump 4).

8. **Cross-host agreement.** `ergo build --platform P` exists (`compiler/cmd/ergo/build_cmd.ergo`). The linux/amd64 seed builds the stage 3 of each other platform, and that image must equal the digest the native host's chain gives for P. A miscompile that depends on the host's own architecture then shows as a difference. **The spec's choice**: it is the diverse double-compile that one compiler with three hosts can do, and it lets one linux/amd64 runner produce every release binary, checked by the native runners.

9. **Making a new seed.** A seed bump picks a commit `C` (before 1.0 any gated commit of main; after 1.0 the previous release, as [tooling.md](../tooling.md#bootstrap-and-release) already rules), runs `build-ergo.sh --seed-lock -seed seed-<n> -source C` on linux/amd64, which builds the chain at `C` from the current seed on every platform (natively where the host is that platform, else with `--platform`), runs item 6 on each image, and prints the lock. The bump commits the lock alone. The batch integrator runs `build-ergo.sh --verify-seed` and `build-ergo.sh --verify-seed --chain` before the batch lands and tags `seed-<n>` on `C`; publishing the seed's binaries is the owner's act. Until they are published, `build-ergo.sh` builds the seed from `source` with the previous seed (item 7) instead of downloading it.

10. **The language the compiler is written in.** The compiler and the std it imports use only what the seed accepts. The three-commit rule of [tooling.md](../tooling.md#bootstrap-and-release) holds unchanged: stop using a construct, bump the seed, remove it. `compiler/CHANGES-since-seed.md` keeps recording what the tree's formatter changed since the seed; a native seed bump empties it as a Go seed bump does.

11. **The first native seed.** `seed-<n>` with `built-by native` is made once from the last tree in which `bin/ergo` is built by Go: that tree's `scripts/build-ergo.sh` gives `bin/ergo-self`, whose stage 3 (the fixpoint of item 5 started from `bin/ergo-self`) is the first native seed. From then on `go run ./scripts/bootstrap` and `build-ergo.sh` both build the tree, and must give the same stage 3, until the Go driver is deleted at the unit that deletes `cmd/ergo`'s Go.

## Release Artifacts, Signing, and Upgrade

1. **Where releases are published.**

   Assumed, awaiting the root's ruling: releases are published as GitHub Releases of the origin repository (`github.com/cevr/ergo`), the same place seeds are fetched from.

   Publishing one is an act reserved to the owner. The pipeline below prepares a draft release; it never publishes.

2. **Artifacts.** For each platform, one archive `ergo-<version>-<os>-<arch>.tar.gz` that unpacks to the prefix layout:

       ergo-<version>-<os>-<arch>/bin/ergo
       ergo-<version>-<os>-<arch>/share/ergo/std/...
       ergo-<version>-<os>-<arch>/LICENSE

   `bin/ergo` is the stage 3 of item 5 above; `share/ergo/std` is the tree's `std/` without `std/gostd`, as `scripts/gofree/install.sh` installs it. The bare executable is also attached as `ergo-<os>-<arch>`, so a release can be a seed with the existing `url` template. Each archive is reproducible: entries sorted by name, mode 0644 or 0755, uid and gid 0, mtime the source commit's commit time, gzip with no name and no time. Two builds of the same commit give the same archive bytes (unit RG-PACK). darwin/amd64 is not a platform: it has no prebuilt runtime table, and the Go route's darwin/amd64 binaries end with Go. **The spec's choice**: a platform is added by adding its prebuilt table, its CI runner and its row here.

3. **Checksums.** One `SHA256SUMS` file per release, a line `<hex>  <asset name>` for every asset, sorted by name. `seed.lock` digests and `SHA256SUMS` lines for the bare executables are the same values.

4. **Signing.** `SHA256SUMS` is signed with Ed25519 (RFC 8032) and the signature attached as `SHA256SUMS.sig` (64 raw bytes, base64, one line). The public keys `ergo` trusts are listed in the checked-in `toolchain/release-keys` (one `ed25519 <base64 key> <name> <valid-from version>` per line) and compiled into `ergo` from that file. The private key is the owner's and never in CI or in the repository; the owner signs on his machine after his own rebuild agreed (item 6). **The spec's choice**: `std/ed25519` already verifies Ed25519 in pure Ergo, so `ergo upgrade` verifies with no external tool, and signing stays with the person who publishes. A key is rotated by a release whose `SHA256SUMS` is signed by the old key and whose `toolchain/release-keys` adds the new one; a key is revoked by a release that removes it, and `ergo` refuses a signature by a key it no longer lists. GitHub's build-provenance attestation may be attached as extra evidence; `ergo` never requires it.

5. **Version.** A release is `vMAJOR.MINOR.PATCH`, tagged on its source commit; `ergo version` prints it from `compiler/ergoversion` (a build without release metadata prints `devel`, as now). Before 1.0 the major is 0.

6. **`ergo upgrade`.** A new command of the self-hosted CLI:

       ergo upgrade [--check] [--to vX.Y.Z] [--prefix DIR]

   - It finds its prefix from its own executable (`<exe dir>/..`, the folder `stdroot.Installed` reads) and refuses (exit 2, one line) when that folder is not an ergo prefix (no `share/ergo/std/ergo.mod` naming std's module) or is not writable: an `ergo` installed by a package manager is upgraded by that manager.
   - It reads the target release (the latest, or `--to`), downloads `SHA256SUMS`, `SHA256SUMS.sig` and its platform's archive, verifies the signature against a compiled-in key, then the archive's digest, and refuses on either failure with the reason; it writes nothing into the prefix before both hold.
   - It unpacks into `<prefix>.new` beside the prefix, runs `<prefix>.new/bin/ergo version` and requires the target version, then renames the prefix to `<prefix>.old` and `<prefix>.new` to the prefix, so a run that stops halfway leaves a working prefix. `<prefix>.old` is removed at the next successful upgrade.
   - `--check` prints the installed and the latest version and exits 0, or 1 when an upgrade is available, and changes nothing. It never downgrades unless `--to` names an older version.
   - It contacts only `github.com` and its release asset host, and only when run.

   **The spec's choice**: the shape of `rustup self update` and `deno upgrade`, with the signature check `std/ed25519` makes possible.

7. **Install.** The README's "Try it" section gains the release install (download the archive, check it against `SHA256SUMS`, unpack anywhere, put `bin/` on `PATH`) above the build from source, which becomes `scripts/build-ergo.sh --bootstrap` once Go is gone.

## Hosted CI Without Go

1. **Host.** GitHub Actions on the origin repository, hosted runners only: `ubuntu-24.04` (linux/amd64), `ubuntu-24.04-arm` (linux/arm64), `macos-15` (darwin/arm64). **The spec's choice**: the repository is on GitHub, and these runners are free for public repositories, so no check here costs money.

2. **No Go on the runner.** Hosted images ship a Go toolchain, so "no Go" is enforced, not assumed: every job runs its steps through `scripts/gofree/rows.sh`'s environment (`env -i`, a fresh `HOME` and `TMPDIR`, a `PATH` of symlinks to a fixed tool list), which refuses to start when `go`, `cc`, `gcc` or `clang` resolves. A job never runs `actions/setup-go`. Follows the roadmap's milestone R3 (every `ergo` command passes in the Go-free environment).

3. **Jobs on every push and pull request.**

   | Job | Runner | What it runs |
   | --- | --- | --- |
   | bootstrap | each platform | `build-ergo.sh` fetches the seed by digest (cached by seed name and digest), builds stages 1 to 3, requires stage 2 = stage 3, uploads stage 3. |
   | cross | ubuntu-24.04 | Builds the linux/arm64 and darwin/arm64 stage 3 with `--platform` and requires each to equal the native bootstrap job's image (Native Seed Bootstrap Chain 8). |
   | gate | each platform | The Go-free gate with the job's stage 3 at `build/gofree-prefix`: `ergo fmt`, `ergo check`, `ergo lint` (one path at a time), `ergo test` over `compiler/...` and `std/...`, and the Go-free rows of `scripts/gofree`. The land's heavier checks stay on the land host. |
   | seed | ubuntu-24.04, on a change of `toolchain/seed.lock` | `build-ergo.sh --verify-seed` and `build-ergo.sh --verify-seed --chain`. |

   While `cmd/ergo`'s Go exists, the Go gate stays where it runs today; the hosted jobs are added beside it and replace it at R3, not before.

4. **Release workflow.** On a pushed tag `v*` (the owner creates it), one workflow runs the bootstrap job on each platform, the cross job, and the reproducible pack, writes `SHA256SUMS`, and creates a **draft** release with the archives, the bare executables and `SHA256SUMS`. It holds no signing key and cannot publish. The owner then rebuilds the release on his Mac with `build-ergo.sh` (`build-ergo.sh --pack` with the tag), compares with the draft's `SHA256SUMS` (they must be equal), signs `SHA256SUMS`, attaches the signature and publishes. **The spec's choice**: two builds on independent machines must agree before a key touches the digests, which is Go's `gorebuild` lesson brought forward to before publishing.

5. **Caches and secrets.** The only cache is the seed (keyed by its digest) and `ergo`'s own build cache (keyed by the commit's `compiler/` and `std/` tree hash). No job has a secret; the default `GITHUB_TOKEN` creates the draft with `contents: write` on the release workflow only.

## Governance and 1.0 Compatibility Promise

1. **Who decides.** The owner decides the language, the promise and every release. Decisions are recorded in `docs/decisions.md` with the owner's words and date; a proposal is a GitHub issue on the origin repository. Agents propose, implement and verify; a seed bump is landed by the batch integrator, and publishing a seed or a release, creating a release key and signing are the owner's acts ([tooling.md](../tooling.md#bootstrap-and-release): "Publishing the seed needs an owner request").

2. **Before 1.0.** No promise. Semantics may change when the change is correct and better, as the owner's goal allows ("If we can correctly change semantics, I mean, like introduce a better way, that's fine"); a change of meaning is recorded in `docs/decisions.md` and ships with an `ergo fix` rewrite where one is mechanical. Go is the initial oracle of behaviour ("Go acts as the initial oracle, and then we can move past it if possible"): a difference from Go is either a recorded, better semantics or a bug.

3. **What 1.0 promises.** A module that checks and passes its tests with Ergo 1.x checks and passes them with every later 1.y, and means the same. Covered:
   - the language as [docs/spec](../spec/) defines it: syntax, typing, the meaning of every construct, laws and their runners;
   - std's exported API under `share/ergo/std` (names, signatures, documented behaviour), except packages marked experimental in their doc comment;
   - the CLI: command names, flags, exit codes, and the field names and meaning of every `--json` output and MCP tool schema (agents read them);
   - the module files (`ergo.mod`, `ergo.cases`, `ergo.laws`) and the install layout (`<prefix>/bin/ergo`, `<prefix>/share/ergo/std`);
   - diagnostic codes (`E_STD`, `S001`, ...): a code keeps its meaning.

   Not covered: the text of a diagnostic and of human-readable output; performance (it is measured and tracked against the floor, and a regression is a bug, not a broken promise); the bytes of executables, objects, caches and receipts between versions; `compiler/` packages as a library; anything a flag or doc comment marks experimental; a fix that makes the implementation hold to the spec; a fix for a security problem, which may break a program that relied on it.

4. **How meaning changes after 1.0.** Only through the language version: `ergo.mod` gains an `ergo 1.N` line, the version whose meaning the module asks for (Go's `go` line). A change of meaning applies to modules that declare the version it shipped in; `ergo fix --to 1.N` rewrites a module up, and an `ergo` reads every earlier `1.x` module. A 2.0 is the only way to drop that. **The spec's choice**: it is the one mechanism that lets a better semantics ship after 1.0 without changing what an existing program means, which is the owner's "without incorrectly changing semantics".

5. **Support.** The latest release is supported; a security fix is released for the latest minor only. The seed of a release is the release before it, so the chain from any 1.x to the next is one step.

## Implementation Units

Each unit lands with its red check red at the base it starts from and green at its head. The first is the seed's reproducibility check on linux/amd64. A command that runs `ergo` needs the unit's own bootstrap output; until `scripts/build-ergo.sh --bootstrap` exists, `bin/ergo-self` from `scripts/build-ergo.sh` stands in.

| # | Unit | What it builds | Red check |
| --- | --- | --- | --- |
| 1 | RG-SEED-REPRO-LINUX-AMD64 | `scripts/build-ergo.sh --verify-seed --platform linux/amd64` (Native Seed Bootstrap Chain 6): two clean exports of a source, each built by the seed, both equal to the seed's digest; with `--self-test` on stub compilers as `nb2fixpoint.sh` has. Its first seed is a local stage 3 of the tree (item 11), since no native seed is published. | `sh scripts/build-ergo.sh --verify-seed --platform linux/amd64 --seed build/s3 --source HEAD` exits 0 (red: the file does not exist, exit 127). |
| 2 | RG-SEED-LOCK-NATIVE | The `built-by native` lock (Native Seed Bootstrap Chain 3), `build-ergo.sh`'s fetch by digest from the lock's `url` and cache, and its refusal of a wrong digest; `scripts/bootstrap` keeps reading the stanza with no `built-by` line. | `sh scripts/build-ergo.sh --self-test` prints `self-test: ok`, with a case that serves a wrong digest from a `file://` fixture. |
| 3 | RG-BOOTSTRAP-GOFREE | `build-ergo.sh --bootstrap OUT`: seed, stages 1 to 3, stage 2 = stage 3, under `scripts/gofree/rows.sh`'s environment. | `scripts/gofree/rows.sh` with a row `bootstrap` running `build-ergo.sh --bootstrap` passes with no `go` on `PATH`. |
| 4 | RG-FIRST-NATIVE-SEED | The first `built-by native` lock from the last Go-built tree (item 11), committed with `seed-go-final` named. Publishing its binaries waits for the owner. | `build-ergo.sh --verify-seed` on each of the three platforms (darwin/arm64 on the Mac check host) exits 0 with the committed lock. |
| 5 | RG-SEED-CHAIN | `build-ergo.sh --verify-seed --chain` and `build-ergo.sh --seed-lock` (items 7 and 9). | `build-ergo.sh --verify-seed --chain` on a lock whose `source` differs from the predecessor's stage 3 exits 1 naming both digests (fixture). |
| 6 | RG-CROSS-AGREE | Native Seed Bootstrap Chain 8: linux/amd64-built `--platform linux/arm64` and `darwin/arm64` images equal the native ones. | `build-ergo.sh --cross` compares the three images and exits 0; red while `--platform` builds of `./cmd/ergo` differ or fail. |
| 7 | RG-PACK | Reproducible archives and `SHA256SUMS` (Release Artifacts 2 and 3). | `build-ergo.sh --pack` twice into two folders gives the same `SHA256SUMS`; red: absent. |
| 8 | RG-SIGN-VERIFY | `toolchain/release-keys`, compiled in; `ergo release verify SHA256SUMS SHA256SUMS.sig` over `std/ed25519`. A seeded property: a flipped bit of the file or signature is refused. | `ergo release verify` on a fixture signed by a test key exits 0 and on a mutated one exits 1; red: `release` is not a command (exit 2). |
| 9 | RG-UPGRADE | `ergo upgrade` (Release Artifacts 6) against a local fixture release served from files. | `ergo upgrade --check` against the fixture prints both versions; an interrupted swap leaves a working prefix; red: `upgrade` is not a command (exit 2). |
| 10 | RG-CI-GOFREE | `.github/workflows/ci.yml` with the four jobs of Hosted CI Without Go 3, each through the Go-free environment. | `test -f .github/workflows/ci.yml`, and its run on a pull request is green on the three runners. |
| 11 | RG-RELEASE-WORKFLOW | `.github/workflows/release.yml` (Hosted CI Without Go 4), draft only, no secret. | A tag on a fork makes a draft release whose `SHA256SUMS` equals `build-ergo.sh --pack`'s on the Mac. |
| 12 | RG-NATIVERT-PREBUILT-TWIN | `scripts/nativert-prebuilt`'s `-check` in Ergo, its Go deleted or its blocking caller named (riff rule of 2026-12-11). | The Ergo twin's `-check` agrees with the Go one on each table; red: no twin. |
| 13 | RG-COMPAT | `docs/compatibility.md` with the promise above, and the `ergo 1.N` line of `ergo.mod` read by the checker. | `ergo check` of a module whose `ergo.mod` names a later version than the binary's refuses it with one diagnostic; red: the line is unknown. |
| 14 | RG-README-INSTALL | README's install from a release (Release Artifacts 7), and [tooling.md, Bootstrap and release](../tooling.md#bootstrap-and-release) pointing here for the Go-free chain. | `grep -n 'SHA256SUMS' README.md` finds the install step; red: absent. |
