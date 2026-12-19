# Podman Rootless Compose (`podman`)

* **Category:** `runtime`
* **Provider ID:** `podman`
* **Capabilities:** `rootless`, `compose`, `live_logs`, `stats`, `exec`
* **OS Support:** Linux (`amd64`, `arm64`, `armv7`) native; experimental on macOS/Windows via Podman Machine

---

## Overview

`podman` runs Compose workloads daemonlessly using rootless Podman (`podman compose` or `podman-compose`). It shares the Compose-first lifecycle of `docker_compose` while defaulting to `podman` as the container CLI.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `binary` | `string` | `podman` | Podman CLI binary (`podman` or `podman-compose`). |

---

## Prerequisites & Host Notes

* Install `podman` and `podman-compose` (or Podman 4.7+ with `podman compose` provider).
* For rootless non-privileged ports (`< 1024`), ensure `net.ipv4.ip_unprivileged_port_start` is configured if binding privileged ports directly, or front apps with Caddy/Traefik.
* On macOS and Windows, `podman machine start` must be running before deploying stacks.

---

## Related Docs

* [Docker / Podman Compose](docker-compose.md)
* [OS & Integration Compatibility Matrix](../compatibility/matrix.md)
