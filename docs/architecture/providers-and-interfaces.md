# Providers & Interfaces

Every infrastructure integration in `homeops` is defined as a Go interface (**Service Provider Interface / SPI**) registered into a central **Provider Registry**. Each provider also declares a **JSON Schema** describing its configuration fields so the UI can render validated settings forms automatically.

---

## 1. Provider Registry & Descriptor Contract

Every provider implements a shared metadata contract alongside its domain methods:

```go
type ProviderMeta struct {
    ID          string            // e.g. "tailscale", "cloudflare", "restic"
    Category    ProviderCategory  // "runtime" | "remote_access" | "ingress" | "cert" | "dns" | "catalog" | "backup" | "notifier" | "auth" | "secret_store" | "ai"
    DisplayName string
    Version     string
    Description string
    Capabilities []string         // e.g. ["dns01", "wildcard_tls", "mesh_ip"]
    ConfigSchema json.RawMessage  // JSON Schema for dynamic Flutter form generation
}

type Provider interface {
    Meta() ProviderMeta
    Configure(ctx context.Context, cfg map[string]any, secrets SecretReader) error
    HealthCheck(ctx context.Context) (HealthStatus, error)
}
```

---

## 2. Core Provider Interfaces

### A. `RuntimeProvider` (Container / Workload Engine)
* **Implementations:** `docker-compose` (v1), `podman-compose`, `k3s` (future).
* **Responsibilities:**
  * `Up(ctx, stackSpec)` / `Down(ctx, appID)` / `Restart(ctx, appID)`
  * `Pull(ctx, appID)` / `Update(ctx, appID)`
  * `Status(ctx, appID)` (container states, health, ports, uptime)
  * `Stats(ctx, appID)` (CPU, RAM, network/disk I/O)
  * `StreamLogs(ctx, appID, opts)` (returns live channel for WebSocket streaming)
  * `Exec(ctx, appID, service, cmd)` (optional maintenance hooks, e.g., DB dump before backup)

### B. `RemoteAccessProvider` (Mesh VPN & Private Overlay)
* **Implementations:** `tailscale` (v1), `headscale`, `wireguard`, `netbird`.
* **Responsibilities:**
  * `Connect(ctx)` / `Disconnect(ctx)` / `AuthURL(ctx)`
  * `NodeIdentity(ctx)` (returns node tailnet IP, MagicDNS hostname, online status)
  * `ListPeers(ctx)` (discovers other devices / `homeopsd` nodes on the overlay)
  * `ExposeService(ctx, serviceName, localPort, mode)` (e.g. tailnet-only bind or Tailscale Serve)

### C. `IngressProvider` (Reverse Proxy & Routing)
* **Implementations:** `caddy` (v1), `traefik`, `nginx`, `cloudflared` (tunnel).
* **Responsibilities:**
  * `ApplyRoute(ctx, routeSpec)` (maps hostname + path + access policy → upstream `host:port`)
  * `RemoveRoute(ctx, routeID)`
  * `ListRoutes(ctx)`
  * `Reload(ctx)` (zero-downtime proxy config reload)

### D. `CertProvider` (TLS Certificate Lifecycle)
* **Implementations:** `acme-dns01` (Lego / Caddy ACME), `local-ca` (internal root CA for offline/LAN-only), `tailscale-cert`.
* **Responsibilities:**
  * `EnsureCert(ctx, domains []string, challenge DNSChallengeSolver)`
  * `CertStatus(ctx, domain)` (expiry, issuer, renewal state)
  * `ExportTrustRoot(ctx)` (for installing local CA cert on user devices when using `local-ca`)

### E. `DNSProvider` (Public & Split-Horizon DNS)
* **Implementations:** `cloudflare` (v1), `route53` (v1), `porkbun`, `adguard-local` (LAN split-DNS).
* **Responsibilities:**
  * `ListZones(ctx)`
  * `UpsertRecord(ctx, zone, record)` (`A`, `AAAA`, `CNAME`, `TXT`)
  * `DeleteRecord(ctx, zone, recordID)`
  * `PresentTXT` / `CleanTXT` (hooked into `CertProvider` for DNS-01 ACME challenges)

### F. `CatalogSource` (App Discovery & Templates)
* **Implementations:** `builtin-catalog` (v1), `git-catalog` (v1), `local-dir`, `compose-importer` (BYO `docker-compose.yml`).
* **Responsibilities:**
  * `Sync(ctx)` (fetch/update manifests)
  * `ListApps(ctx, filter)` (category, arch compatibility)
  * `GetApp(ctx, appID, version)` (returns parsed manifest + default config schema)

### G. `BackupProvider` (Engine + Storage Target Split)
* **Engine Implementations:** `restic` (v1), `borg`, `kopia`.
* **Storage Targets:** `local-disk`, `s3` (AWS / MinIO / R2), `b2`, `sftp`, `smb`.
* **Responsibilities:**
  * `InitRepo(ctx, targetCfg)`
  * `Snapshot(ctx, appID, paths, preHooks)`
  * `ListSnapshots(ctx, appID)`
  * `Restore(ctx, snapshotID, destPath)`

### H. `NotifierProvider` (Alerts & Events)
* **Implementations:** `ntfy` (v1), `discord` (v1), `slack`, `telegram`, `webhook`, `smtp`.
* **Responsibilities:**
  * `Send(ctx, notification)` (severity: `info` | `warning` | `critical`, title, body, action URL)

### I. `AuthProvider` (Identity & Access Control)
* **Implementations:** `local-token` (v1: admin password + QR device-scoped tokens), `oidc` (Authentik / Authelia / Keycloak), `passkey`.
* **Responsibilities:**
  * `Authenticate(ctx, credentials)` → session/JWT
  * `CreatePairingToken(ctx, scope, ttl)` → mobile/node onboarding
  * `ExchangePairingToken(ctx, token, deviceMeta)` → persistent scoped token
  * `VerifyRequest(ctx, token)` → `Principal`

### J. `SecretStore` (Encrypted Credential Vault)
* **Implementations:** `encrypted-file` (v1: Age / AES-256-GCM vault—portable across all OSes and Docker), `os-keychain` (macOS Keychain / Windows Credential Manager / Linux Secret Service), `sops`.
* **Responsibilities:**
  * `Unlock(ctx, passphraseOrKey)`
  * `Set(ctx, key, plaintext)` / `Get(ctx, key)` / `Delete(ctx, key)` / `ListKeys(ctx)`

### K. `AIProvider` (Optional Diagnostics & Chat Assistant)
* **Implementations:** `ollama` (local), `openai-compatible`, `gemini`, `anthropic`.
* **Safety Rule:** AI executes via **read-only inspection tools** by default (check logs, inspect health, explain errors); any mutating action (restart, edit config) requires explicit user confirmation in the UI.
* **Responsibilities:**
  * `ChatStream(ctx, messages, toolDefs)` → streamed response + tool-call proposals.

---

## 3. What About Widgets & Themes?

**Widgets** and **Themes** are **presentation/telemetry extensions**, not infrastructure SPIs:
* **Backend Telemetry Feed:** Core exposes `/api/v1/widgets/data` (system stats, container stats, plus declarative HTTP/Prometheus poller results).
* **Frontend Registry:** Flutter maintains a `WidgetRegistry` and `ThemeEngine` that render cards dynamically from JSON/YAML specs (see [Theming & Widgets](../ui/theming-and-widgets.md)).
