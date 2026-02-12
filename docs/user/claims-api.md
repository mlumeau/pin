# Claims API

PIN provides an authenticated machine-to-machine claims API for backend systems
that need identity data keyed by a stable subject identifier.

This API is implementation-specific and separate from the PINC public contract
in [RFC-PINC.md](../../RFC-PINC.md).

## Purpose

Use this API when an integration (for example, an external OIDC server) needs:

- stable subject lookup (`subject_id` / `meta.subject`)
- policy-controlled claim release per backend client
- token-protected backend access (instead of private bearer URLs)
- incremental synchronization (`/api/claims/changes`)

## Enable the API

Set at minimum:

- `PIN_CLAIMS_API_ENABLED=true`
- one credential source:
  - `PIN_CLAIMS_API_TOKEN=<long-random-token>`, or
  - `PIN_CLAIMS_API_CLIENTS_JSON=[...]`

Optional default-token policy:

- `PIN_CLAIMS_API_TOKEN_EXPIRES_AT=<RFC3339>`
- `PIN_CLAIMS_API_ALLOW_PRIVATE=false|true`
- `PIN_CLAIMS_API_ALLOW_SYNC=false|true`

Recommended per-client policy (preferred):

- `PIN_CLAIMS_API_CLIENTS_JSON` with one or more clients
- each client can have its own token, scopes, private/sync permissions, and
  optional token expiration

Example:

```json
[
  {
    "name": "keycloak-sync",
    "token": "replace-with-long-random-token",
    "scopes": ["profile", "email", "sync"],
    "allow_private": false,
    "allow_sync": true,
    "expires_at": "2026-12-31T23:59:59Z"
  }
]
```

## Authentication

Supply either:

- `Authorization: Bearer <token>`
- `X-PIN-Claims-Token: <token>`

Optional client assertion header:

- `X-PIN-Claims-Client: <client-name>`

If provided, `X-PIN-Claims-Client` must match the configured client name.

## Claim scopes

Supported scopes:

- `profile`
- `email`
- `phone`
- `address`
- `location`
- `links`
- `social`
- `wallets`
- `public_keys`
- `verified_domains`
- `custom_fields`
- `atproto`
- `all`
- `sync` (used for change feed authorization)

Read behavior:

- `scope` query param accepts comma/space separated values.
- If `scope` is omitted, all scopes allowed by client policy are used.
- If requested scopes are outside client policy, request is rejected (`403`).
- Unknown scope values are rejected (`400`).

## Endpoints

### Read claims

- `GET /api/claims/{subject_id}?view=public|private&scope=...`

Notes:

- `view` defaults to `public`.
- `view=private` requires private access in client/token policy.
- Response payload is PINC-shaped (`meta` + `identity`).
- `Cache-Control: no-store`.

### Incremental changes feed

- `GET /api/claims/changes?since=<RFC3339>&limit=<n>&view=public|private`

Query params:

- `since` optional RFC3339 cursor; returns identities updated strictly after it.
- `limit` optional positive integer (`default=100`, capped at `500`).
- `view` optional (`public` default, `private` requires private access).

Auth/policy requirements:

- client/token must have sync access (`allow_sync=true`)
- client scopes must include `sync` or `all`

Response shape:

- `meta.base_url`, `meta.view`, `meta.since`, `meta.next_since`
- `meta.count`, `meta.has_more`
- `changes[]` entries with `subject`, `handle`, `updated_at`, `self`

## Subject IDs

- Each identity has an immutable `subject_id`.
- The same value is returned as `meta.subject` in PINC JSON responses.
- Use `meta.subject` as your durable key, not `handle`.

## Status codes

Read endpoint:

- `200` success
- `400` invalid subject, `view`, or `scope`
- `401` missing/invalid/expired token
- `403` disallowed private view or disallowed scopes
- `404` subject not found (or API disabled / no clients configured)
- `405` method not allowed
- `500` API misconfigured or internal read error

Changes endpoint:

- `200` success
- `400` invalid `since` or `limit`
- `401` missing/invalid/expired token
- `403` sync/private view disallowed by policy
- `404` API disabled / no clients configured
- `405` method not allowed
- `500` API misconfigured or internal sync error

## Audit events

Claims API access writes audit events:

- `claims.policy` (read policy decision)
- `claims.read` (identity read attempt/result)
- `claims.sync` (changes feed attempt/result)

## Examples

Read scoped claims:

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_TOKEN" \
  "https://pin.example/api/claims/urn:pin:subject:abc123?scope=profile,email"
```

Read private claims:

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_TOKEN" \
  "https://pin.example/api/claims/urn:pin:subject:abc123?view=private&scope=all"
```

Poll change feed:

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_TOKEN" \
  "https://pin.example/api/claims/changes?since=2026-02-01T00:00:00Z&limit=100"
```
