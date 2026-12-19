# WireGuard / Headscale Mesh (`wireguard`)

* **Category:** `remote_access`
* **Provider ID:** `wireguard`
* **Capabilities:** `mesh`, `peer_discovery`, `self_hosted`
* **OS Support:** Linux (`amd64`, `arm64`, `armv7`) native; macOS/Windows require `wg` CLI in `PATH`

---

## Overview

The `wireguard` provider enables self-hosted encrypted mesh VPN access using standard WireGuard kernel/userspace interfaces or a self-hosted **Headscale** control server. HomeOps inspects interface health and peers via `wg show <interfaceName>`.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `interfaceName` | `string` | `wg0` | WireGuard network interface name. |
| `endpoint` | `string` | — | Node tunnel IP or hostname. |
| `listenPort` | `integer` | `51820` | UDP listen port. |
| `headscaleUrl` | `string` | — | Optional Headscale coordination server URL. |
| `privateKey` | `secret` | — | Optional WireGuard private key. |

---

## Prerequisites & Host Notes

* `wireguard-tools` (`wg` binary) must be installed and available on the host `PATH`.
* Running `wg show` may require elevated privileges (`CAP_NET_ADMIN` or `sudo`) depending on OS permissions.
* On Docker Container Mode, host networking or `NET_ADMIN` capability is required to inspect host WireGuard interfaces.

---

## Related Docs

* [Tailscale](tailscale.md)
* [OS & Integration Compatibility Matrix](../compatibility/matrix.md)
