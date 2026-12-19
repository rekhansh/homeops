# Encrypted Vault File (`encrypted_file`)

* **Category:** `secret_store`
* **Provider ID:** `encrypted_file`
* **Capabilities:** `portable`, `zero_external_deps`
* **OS Support:** All platforms (pure Go `AES-256-GCM`)

---

## Overview

`encrypted_file` is HomeOps's built-in secret store. All provider tokens, API keys, OIDC client secrets, and JWT signing keys are encrypted at rest with **AES-256-GCM** in `<stateDir>/secrets.enc`—with zero external dependencies like HashiCorp Vault or OS keyrings required.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `path` | `string` | `<stateDir>/secrets.enc` | Optional custom path for the encrypted vault file. |

---

## Related Docs

* [Password Reset & Vault Recovery](../guides/password-reset-and-recovery.md)
