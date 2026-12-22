# Changelog

## 0.3.0

- Sync with the production API (144 operations, 983 schemas).
- Add KP horary: `Vedic.KPHorary` (chart from a 1-249 number) and `Vedic.KPHoraryTable` (the 249 divisions).
- **Type change:** `House` in `v1_transits_calculate` transit planets is now `*int` (was `int`), as the API can return `null`; check for `nil` before using it.
- Add `second` to most Vedic v1 requests.
- Add `orb_policy` to transit timeline metadata and `day_start` to the KP ruling planets.
- Add `lang` to the bulk daily horoscope; `locale` is now a deprecated alias.

## 0.2.0

- Sync with the production API (142 operations, 976 schemas). New, all additive:
  - `DashaRequestV2.BoundaryPrecision` (`v2_vedic_dasha`, `v2_vedic_dasha_insights`): `date`
    (calendar-date boundaries, the default) or `datetime` (exact boundary instants, returned
    as `start_datetime`/`end_datetime` in UTC; needs `dasha_mode=classical`). Constants
    `api.BoundaryPrecisionDate` and `api.BoundaryPrecisionDatetime`.
  - `api.EphemerisInfo`, the ephemeris that computed a response, in `meta.ephemeris` of the
    western transit insights, search, timeline and timeline index responses, and in
    `metadata.ephemeris` of the vedic chart, vargas and dasha responses (and their parts in
    `v2_vedic_calculate`).
- Generator: an enum value that would become a name declared in `api/doc.go` (`Date`,
  `DateFormat`, `UUID`, `Email`, `File`) now gets constants prefixed with its field or schema
  name instead of a clashing constant. No existing constant changes name.

## 0.1.0

- First release of the Go SDK, `github.com/GabrielRw/freeastroapi-go-sdk` (package `freeastro`).
- Cover every operation in the public FreeAstroAPI OpenAPI document (142 operations), grouped
  by URL path as in the TypeScript and Python SDKs; the latest API version gets the plain method
  name and older versions a `V1`/`V2` suffix. `Operations()` lists every operation.
- Request and response types in package `api`, generated with oapi-codegen v2.8.2 from the
  vendored spec (`spec/freeastro.json`, 142 operations, 975 schemas). Every operation has a
  typed response: the 130 JSON operations return `*api.T`; images (SVG, PNG) and PDF are
  returned as `*Content`, with a `ReportRaw` variant for the JSON-or-PDF report job.
- Lenient response decoding: a missing required field, a `null` in a non-null field (dates
  included, through `api.Date`), an unknown field or an unknown enum value never makes a call
  fail. Request types keep their required fields.
- `NewClient` with functional options: API key (falls back to `FREEASTRO_API_KEY`), base URL,
  HTTP client, per-attempt timeout, retries, headers and User-Agent (`freeastroapi-go/0.1.0`).
- The retry policy shared by every FreeAstroAPI SDK: 2 retries by default, exponential backoff
  from 0.5 s (factor 2, full jitter, 8 s cap). 429 is retried for every operation, honouring
  `Retry-After` and `retry_after_ms` (a wait over 30 s returns the `RateLimitError` at once);
  408, 5xx, network errors and timeouts are retried for every operation except the
  side-effecting ones (`SideEffectingOperations()`), which need an idempotency key or
  `WithRetry(true)`. Other 4xx are never retried. Per call: `WithIdempotencyKey`, `WithRetry`
  and `WithRequestMaxRetries`.
- Typed errors: `APIError`, `AuthenticationError`, `PermissionError`, `NotFoundError`,
  `ConflictError`, `ValidationError`, `RateLimitError`, `ServerError`, `NetworkError`,
  `TimeoutError` and `DecodeError`. Error bodies follow `api.ErrorResponse`
  (`APIError.ErrorResponse()`); `Code` carries the stable error code and
  `RateLimitError.RetryAfter` the server's requested wait.
- `Client.Do` escape hatch for endpoints newer than the SDK.
- CI (tests on Go 1.24 and 1.26, generated-code check, synthetic spec fixtures, Prism contract
  tests), tag-triggered releases, a daily spec sync pull request and a daily live smoke test.
