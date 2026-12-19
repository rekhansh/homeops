# OS Support & Storage Layout

`homeops` is engineered to run uniformly across desktop OSes, single-board computers, Linux servers, and container-based NAS appliances using a single Go codebase (`CGO_ENABLED=0`).

---

## 1. OS & Platform Support Matrix

### Backend / Node (`homeopsd` + `homeops` CLI)

| Platform | Architectures | Execution Modes | Service / Runtime Integration |
| :--- | :--- | :--- | :--- |
| **Linux** (Ubuntu, Debian, Fedora, Arch, Alpine) | `amd64`, `arm64` | Native binary **or** Docker Compose | `systemd` unit + `/var/run/docker.sock` or Podman socket |
| **Raspberry Pi / SBCs** (RPi OS, DietPi, Armbian) | `arm64`, `armv7` | Native binary **or** Docker Compose | `systemd` + ARM image compatibility checks + thermal telemetry |
| **NAS / Appliances** (TrueNAS SCALE, Unraid, Synology DSM, OMV) | `amd64`, `arm64` | **Docker Compose** (multi-arch image) | Sibling-container spawning via socket + `HOMEOPS_HOST_DATA_DIR` |
| **macOS** (Apple Silicon & Intel) | `arm64`, `amd64` | Native binary (`brew` / `.app` helper) | `launchd` agent + Docker Desktop / OrbStack / Colima socket |
| **Windows 10/11 & Server** | `amd64`, `arm64` | Native Windows Service, WSL2 Linux, or Docker Desktop | Windows Service / tray runner + `\\.\pipe\docker_engine` or WSL2 socket |
| **BSD** (FreeBSD / OpenBSD) | `amd64`, `arm64` | Native binary (experimental) | Control-plane/remote management or future jail/Podman runtime |

### Client UI
* **Flutter Desktop:** Windows, macOS, Linux
* **Flutter Mobile:** iOS, iPadOS, Android
* **Browser Fallback:** Embedded Web UI served directly by `homeopsd` (`http://<host>:8080`) for zero-install onboarding from any device.

---

## 2. `OSPlatform` Abstraction Layer

OS differences are isolated inside `backend/internal/platform/` behind a unified `OSPlatform` interface:

* **Socket Discovery:** Probes OS-specific container engine sockets (`DOCKER_HOST`, Unix socket, macOS Colima/OrbStack/Docker Desktop sockets, Windows named pipe).
* **Host Telemetry:** Reads CPU, memory, disk usage, and SBC/CPU temperature across `/proc`/`sysfs` (Linux/RPi), Darwin sysctl (macOS), and WMI/Win32 APIs (Windows).
* **Path Normalization & Sibling Translation:**
  * Normalizes host paths for Compose volume mounts across Windows (`D:\homeops\...`), macOS, and Linux.
  * When `HOMEOPS_IN_CONTAINER=true`, translates internal paths (`/data/apps/...`) to `HOMEOPS_HOST_DATA_DIR` (`/srv/homeops/apps/...`) before writing `compose.yaml` for sibling containers.
* **Service Lifecycle:** Generates/installs `systemd`, `launchd`, or Windows Service definitions via `homeops service install`.
* **Architecture Guardrails:** Exposes host OS/Arch (`linux/arm64`, `linux/amd64`, etc.) so the Catalog filters or warns when an image lacks an ARM64 build on Raspberry Pi.

---

## 3. Storage Architecture (Strict 4-Way Separation)

`homeops` separates **binaries**, **configuration**, **control-plane state**, and **workload data** so backups and OS migrations remain clean.

| Category | Contents | Linux / RPi (System / User) | macOS | Windows | Docker Container Mode |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **1. Binary** | `homeopsd`, `homeops` | `/usr/local/bin/` | `/opt/homebrew/bin/` | `%ProgramFiles%\homeops\` | Image `/usr/local/bin/` |
| **2. Config** | `config.yaml`, provider settings, node identity | `/etc/homeops/` or `~/.config/homeops/` | `~/Library/Application Support/homeops/config/` | `%APPDATA%\homeops\config\` | `/data/config/` |
| **3. State & Secrets** | `homeops.db` (pure-Go SQLite), `secrets.enc` | `/var/lib/homeops/` or `~/.local/share/homeops/` | `~/Library/Application Support/homeops/state/` | `%LOCALAPPDATA%\homeops\state\` | `/data/state/` |
| **4. Workload Data Root** *(user-chosen)* | Deployed app stacks, `.env`, persistent app volumes | `/srv/homeops/` (or external SSD/HDD) | `~/homeops-data/` | `D:\homeops\` (or `%USERPROFILE%\homeops\`) | `${HOMEOPS_HOST_DATA_DIR}` |

> All paths are overridable via `--config-dir`, `--state-dir`, `--data-dir`, or `HOMEOPS_*` environment variables.

### Workload Data Root Layout
```text
<workload-data-root>/
├── ingress/                  # Generated Caddyfile / Traefik config & ACME certs
├── apps/
│   ├── vaultwarden/
│   │   ├── compose.yaml      # Standard Compose file (zero lock-in)
│   │   ├── .env              # Generated env vars (secrets injected cleanly)
│   │   └── data/             # App-specific persistent data
│   └── immich/
└── backups/                  # Optional local backup repository
```
