# OIDC Sync Pattern (Reference)

This document describes a reference pattern for using PIN as an identity and
claims authority behind an existing OIDC server.

Use it with systems such as Keycloak, Authentik, ORY Hydra/Kratos, Zitadel, or
any custom OIDC stack that supports user import/sync hooks.

## Goal

- Keep token issuance in your OIDC server.
- Keep canonical profile and subject identity in PIN.
- Sync changes from PIN into your OIDC user store.

## Data model alignment

- Store `meta.subject` from PIN as your durable user key.
- Treat `identity.handle` as display/alias data, not a primary key.
- Keep claim mapping explicit (scope-by-scope) in your sync job.

## Recommended flow

1. Configure a dedicated sync client in `PIN_CLAIMS_API_CLIENTS_JSON`.
2. Persist a `since` cursor in your OIDC integration worker.
3. Poll `GET /api/claims/changes?since=<cursor>&limit=100`.
4. For each change entry, call `GET /api/claims/{subject_id}` with required
   scopes.
5. Upsert user/profile data in the OIDC backing store.
6. Advance the cursor using `meta.next_since`.

## Suggested scopes by use case

- Basic profile bootstrap: `profile`
- Email-based login linking: `profile email`
- Contact sync: `profile email phone`
- Full trust internal sync: `all` (only for tightly controlled clients)

## Operational notes

- Use short-lived tokens where practical (`expires_at`), rotate regularly.
- Grant `allow_private` only for strictly internal trusted connectors.
- Grant `allow_sync` only to polling workers.
- Keep claim transformation logic versioned and tested outside PIN.
