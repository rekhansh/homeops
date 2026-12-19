# OS & Integration Compatibility Matrix

This matrix documents supported operating systems, architectures, and the current verification status of every HomeOps integration across platforms.

---

## Status Legend

| Icon | Status | Meaning |
| :---: | :--- | :--- |
| 🟢 | **Tested & Working** | Verified in CI builds/tests and end-to-end runtime usage on the target platform. |
| 🟡 | **Unit-Tested** | Go provider implementation passes unit tests (`go test -race`) and cross-compiles cleanly (`CGO_ENABLED=0`), but live hardware/service E2E on that OS is pending. |
| 🟠 | **Experimental** | Compiles or runs with manual setup; not yet part of primary release verification. |
| ⚪ | **N/A** | Not applicable to this platform (e.g., Linux-only kernel feature or host-only runtime). |

---

## 1. Platform & Client Build Matrix

| Platform | Architectures | Backend (`homeopsd` / `homeops`) | Flutter Client UI | Container / Service Notes |
| :--- | :--- | :---: | :---: | :--- |
| **Linux** (Ubuntu, Debian, Fedora, Arch, Alpine) | `amd64`, `arm64`, `armv7` | 🟢 CI cross-compile + tests | 🟢 Linux GTK + Web UI | `systemd` + `/var/run/docker.sock` or Podman socket |
| **Raspberry Pi / SBCs** (RPi OS, DietPi, Armbian) | `arm64`, `armv7` | 🟢 `linux/arm64` & `linux/arm` v7 | 🟢 Web UI (`:8080`) | `systemd` + ARM image compatibility checks + thermal telemetry |
| **NAS / Docker Container Mode** (TrueNAS SCALE, Unraid, Synology DSM, OMV) | `amd64`, `arm64` | 🟢 Multi-arch GHCR image | 🟢 Embedded Web UI (`:8080`) | Sibling containers via Docker socket + `HOMEOPS_HOST_DATA_DIR` |
| **macOS** (Apple Silicon & Intel) | `arm64`, `amd64` | 🟢 CI cross-compile | 🟢 macOS release build | `launchd` + Docker Desktop / OrbStack / Colima |
| **Windows 10 / 11 & Server** | `amd64`, `arm64` | 🟢 CI cross-compile | 🟢 Windows release build | Docker Desktop (`\\.\pipe\docker_engine`) or WSL2 |
| **Android** | `arm64`, `arm` | ⚪ Client only | 🟡 Debug APK smoke build | Mobile companion + QR pairing |
| **iOS / iPadOS** | `arm64` | ⚪ Client only | 🟠 Unsigned IPA CI check | Mobile companion + QR pairing |
| **BSD** (FreeBSD / OpenBSD) | `amd64`, `arm64` | 🟠 Manual build | 🟢 Web UI (`:8080`) | Control-plane / remote management |

---

## 2. Integration × OS Compatibility Matrix

> **Note:** Pure-API integrations (`cloudflare`, `route53`, `acme_dns01`, `local_ca`, `ntfy`, `discord`, `openai_compatible`, `gemini`, `anthropic`, `local_token`, `oidc`, `encrypted_file`) use pure Go HTTPS/crypto with no OS-specific binary dependencies, so they behave identically across all OSes.

| Category | Integration | Linux | RPi | Windows | macOS | Container | Host / Binary Requirement |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :--- |
| **Runtime** | [Docker Compose](../integrations/docker-compose.md) (`docker_compose`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | `docker` + `docker compose` v2 |
| **Runtime** | [Podman Compose](../integrations/podman.md) (`podman`) | 🟡 | 🟡 | 🟠 | 🟠 | ⚪ | `podman` / `podman-compose` |
| **Remote Access** | [Tailscale](../integrations/tailscale.md) (`tailscale`) | 🟢 | 🟢 | 🟢 | 🟡 | 🟡 | `tailscale` CLI / Windows app |
| **Remote Access** | [WireGuard / Headscale](../integrations/wireguard.md) (`wireguard`) | 🟡 | 🟡 | 🟠 | 🟠 | 🟠 | `wireguard-tools` (`wg` CLI) |
| **DNS** | [Cloudflare DNS](../integrations/cloudflare-dns.md) (`cloudflare`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | None (HTTPS API) |
| **DNS** | [AWS Route 53](../integrations/aws-route53.md) (`route53`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTPS API) |
| **Ingress** | [Caddy](../integrations/caddy.md) (`caddy`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | Caddy Admin API (`:2019`) |
| **Ingress** | [Traefik](../integrations/traefik.md) (`traefik`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | Traefik watching `dynamicDir` |
| **Ingress** | [Cloudflare Tunnel](../integrations/cloudflared.md) (`cloudflared`) | 🟡 | 🟡 | 🟢 | 🟡 | 🟡 | `cloudflared` binary / container |
| **Certs** | [ACME DNS-01](../integrations/acme-dns01.md) (`acme_dns01`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | DNS provider (`cloudflare` / `route53`) |
| **Certs** | [Local Internal CA](../integrations/local-ca.md) (`local_ca`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | None (pure Go ECDSA P-256) |
| **Backup** | [Restic](../integrations/restic.md) (`restic`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | `restic` CLI in `PATH` |
| **Notifier** | [ntfy](../integrations/ntfy.md) (`ntfy`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTPS API) |
| **Notifier** | [Discord](../integrations/discord.md) (`discord`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTPS Webhook) |
| **AI** | [Ollama](../integrations/ai-ollama.md) (`ollama`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | Reachable Ollama HTTP server |
| **AI** | [OpenAI Compatible](../integrations/ai-openai-compatible.md) (`openai_compatible`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTP/HTTPS API) |
| **AI** | [Google Gemini](../integrations/ai-gemini.md) (`gemini`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTPS API) |
| **AI** | [Anthropic Claude](../integrations/ai-anthropic.md) (`anthropic`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | None (HTTPS API) |
| **Auth** | [Local Token](../integrations/auth-local-token.md) (`local_token`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | None (pure Go) |
| **Auth** | [OIDC SSO](../integrations/auth-oidc.md) (`oidc`) | 🟡 | 🟡 | 🟡 | 🟡 | 🟡 | Reachable OIDC IdP |
| **Catalog** | [Builtin / Import / Git](../integrations/catalog-sources.md) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | `git` CLI (for external Git catalogs) |
| **Secret Store** | [Encrypted File](../integrations/secret-store-encrypted-file.md) (`encrypted_file`) | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | None (pure Go AES-256-GCM) |

---

## Related Docs

* [OS Support & Storage Layout](../architecture/os-and-storage.md)
* [Known Bugs & Limitations](../releases/known-bugs.md)
* [Pending & Planned Integrations](../integrations/planned.md)
