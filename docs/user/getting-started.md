# Getting Started

## Prerequisites
- Go 1.22+
- SQLite (bundled via Go driver)
- `cwebp` installed and available in PATH (for WebP encoding)

Install `cwebp`:
- macOS: `brew install webp`
- Linux (Debian/Ubuntu): `sudo apt-get install webp`
- Linux (Fedora): `sudo dnf install libwebp-tools`
- Windows: `choco install webp`

## Run locally
```bash
git clone <repo>
cd pin
go run .
```

Open http://127.0.0.1:5000 and complete the setup flow at `/setup` to create the owner account.

## First run checklist
- Visit `/setup` and create the owner account.
- Save the TOTP secret in your authenticator app.
- Log in at `/login` to access settings.
- Use `meta.subject` from `/json` if you need a stable identity key for integrations.

## Configuration
All settings are configured through environment variables. See [configuration.md](configuration.md).

## Claims API (optional)
PIN includes an authenticated backend claims API:

- `/api/claims/{subject_id}` for scoped subject reads
- `/api/claims/changes` for incremental sync polling
- `/api/claims/interop/{profile}/{subject_id}` for LDAP/AD/SAML/Kerberos projections

- Keep this disabled unless you need machine-to-machine claim reads.
- Prefer per-client credentials with `PIN_CLAIMS_API_CLIENTS_JSON`.
- Use long random tokens and optional expiry (`expires_at` / `PIN_CLAIMS_API_TOKEN_EXPIRES_AT`).
- Enable private/sync access only when required (`allow_private`, `allow_sync`).
- Add `PIN_CLAIMS_API_WEBHOOKS_JSON` if downstream systems should receive push updates.
- Set `PIN_CLAIMS_API_KERBEROS_REALM` if Kerberos interop should use a fixed realm.

Full details: [claims-api.md](claims-api.md).
High-level capability summary: [identity-claims-authority.md](identity-claims-authority.md).

## Protocol reference
For the external contract and identity export rules, see [RFC-PINC.md](../../RFC-PINC.md).

## Build a binary
```bash
go build -o pin
./pin
```

## Where data lives
- Database: `identity.db` (default)
- Uploads: `static/uploads/` (default)

If you change `PIN_DB_PATH` or `PIN_UPLOADS_DIR`, ensure the parent directories exist and are writable.

## Base URL (recommended for deployment)
Set `PIN_BASE_URL` when running behind a reverse proxy or over HTTPS so links and OAuth callbacks are correct.

## Backup/export
See [backup.md](backup.md).

## Tests
```bash
go test ./...
```
