<p align="center">
  <img src="ui/web/icons/Icon-192.png" alt="HomeOps Logo" width="96" height="96" />
</p>

<h1 align="center">HomeOps</h1>

<p align="center">
  <strong>An open-source, cross-platform homelab control plane built with Go and Flutter.</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-38BDF8.svg?style=flat-square" alt="License: Apache 2.0" /></a>
  <a href="https://github.com/rekhansh/homeops/actions/workflows/backend-ci.yml"><img src="https://github.com/rekhansh/homeops/actions/workflows/backend-ci.yml/badge.svg" alt="Backend CI" /></a>
  <a href="https://github.com/rekhansh/homeops/actions/workflows/ui-ci.yml"><img src="https://github.com/rekhansh/homeops/actions/workflows/ui-ci.yml/badge.svg" alt="UI CI" /></a>
  <a href="https://codecov.io/github/rekhansh/homeops"><img src="https://codecov.io/github/rekhansh/homeops/graph/badge.svg" alt="codecov" /></a>
  <a href="backend/go.mod"><img src="https://img.shields.io/badge/Go-1.23+-00ADD8.svg?style=flat-square&logo=go&logoColor=white" alt="Go 1.23+" /></a>
  <a href="ui/pubspec.yaml"><img src="https://img.shields.io/badge/Flutter-3.x-02569B.svg?style=flat-square&logo=flutter&logoColor=white" alt="Flutter" /></a>
  <a href="CONTRIBUTING.md"><img src="https://img.shields.io/badge/PRs-welcome-22C55E.svg?style=flat-square" alt="PRs Welcome" /></a>
</p>

<p align="center">
  <a href="https://homeops.rekhansh.com">Website</a> •
  <a href="#30-second-quickstart">Quickstart</a> •
  <a href="#key-features">Features</a> •
  <a href="#documentation">Documentation</a> •
  <a href="#contributing">Contributing</a> •
  <a href="#security--license">License</a>
</p>

---

Run `homeops` on **Linux, Raspberry Pi, macOS, Windows, or NAS appliances (via Docker Compose)** to deploy and manage self-hosted apps with standard `compose.yaml` files—no vendor lock-in.

---

## Key Features

* **Works Everywhere:** Single static Go daemon (`homeopsd`) + CLI (`homeops`) compiled with `CGO_ENABLED=0` for `linux/amd64`, `linux/arm64` (Raspberry Pi), `linux/armv7`, `darwin`, and `windows`, plus multi-arch Docker Compose images.
* **One Decoupled Flutter UI:** Native Desktop (Windows, macOS, Linux), Mobile (iOS, Android), and embedded Flutter Web UI served straight from `homeopsd :8080`—with a tokenized JSON theme engine (`Midnight Slate`, `Daylight Clean`, `Compact Ops`).
* **Extensible Provider Architecture:** Pluggable Go Service Provider Interfaces (`Runtime`, `RemoteAccess`, `Ingress`, `Cert`, `DNS`, `Catalog`, `Auth`, `SecretStore`, `Backup`, `Notifier`, `AI`) with JSON-Schema-driven UI forms.
* **Automated Private & Public Routing:** Coordinate **Tailscale**, **WireGuard / Headscale**, **Caddy** (native or container), **Cloudflare Tunnel (`cloudflared`)**, **Traefik**, **Local CA / ACME DNS-01**, and **Cloudflare / AWS Route 53** across `no_domain`, `wifi_lan`, `lan_only`, `tailscale_private`, and `public` access modes.
* **Zero Lock-In:** Every app writes readable `compose.yaml` + `.env` files to your chosen Workload Data Root and supports importing existing `docker-compose.yml` stacks.

---

## Screenshots

| Dashboard | App Catalog |
| :---: | :---: |
| ![HomeOps Dashboard](docs/assets/screenshots/dashboard.png) | ![HomeOps App Catalog](docs/assets/screenshots/catalog.png) |
| **Access & Routing** | **Integrations** |
| ![HomeOps Access and Routing](docs/assets/screenshots/access-routing.png) | ![HomeOps Integrations](docs/assets/screenshots/integrations.png) |

---

## 30-Second Quickstart

### Option A: Docker Compose (Linux / Raspberry Pi / NAS)
```bash
docker compose -f deploy/docker/compose.yaml up -d
# Open http://localhost:8080 in your browser
```

### Option B: Run from Source (Go + Flutter)
```bash
# Terminal 1 — Start backend daemon
cd backend
go run ./cmd/homeops preflight
go run ./cmd/homeopsd

# Terminal 2 — Launch Flutter Desktop UI (or use -d chrome)
cd ui
flutter create --platforms=windows .   # desktop only if absent; android/ios/web are included
flutter pub get
flutter run -d windows
```

> See the step-by-step **[Installation & Setup Guide](docs/guides/installation-and-setup.md)** and **[Running & Testing from Source](docs/guides/running-and-testing.md)** for full instructions and troubleshooting.

---

## Documentation

Browse the full [HomeOps Docs Hub](docs/index.md) (built with [VitePress](docs/.vitepress/config.mts) and published to GitHub Pages via [docs-site workflow](.github/workflows/docs-site.yml)).

### Guides (`docs/guides/`)
* [Installation & First-Time Setup](docs/guides/installation-and-setup.md) — Docker Compose, native binaries, onboarding wizard, CLI quick reference, and troubleshooting.
* [Tailscale Private Access, Domains & Public Apps](docs/guides/tailscale-and-domain-access.md) — Accessing HomeOps & private apps over Tailscale from your phone, setting up Cloudflare/ACME HTTPS, and selectively exposing specific apps publicly.
* [Access Modes & Networking](docs/guides/access-modes.md) — Comparing `Direct Port`, `Wi-Fi / LAN`, `LAN HTTPS`, `Tailscale Private`, and `Public HTTPS`.
* [Security & Public Exposure Hardening](docs/guides/security-and-public-exposure.md) — Built-in login rate limiting, security headers, strict CORS, and safe public app exposure checklist.
* [Apps, Compose YAML & Lifecycle](docs/guides/apps-and-compose.md) — Catalog stacks, BYO Compose imports, live YAML & image upgrades, rollback, and logs.
* [Local CA & TLS Certificates](docs/guides/local-ca-and-tls.md) — Trusting internal `.home.arpa` Root CA certs across Windows, macOS, Linux, iOS, and Android vs ACME DNS-01.
* [Built-In Providers Reference](docs/guides/providers-reference.md) — Exact fields, permissions, and secret keys for Tailscale, Cloudflare, Route 53, Caddy, ACME, Local CA, and Auth.
* [CLI & Environment Variables](docs/guides/cli-and-env-reference.md) — `homeops` commands, `homeopsd` flags, and `HOMEOPS_*` environment variables.
* [Running & Testing from Source](docs/guides/running-and-testing.md) — Local Go + Flutter dev workflow, embedding Flutter Web, Docker builds, and running tests.
* [Password Reset & Vault Recovery](docs/guides/password-reset-and-recovery.md) — Recovering from a forgotten passphrase, revoking device tokens, and rotating credentials safely.
* [Troubleshooting Guide](docs/guides/troubleshooting.md) — Diagnosing container runtime sockets, `.home.arpa` hosts resolution, Wi-Fi firewall rules, Caddy `:2019`, and vault locks.

### Architecture (`docs/architecture/`)
* [Architecture Overview](docs/architecture/overview.md) — 5-layer system model, deployment topologies, Docker Compose sibling-container architecture, and dependency rules.
* [OS Support & Storage Layout](docs/architecture/os-and-storage.md) — OS/arch matrix, `OSPlatform` abstraction, and Config/State/Workload directory separation.
* [Providers & Interfaces](docs/architecture/providers-and-interfaces.md) — Go SPI contracts and JSON-Schema auto-UI descriptors.

### Flows & UI (`docs/flows/`, `docs/ui/`)
* [User Flows](docs/flows/user-flows.md) — Onboarding, provider setup, app deployment, daily ops, mobile QR pairing, multi-node, and backups.
* [System Pipelines](docs/flows/system-pipelines.md) — Reconciliation state machine, access-mode matrix, rollback, and host path mapping.
* [UI Design & Architecture](docs/ui/design-and-architecture.md) — Single Flutter client across Desktop, Mobile, and Embedded Web.
* [Theming & Widgets](docs/ui/theming-and-widgets.md) — Tokenized `theme.json` engine and declarative `WidgetSpec` format.
* [Screens & Navigation](docs/ui/screens-and-navigation.md) — Desktop and mobile screen layouts.

### Technical Specs & Contributing (`docs/specs/`, `docs/development/`)
* [App Catalog Spec](docs/specs/app-catalog-spec.md) — Declarative app manifests, arch compatibility, and Compose import rules.
* [API Contract](docs/specs/api-contract.md) & [OpenAPI Schema](contracts/openapi.yaml) — Versioned `/api/v1/...` REST and WebSocket endpoints.
* [Project Roadmap](docs/development/roadmap.md) — Incremental phases (Phase 0 → Phase 6).
* [CI/CD & Releases](docs/development/ci-cd-and-releases.md) — GitHub Actions pipelines, GoReleaser, GHCR images, and Flutter release packaging.
* [Extensibility Guide](docs/development/extensibility-guide.md) & [Repository Structure](docs/development/repo-structure.md).

---

## Repository Layout

| Directory | Purpose |
| :--- | :--- |
| `backend/` | Go daemon (`homeopsd`), CLI (`homeops`), SPI providers, and embedded web UI |
| `ui/` | Cross-platform Flutter client (Desktop, Mobile, and Web) |
| `catalog/` | Declarative 1-click app manifests and `compose.template.yaml` stacks |
| `contracts/` | OpenAPI schema (`contracts/openapi.yaml`) |
| `deploy/` | Docker Compose deployment files |
| `docs/` | Architecture, user guides, specs, and VitePress documentation |
| `landing/` | Public marketing/landing page published with the docs site |

---

## Contributing

Contributions are welcome! Whether you are adding a catalog app, theme pack, Go provider, or UI improvement:

* Read the [Contributing Guide](CONTRIBUTING.md) and [Code of Conduct](CODE_OF_CONDUCT.md) before getting started.
* Found a bug or have an idea? Open a [Bug Report](.github/ISSUE_TEMPLATE/bug_report.yml) or [Feature Request](.github/ISSUE_TEMPLATE/feature_request.yml).
* Submitting code? Follow the [Pull Request Template](.github/PULL_REQUEST_TEMPLATE.md) and check `Taskfile.yml` for local test & build tasks.

---

## Security & License

* **Security:** Please report vulnerabilities responsibly by following our [Security Policy](SECURITY.md) — do not open public issues for security bugs.
* **License:** Licensed under the [Apache License 2.0](LICENSE).
