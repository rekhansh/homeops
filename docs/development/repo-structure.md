# Repository & Build Structure

This document defines the planned monorepo layout for `homeops`, cross-compilation targets, and the self-hosted Docker Compose deployment template.

---

## 1. Planned Monorepo Layout

```text
homeops/
├── README.md
├── LICENSE                       # Open-source license (Apache-2.0 or MIT)
├── CONTRIBUTING.md               # Contributor guide & PR checklist
├── SECURITY.md                   # Security & vulnerability disclosure policy
├── CODE_OF_CONDUCT.md            # Community code of conduct
├── .goreleaser.yaml              # Cross-OS Go binary, .deb/.rpm & checksum releases
├── Taskfile.yml / Makefile       # Unified dev, test, lint, and cross-build tasks
├── .github/
│   ├── workflows/                # backend-ci, ui-ci, catalog-validate, docs-lint, release
│   ├── ISSUE_TEMPLATE/           # Bug report, feature request, app catalog request
│   ├── PULL_REQUEST_TEMPLATE.md
│   └── dependabot.yml
├── contracts/
│   └── openapi.yaml              # Source of truth for backend <-> Flutter API
├── backend/                      # Go module (homeopsd + homeops CLI)
│   ├── cmd/
│   │   ├── homeopsd/             # Daemon entrypoint (API + orchestrator + embedded Web UI)
│   │   └── homeops/              # CLI entrypoint (service install, deploy, status, logs)
│   ├── internal/
│   │   ├── api/                  # HTTP router, Auth middleware, WebSocket hub
│   │   ├── core/                 # Orchestrator, Reconciler, Scheduler, EventBus, AI Agent
│   │   ├── providers/            # Pluggable SPI implementations by category
│   │   │   ├── registry/
│   │   │   ├── runtime/          # docker, podman
│   │   │   ├── remote_access/    # tailscale, headscale, wireguard
│   │   │   ├── ingress/          # caddy, traefik, cloudflared
│   │   │   ├── cert/             # acme_dns01, local_ca
│   │   │   ├── dns/              # cloudflare, route53, adguard_local
│   │   │   ├── catalog/          # builtin, git, compose_import
│   │   │   ├── backup/           # restic (+ local/s3 targets)
│   │   │   ├── notifier/         # ntfy, discord
│   │   │   ├── auth/             # local_token, oidc
│   │   │   ├── secret_store/     # encrypted_file, os_keychain
│   │   │   └── ai/               # ollama, openai_compat
│   │   ├── platform/             # OSPlatform (linux, darwin, windows, container)
│   │   └── store/                # Pure-Go SQLite migrations & repositories
│   └── go.mod
├── ui/                           # Decoupled Flutter application
│   ├── lib/
│   │   ├── core/                 # API client, auth token storage, multi-node manager
│   │   ├── theme/                # Design tokens & ThemeEngine
│   │   ├── widgets_engine/       # Dashboard grid & declarative WidgetRegistry
│   │   ├── schema_forms/         # JSON Schema form renderer
│   │   └── features/             # Onboarding, Dashboard, Apps, Catalog, Network, Backups, AI
│   └── pubspec.yaml
├── catalog/                      # Built-in curated app manifests & widgets
├── deploy/
│   ├── docker/
│   │   ├── Dockerfile            # Multi-arch image (linux/amd64, linux/arm64)
│   │   └── compose.yaml          # Reference self-hosting Compose file
│   └── installers/               # systemd, launchd, Windows Service helpers
└── docs/                         # Architecture, Flows, UI, Specs, Development
```

---

## 2. Cross-Compilation Targets (Go Backend)

Because `backend/` avoids CGO (`CGO_ENABLED=0` + pure-Go SQLite), every target builds from a single CI workflow:

| Artifact | `GOOS` | `GOARCH` | Target Environments |
| :--- | :--- | :--- | :--- |
| `homeops-linux-amd64` | `linux` | `amd64` | x86_64 Linux PCs, Servers, WSL2 |
| `homeops-linux-arm64` | `linux` | `arm64` | Raspberry Pi 4/5 (64-bit), ARM64 SBCs & Servers |
| `homeops-linux-armv7` | `linux` | `arm` (`GOARM=7`) | Older 32-bit Raspberry Pi / ARM SBCs |
| `homeops-darwin-arm64` | `darwin` | `arm64` | Apple Silicon Macs |
| `homeops-darwin-amd64` | `darwin` | `amd64` | Intel Macs |
| `homeops-windows-amd64.exe` | `windows` | `amd64` | Windows 10/11 & Server (x64) |
| `homeops-windows-arm64.exe` | `windows` | `arm64` | Windows on ARM PCs |

---

## 3. Self-Hosted Docker Compose Reference (`deploy/docker/compose.yaml`)

For Linux, Raspberry Pi, TrueNAS SCALE, Unraid, and Synology users who prefer running `homeops` itself via Docker Compose:

```yaml
services:
  homeops:
    image: ghcr.io/<org>/homeops:latest
    container_name: homeops
    restart: unless-stopped
    ports:
      - "8080:8080"   # API + Embedded Web UI (bind to LAN or Tailscale IP as needed)
    environment:
      - HOMEOPS_IN_CONTAINER=true
      - HOMEOPS_DATA_DIR=/data
      - HOMEOPS_HOST_DATA_DIR=/srv/homeops   # Host path passed to sibling containers
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /srv/homeops:/data
```

*Note: If running a Tailscale sidecar instead of host Tailscale, attach a `tailscale` service in the same Compose file or run `network_mode: host` with `NET_ADMIN` as documented in [Architecture Overview](../architecture/overview.md).*
