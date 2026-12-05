# cloudflare

An Ergo module of this repository (`modules/`): the distilled Cloudflare REST-JSON v4 envelope codec, typed error-code dispatch, cursor pagination extraction, and bearer-token `http` transport foundation.

| Package | What |
| --- | --- |
| `cf` | `ApiError`, `ResultInfo`, `Envelope[T]`, the closed failure union (`AuthError | RateLimited | NotFound | Conflict | ValidationError | ServerError | MalformedEnvelope`), `DecodeEnvelope[T]`, `EncodeEnvelope[T]`, `EncodeErrorEnvelope`, `NextCursor`, `BearerHeader`, `BearerCredential`, `BearerTransport`, `NetTransport`, and the `Transport` operation type with its `BearerHeaderAndEnvelopeRoundTrip` law. |
| `memory` | In-memory `cf.Transport` provider (`Memory`), `Handler` middleware checking `Authorization: Bearer <token>`, request recording (`Requests`), and `onMemory` law context. |

## Laws

- `Transport.BearerHeaderAndEnvelopeRoundTrip`: sending an encoded envelope payload through any `Transport` provider delivers the `Authorization: Bearer <token>` header to the server and decodes the response envelope and `result_info.cursor` back unchanged.
- `DecodeEnvelopeSuccessRoundTrips`: encoding and decoding a typed result and optional `ResultInfo` round-trips identically.
- `DecodeEnvelopeSuccessFalseFails`: an HTTP 200 response with `success: false` never succeeds and dispatches a typed failure.
- `DecodeEnvelopeErrorDispatch`: HTTP status codes and Cloudflare numeric error codes map deterministically to `AuthError`, `RateLimited`, `NotFound`, `Conflict`, `ValidationError`, `ServerError`, or `MalformedEnvelope`.
- `DecodeEnvelopeEmptyErrorsFallback`: non-2xx responses with empty `errors` arrays or empty bodies produce a non-empty fallback message without panicking.
- `NextCursorExtractsNonEmpty`: `NextCursor` yields `None` when `result_info` or `cursor` is absent or empty, and `Some{cursor}` otherwise.
- `BearerTransportAttachesAuthAndForwards`: `BearerTransport` attaches `Authorization: Bearer <token>`, `Accept: application/json`, and JSON `Content-Type`, while `BearerCredential` binds the bearer header on `http.Net`.
- `MemoryRecordsAuthorizedRequests`: `memory.Memory` records every authorized request and rejects unauthenticated requests with HTTP 401 `AuthError`.
