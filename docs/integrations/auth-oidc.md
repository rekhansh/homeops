# OpenID Connect / SSO (`oidc`)

* **Category:** `auth`
* **Provider ID:** `oidc`
* **Capabilities:** `sso`, `oidc_discovery`, `jwt`
* **OS Support:** All platforms (pure HTTPS)

---

## Overview

The `oidc` auth provider integrates **Authentik**, **Authelia**, **Keycloak**, or any standard OpenID Connect identity provider via `.well-known/openid-configuration` discovery, while falling back cleanly to `local_token` for emergency recovery.

---

## Configuration Fields

| Field | Type | Required | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- |
| `issuerUrl` | `string` | Yes | — | OIDC Issuer URL (e.g., `https://auth.example.com/application/o/homeops/`). |
| `clientId` | `string` | Yes | — | OIDC Client ID. |
| `clientSecret` | `secret` | No | `providers.auth.oidc.clientSecret` | OIDC Client Secret (for confidential clients). |
| `redirectUri` | `string` | No | — | Callback redirect URI registered in your IdP. |

---

## Related Docs

* [Local Admin & Device Tokens](auth-local-token.md)
