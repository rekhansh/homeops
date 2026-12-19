# Project Roadmap

`homeops` is developed in **7 incremental phases (Phase 0 → Phase 6)**. Each phase produces a working, testable vertical slice and ships automated GitHub Actions builds.

> **Status:** Phases 0–6 are implemented and verified locally, including persistent **System & Audit Logs** (`/api/v1/system/logs`) in the control plane and Diagnostics UI.

---

## Phase 0 — Foundation, Cross-OS Base & Open-Source GitHub Setup
**Goal:** Establish the monorepo, API contract, pure-Go storage, multi-OS abstraction, and GitHub CI/open-source scaffolding.
* **Deliverables:**
  * Monorepo layout (`backend/`, `ui/`, `contracts/`, `catalog/`, `deploy/`, `.github/`) per [repo-structure.md](repo-structure.md).
  * Open-source baseline: `LICENSE` (Apache-2.0 or MIT), `CONTRIBUTING.md`, `SECURITY.md`, GitHub Issue/PR templates, and `CODE_OF_CONDUCT.md`.
  * `contracts/openapi.yaml` (v1 schema baseline) + `Taskfile.yml`.
  * Pure-Go SQLite (`modernc.org/sqlite`) store + migrations + `SecretStore` (`encrypted-file` Age/AES-GCM).
  * `OSPlatform` adapter (`linux`, `darwin`, `windows`, `arm64` RPi) + container-mode path translation (`HOMEOPS_HOST_DATA_DIR`).
  * `ProviderRegistry` + `ProviderMeta` JSON-Schema descriptor contract.
  * **GitHub CI:** `backend-ci.yml` (`go test`, `go vet`, `CGO_ENABLED=0` cross-compile checks for Linux/RPi/macOS/Windows) and `docs-lint.yml`.
* **Exit Milestone:** Tagged `v0.0.1-alpha` builds cleanly on GitHub Actions across Windows, macOS, Linux, and `linux/arm64`, and `homeops preflight` detects OS, arch, and Docker socket cleanly.

---

## Phase 1 — Core Runtime, CLI & Local App Lifecycle (MVP Engine)
**Goal:** Deploy, manage, update, and inspect apps locally (or inside Docker Compose) via CLI & API, and publish multi-arch container images to GHCR.
* **Deliverables:**
  * `RuntimeProvider` (`docker-compose` v1): `Pull`, `Up`, `Down`, `Restart`, `Status`, `Stats`, `StreamLogs`, `Update` + auto-rollback.
  * `CatalogSource`: `builtin` + `compose-importer` (BYO `docker-compose.yml`) with 3 starter apps (e.g., `uptime-kuma`, `vaultwarden`, `filebrowser`).
  * `AuthProvider` (`local-token` admin login + JWT).
  * Core REST + WebSocket server (`/api/v1/nodes/*`, `/api/v1/apps/*`, `/api/v1/catalog/*`, `/api/v1/events`, `/logs/stream`) + `homeops` CLI.
  * Multi-arch `Dockerfile` + `deploy/docker/compose.yaml` (sibling-container mode).
  * **GitHub Release Pipeline:** GoReleaser + Docker Buildx publishing binaries + `ghcr.io/<org>/homeops` (`linux/amd64`, `linux/arm64`) with SHA256 checksums.
* **Exit Milestone:** End-to-end deploy, live log streaming, update, and rollback of an app via CLI/API on both native OS and the published GHCR Docker Compose image.

---

## Phase 2 — Extensible Networking, Ingress, Certs & Domains
**Goal:** Automate `LAN Only`, `Tailscale Private`, and `Public` HTTPS routing cleanly.
* **Deliverables:**
  * `RemoteAccessProvider`: `tailscale` v1 (status, tailnet IP, peer list, expose `homeopsd` API over tailnet).
  * `IngressProvider`: `caddy` v1 (dynamic routes + zero-downtime reload).
  * `CertProvider`: `acme-dns01` + `local-ca` (for offline LAN HTTPS).
  * `DNSProvider`: `cloudflare` + `route53` (zones, A/AAAA/CNAME upsert, DNS-01 TXT hooks).
  * **Route/DNS Reconciler** implementing the access-mode matrix in [system-pipelines.md](../flows/system-pipelines.md).
* **Exit Milestone:** Deploying `vaultwarden` in `tailscale_private` mode automatically configures Caddy, issues a valid DNS-01 TLS cert, and creates the private tailnet DNS record with zero open router ports.

---

## Phase 3 — Decoupled Flutter Desktop App, Theme Engine & Web Fallback
**Goal:** Deliver a polished, themeable UI for Windows, macOS, and Linux—plus browser onboarding and automated GitHub desktop release artifacts.
* **Deliverables:**
  * Flutter Desktop client (`core/api`, secure token storage, `schema_forms` auto-generating forms from provider JSON Schemas).
  * **Onboarding Wizard** (Preflight → Workload Data Root → Vault init → Optional Tailscale/DNS).
  * **Core Screens:** Dashboard, App Catalog & 3-field Deploy Wizard, Service Detail (Live Logs + Config Editor + Updates), Providers & Network/Domain screens.
  * **Tokenized Theme Engine** (`theme.json` loader, Light/Dark/Compact presets, custom accent/radius/density editor).
  * **Embedded Web UI Fallback** served on `:8080` by `homeopsd` for zero-install NAS/RPi onboarding.
  * **GitHub UI CI/CD:** `ui-ci.yml` (`flutter analyze`, `flutter test`) and desktop release builds attached to GitHub Releases (Windows `.exe`/zip, macOS `.dmg`, Linux AppImage/`.deb`).
* **Exit Milestone:** Users download a GitHub Release installer (or run GHCR Compose + browser fallback), complete onboarding in UI, connect Tailscale + Cloudflare/Route53, and deploy apps with live progress timelines.

---

## Phase 4 — Mobile Management, Multi-Node & Declarative Widgets
**Goal:** Manage multiple nodes from anywhere on iOS/Android and customize dashboard widgets.
* **Deliverables:**
  * **Mobile QR Pairing:** `/api/v1/auth/pairing-tokens`, `/api/v1/auth/pair`, and device revocation.
  * **Flutter Mobile Layouts (iOS & Android):** Responsive dashboard, QR scanner, quick start/restart, live log tailing, low-bandwidth polling mode.
  * **Multi-Node Control:** Node registry, header switcher, and per-node app deployment targeting.
  * **Widget Engine:** Backend `/api/v1/widgets/data` poller (`http_json`, `prometheus`, `system_metric`) + Flutter customizable grid & `WidgetRegistry`.
  * **GitHub Mobile Builds:** Automated Android APK/AAB release artifacts (and iOS TestFlight / unsigned IPA CI validation).
* **Exit Milestone:** Scan a desktop QR code from your phone over Tailscale, switch between two nodes (e.g., `rpi-node` and `pc-lab`), view custom widgets, and restart/debug a service remotely.

---

## Phase 5 — Backups, Alerts & Hardware-Aware Workload Catalog
**Goal:** Protect user data and expand the catalog for media, home automation, and self-hosted cloud workloads.
* **Deliverables:**
  * `BackupProvider`: `restic` v1 supporting `local-disk`, `s3`, `b2`, and `sftp` targets + schedules + pre-snapshot DB hooks + restore flow.
  * `NotifierProvider`: `ntfy` + `discord` (alerts for unhealthy apps, failed rollbacks, disk thresholds, backup results).
  * **Curated Catalog Expansion:** Templates with arch & GPU presets for `Immich`, `Jellyfin` (QuickSync/NVENC), `Home Assistant`, `AdGuard Home`, `Paperless-ngx`, and `Ollama + Open WebUI`.
  * **Catalog CI:** `catalog-validate.yml` validating every community PR's `manifest.yaml`, Compose syntax, and arch metadata automatically on GitHub.
  * **Next Provider Wave:** `podman` runtime, `wireguard`/`headscale` remote access, `traefik` ingress, `oidc` auth.
* **Exit Milestone:** Automated scheduled Restic backups with verified restore onto a fresh machine + instant `ntfy`/Discord alerts on service failure.

---

## Phase 6 — AI Diagnostics Assistant & External Plugin Ecosystem
**Goal:** Add safe AI troubleshooting and open up Tier 3 out-of-process plugins.
* **Deliverables:**
  * `AIProvider`: `ollama` (local) + `openai-compatible` / `gemini` / `anthropic`, wired to read-only inspection tools (logs, health, config) with explicit user confirmation before any mutating action.
  * **External Git Catalogs:** User-added community Git catalog URLs + compatibility adapters.
  * **Out-of-Process Plugin Bridge (Tier 3):** `go-plugin` / gRPC bridge + webhook subscriptions for `EventBus` events.
  * **Supply-Chain Hardening:** Cosign image/binary signing & SLSA/SBOM attestation in GitHub Releases.
* **Exit Milestone:** Ask the AI drawer *"Why is Immich unhealthy?"* to get log-backed root-cause diagnostics, and run third-party plugins without recompiling `homeopsd`.
