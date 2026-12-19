# Architecture Overview

`homeops` separates **control-plane orchestration** (Go) from **user presentation** (Flutter / Web) and isolates every infrastructure tool behind strict **Provider Interfaces**.

---

## 1. Five-Layer System Model

```text
┌─────────────────────────────────────────────────────────────────────────┐
│ LAYER 1: PRESENTATION (Decoupled Clients)                               │
│   Flutter Desktop (Win/Mac/Linux) • Flutter Mobile (iOS/Android)        │
│   Embedded Web UI Fallback • Theme Engine • Widget Registry             │
└────────────────────────────────────┬────────────────────────────────────┘
                                     │ REST / OpenAPI + WebSocket (TLS / Tailnet)
┌────────────────────────────────────▼────────────────────────────────────┐
│ LAYER 2: API & SECURITY GATEWAY (homeopsd)                              │
│   HTTP/WS Router • AuthProvider • Device Pairing • Audit Log • EventBus │
└────────────────────────────────────┬────────────────────────────────────┘
                                     │
┌────────────────────────────────────▼────────────────────────────────────┐
│ LAYER 3: CORE ORCHESTRATION ENGINE (Vendor-Agnostic Logic)              │
│   App Lifecycle • Route/DNS Reconciler • Scheduler • AI Agent (Optional)│
└────────────────────────────────────┬────────────────────────────────────┘
                                     │ Go Provider Interfaces (SPI)
┌────────────────────────────────────▼────────────────────────────────────┐
│ LAYER 4: PLUGGABLE PROVIDERS                                            │
│   Runtime • RemoteAccess • Ingress • Cert • DNS • CatalogSource         │
│   Backup • Notifier • SecretStore • AIProvider                          │
└────────────────────────────────────┬────────────────────────────────────┘
                                     │
┌────────────────────────────────────▼────────────────────────────────────┐
│ LAYER 5: PLATFORM & PERSISTENCE                                         │
│   OSPlatform Adapter (Linux/RPi/macOS/Windows/Container)                │
│   Pure-Go SQLite (State) • Encrypted Vault • Standard Compose Files     │
└─────────────────────────────────────────────────────────────────────────┘
```

### Core Dependency Rule
* **Downward-only dependencies:** Layer 1 knows only the API contract. Layer 3 coordinates Layer 4 providers via interfaces—**providers never import or call each other directly**.
* For example, `RuntimeProvider` (Docker) never talks to `DNSProvider` (Cloudflare) or `IngressProvider` (Caddy). The **Reconciler** in Layer 3 gathers the container endpoint from `Runtime`, registers the route in `Ingress`, issues TLS via `Cert`, and updates the record in `DNS`.

---

## 2. Supported Deployment Topologies

### Topology A: Single PC All-in-One (Windows / macOS / Linux / Raspberry Pi)
`homeopsd` runs as a native background service on the same machine as Docker. The Flutter desktop app connects over `localhost`.

### Topology B: Self-Hosted Docker Compose (NAS / Appliance / Linux Server)
`homeopsd` runs inside a multi-arch container (`linux/amd64`, `linux/arm64`) with access to the host's Docker/Podman socket and a mapped data directory (`HOMEOPS_HOST_DATA_DIR`). Any browser on the LAN can immediately open the embedded Web UI (`:8080`) or connect from the Flutter desktop/mobile app.

```mermaid
flowchart LR
    Host["Host OS (TrueNAS / Unraid / Debian / RPi)"]
    Sock["/var/run/docker.sock"]
    Data["/srv/homeops (Host Data Root)"]
    Container["homeopsd Container"]
    Apps["Sibling App Containers (Immich, Vaultwarden, Caddy)"]

    Container -->|Controls via socket| Sock
    Sock -->|Spawns & mounts Host Data Root| Apps
    Data <-->|Mapped as /data inside homeopsd| Container
    Data <-->|Mounted directly by host path| Apps
```

### Topology C: Remote & Mobile Control via Mesh (`Tailscale` v1)
The `homeopsd` API binds safely to the node's tailnet interface (or localhost + Tailscale Serve). Flutter Mobile (iOS/Android) or a remote laptop connects over Tailscale with device-scoped tokens—**no router port-forwarding required**.

### Topology D: Multi-Node Control Plane
A single Flutter UI registers multiple `homeopsd` instances (e.g., `mini-pc` running Home Assistant + `gpu-box` running Ollama/Jellyfin) and lets the user target deployments per node.

---

## 3. Zero Vendor Lock-In Guarantee

Every deployed workload writes plain, human-readable `compose.yaml` and `.env` files to the user's Workload Data Root. If `homeopsd` is stopped or uninstalled, every running container stack continues working as standard Docker Compose infrastructure.
