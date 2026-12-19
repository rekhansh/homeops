# Tailscale (`tailscale`)

* **Category:** `remote_access`
* **Provider ID:** `tailscale`
* **Capabilities:** `mesh_ip`, `magic_dns`, `peer_discovery`, `serve`
* **OS Support:** Linux, Raspberry Pi, macOS, Windows, Docker Container Mode (with host/sidecar Tailscale)

---

## Overview

The `tailscale` provider integrates HomeOps with your Tailscale tailnet. It detects your node's tailnet IP, MagicDNS hostname, and peer list, and can automatically bridge `homeopsd` (`:8080`) over your tailnet so you can manage your homelab securely from desktop or mobile without opening router ports.

---

## Configuration Fields

| Field | Type | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- |
| `binary` | `string` | `tailscale` | — | Path or binary name for the Tailscale CLI. |
| `authKey` | `secret` | — | `providers.remote_access.tailscale.authKey` | Pre-auth key for headless `tailscale up --authkey=...` servers. |
| `exposeDaemon` | `boolean` | `true` | — | Automatically bridges `<tailscale-ip>:8080 → 127.0.0.1:8080`. |

---

## Setup Steps

1. Install and sign in to Tailscale on your host (`tailscale up`), or provide a reusable/ephemeral `authKey` from the Tailscale Admin Console.
2. Open **Integrations → Remote Access → Tailscale** in HomeOps and click **Save & Test**.
3. Use `tailscale_private` access mode on apps to expose them exclusively to your tailnet with HTTPS.

---

## Related Docs

* [Tailscale Private Access, Domains & Public Apps](../guides/tailscale-and-domain-access.md)
* [Access Modes & Networking](../guides/access-modes.md)
