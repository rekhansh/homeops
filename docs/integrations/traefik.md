# Traefik Dynamic Ingress (`traefik`)

* **Category:** `ingress`
* **Provider ID:** `traefik`
* **Capabilities:** `dynamic_yaml`, `tls`, `path_routing`
* **OS Support:** Linux, Raspberry Pi, macOS, Windows, Docker Container Mode

---

## Overview

The `traefik` ingress provider generates a Traefik file-provider configuration (`homeops-routes.yml`) inside your configured `dynamicDir`, enabling Traefik to watch and hot-reload routers, services, TLS, and path-based routes automatically.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `dynamicDir` | `string` | — | Directory watched by Traefik's file provider (`providers.file.directory`). |
| `certResolver` | `string` | `letsencrypt` | Optional Traefik `certResolver` name for automatic TLS. |

---

## Setup Notes

1. Configure Traefik with `--providers.file.directory=/path/to/dynamic` and `--providers.file.watch=true`.
2. Point HomeOps `dynamicDir` to that same directory (or its host-mounted equivalent in Docker Container Mode).

---

## Related Docs

* [Caddy Reverse Proxy](caddy.md)
* [Cloudflare Tunnel](cloudflared.md)
