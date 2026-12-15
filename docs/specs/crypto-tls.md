# Native crypto, TLS 1.3, system roots and DNS

Status: spec (LC-SPEC-STD-CRYPTO-TLS-DNS, 2026-12-15). Scope: what the
native route needs so that `std/http` speaks HTTPS and `std/net` dials a host
name without Go's `crypto/tls`, `crypto/x509` and `net`.

Goal (owner, restated 2026-12-14): Go is the floor and the first oracle.
Each native piece first answers what Go answers (the same bytes on the wire,
the same accepted and rejected chains, the same addresses in the same
order), held to Go by a law on the Go route, as `SumAgreesWithGo` holds
`std/sha256/native.ergo` to Go's `crypto/sha256`. Where Ergo can do better without
changing what a correct program observes (a constant-time property the
checker holds instead of a reviewer, a typed failure instead of an error
string), it does, and this spec names each such place.

## Where it stands

- Plain TCP and Unix sockets are native: `std/net/native.ergo` over
  `compiler/nativert/ergo_net.c`. A host other than a literal address or
  `localhost` fails with `nameReason` ("name resolution is not on the native
  route (docs/specs/crypto-tls.md)").
- HTTP on the Go route is `runtime/v1/http/http_client.go`: a cloned
  `http.DefaultTransport` per header budget, so TLS, roots, proxies and DNS
  are Go's. The loopback transport refuses a non-loopback origin
  (`HTTPDenied`). Native `std/http` serves plain HTTP only.
- Digests and MACs are native Ergo already: `std/sha256/native.ergo`,
  `std/sha512/native.ergo`, `std/sha1/native.ergo`, `std/hmac/native.ergo` (HMAC-SHA1,
  -SHA256, -SHA512, keyed states that resume Go's `MarshalBinary` form, and
  `equalBody`, a constant-time compare). `std/ed25519` is pure Ergo (RFC 8032).
- Randomness: `std/rand`'s `SecureHost` draws from `secureBytes`, which the native
  route binds to `ergo_rand_bytes` (kernel `getrandom` in
  `compiler/nativert/ergo_os.c`). `std/bits` has `Add64`, `Sub64` and `Mul64`.

## Prior art

- **Gleam and Elixir (BEAM).** Neither owns crypto. Both call OTP: `:crypto`
  is a NIF over OpenSSL's libcrypto, `:ssl` implements TLS 1.2/1.3 in Erlang
  over it, `:public_key` parses X.509 and, since OTP 25,
  `public_key:cacerts_get/0` loads the OS roots (a list of Linux PEM bundle
  paths; on macOS it shells out to `security find-certificate`). DNS is
  `:inet_res` (an Erlang stub resolver reading `resolv.conf` and the hosts
  file) or the native `inet_gethost` port program over `getaddrinfo`. Elixir's
  HTTP clients (Mint, Finch, Req) add `castore`, a vendored Mozilla bundle,
  because the OS store was not always reachable. Gleam's JS target uses the
  host's `fetch`.
- **ReScript (JS).** Binds Node: `tls` and `https` are OpenSSL inside Node;
  `dns.lookup` is `getaddrinfo` on libuv's thread pool, `dns.resolve*` is c-ares
  reading `resolv.conf`. Roots are Node's bundled Mozilla list unless
  `--use-system-ca` / `NODE_EXTRA_CA_CERTS`.
- **Go (the floor).** Pure-Go `crypto/tls` (TLS 1.2 and 1.3, client default
  key shares X25519MLKEM768 then X25519 since Go 1.24), `crypto/x509` with
  `systemRoots`: on Linux the first readable file of a fixed list
  (`/etc/ssl/certs/ca-certificates.crt`, `/etc/pki/tls/certs/ca-bundle.crt`,
  `/etc/ssl/ca-bundle.pem`, `/etc/pki/tls/cacert.pem`,
  `/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem`, `/etc/ssl/cert.pem`) plus
  the directories `/etc/ssl/certs` and `/etc/pki/tls/certs`, overridden by
  `SSL_CERT_FILE` and `SSL_CERT_DIR`; on macOS (since Go 1.18) verification is
  handed to Security.framework (`SecTrustEvaluateWithError`) through libSystem
  trampolines without cgo. The resolver is pure Go on Linux (hosts file,
  `nsswitch.conf`, `resolv.conf`, A and AAAA in parallel, TCP on truncation,
  RFC 6724 sorting) and libSystem's on macOS.
- **Freestanding runtimes (what Ergo is).** No libc on Linux, so nothing to
  borrow there. Zig's std is the closest model: `std.crypto` primitives,
  `std.crypto.tls.Client` (began TLS 1.3 only, client only),
  `std.crypto.Certificate.Bundle` rescans the Linux PEM files and on macOS
  parses the system keychain file itself, and `std.net` parses
  `/etc/hosts` and `resolv.conf` and speaks DNS itself. Rust's rustls (with
  ring or aws-lc-rs) and `rustls-platform-verifier` show the split Go also
  makes: own the protocol, hand verification to the platform where the
  platform owns trust (macOS). BearSSL is the reference for constant-time
  code without hardware help (bitsliced AES, `ghash_ctmul64`).

The lesson Ergo takes: own the protocol and the primitives (as Go and Zig
do; no OpenSSL to link on a no-libc Linux binary), read Linux trust from the
PEM files exactly as Go does, and on macOS ask Security.framework as Go does,
since the Mach-O route links libSystem already (`compiler/nativert/ergo_sys_darwin.c`).

## Threat Model and Audit Boundary

**Assets.** Session keys and traffic secrets, private keys (Ed25519 seeds,
ECDHE scalars), the integrity of the peer's identity (the chain and the host
name), and the integrity of resolved addresses.

**Adversaries in scope.**

1. An active network attacker between client and server: reads, drops,
   reorders, replays, injects and rewrites any byte, and runs servers of its
   own with certificates from any CA not in the trust store. TLS 1.3 with
   chain and name verification must defeat it; a failure is a typed
   `Unverified` or `Alert` failure, never a silent downgrade.
2. A malicious server that holds a valid certificate for its own name: it
   may send malformed records, oversized lengths, deep chains, huge
   extensions and decompression bombs. Every parser is total (a bad input
   is a failure, never a defect or an unbounded allocation) and every
   length is bounded before it is allocated.
3. An off-path DNS spoofer: it guesses the query ID and source port. Each
   query draws a fresh 16-bit ID from `SecureHost`, the source port is the
   kernel's ephemeral choice, and an answer is taken only when its ID, its
   question (name, type, class; name compared case-insensitively) and its
   source address match the query. Go does the same and no more.
4. A co-resident attacker who measures time and cache behaviour of the
   process: every operation on secret data is constant time (next section).

**Out of scope.** An on-path DNS attacker (DNS is unauthenticated; TLS name
verification is the defence, as in Go; no DNSSEC validation, the `trust-ad`
option is passed through only), power and EM analysis, fault injection,
speculative-execution gadgets beyond the constant-time discipline, a
compromised root store or OS, and memory disclosure by other bugs of the
same process. Key zeroization is best effort: the native heap frees a
secret buffer after overwriting it (a `secret` drop hook in the RC runtime),
which Go cannot promise because its GC copies; that is a place Ergo goes
past the floor.

**Audit boundary.** Everything that touches secret bytes or decides trust
lives in a closed set of std packages, and nothing else in the tree may
implement a cipher, a curve, a MAC compare or a certificate check:

| Package | Holds |
|---|---|
| `std/sha256`, `std/sha512`, `std/sha1`, `std/hmac` | digests, HMAC, constant-time equal (existing) |
| `std/ed25519` | Ed25519 (existing) |
| `std/rand` (`secure.ergo`) | the only source of key material (existing) |
| `std/hkdf` | HKDF-Extract/Expand (RFC 5869), TLS 1.3 `HKDF-Expand-Label` |
| `std/aead` | AES-128/256-GCM, ChaCha20-Poly1305 behind one `AEAD` operation type |
| `std/ecdh` | X25519, P-256 ECDHE (later ML-KEM-768 hybrid) |
| `std/x509` | PEM, DER, X.509 parse, RSA and ECDSA verify, chain building, name check, root stores |
| `std/tls` | record layer, key schedule, handshake machine |
| `std/dns` | hosts file, resolver configuration, wire format, the stub resolver |

The audit set is these files plus the `extern` lines they hold; an
implementation unit that adds a file to the set names it in this table. A
residue rule in `compiler/hygiene` (unit CT-0) fails a build that defines a
function marked constant time outside the set, or that calls
`secureBytes` for key material from outside `std/rand`.

## Primitive and Provider Contracts

Every primitive is an operation type with its laws (the provider pattern of
`std/rand`'s `Secure`): a pure scalar Ergo body is the model; a hardware
provider (AES-NI and PCLMULQDQ on amd64, ARMv8 AES and PMULL on arm64) is a
boot-selected provider that a law proves bit-identical to the scalar model
(NORTH_STAR native floor north star 2). On the Go route each body is held to
Go's own function by an `…AgreesWithGo` law, as `std/sha256` is today.

**Constant-time rule.** A function marked `// constant time` (doc-comment
marker) may not branch on, index memory by, divide or take a remainder by,
or bound a loop by a secret value; it uses masks (`0 - bit`), `Mul64`,
`Add64`/`Sub64` carries and fixed-trip loops. The checker cannot see secrecy,
so the rule is held two ways, both deterministic (no timing, AGENTS.md
Tests):

1. **Trace law.** `compiler/eval` records a control trace for a call: the
   sequence of branch outcomes and the index of every memory read and write.
   A seeded property runs each constant-time function on two random secrets
   of the same public shape and requires equal traces. A mutant that turns a
   mask into an `if` is killed by it.
2. **Lowering guard.** The release tier's law-driven rewrites (NB-8) may not
   turn a mask select into a branch inside a marked function; the native
   lowering keeps `cmov`/`csel` and the trace law is re-run on the lowered
   code through the native interpreter of NB-4.

Go relies on review and `crypto/subtle` for this; the trace law makes it a
checked property, which is the place Ergo goes past the floor.

| Primitive | Status | Constant-time requirement |
|---|---|---|
| SHA-1, SHA-256, SHA-512 | native (`std/sha*/native.ergo`) | inherent: no secret-indexed table, fixed rounds; length is public |
| SHA-384 | new, `std/sha512` (`Sum384`, other IV, 48-byte cut) | as SHA-512 |
| HMAC | native (`std/hmac/native.ergo`) | inherent over its hash; `Equal` (`equalBody`) is constant time in content, leaks only length (as Go's `hmac.Equal`) |
| HKDF, `HKDF-Expand-Label` | new, `std/hkdf` | inherent over HMAC |
| Secure random | native (`ergo_rand_bytes` over `getrandom`, macOS `getentropy`) | n/a; blocks until the kernel pool is seeded, never falls back to a weaker source |
| ChaCha20 | new, `std/aead` | inherent (add, rotate, xor) |
| Poly1305 | new | 64-bit limbs with `Mul64`; final reduction by mask, no branch on the accumulator; tag compare by `equalBody` |
| AES-128/256 | new | no S-box table indexed by key or state: the scalar model is bitsliced (BearSSL `aes_ct64`); hardware provider AES-NI / ARMv8 AES. Go's generic fallback is table based; Ergo's is not |
| GHASH | new | scalar model is `ghash_ctmul64` (multiply with holes, no table indexed by H); hardware provider PCLMULQDQ / PMULL |
| X25519 | new, `std/ecdh` | Montgomery ladder of 255 fixed steps, masked conditional swap, field in 51-bit limbs, inversion by fixed exponentiation |
| P-256 ECDHE | new | fiat-crypto style field (Montgomery, fixed limbs), complete addition formulas, fixed-window scalar multiplication with masked table selection |
| ECDSA P-256/P-384 verify | new, `std/x509` | public inputs only: variable time allowed, marked so |
| RSA PKCS#1 v1.5 and PSS verify | new | public inputs only: variable time allowed; modulus 2048 to 8192 bits (Go's bound 8192 for verify, 1024 minimum rejected as Go 1.24 does) |
| Ed25519 | native (`std/ed25519`) | verify is public; `Sign` must pass the trace law (unit CT-0 audits it) |
| ML-KEM-768 | later | FIPS 203; constant-time decapsulation with implicit rejection |

**Provider seam.** `std/aead` exposes `AEAD { Seal(nonce, plain, extra) string, Open(nonce, sealed, extra) string fails Unauthentic, law OpenSeals(...) }`;
`std/ecdh` exposes `KeyShare` with `Public` and `Shared(peer) fails BadPoint`
(an all-zero X25519 output is `BadPoint`, as Go rejects it). Hardware
providers bind through `extern c` only on the native route and are chosen once
at start from CPUID / `hwcap`; a test may force the scalar provider.

## TLS 1.3 and System Root Stores

**Protocol (RFC 8446), client first.** Cipher suites
`TLS_AES_128_GCM_SHA256`, `TLS_AES_256_GCM_SHA384`, `TLS_CHACHA20_POLY1305_SHA256`,
ordered as Go orders them (AES first when the host has AES hardware,
ChaCha20 first otherwise). Key shares: X25519 offered, P-256 accepted on
HelloRetryRequest; X25519MLKEM768 joins in a later unit to reach Go's
default. Signature schemes for CertificateVerify: `ecdsa_secp256r1_sha256`,
`ecdsa_secp384r1_sha384`, `rsa_pss_rsae_sha256/384/512`, `ed25519`; in
certificates also `rsa_pkcs1_sha256/384/512`. Extensions: SNI, ALPN
(`h2`, `http/1.1` as `std/http` asks), supported_versions, key_share,
signature_algorithms, psk_key_exchange_modes (for later resumption). No
0-RTT (Go's client sends none). A server that answers TLS 1.2 fails with
`Alert(protocol_version)` until the TLS 1.2 unit lands; Go negotiates 1.2,
so that unit is part of reaching the floor.

**Structure.**

- *Record layer:* 5-byte header, records at most 2^14 plaintext bytes (2^14
  + 256 ciphertext), per-direction 64-bit sequence number xored into the
  static IV, inner content type and zero padding stripped, a record over
  the limit is `Alert(record_overflow)`, a sequence number about to wrap
  closes the connection. ChangeCipherSpec in the middlebox-compatible form
  is sent once and ignored on read, as Go does.
- *Key schedule:* Early, Handshake and Master secrets by HKDF over the
  suite's hash; transcript hash over the handshake messages as sent.
- *Handshake:* an Ergo `machine` (states ClientHello sent, HRR received,
  ServerHello, EncryptedExtensions, Certificate, CertificateVerify,
  Finished, Connected, Closed) so that its laws state the RFC's ordering:
  no application data before Finished verifies, at most one HRR, a
  KeyUpdate answered once. Finished compares by `equalBody`.
- *Failures:* one closed union, `TLSFailed = Alert(code) | Unverified(reason) | Transport(Failed)`,
  where `reason` is `UnknownAuthority | Expired | NameMismatch | BadSignature | Malformed`.
  Go returns error strings; the union is the typed improvement, and the
  Go-route law maps Go's error types onto it.

**Certificate verification (Go's `x509.Verify` as the oracle).** DER parse
with the same strictness Go 1.24 has (negative serials rejected unless
`x509negativeserial`, unknown critical extensions rejected); chain
building over the intermediates the server sent plus the roots, depth at
most Go's limit; validity at the time the caller's clock gives (a
`std/time` operation, so a test fixes it); name check by SAN only (no
Common Name fallback, as Go), wildcards in the left-most label only, IP
SANs for IP hosts; Basic Constraints, Key Usage, Extended Key Usage
(serverAuth), Name Constraints. A law `VerifyAgreesWithGo` runs both over
seeded chains (generated with `std/ed25519` and fixed RSA/ECDSA test keys) on
the Go route.

**Linux root store.** Exactly Go's `crypto/x509/root_linux.go` order: if
`SSL_CERT_FILE` is set, that file only; else the first readable file of
`/etc/ssl/certs/ca-certificates.crt`, `/etc/pki/tls/certs/ca-bundle.crt`,
`/etc/ssl/ca-bundle.pem`, `/etc/pki/tls/cacert.pem`,
`/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem`, `/etc/ssl/cert.pem`; then
every file of `SSL_CERT_DIR` (colon separated) or else of `/etc/ssl/certs` and
`/etc/pki/tls/certs`. PEM blocks other than `CERTIFICATE` are skipped, a bad
block is skipped (Go's `AppendCertsFromPEM`). The store loads once per
process, lazily, under `std/fs` with the `Ambient` row; a test provides a
store from bytes. Parsing is cheap enough to defer: certificates are kept
as DER and parsed when chain building first touches one (Go 1.19's lazy
pool), which is how a native binary starts faster than reading 140
certificates up front.

**macOS root store.** Go does not read a file on macOS: it builds a
`SecTrustRef` from the leaf and intermediates, sets the SSL policy for the
host name, and calls `SecTrustEvaluateWithError`, so user-installed roots,
MDM profiles and revocation by the platform apply. The native route does
the same through `extern c` (`compiler/bindc`) to Security.framework and
CoreFoundation: `SecCertificateCreateWithData`, `SecPolicyCreateSSL`,
`SecTrustCreateWithCertificates`, `SecTrustSetVerifyDate`,
`SecTrustEvaluateWithError`, mapping `errSecCertificateExpired` and the
host-name errors onto `Unverified(reason)`. A caller-supplied root set
(`tls.Config`'s RootCAs in Go) uses the Ergo verifier on both systems. Reading
the keychain file directly (Zig) is rejected: it misses user and MDM
trust settings that Go honours.

## Native DNS Resolution

Go's resolver is the oracle; `std/net`'s `dialBody` and `std/http`'s dial call
`std/dns` for a host that is not a literal address, and `nameReason` is
deleted when the last case it covers resolves.

**Order (Linux).** Go's `hostLookupOrder`: `/etc/nsswitch.conf`'s `hosts:` line
decides files-then-dns (the default when the file is absent) or
dns-then-files; a source Go's pure resolver cannot serve (`mdns`,
`myhostname`, `resolve` for systemd) makes Go fall back to cgo; the native
route has no libc, so it treats `resolve` as dns (systemd-resolved listens on
127.0.0.53, which `resolv.conf` names) and skips the others, and the Go-route
law names that difference as the one deliberate divergence. A name of
`localhost` or ending in `.localhost` not found in the hosts file answers
loopback (RFC 6761, Go 1.22).

**Hosts file.** `/etc/hosts` parsed as Go's `net/hosts.go`: `#` comments, fields
split on spaces and tabs, the first field an IP (an invalid one skips the
line), names compared case-insensitively and with a trailing dot removed,
IPv6 zones kept. Go re-reads the file when its mtime changes, at most every
5 seconds; native keeps the same cache rule over `std/fs` stat.

**resolv.conf.** Go's `dnsReadConfig`: `nameserver` (up to 3, IPv4 or IPv6,
port 53), `search` and `domain` (the last one wins; default the host name's
domain), `options` `ndots:n` (default 1, at most 15), `timeout:n` (default 5 s,
at most 30), `attempts:n` (default 2, at most 5), `rotate`, `single-request`,
`single-request-reopen`, `use-vc`/`tcp`, `edns0`, `trust-ad`, `no-reload`.
No nameserver line means `127.0.0.1:53` and `[::1]:53`. `LOCALDOMAIN` and
`RES_OPTIONS` are read as Go reads them. Reloaded on the same mtime rule.

**Wire protocol (RFC 1035, 3596, 6891).** Queries: a random ID, RD set,
one question, EDNS0 OPT with a 1232-byte payload when `edns0` is set (Go
always sends OPT with 1232), A and AAAA sent together on one socket unless
`single-request`. Answers: header check (QR, opcode, ID, RCODE), question
echo match, name decompression with a bound on pointer hops and on the
total name length (255), CNAME chains followed within the answer section,
TTLs read but not cached (Go caches nothing; neither does native). TC set
means the same query over TCP (2-byte length prefix). NXDOMAIN with an
authoritative SOA ends the search list walk as Go does; SERVFAIL tries the
next server. Search list: a name with fewer than `ndots` dots is tried with
each suffix first, then as is; a name ending in a dot is tried as is only.

**Transport.** UDP is a connected datagram socket through the existing
`rawSocket`/`rawConnect`/`rawRead`/`rawWrite` of `std/net/native.ergo` with
`SOCK_DGRAM` (the kernel picks the source port and filters other
sources); the timeout is a scheduler deadline (`std/timeout`), so a test
drives it with the virtual timeline, never a wall clock.

**Answer order.** RFC 6724 destination sorting as Go's `sortByRFC6724`
(source address probed by a connected UDP socket without sending), and
`std/net`'s dial tries the addresses in that order with Go's
fallback-delay race between IPv6 and IPv4 (Happy Eyeballs, 300 ms) as a
later refinement once a plain sequential dial matches Go's first choice.

**macOS.** Go hands lookups to libSystem (so `/etc/resolver/*`, VPN split DNS
and mDNS apply). The native route calls libSystem's `getaddrinfo` through
`extern c` on a blocking-call hand-off thread (NB-5C), and parses nothing
itself there; the Linux parser is not used on macOS.

## Implementation Units

Each unit is under 90 minutes for one implementor, touches one package
plus its testdata, and has a red check: a named law or test that fails or
does not exist at its base. Every new law or test names its mutant in the
package's `testdata/mutants.json` (AGENTS.md Tests). Units in one group run
in order; the groups run in order, except that CT-0 may run beside DNS-1.

**Native DNS name resolution (for `std/net` dial)**

1. **DNS-1 hosts file.** `std/dns` `parseHosts(text)` and lookup by name and by
   address, Go's rules above. Red: seeded property `HostsMatchModel`
   (random hosts texts against a line-by-line reference model of Go's rules,
   which the law states) and the row `HostsTrailingDotAndCase` are absent:
   `bin/ergo test std/dns -k Hosts` finds no package.
2. **DNS-2 resolver configuration.** `parseResolvConf` and `parseNsswitch`
   with Go's defaults and caps. Red: `bin/ergo test std/dns -k ResolvConfDefaults`
   (law: an empty text yields 127.0.0.1:53 and ::1:53, ndots 1, timeout 5,
   attempts 2) fails.
3. **DNS-3 wire format.** Message encode and total decode (compression,
   bounds, A, AAAA, CNAME, SOA, OPT). Red: seeded property
   `DecodeIsTotal` (random bytes decode to a message or a `Malformed` failure,
   never a defect) and law `EncodeDecodes` (round trip) fail at the base.
4. **DNS-4 the stub resolver.** Search list, ndots, attempts, rotate, A+AAAA
   on one socket, TC to TCP, ID and question match, over an injected
   exchange operation; a fake server in the law. Red: law
   `TruncatedRetriesOverTCP` and `MismatchedIDIgnored` fail.
5. **DNS-5 dial by name.** `std/net`'s `dialVia` resolves through `std/dns`
   (files then dns by nsswitch, RFC 6761 localhost, RFC 6724 order) and the
   `nameReason` text goes. Red: a law dialing `svc.example.test:port` over
   fake sockOps whose hosts file names it gets `nameReason` at the base.
6. **DNS-6 macOS.** `getaddrinfo` through `extern c` on darwin. Red: on the
   Mac, `bin/ergo test std/net -k DialByNameDarwin` fails with `nameReason`.
   Runs on a darwin host only.

**TLS 1.3 record layer and its primitives**

7. **CT-0 constant-time trace law.** `compiler/eval` control trace, the
   `// constant time` marker, the `compiler/hygiene` audit-set rule; first
   subjects `std/hmac` `equalBody` and `std/ed25519` Sign. Red: a mutant of
   `equalBody` that returns early on the first differing byte survives every
   existing law (it does today) and is killed by the trace law.
8. **CR-1 SHA-384 and HKDF.** `std/sha512` `Sum384`, `std/hkdf` Extract, Expand,
   ExpandLabel. Red: `Sum384AgreesWithGo` and RFC 5869 / RFC 8448 vector laws
   fail (no function).
9. **CR-2 ChaCha20-Poly1305.** `std/aead` scalar model, RFC 8439 vectors, Go
   agreement, trace law. Red: `ChaChaPolyAgreesWithGo` absent.
10. **CR-3 AES-GCM scalar.** Bitsliced AES-128/256 and `ghash_ctmul64`, GCM
    with 12-byte nonces, Go agreement, trace law. Red: `AESGCMAgreesWithGo`
    absent.
11. **CR-4 AES-GCM hardware providers.** AES-NI+PCLMULQDQ and ARMv8
    AES+PMULL through `extern c`, held bit-identical to CR-3 by a law,
    selected at start. Red: law `HardwareAgreesWithScalar` absent. Its speed
    claim, if any, is measured and goes to the Gemini pool (owner rule
    2026-12-13 on performance work).
12. **TLS-1 record layer.** `std/tls` record framing, nonce construction,
    inner type and padding, limits, sequence wrap, over an AEAD provider
    and an in-memory conn. Red: law `RecordSealOpens` and property
    `TamperedRecordFails` absent.
13. **TLS-2 key schedule.** Secrets and traffic keys from a transcript; red:
    the RFC 8448 "Simple 1-RTT Handshake" trace as a law `KeyScheduleRFC8448`
    fails.

**Handshake and X.509 verification**

14. **EC-1 X25519.** `std/ecdh`, RFC 7748 vectors, Go agreement, trace law.
    Red: `X25519AgreesWithGo` absent.
15. **EC-2 P-256 ECDHE and ECDSA verify.** Red: `P256AgreesWithGo` and
    `ECDSAVerifyAgreesWithGo` absent.
16. **X-1 PEM and DER.** `std/x509` PEM blocks, DER TLV reader, certificate
    fields. Red: property `ParseAgreesWithGo` over the host's own root bundle
    and seeded certificates absent.
17. **X-2 RSA verify.** PKCS#1 v1.5 and PSS over a bigint built on `Mul64`.
    Red: `RSAVerifyAgreesWithGo` absent.
18. **X-3 chain and name verification.** Go's `Verify` rules above. Red:
    `VerifyAgreesWithGo` over seeded chains (expired, wrong name, wildcard,
    missing intermediate, name constraint) absent.
19. **X-4 Linux root store.** Go's file and directory order, env overrides,
    lazy parse. Red: law `RootFilesInGoOrder` over a fake `std/fs` absent.
20. **TLS-3 client handshake.** The handshake machine with HRR, the
    failure union, against Go's `crypto/tls` server on loopback on the Go
    route (`os.TestLoopback`). Red: law `HandshakesWithGoServer` absent.
21. **TLS-4 HTTPS in std/http.** `std/http` dials `https` origins natively over
    DNS-5 and TLS-3. Red: an `https://` request on the native route fails
    with the plain-HTTP-only failure today.
22. **X-5 macOS trust.** Security.framework through `extern c`. Red, on the
    Mac: `bin/ergo test std/x509 -k PlatformVerifyDarwin` absent.

**To the floor and past it (after the above)**

23. **TLS-5 TLS 1.2 client** (ECDHE with AES-GCM and ChaCha20-Poly1305 only,
    as Go 1.22+ defaults); 24. **EC-3 X25519MLKEM768** (Go 1.24 default key
    share); 25. **TLS-6 session resumption** (PSK tickets); 26. **TLS-7
    server side** (std/http's Listen over TLS, certificate from PEM).
    Each has its `…AgreesWithGo` red law as above.

Once TLS-4, DNS-5 and DNS-6 are on main, `runtime/v1/http`'s client and the
Go-route DNS are Go-route only; their deletion waits on NB-7 like the rest
of `runtime/v1`, and the request of TLS-4 names that caller.
