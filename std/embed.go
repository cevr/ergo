// Package std holds the Ergo source of the language's prelude and
// standard library, embedded, and nothing else: its API is
// internal/stage0/stdlib. Go recompiles every importer of a package whose
// embedded files changed, so the importer is only stdlib, whose compiled
// form a std edit does not change; check, lower and the rest import stdlib
// and are not recompiled (gate-speed GS25). scripts/gs25-move-std-api keeps
// it so.
package std

import "embed"

// Sources are the std packages' .ergo files, by path under this directory.
// Only stdlib reads them.
//
//go:embed prelude.ergo builtin.ergo collections/*.ergo option/*.ergo core/*.ergo timeout/*.ergo task/*.ergo scope/*.ergo slices/*.ergo queue/*.ergo log/*.ergo trace/*.ergo strings/*.ergo strconv/*.ergo
//go:embed os/*.ergo os/host/*.ergo signal/*.ergo
//go:embed fs/*.ergo fs/mapped/*.ergo fstest/*.ergo
//go:embed io/*.ergo input/*.ergo term/*.ergo prompt/*.ergo
//go:embed utf8/*.ergo url/*.ergo
//go:embed flag/*.ergo api/*.ergo
//go:embed maps/*.ergo cmp/*.ergo set/*.ergo
//go:embed rand/*.ergo
//go:embed sync/*.ergo
//go:embed embed/*.ergo
//go:embed atomic/*.ergo pace/*.ergo
//go:embed filepath/*.ergo
//go:embed exec/*.ergo
//go:embed math/*.ergo bits/*.ergo decimal/*.ergo
//go:embed hex/*.ergo base64/*.ergo sha256/*.ergo crc32/*.ergo sha512/*.ergo sha1/*.ergo sha1dc/*.ergo hmac/*.ergo hkdf/*.ergo uuid/*.ergo ed25519/*.ergo
//go:embed machines/*.ergo
//go:embed csv/*.ergo codec/*.ergo json/*.ergo toml/*.ergo rpc/*.ergo config/*.ergo
//go:embed jsonschema/*.ergo
//go:embed mcp/*.ergo mcp/memory/*.ergo mcp/stdio/*.ergo mcp/httpmcp/*.ergo
//go:embed testing/*.ergo testing/allocs/*.ergo explore/*.ergo gen/*.ergo temporal/*.ergo
//go:embed tasks/*.ergo supervise/*.ergo pubsub/*.ergo stream/*.ergo
//go:embed schedule/*.ergo cron/*.ergo process/*.ergo
//go:embed http/*.ergo net/*.ergo nettest/*.ergo
//go:embed sql/*.ergo sqltest/*.ergo
//go:embed ratelimit/*.ergo ratelimit/memory/*.ergo
//go:embed kv/*.ergo kv/memory/*.ergo kv/file/*.ergo
//go:embed jobs/*.ergo jobs/memory/*.ergo jobs/file/*.ergo
//go:embed session/*.ergo session/memory/*.ergo session/file/*.ergo
//go:embed workflow/*.ergo workflow/memory/*.ergo workflow/file/*.ergo
//go:embed totp/*.ergo proof/*.ergo proof/memory/*.ergo proof/file/*.ergo
//go:embed actor/*.ergo
//go:embed journal/*.ergo journal/memory/*.ergo journal/file/*.ergo
//go:embed llm/*.ergo llm/memory/*.ergo llm/recorded/*.ergo
//go:embed time/*.ergo civil/*.ergo tz/*.ergo tz/iana/*.ergo tz/host/*.ergo cache/*.ergo
//go:embed arena/*.ergo dense/*.ergo
//go:embed ui/*.ergo
//go:embed text/*.ergo
//go:embed llm/*.ergo llm/memory/*.ergo
//go:embed lint/*.ergo
//go:embed bench/*.ergo
//go:embed ui/layout/*.ergo ui/scene/*.ergo ui/raster/*.ergo ui/font/*.ergo
//go:embed semver/*.ergo
//go:embed code/*.ergo
//go:embed graph/*.ergo codegraph/*.ergo
//go:embed html/*.ergo xml/*.ergo
//go:embed build/*.ergo
//go:embed glob/*.ergo
//go:embed color/*.ergo
//go:embed yaml/*.ergo
//go:embed markdown/*.ergo
//go:embed zlib/*.ergo
//go:embed archive/*.ergo
//go:embed metric/*.ergo
//go:embed content/*.ergo
//go:embed regex/*.ergo
//go:embed datafile/*.ergo
//go:embed lsp/*.ergo
//go:embed profile/*.ergo profile/memory/*.ergo
var Sources embed.FS

// Module is the module path this folder's ergo.mod declares: a program
// loaded from std's own source is of this module, and its ergo.laws is
// LedgerText, which only `go run ./scripts/stdlaws` writes.
const Module = "github.com/cevr/ergo/std"

// LedgerText is the std law ledger (runtime.md, Tests 10), as
// `go run ./scripts/stdlaws` writes it. Only stdlib reads it.
//
//go:embed ergo.laws
var LedgerText string

// TestRedText is the shipped standard-library test red list.
//
//go:embed std-red.txt
var TestRedText string
