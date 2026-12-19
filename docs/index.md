# HomeOps Documentation

**HomeOps** is an open-source, cross-platform homelab control plane built in **Go + Flutter** with zero vendor lock-in. Deploy Docker or Podman Compose apps locally, automate Tailscale/WireGuard private HTTPS and selective public routes, and manage everything from Desktop, Mobile, Web, or CLI.

---

## Quick Navigation

| Track | Start Here |
| :--- | :--- |
| **Install & Onboard** | [Installation & First-Time Setup](guides/installation-and-setup.md) |
| **Integrations Hub** | [All Integrations (22+ Providers)](integrations/index.md) |
| **OS & Tested Matrix** | [Compatibility & Tested Matrix](compatibility/matrix.md) |
| **Known Bugs & Releases** | [Known Bugs](releases/known-bugs.md) • [Release Plan](releases/release-plan.md) |
| **Tailscale & Domain HTTPS** | [Tailscale Private Access, Custom Domains & Selective Public Apps](guides/tailscale-and-domain-access.md) |
| **Access Modes & Ports** | [Access Modes & Networking Guide](guides/access-modes.md) |
| **Apps & Compose Editing** | [Apps, Compose YAML & Lifecycle Guide](guides/apps-and-compose.md) |
| **CLI & Environment** | [CLI & Environment Variable Reference](guides/cli-and-env-reference.md) |
| **Troubleshooting** | [Troubleshooting Guide](guides/troubleshooting.md) |

---

## Core Design Principles

* **Runs Everywhere:** Native binaries & desktop app on **Windows, macOS, Linux, and ARM64 (Raspberry Pi)**, plus Docker Compose sibling-container mode with embedded Flutter Web UI on `:8080`.
* **Safe Networking by Default:** Keep `homeopsd` and private apps inside your LAN or **Tailscale** tailnet, trust internal `.home.arpa` HTTPS via [Local CA](guides/local-ca-and-tls.md), and promote only specific apps to **Public HTTPS**.
* **No Lock-In (`Compose`-First):** Every app lives in `<dataRoot>/apps/<id>/compose.yaml` with backup/rollback and live YAML editing.
* **Extensible Provider Architecture:** Plug in DNS (`Cloudflare`, `AWS Route 53`), Ingress (`Caddy`, `Traefik`, `Cloudflare Tunnel`), Certs (`ACME DNS-01`, `Local CA`), Remote Access (`Tailscale`, `WireGuard`), Backups (`Restic`), Notifiers (`ntfy`, `Discord`), AI (`Ollama`, `OpenAI`, `Gemini`, `Claude`), Auth (`Local Token`, `OIDC`), and Storage/Vault (`SQLite` + `AES-256-GCM`) via Go SPI interfaces.
