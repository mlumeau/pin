# Identity and Claims Authority

This document summarizes the identity and claims-authority capabilities added
through the current roadmap phases.

PIN is positioned as a canonical identity source for downstream systems, not as
a full token-issuing IdP.

## What is implemented

### Stable identity key

- Each identity has an immutable `subject_id`.
- Canonical PINC responses expose it as `meta.subject`.
- Use `meta.subject` as your durable join key in external systems.

### Deterministic canonical exports

- PINC JSON responses include deterministic payload ordering and a stable
  revision marker (`meta.rev`).
- This enables cache/compare pipelines and reliable change detection.

### Authenticated machine claims API

- `GET /api/claims/{subject_id}?view=public|private&scope=...`
- Policy controls are per-client (or default token): scopes, private access,
  sync access, and optional expiry.

### Incremental sync and push delivery

- Pull model: `GET /api/claims/changes?since=<RFC3339>&limit=<n>&view=...`
- Push model: optional webhook delivery on identity changes
  (`PIN_CLAIMS_API_WEBHOOKS_JSON`).

### Enterprise protocol projection

- `GET /api/claims/interop/{profile}/{subject_id}?view=...&scope=...`
- Supported profiles:
  - `ldap`
  - `ad`
  - `saml`
  - `kerberos`

Kerberos realm resolution order:

1. `realm` query parameter
2. `PIN_CLAIMS_API_KERBEROS_REALM`
3. identity/base URL hints

### Auditing

Claims workflows are audited with actions including:

- `claims.policy`
- `claims.read`
- `claims.sync`
- `claims.interop`
- `claims.webhook.deliver`

## Integration fit

PIN fits well as:

- the canonical identity + claims source behind OIDC/SAML servers
- a source of truth feeding AD/LDAP sync connectors
- a profile/subject authority for enterprise automation pipelines

PIN is intentionally not:

- a native OIDC authorization server (`/authorize`, `/token`, `id_token`)
- a replacement for AD/LDAP/Kerberos authentication infrastructure

## Related docs

- [claims-api.md](claims-api.md)
- [endpoints.md](endpoints.md)
- [../consumer/oidc-sync.md](../consumer/oidc-sync.md)
- [../consumer/enterprise-interop.md](../consumer/enterprise-interop.md)
- [../../RFC-PINC.md](../../RFC-PINC.md)
