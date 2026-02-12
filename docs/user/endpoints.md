# Endpoints

This is a high-level overview of the main routes. See feature `routes.go` files for the full list.
For the normative PINC contract, see [RFC-PINC.md](../../RFC-PINC.md).

## PINC endpoints (RFC-PINC)
All paths are relative to the Base URL.

### Owner identity
- `/json` - owner identity (public) Canonical JSON
- `/xml`, `/txt`, `/vcf` - owner identity alternate formats
- `/` - landing or profile page

### Public identities
- `/{handle}.json` - identity (public) Canonical JSON
- `/{handle}` - identity page or content negotiation
- `/{handle}.xml`, `/{handle}.txt`, `/{handle}.vcf` - alternate formats

### Private identities
- `/p/{...}.json` - identity (private) Canonical JSON
- `/p/{...}` - private page or content negotiation
- `/p/{...}.xml`, `/p/{...}.txt`, `/p/{...}.vcf` - alternate formats

### Profile pictures
- `/{handle}/profile-picture?s=160&format=webp` - public profile picture
- `/p/{...}/profile-picture?s=160&format=webp` - private profile picture

### Capability and schema
- `/.well-known/pinc` - capability document
- `/.well-known/pinc/identity` - JSON schema for canonical identity

## Public pages
- `/landing` - landing page regardless of default mode

## Setup and auth
- `/setup` - first-run setup (when no user exists)
- `/login` - login page
- `/logout` - logout
- `/invite/{token}` - invite flow

## Settings and admin
Most of these require a session.
- `/settings`, `/settings/profile`, `/settings/security`, `/settings/appearance`
- `/settings/profile/profile-picture/*` - select/delete/upload/alt
- `/settings/profile/verified-domains/*` - create/verify/delete
- `/settings/profile/social/bluesky` - connect Bluesky
- `/settings/admin/server`
- `/settings/admin/users` and `/settings/admin/users/{id}`
- `/settings/admin/invites/*`
- `/settings/admin/audit-log/download`

## Passkeys and OAuth
- `/passkeys/register/options`
- `/passkeys/register/finish`
- `/passkeys/delete`
- `/passkeys/login/options`
- `/passkeys/login/finish`
- `/oauth/github/start` and `/oauth/github/callback`
- `/oauth/reddit/start` and `/oauth/reddit/callback`

## Federation and other well-known
- `/.well-known/webfinger`
- `/.well-known/atproto-did`
- `/.well-known/pin-verify`
- `/users/{handle}` - ActivityPub actor

## MCP
- `/mcp` - MCP JSON-RPC endpoint (when enabled)

## Claims API
- `/api/claims/{subject_id}?view=public|private&scope=...` - machine claims endpoint (PINC JSON envelope)
- `/api/claims/changes?since=<RFC3339>&limit=<n>&view=public|private` - incremental change feed
- `/api/claims/interop/{profile}/{subject_id}?view=public|private&scope=...` - protocol projection endpoint (`profile` = `ldap|ad|saml|kerberos`)

Notes:
- `view` defaults to `public`.
- `scope` is optional; when omitted, all claims allowed by the authenticated client policy are returned.
- `view=private` requires private access for the authenticated client/token policy.
- `subject_id` is the stable identity key returned in `meta.subject`.
- Claims API is disabled by default (`PIN_CLAIMS_API_ENABLED=false`).
- `/api/claims/changes` requires sync access for the authenticated client/token policy.
- `/api/claims/interop/*` uses the same token/client policy checks as `/api/claims/{subject_id}`.
- For Kerberos projection, realm is resolved from `?realm=`, then `PIN_CLAIMS_API_KERBEROS_REALM`, then identity/base URL hints.
- Auth supports `Authorization: Bearer <token>` or `X-PIN-Claims-Token: <token>`.
- Optional client assertion header: `X-PIN-Claims-Client: <client-name>`.
- Optional outbound webhook push delivery can be configured; see [claims-api.md](claims-api.md).
- See [claims-api.md](claims-api.md) for full behavior and examples.

## Health
- `/health/images` - image processing diagnostics
