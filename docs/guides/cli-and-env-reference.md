# CLI & Environment Variable Reference

HomeOps ships two binaries:
* **`homeopsd`** — Control-plane HTTP/WebSocket daemon & embedded Flutter Web UI server.
* **`homeops`** — Local diagnostics, onboarding, and remote REST CLI.

---

## `homeopsd` Daemon Flags & Address Binding

```bash
homeopsd [--addr 127.0.0.1:8080]
```

* `--addr` *(default `HOMEOPS_ADDR` or `127.0.0.1:8080`)*: Bind address for the control-plane API and embedded Web UI.
  * Use `127.0.0.1:8080` for local desktop use (recommended; HomeOps automatically exposes `<tailscale-ip>:8080` separately when Tailscale `exposeDaemon` is enabled).
  * Use `0.0.0.0:8080` when running inside Docker or when serving directly on your Wi-Fi / LAN interface.

---

## `homeops` CLI Commands

### Host & Initialization
* `homeops version` — Print version and host OS/architecture (`windows/amd64`, `linux/arm64`, etc.).
* `homeops preflight [--json]` — Run OS, container runtime socket (`Docker`/`Podman`), `HOMEOPS_HOST_DATA_DIR`, and Tailscale detection checks.
* `homeops init [--name <node>] [--data-dir <path>] [--passphrase <pass>]` — Initialize local node configuration and AES-256-GCM vault.
* `homeops status` — Print current node status and `ConfigDir` / `StateDir` / `DataRoot` paths.
* `homeops reset [--scope auth|state|all-data] [--yes]` — Reset admin credentials/vault, application state, or all data cleanly.

### Auth & Discovery
* `homeops login [--password <pass>]` — Authenticate with `homeopsd` and print a bearer JWT.
* `homeops providers` — List registered providers and categories.
* `homeops catalog` — List built-in catalog apps and architecture compatibility.
* `homeops provider-verify <category> <id>` — Run live `HealthCheck` on a provider.
* `homeops dns-zones` — List hosted zones from the active DNS provider.
* `homeops network-peers` — Print Tailscale node identity and peers.

### Application Management
* `homeops apps` — List deployed apps.
* `homeops deploy <catalog-id>` — Deploy a catalog app via `homeopsd`.
* `homeops import-compose --name <id> --file <docker-compose.yml>` — Import and deploy a custom Compose stack.
* `homeops start|stop|restart|update|rollback <id>` — Lifecycle operations on an app.
* `homeops remove <id> [--purge]` — Stop containers and remove an app (optionally deleting `<dataRoot>/apps/<id>`).

---

## Environment Variables

### Server & Container Paths (`homeopsd`)
| Variable | Purpose | Default |
| :--- | :--- | :--- |
| `HOMEOPS_ADDR` | HTTP listen address for `homeopsd` | `127.0.0.1:8080` |
| `HOMEOPS_PASSPHRASE` | Auto-unlock encrypted secret vault (`secrets.enc`) on daemon startup | *(unset; prompt on unlock)* |
| `HOMEOPS_IN_CONTAINER` | Set to `true` when `homeopsd` runs inside a Docker container | `false` |
| `HOMEOPS_DATA_DIR` | Override internal workload/data directory root | OS default (`/data` in container) |
| `HOMEOPS_HOST_DATA_DIR` | Host path mapped to `/data` (required for sibling-container volume mounts when `HOMEOPS_IN_CONTAINER=true`) | *(unset)* |
| `HOMEOPS_CONFIG_DIR` | Override config directory path (native mode) | OS config dir |
| `HOMEOPS_STATE_DIR` | Override state/SQLite/vault directory path (native mode) | OS state dir |
| `HOMEOPS_CORS_ORIGINS` | Comma-separated extra allowed CORS origins (`*` for wildcard) | Loopback origins allowed |

### CLI & UI Client
| Variable | Purpose | Default |
| :--- | :--- | :--- |
| `HOMEOPS_URL` | Target `homeopsd` API URL for `homeops` CLI commands | `http://127.0.0.1:8080` |
| `HOMEOPS_TOKEN` | Bearer JWT used by `homeops` CLI commands | *(unset)* |
| `HOMEOPS_API_URL` | Compile-time (`--dart-define=HOMEOPS_API_URL=...`) default API URL for the Flutter client | Same origin on Web, `http://127.0.0.1:8080` on Desktop/Mobile |
