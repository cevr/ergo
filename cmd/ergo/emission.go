package main

import (
	"os"

	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0front"
)

// fallbackOff reports whether IR lowering refuses bodies that fall back to
// the text emitter. Text fallback is refused by default; -fallback=on or
// ERGO_FALLBACK=on opts in (with an explicit -fallback= flag taking
// precedence over the environment variable).
func fallbackOff(opts fileOptions) bool {
	switch opts.fallback {
	case "on":
		return false
	case "off":
		return true
	}
	return os.Getenv("ERGO_FALLBACK") != "on"
}

// fallbackKey is opts' fallback setting for the warm cache key.
func fallbackKey(opts fileOptions) string {
	if opts.fallback != "" {
		return opts.fallback
	}
	if os.Getenv("ERGO_FALLBACK") == "on" {
		return "on"
	}
	return "off"
}

// irLowering is BuildRequest.IR of a build that tc links: every ergo
// build lowers through IR but a coverage build (build.CoverVariable,
// tc.Cover), which is the source lowering, the reference every IR body
// agrees with. go build -cover counts only Go bodies: an IR body has none
// (its function is bodiless in the Go, so its lines are never covered),
// and the counter cover writes into a generic function's placeholder body
// makes the patched compile refuse it ("has a Go body as well as an IR
// body"). Every build request of this command takes IR from here.
func irLowering(tc build.Toolchain) bool { return tc.Cover == "" }

// emissionRequest is the part of a build request of the loaded package l
// that decides the Go module a build of mode links: its mode, its source,
// the IR lowering, and for a run build the rewrite-law ledger it lowers
// with and whether a stale entry refuses. ergo build, ergo test and every
// --emitted reading (printEmitted, test --emitted --json) take it from
// here, so a digest names the module the build links: a reading of its
// own once hashed the text lowering where builds linked the IR one, and
// an edit of the IR lowering replayed the examples runner's old verdicts
// (gate-speed GS32c). The caller adds what only a build needs (output,
// cache, toolchain, reuse).
func emissionRequest(opts fileOptions, l loaded, mode build.Mode) stage0front.BuildRequest {
	req := stage0front.BuildRequest{Mode: mode, Source: l.source.Admitted(), IR: irLowering(build.HostToolchain())}
	req.NoViews, req.Rewrites = opts.noViews, opts.rewrites
	req.NoFallback = fallbackOff(opts)
	if mode == build.ModeBuild {
		req.Ledger, req.Locked = ledgerPath(opts.file), opts.locked
	}
	return req
}
