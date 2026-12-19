# System Pipelines

This document specifies how Layer 3 (**Core Orchestration Engine**) coordinates Layer 4 providers during deployments, route changes, updates, and container-mode execution.

---

## 1. App Deployment & Reconciliation Pipeline

Deployments are modeled as an **idempotent state machine** (`pending` → `preparing` → `pulling` → `starting` → `networking` → `verifying` → `running` | `failed`). Every transition emits an event onto the `EventBus` for live UI progress.

```mermaid
flowchart TD
    Start["Deploy Request (AppManifest + UserValues)"] --> Validate["1. Validate Schema & Host Arch"]
    Validate --> Secrets["2. Resolve/Generate Secrets via SecretStore"]
    Secrets --> Render["3. Render compose.yaml + .env (with Host Path Mapping)"]
    Render --> Pull["4. RuntimeProvider.Pull()"]
    Pull --> Up["5. RuntimeProvider.Up()"]
    Up --> Health{"6. Health Check Passed?"}
    Health -- No --> Rollback["Log Error / Mark Degraded (Keep Logs Accessible)"]
    Health -- Yes --> Access["7. Reconcile Access Mode (Ingress + Cert + DNS)"]
    Access --> Notify["8. Persist State (SQLite) & Emit Running Event"]
```

### Key Guarantees
* **Crash recovery:** Desired state is saved in SQLite before execution; if `homeopsd` restarts mid-deploy, it resumes or reconciles cleanly.
* **No partial secret leaks:** Generated passwords/keys are written to `.env` with `0600` permissions (on POSIX) and never logged to console/WebSocket streams.

---

## 2. Access Mode Resolution Matrix

When an app specifies an **Access Mode**, the **Route/DNS Reconciler** configures `RemoteAccessProvider`, `IngressProvider`, `CertProvider`, and `DNSProvider` consistently:

| Access Mode | Target IP / Endpoint | Ingress Route | TLS Certificate | DNS Action |
| :--- | :--- | :--- | :--- | :--- |
| **`lan_only`** | Host LAN IP | Bind to LAN interface (`*.home.domain`) or local port | `acme-dns01` (if domain exists) or `local-ca` / HTTP | `adguard-local` split DNS or `A` record pointing to private LAN IP |
| **`tailscale_private`** | Node Tailscale IP (`100.x.y.z`) | Bind to Tailscale IP / Tailscale Serve | `acme-dns01` or `tailscale-cert` | Upsert `A` record in Cloudflare/Route53 pointing to `100.x.y.z` (no public exposure!) |
| **`public`** | Tunnel / Edge / Public IP | Public Ingress (`cloudflared` tunnel or hardened reverse proxy + optional `AuthProvider` SSO) | `acme-dns01` or edge-managed TLS | Upsert public `CNAME`/`A` record |
| **`no_domain`** *(zero-config)* | Host LAN IP / Tailnet IP | Direct port or `<host>.local:<port>` | None / optional self-signed | None required |

> **Why `tailscale_private` + DNS-01 is powerful:** Even with zero open router ports, `https://vault.home.example.com` resolves to your private `100.x.y.z` Tailscale IP with a real Let's Encrypt certificate—no browser cert warnings.

---

## 3. Safe Image Update & Rollback Pipeline

1. **Snapshot Pre-Update State:** Record current image digest(s) and `compose.yaml` revision in SQLite.
2. **Pull New Image:** `RuntimeProvider.Pull(appID)`.
3. **Recreate Stack:** `RuntimeProvider.Up(appID)` with new image.
4. **Health Verification Window (e.g., 60s):** Poll container healthcheck / HTTP readiness probe.
5. **Auto-Rollback on Failure:** If unhealthy after timeout, restore previous image tag/digest, re-run `Up()`, and dispatch `NotifierProvider.Send(critical, "Update rolled back")` so the user isn't left with a broken service.

---

## 4. Container-Mode Path Translation (`Docker Compose` Host)

When `homeopsd` itself runs inside a Docker container (`HOMEOPS_IN_CONTAINER=true`):

1. User/Catalog specifies logical data path: `apps/immich/data`.
2. `homeopsd` writes config files inside its own mounted path: `/data/apps/immich/compose.yaml`.
3. Before writing volume mounts into `compose.yaml`, `OSPlatform.TranslateHostPath()` maps:
   * Internal prefix: `/data` (`HOMEOPS_DATA_DIR`)
   * Host prefix: `/srv/homeops` (`HOMEOPS_HOST_DATA_DIR`)
   * Resulting volume in `compose.yaml`: `/srv/homeops/apps/immich/data:/usr/src/app/upload`
4. The host Docker daemon mounts `/srv/homeops/apps/immich/data` cleanly into the sibling `immich` container.
