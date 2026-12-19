# API Contract (`homeopsd` v1)

The `homeopsd` daemon exposes a versioned **REST API** (`/api/v1/...`) for commands/queries and **WebSockets** for real-time logs, deploy timelines, and host telemetry.

* **Serialization:** JSON (documented via OpenAPI 3.1 in `contracts/openapi.yaml`)
* **Authentication:** `Authorization: Bearer <token>` (or WebSocket subprotocol / query handshake for browser clients)
* **Transport Security:** `localhost` on single-PC installs; HTTPS / Tailscale encrypted channel for remote & mobile clients

---

## 1. Authentication & Device Pairing

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `POST` | `/api/v1/auth/login` | Admin login → returns session JWT |
| `POST` | `/api/v1/auth/pairing-tokens` | Generates short-lived QR payload (`ttl`, `scope`) for mobile/node pairing |
| `POST` | `/api/v1/auth/pair` | Exchanges one-time pairing token + device metadata for a persistent device-scoped token |
| `GET` | `/api/v1/auth/devices` | Lists paired mobile devices & remote controllers |
| `DELETE` | `/api/v1/auth/devices/{id}` | Revokes a lost/old device token |

---

## 2. Node, Preflight & Platform Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/api/v1/nodes/preflight` | Reports OS, Arch, container socket status, mesh provider status, and storage readiness |
| `POST` | `/api/v1/nodes/init` | Initializes node name, Workload Data Root, and encrypted `SecretStore` |
| `GET` | `/api/v1/nodes/status` | Live host info (OS, CPU/RAM/disk/temp, active providers, health summary) |

---

## 3. Extensible Providers Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/api/v1/providers` | Lists all registered providers by category, including `ConfigSchema` JSON Schema & health |
| `PUT` | `/api/v1/providers/{category}/{id}` | Configures/updates a provider (writes secrets into `SecretStore`) |
| `POST` | `/api/v1/providers/{category}/{id}/verify` | Runs `HealthCheck()` / credential verification |
| `GET` | `/api/v1/dns/zones` | Lists DNS zones from configured `DNSProvider` (Cloudflare / Route53) |
| `GET` | `/api/v1/network/peers` | Lists tailnet/mesh peers from active `RemoteAccessProvider` |

---

## 4. Catalog & App Lifecycle Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/api/v1/catalog/apps` | Lists catalog apps with arch compatibility flags |
| `POST` | `/api/v1/catalog/import-compose` | Parses a custom `docker-compose.yml` into a deployable app draft |
| `POST` | `/api/v1/apps` | Deploys a new app (triggers async deployment pipeline; returns `jobId`) |
| `GET` | `/api/v1/apps` | Lists installed apps, statuses, URLs, and resource summaries |
| `GET` | `/api/v1/apps/{id}` | Full app detail (containers, routes, volumes, effective config) |
| `PATCH` | `/api/v1/apps/{id}` | Updates env, subdomain, or `accessMode` and reconciles routes/DNS |
| `POST` | `/api/v1/apps/{id}/actions` | Executes `start`, `stop`, `restart`, `update`, or `rollback` |
| `DELETE` | `/api/v1/apps/{id}` | Stops stack and optionally deletes routes/DNS/data (`purgeData` flag) |

---

## 5. Backups, Widgets & AI Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` / `POST` | `/api/v1/backups/targets` | Manage backup destinations (`local`, `s3`, `b2`, `sftp`) |
| `POST` | `/api/v1/backups/apps/{id}/snapshot` | Trigger immediate snapshot; `GET .../snapshots` lists restore points |
| `POST` | `/api/v1/backups/restore` | Restores app config & volumes from a snapshot |
| `GET` | `/api/v1/widgets/data` | Returns normalized data payloads for registered dashboard widgets |
| `POST` | `/api/v1/ai/chat` | Runs `AIProvider` read-only inspection diagnostics and returns proposed actions |
| `POST` | `/api/v1/ai/execute` | Executes a user-confirmed `AIProposedAction` (`confirmed: true` required) |
| `GET` / `POST` / `DELETE` | `/api/v1/catalog/sources` | Manages external community/private Git app catalog sources (+ `POST .../sync`) |
| `GET` / `POST` / `DELETE` | `/api/v1/plugins` | Registers Tier 3 out-of-process JSON-RPC plugins and HMAC-signed EventBus webhooks (+ `POST .../ping`) |
| `GET` / `DELETE` | `/api/v1/system/logs` | Queries or clears persisted **System** and **Audit** log entries (`kind`, `level`, `appId`, `limit`) |

---

## 6. WebSocket Streaming Protocol

* **`WS /api/v1/events`** — Multiplexed event feed:
  ```json
  {
    "type": "deploy.progress",
    "appId": "vaultwarden",
    "step": "networking",
    "status": "in_progress",
    "message": "Configuring Caddy route and DNS record",
    "timestamp": "2026-12-02T09:45:00Z"
  }
  ```
  Other event types: `host.metrics`, `app.health_changed`, `backup.completed`, `alert.triggered`.
* **`WS /api/v1/apps/{id}/logs/stream?service=web&tail=200`** — Streams live stdout/stderr lines from `RuntimeProvider.StreamLogs()`.
