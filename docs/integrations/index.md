# Integrations Overview

HomeOps is built around a modular **Service Provider Interface (`spi`)** in Go. Every integration exposes a `ConfigSchema` (JSON Schema) that dynamically renders its configuration form in the Flutter Desktop, Mobile, and Web UIs. Secrets marked `"format": "secret"` are stored encrypted in `<stateDir>/secrets.enc` (AES-256-GCM) and never returned in plain text over API responses.

---

## Built-In Integrations by Category

> **Legend:** 🟢 Tested & Working · 🟡 Unit-Tested (live E2E pending on some/all OSes) — see [Compatibility Matrix](../compatibility/matrix.md) for per-OS details.

| Category | Integration | Provider ID | Status | Capabilities | Docs |
| :--- | :--- | :--- | :---: | :--- | :--- |
| **Runtime** | Docker / Podman Compose | `docker_compose` | 🟢 | `compose_v2`, `podman`, `live_logs`, `stats`, `exec` | [Docker Compose](docker-compose.md) |
| **Runtime** | Podman Rootless Compose | `podman` | 🟡 | `rootless`, `compose`, `live_logs`, `stats`, `exec` | [Podman](podman.md) |
| **Remote Access** | Tailscale | `tailscale` | 🟢 | `mesh_ip`, `magic_dns`, `peer_discovery`, `serve` | [Tailscale](tailscale.md) |
| **Remote Access** | WireGuard / Headscale Mesh | `wireguard` | 🟡 | `mesh`, `peer_discovery`, `self_hosted` | [WireGuard / Headscale](wireguard.md) |
| **DNS** | Cloudflare DNS | `cloudflare` | 🟢 | `dns_records`, `dns01`, `wildcard_tls` | [Cloudflare DNS](cloudflare-dns.md) |
| **DNS** | AWS Route 53 | `route53` | 🟡 | `dns_records`, `dns01`, `wildcard_tls` | [AWS Route 53](aws-route53.md) |
| **Ingress** | Caddy Reverse Proxy | `caddy` | 🟢 | `reverse_proxy`, `auto_tls`, `hot_reload` | [Caddy](caddy.md) |
| **Ingress** | Traefik Dynamic Ingress | `traefik` | 🟡 | `dynamic_yaml`, `tls`, `path_routing` | [Traefik](traefik.md) |
| **Ingress** | Cloudflare Tunnel | `cloudflared` | 🟢 | `reverse_proxy`, `public_tunnel`, `no_public_ip` | [Cloudflare Tunnel](cloudflared.md) |
| **Certificates** | ACME DNS-01 | `acme_dns01` | 🟢 | `public_tls`, `wildcard_tls`, `dns01` | [ACME DNS-01](acme-dns01.md) |
| **Certificates** | Local Internal CA | `local_ca` | 🟢 | `lan_tls`, `trust_root_export` | [Local CA](local-ca.md) |
| **Backup** | Restic Backup Engine | `restic` | 🟡 | `local-disk`, `s3`, `b2`, `sftp`, `pre_hooks`, `restore` | [Restic](restic.md) |
| **Notifier** | ntfy Push Notifications | `ntfy` | 🟡 | `push`, `priority_levels`, `action_urls` | [ntfy](ntfy.md) |
| **Notifier** | Discord Webhook Alerts | `discord` | 🟡 | `webhooks`, `embeds` | [Discord](discord.md) |
| **AI Assistant** | Ollama (Local AI) | `ollama` | 🟡 | `local`, `diagnostics_chat` | [Ollama](ai-ollama.md) |
| **AI Assistant** | OpenAI / Compatible API | `openai_compatible` | 🟡 | `cloud_or_lan`, `diagnostics_chat` | [OpenAI Compatible](ai-openai-compatible.md) |
| **AI Assistant** | Google Gemini | `gemini` | 🟡 | `cloud`, `diagnostics_chat` | [Google Gemini](ai-gemini.md) |
| **AI Assistant** | Anthropic Claude | `anthropic` | 🟡 | `cloud`, `diagnostics_chat` | [Anthropic Claude](ai-anthropic.md) |
| **Auth** | Local Admin & Device Tokens | `local_token` | 🟢 | `jwt`, `device_pairing` | [Local Token](auth-local-token.md) |
| **Auth** | OpenID Connect (OIDC) | `oidc` | 🟡 | `sso`, `oidc_discovery`, `jwt` | [OIDC](auth-oidc.md) |
| **Catalog** | Built-in, Compose Import & Git | `builtin` | 🟢 | `multi_arch`, `compose_templates`, `git_sync` | [Catalog Sources](catalog-sources.md) |
| **Secret Store** | Encrypted Vault File | `encrypted_file` | 🟢 | `portable`, `zero_external_deps` | [Encrypted File](secret-store-encrypted-file.md) |

---

## Compatibility & Future Roadmap

* See the **[OS & Integration Compatibility Matrix](../compatibility/matrix.md)** for tested OS/architecture combinations and host requirements.
* See **[Pending & Planned Integrations](planned.md)** for integrations awaiting live E2E hardware verification or scheduled for upcoming releases.
* Want to build your own? Read the **[Extensibility Guide](../development/extensibility-guide.md)**.
