# Caddy Reverse Proxy (`caddy`)

* **Category:** `ingress`
* **Provider ID:** `caddy`
* **Capabilities:** `reverse_proxy`, `auto_tls`, `hot_reload`
* **OS Support:** Linux, Raspberry Pi, macOS, Windows, Docker Container Mode

---

## Overview

`caddy` is HomeOps's default reverse proxy ingress provider. It maintains `<dataRoot>/ingress/routes.json` and generates `<dataRoot>/ingress/Caddyfile`, then hot-reloads Caddy via its Admin API (`http://127.0.0.1:2019` by default) with zero downtime.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `adminUrl` | `string` | `http://127.0.0.1:2019` | Local Caddy Admin API endpoint used for hot-reloading routes. |

---

## Managed Files

* `<dataRoot>/ingress/routes.json`
* `<dataRoot>/ingress/Caddyfile`

---

## Notes

* Ensure Caddy is running (either natively or via the catalog `caddy` stack) and listening on `:2019` locally.
* Never expose `:2019` publicly.

---

## Related Docs

* [Access Modes & Networking](../guides/access-modes.md)
* [Troubleshooting Guide](../guides/troubleshooting.md)
