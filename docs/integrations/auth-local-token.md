# Local Admin & Device Tokens (`local_token`)

* **Category:** `auth`
* **Provider ID:** `local_token`
* **Capabilities:** `jwt`, `device_pairing`
* **OS Support:** All platforms (pure Go crypto + SQLite)

---

## Overview

`local_token` is HomeOps's built-in authentication provider. It uses **PBKDF2-SHA256** (100,000 iterations) for the local admin passphrase, issues **HS256 JWT** sessions signed with a vault-stored key (`auth.jwt_signing_key`), and supports **one-time QR device pairing** for mobile clients (issuing 365-day revocable device tokens).

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `sessionTtlHours` | `integer` | `168` (7 days) | Session lifetime for web/desktop logins (clamped `1..8760` hours). Active sessions automatically refresh via `POST /api/v1/auth/refresh`. |

---

## Related Docs

* [Password Reset & Vault Recovery](../guides/password-reset-and-recovery.md)
* [OpenID Connect (OIDC)](auth-oidc.md)
