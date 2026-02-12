# Claims API

PIN provides an authenticated machine-to-machine claims API for backend systems
that need identity data keyed by a stable subject identifier.

This API is implementation-specific and is separate from the PINC public
contract in [RFC-PINC.md](../../RFC-PINC.md).

## Purpose

Use this API when an integration (for example, an external OIDC server) needs:

- a stable subject key (`subject_id`)
- a PINC-shaped JSON identity payload
- explicit public/private view selection
- token-protected backend access instead of private bearer URLs

## Enable the API

Set these environment variables:

- `PIN_CLAIMS_API_ENABLED=true`
- `PIN_CLAIMS_API_TOKEN=<long-random-token>`
- `PIN_CLAIMS_API_ALLOW_PRIVATE=false` (or `true` if private view is required)

See [configuration.md](configuration.md) for the full configuration reference.

## Endpoint

- `GET /api/claims/{subject_id}?view=public|private`

Notes:

- `view` defaults to `public` when omitted.
- `view=private` is allowed only when `PIN_CLAIMS_API_ALLOW_PRIVATE=true`.
- Response payload is the PINC JSON envelope (`meta` + `identity`).

## Authentication

Supply either:

- `Authorization: Bearer <PIN_CLAIMS_API_TOKEN>`
- `X-PIN-Claims-Token: <PIN_CLAIMS_API_TOKEN>`

Optional client identity header for audit metadata:

- `X-PIN-Claims-Client: <client-name>`

## Subject IDs

- Each identity has an immutable `subject_id`.
- The same value is returned as `meta.subject` in PINC JSON responses.
- Use `meta.subject` as your durable key, not `handle`.

## Response behavior

- `Content-Type: application/json; charset=utf-8`
- `Cache-Control: no-store`

## Status codes

- `200` success
- `400` invalid subject or invalid `view` parameter
- `401` missing or invalid token
- `403` private view requested while disabled by policy
- `404` subject not found (or API disabled/token not configured)
- `405` method not allowed

## Audit events

Claims API access writes audit events:

- `claims.policy` (allow/deny decision)
- `claims.read` (read attempt/result)

## Examples

Public view:

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_API_TOKEN" \
  "https://pin.example/api/claims/urn:pin:subject:abc123"
```

Private view (requires `PIN_CLAIMS_API_ALLOW_PRIVATE=true`):

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_API_TOKEN" \
  "https://pin.example/api/claims/urn:pin:subject:abc123?view=private"
```

