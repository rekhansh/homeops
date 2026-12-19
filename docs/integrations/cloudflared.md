# Cloudflare Tunnel (`cloudflared`)

* **Category:** `ingress`
* **Provider ID:** `cloudflared`
* **Capabilities:** `reverse_proxy`, `public_tunnel`, `no_public_ip`
* **OS Support:** Linux, Raspberry Pi, macOS, Windows, Docker Container Mode

---

## Overview

The `cloudflared` provider exposes selected HomeOps apps over public HTTPS without a static public IP or router port forwarding, using outbound-only Cloudflare Tunnels. It supports automatic Cloudflare API route sync (`*.cfargotunnel.com` proxied CNAMEs when paired with **Cloudflare DNS**).

---

## Setup Modes

1. **Existing `cloudflared` service (Windows / Linux):** Run your Cloudflare Tunnel service on the host using your tunnel token, and configure `accountId`, `tunnelId`, and `apiToken` (`Account:Cloudflare Tunnel:Edit`) in HomeOps so HomeOps syncs ingress rules and DNS CNAMEs automatically.
2. **HomeOps-managed `cloudflared` binary:** Provide `tunnelToken` (plus `accountId`, `tunnelId`, and `apiToken` for API route sync) and use **Start Service** in **Integrations → Cloudflare Tunnel**.
3. **Container Mode:** Deploy the **Cloudflare Tunnel** (`cloudflared`) stack directly from the **App Catalog** with your `TUNNEL_TOKEN`.

---

## Important Routing & SSL Notes

* **Cloudflare Free Universal SSL (1-level subdomains):** Cloudflare's free Universal SSL covers `example.com` and `*.example.com` (1 subdomain level). A 2-level subdomain such as `status.homeops.example.com` requires Cloudflare's paid Advanced Certificate Manager for HTTPS. For free HTTPS with a prefix, set **DNS Base Domain** to `example.com` and **Subdomain** to `homeops-status` (`https://homeops-status.example.com`).
* **URL Path (`/app`) forwarding:** Cloudflare Tunnel forwards matching paths (e.g. `/status/*`) to the upstream app **without stripping the prefix**. Apps marked `Subdomain Only` (`supportsPathRouting: false`, such as Uptime Kuma or Immich) require **DNS Name (Subdomain)**.

---

## Configuration Fields

| Field | Type | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- |
| `tunnelToken` | `secret` | — | `providers.ingress.cloudflared.tunnelToken` | Cloudflare Tunnel token. |
| `accountId` | `string` | — | — | Cloudflare Account ID (for API route sync). |
| `tunnelId` | `string` | — | — | Cloudflare Tunnel ID (for API route sync & CNAME). |
| `apiToken` | `secret` | — | `providers.ingress.cloudflared.apiToken` | Optional Cloudflare API Token (`Tunnel:Edit`). |
| `binary` | `string` | `cloudflared` | — | Path or binary name for `cloudflared`. |

---

## Related Docs

* [Cloudflare DNS](cloudflare-dns.md)
* [Access Modes & Networking](../guides/access-modes.md)
