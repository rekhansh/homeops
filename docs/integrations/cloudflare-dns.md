# Cloudflare DNS (`cloudflare`)

* **Category:** `dns`
* **Provider ID:** `cloudflare`
* **Capabilities:** `dns_records`, `dns01`, `wildcard_tls`
* **OS Support:** All platforms (pure HTTPS API)

---

## Overview

The `cloudflare` DNS provider automates `A`, `AAAA`, and `CNAME` record management and ACME DNS-01 `_acme-challenge` TXT verification records against the Cloudflare v4 API.

---

## Configuration Fields

| Field | Type | Required | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- |
| `apiToken` | `secret` | Yes | `providers.dns.cloudflare.apiToken` | Scoped Cloudflare API Token. |
| `baseDomain` | `string` | No | — | Default zone (e.g., `home.example.com`). Selectable via **Fetch Zones**. |

---

## Required Token Permissions

Create a scoped API Token in Cloudflare Dashboard → **My Profile → API Tokens** with:
* `Zone` → `Zone` → `Read`
* `Zone` → `DNS` → `Edit`

---

## Related Docs

* [Tailscale Private Access, Domains & Public Apps](../guides/tailscale-and-domain-access.md)
* [ACME DNS-01 Certificates](acme-dns01.md)
