# Docker / Podman Compose (`docker_compose`)

* **Category:** `runtime`
* **Provider ID:** `docker_compose`
* **Capabilities:** `compose_v2`, `podman`, `live_logs`, `stats`, `exec`
* **OS Support:** Linux (`amd64`, `arm64`, `armv7`), macOS (`arm64`, `amd64`), Windows (`amd64`, `arm64`), Docker Container Mode (sibling containers)

---

## Overview

`docker_compose` is HomeOps's primary container runtime provider. It manages isolated Docker Compose stacks under `<dataRoot>/apps/<app-id>/compose.yaml` and supports pulling, starting, stopping, restarting, inspecting stats, streaming logs, and performing updates with automatic rollback.

When `binary` is set to `auto`, HomeOps probes available container CLIs in order (`docker`, `podman`, `podman-compose`, `nerdctl`).

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `binary` | `string` | `auto` | Container CLI binary (`auto`, `docker`, `podman`, `podman-compose`, or `nerdctl`). |

---

## Prerequisites & Host Notes

* **Linux / Raspberry Pi:** Docker Engine with Compose v2 plugin (`docker compose`) and access to `/var/run/docker.sock`.
* **macOS:** Docker Desktop, OrbStack, or Colima running.
* **Windows:** Docker Desktop with WSL2 backend (`\\.\pipe\docker_engine`) or Docker inside WSL2.
* **Docker Container Mode:** Mount `/var/run/docker.sock:/var/run/docker.sock` and set `HOMEOPS_IN_CONTAINER=true` + `HOMEOPS_HOST_DATA_DIR` so sibling container volume mounts resolve on the host.

---

## Related Docs

* [Apps, Compose YAML & Lifecycle](../guides/apps-and-compose.md)
* [OS & Integration Compatibility Matrix](../compatibility/matrix.md)
