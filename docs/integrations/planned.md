# Pending & Planned Integrations

This page tracks integrations that are **implemented and pending live hardware/cloud verification**, as well as **planned future integrations** on the HomeOps roadmap.

---

## 1. Implemented — Pending Full Cross-OS Verification

These providers are implemented in Go (`backend/internal/providers/`) and pass automated unit tests in CI, but are still undergoing full end-to-end testing across all target OSes:

> **Legend:** 🟢 Tested & Working (on listed OS) · 🟡 Unit-Tested (live E2E pending)

| Category | Integration | Provider ID | Status | What Remains |
| :--- | :--- | :--- | :---: | :--- |
| **Runtime** | Podman Rootless Compose | `podman` | 🟡 | Live E2E verification on Fedora/Ubuntu rootless + macOS/Windows Podman Machine |
| **Remote Access** | WireGuard / Headscale Mesh | `wireguard` | 🟡 | Live peer-discovery & Headscale coordination E2E on Linux/RPi |
| **Ingress** | Traefik Dynamic Ingress | `traefik` | 🟡 | Live multi-route + ACME certResolver verification with Traefik v3 |
| **Ingress** | Cloudflare Tunnel | `cloudflared` | 🟢 Windows | Live E2E verification on Linux, macOS, and Container Mode |
| **Backup** | Restic Backup Engine | `restic` | 🟡 | Live restore drills across S3, Backblaze B2, and SFTP targets |
| **Auth** | OpenID Connect (OIDC) | `oidc` | 🟡 | Live SSO login flows with Authentik, Authelia, and Keycloak |
| **AI Assistant** | OpenAI / Gemini / Claude | `openai_compatible`, `gemini`, `anthropic` | 🟡 | Live diagnostic tool-calling soak tests |

---

## 2. Planned Future Integrations

These integrations are **not yet implemented** and are planned for upcoming releases (or community contributions via Tier 3 plugins / Go SPI):

| Category | Planned Integration | Target Priority | Notes |
| :--- | :--- | :--- | :--- |
| **DNS** | Porkbun, Namecheap, DigitalOcean, Hetzner DNS | High | Broaden ACME DNS-01 & domain automation beyond Cloudflare/Route 53 |
| **Ingress** | Nginx Proxy Manager / Nginx | Medium | Popular homelab reverse proxy alternative |
| **Certificates** | ACME HTTP-01 (`acme_http01`) | Medium | For users with port 80 open who don't use API-managed DNS |
| **Backup** | Kopia & BorgBackup | Medium | Alternative deduplicated backup engines |
| **Notifier** | Slack, Gotify, Pushover, SMTP Email | High | Expand alerting channels beyond ntfy and Discord |
| **Remote Access** | NetBird / ZeroTier | Low | Additional zero-config mesh VPN options |
| **Runtime** | Proxmox LXC / K3s (Lightweight Kubernetes) | Future | Multi-node VM/LXC & single-binary k8s orchestration |
| **Secret Store** | OS Keyring / HashiCorp Vault / 1Password CLI | Low | Optional external secret backends |

---

## Request or Contribute an Integration

* Open a feature request using the [GitHub Feature Request template](https://github.com/rekhansh/homeops/issues/new?template=feature_request.yml).
* Build a native Go SPI provider or Tier 3 out-of-process plugin using the [Extensibility Guide](../development/extensibility-guide.md).
