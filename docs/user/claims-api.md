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
- optional push-based change delivery via webhooks
- protocol-focused claim projection for LDAP/AD/SAML/Kerberos adapters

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

Optional webhook push configuration:

- `PIN_CLAIMS_API_WEBHOOKS_JSON` with one or more webhook endpoints
- `PIN_CLAIMS_API_WEBHOOK_TIMEOUT_MS` to tune delivery timeout

Webhook endpoint format:

```json
[
  {
    "name": "idp-sync",
    "url": "https://idp.example/hooks/pin",
    "token": "optional-bearer-token",
    "secret": "optional-hmac-secret",
    "timeout_ms": 5000,
    "max_retries": 2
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

### Webhook push delivery

When webhook endpoints are configured, PIN pushes identity change events on
identity create/update/private-token rotation operations.

Request details:

- `POST` to each configured webhook URL
- `Content-Type: application/json; charset=utf-8`
- `X-PIN-Webhook-Event: identity.changed`
- `X-PIN-Webhook-Subject: <subject_id>`
- optional `Authorization: Bearer <token>` when `token` is configured
- optional `X-PIN-Webhook-Signature: sha256=<hex>` when `secret` is configured

Payload shape:

```json
{
  "event": "identity.changed",
  "meta": {
    "base_url": "https://pin.example",
    "sent_at": "2026-02-12T15:04:05Z"
  },
  "change": {
    "subject": "urn:pin:subject:abc123",
    "handle": "alice",
    "updated_at": "2026-02-12T15:04:05Z",
    "self": "https://pin.example/api/claims/urn%3Apin%3Asubject%3Aabc123?view=public"
  }
}
```

Delivery behavior:

- asynchronous and non-blocking for user-facing requests
- retries up to `max_retries` (default `2`) for non-2xx responses or transport errors
- audited as `claims.webhook.deliver`

### Protocol interop projection

- `GET /api/claims/interop/{profile}/{subject_id}?view=public|private&scope=...`

Path params:

- `profile` is one of `ldap`, `ad`, `saml`, `kerberos`
- `subject_id` is the immutable subject identifier

Query params:

- `view` optional (`public` default, `private` requires private access)
- `scope` optional (same semantics as `GET /api/claims/{subject_id}`)
- `realm` optional (Kerberos only; overrides configured/default realm)

Behavior:

- uses the same auth and claim-release policy controls as the claims read endpoint
- attributes are generated from the scope-filtered identity payload
- response is deterministic and protocol-profile specific

Response shape:

```json
{
  "meta": {
    "source": "claims_api",
    "profile": "ldap",
    "subject": "urn:pin:subject:abc123",
    "view": "public",
    "base_url": "https://pin.example",
    "self": "https://pin.example/api/claims/urn%3Apin%3Asubject%3Aabc123?view=public",
    "generated_at": "2026-02-12T15:04:05Z"
  },
  "attributes": [
    { "name": "uid", "values": ["alice"] },
    { "name": "mail", "values": ["alice@example.com"] }
  ]
}
```

Kerberos realm resolution order:

1. `realm` query param
2. `PIN_CLAIMS_API_KERBEROS_REALM`
3. identity/base URL hints (email domain, verified domain, base URL host)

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

Interop endpoint:

- `200` success
- `400` invalid interop path/profile (or unresolved Kerberos realm)
- `401` missing/invalid/expired token
- `403` disallowed private view or disallowed scopes
- `404` subject not found (or API disabled / no clients configured)
- `405` method not allowed
- `500` API misconfigured or internal read error

## Audit events

Claims API access writes audit events:

- `claims.policy` (read policy decision)
- `claims.read` (identity read attempt/result)
- `claims.sync` (changes feed attempt/result)
- `claims.interop` (protocol projection attempt/result)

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

Project claims for LDAP/AD/SAML/Kerberos:

```bash
curl -H "Authorization: Bearer $PIN_CLAIMS_TOKEN" \
  "https://pin.example/api/claims/interop/ldap/urn:pin:subject:abc123?scope=profile,email"
```
