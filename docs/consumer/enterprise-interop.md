# Enterprise Interop Profiles

This document describes how to consume PIN claims using protocol-focused
projection profiles for LDAP, Active Directory (AD), SAML, and Kerberos.

Use this when PIN is your identity/claims authority and another system remains
responsible for authentication, token issuance, or protocol runtime.

## Endpoint

- `GET /api/claims/interop/{profile}/{subject_id}?view=public|private&scope=...`
- `profile` values: `ldap`, `ad`, `saml`, `kerberos`

The request uses the same token auth and scope policy model as
`GET /api/claims/{subject_id}`.

## Recommended pattern

1. Detect changed subjects via `/api/claims/changes` or webhook push events.
2. Request interop projection for each changed subject.
3. Map returned attributes into the target bridge/connector.
4. Keep `meta.subject` as your durable key across all systems.

## Profile notes

### LDAP

Returns directory-style attributes such as:

- `uid`, `cn`, `displayName`
- `mail`, `telephoneNumber`, `streetAddress`
- `o`, `title`, `preferredLanguage`
- `associatedDomain`, `labeledURI`

### Active Directory (`ad`)

Returns AD-oriented attributes such as:

- `sAMAccountName`, `userPrincipalName`, `displayName`
- `mail`, `proxyAddresses`, `telephoneNumber`
- `company`, `title`, `wWWHomePage`

### SAML

Returns assertion-friendly attributes including:

- `sub`, `NameID`, `uid`, `displayName`, `mail`
- OID keys (for example `urn:oid:0.9.2342.19200300.100.1.3`)

### Kerberos

Returns principal-oriented attributes such as:

- `krbRealm`, `krbCanonicalName`, `krbPrincipalName`
- `userPrincipalName` (derived)

Realm resolution order:

1. `realm` query parameter
2. `PIN_CLAIMS_API_KERBEROS_REALM`
3. identity/base URL hints (email domain, verified domain, base URL host)

## Security and policy

- Keep projections scope-minimized (`scope=profile,email` etc.).
- Use separate clients/tokens per connector.
- Grant `view=private` only when required by the consuming system.
- Rotate tokens and set `expires_at` for clients when possible.

