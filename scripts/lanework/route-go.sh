# route-go.sh: the Go route of lanework.sh, sourced by it only when the
# route is go (ERGO_ROUTE=go, or ERGO_ROUTE unset and go on PATH). It
# holds every line of lanework.sh that runs the go command or names a Go
# variable: the shared Go cache, its trim, the lane's Go environment
# (GOCACHE, go.mod's Go first on PATH, GOROOT) and the Go warm-up. The
# native route never reads it; the Go route's deletion
# (GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED) deletes this file.

# The Go build cache every lane shares: one folder on the source's file
# system, outside the source and every workspace, so no clone or snapshot
# copies it. Go's cache is safe for concurrent go commands and trims
# itself by age (a day's trim of entries unused for five days), never by
# size: lanes kept 319 GB of distinct entries, all used within five days
# (2026-11-22), so trim_gocache bounds it by size too.
SHARED_CACHE=${LANE_GOCACHE:-/workspaces/.cache/ergo-gocache}
SHARED_CACHE_MAX_GIB=${LANE_GOCACHE_MAX_GIB:-40}

# lane_gocache prints the shared GOCACHE and makes its folder, placed as
# lane_shared_dir places a shared cache (outside the source, its
# workspace storage and the lane at $1, when given).
lane_gocache() {
  lane_shared_dir 'Go cache' "$SHARED_CACHE" ${1:+"$1"}
}

# trim_gocache bounds the shared cache at $1 by size, on the terms Go's
# own trim deletes on. Over SHARED_CACHE_MAX_GIB, it deletes the entries
# unused the longest, in steps of last use from four days down to two
# hours, until the cache is under the bound. Go marks an entry used at
# most once an hour, so an entry that a running build looked up is never
# deleted. Only the cache's entries (the files in its 00 to ff folders)
# are deleted, and one trim runs at a time; a second one skips.
trim_gocache() {
  case "$1" in /?*) ;; *) fail "trim of a cache that is not an absolute path: '$1'" ;; esac
  limit_kib=$((SHARED_CACHE_MAX_GIB * 1024 * 1024))
  (
    flock -n 8 || exit 0
    for minutes in 5760 2880 1440 720 360 120; do
      [ "$(du -sk "$1" | cut -f1)" -gt "$limit_kib" ] || break
      nice -n 19 find "$1" -mindepth 2 -maxdepth 2 -type f -mmin +"$minutes" -delete
    done
  ) 8>"$1/trim.lock"
}

# go_check_cache refuses a Go cache a clone would copy and bounds it.
go_check_cache() {
  cache=$(lane_gocache)
  trim_gocache "$cache"
}

# lane_go_env prints the Go lines of a lane's env.
lane_go_env() {
  cache=$(lane_gocache "$1")
  printf 'export GOCACHE=%s\n' "$cache"
  bin=$(lane_go_bin)
  if [ -n "$bin" ]; then
    printf 'export PATH=%s:$PATH GOTOOLCHAIN=local\n' "$bin"
  fi
  # GOROOT stated: a Go built with -trimpath (a test binary, ergo
  # itself) has no GOROOT of its own, and go/build's default then finds
  # no standard library (TRIMPATH-SHARE measure 1).
  printf 'export GOROOT=%s\n' "$(lane_goroot "$bin")"
}

# lane_goroot prints the GOROOT of the lane's Go: the folder above the
# toolchain's bin, or the go on PATH's when the lane has none.
lane_goroot() {
  if [ -n "$1" ]; then
    printf '%s\n' "${1%/bin}"
    return
  fi
  root=$(go env GOROOT)
  [ -n "$root" ] || fail 'go env GOROOT is empty'
  printf '%s\n' "$root"
}

# lane_go_bin prints the folder of the Go the source's go.mod names on
# its toolchain line, so a lane builds with it first on its PATH: by
# default the module cache's golang.org/toolchain of that version, for
# this host's GOOS and GOARCH; LANE_GO_BIN names another, which must
# hold go. With no toolchain line, or no such toolchain downloaded, it
# prints nothing and the lane uses the go on its PATH.
lane_go_bin() {
  if [ -n "${LANE_GO_BIN:-}" ]; then
    [ -x "$LANE_GO_BIN/go" ] || fail "LANE_GO_BIN has no go: $LANE_GO_BIN"
    printf '%s\n' "$LANE_GO_BIN"
    return
  fi
  version=$(awk '$1 == "toolchain" { print $2 }' "$SRC/go.mod" 2>/dev/null || true)
  [ -n "$version" ] || return 0
  dir="$(go env GOMODCACHE)/golang.org/toolchain@v0.0.1-$version.$(go env GOOS)-$(go env GOARCH)/bin"
  if [ -x "$dir/go" ]; then
    printf '%s\n' "$dir"
  fi
}

# go_warm builds the source with the shared Go cache, then bin/ergo and
# the Ergo-built tools, then vets it.
go_warm() {
  cache=$(lane_gocache)
  trim_gocache "$cache"
  (
    cd "$SRC"
    umask 022
    export GOCACHE="$cache" GOMEMLIMIT=6GiB GOMAXPROCS=${GOMAXPROCS:-2} GOFLAGS=-p=2
    bounded go build ./...
    # scripts/build-ergo.sh builds bin/ergo (stage 0, without cgo:
    # internal/ergobuild, so a package above net is a separate cache entry
    # per cgo setting) and bin/ergo-self (compiler/cmd/ergo, built by the
    # fresh bin/ergo).
    bounded sh scripts/build-ergo.sh
    bounded go vet ./...
  ) 9>&-
}
