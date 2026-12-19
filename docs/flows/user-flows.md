# User Flows

These flows describe how end users interact with `homeops` across **Desktop (Windows / macOS / Linux)**, **Web Browser Fallback**, and **Mobile (iOS / Android)**.

---

## Flow 1: First-Time Setup & Host Onboarding
**Goal:** Turn any PC, Raspberry Pi, or NAS into a working homelab node with minimal technical effort.

1. **Install & Launch:**
   * *Desktop/PC:* User installs `homeops` (native installer or starts `homeopsd`) and opens the **Flutter Desktop App** (connects to `localhost`).
   * *Headless/NAS:* User runs `docker compose up -d` and opens `http://<server-ip>:8080` in any browser.
2. **Automated Preflight Checks:**
   * Backend detects OS (`linux`/`darwin`/`windows`), CPU arch (`amd64`/`arm64`), container runtime socket (Docker/Podman), and installed mesh provider (Tailscale).
   * Missing dependencies show clear, OS-specific guided instructions (e.g., "Start Docker Desktop" or "Install Tailscale").
3. **Node Initialization:**
   * User sets a **Node Name** (e.g., `desk-lab`), chooses the **Workload Data Root** (e.g., an external SSD or `/srv/homeops`), and creates an **Admin Password** (initializes `SecretStore`).
4. **Ready State:** User lands on the **Node Dashboard**. Networking/domain setup is optional—LAN-only deployment works immediately.

---

## Flow 2: Provider Setup (Networking & Domain)
**Goal:** Configure extensible providers once so apps automate remote access, reverse proxy routing, and HTTPS.

### 2A. Remote Access (`NetworkProvider` — Tailscale v1)
1. Navigate to **Settings → Providers → Remote Access**.
2. Select **Tailscale** (future providers like `Headscale` or `WireGuard` appear in the same list).
3. Click **Connect**: `homeopsd` queries Tailscale status; if unauthenticated, displays the login URL / QR code.
4. Enable **"Expose homeops API over Tailscale"** to allow mobile and multi-node connections with zero open router ports.

### 2B. Domain & DNS (`DNSProvider` — Cloudflare / Route53)
1. Navigate to **Settings → Providers → Domains → Add Provider**.
2. Select **Cloudflare** or **AWS Route53**; UI dynamically renders the form from the provider's JSON Schema.
3. Enter API credentials (stored encrypted in `SecretStore`) and click **Verify**.
4. Select the base domain/zone (e.g., `home.example.com`) and TLS strategy (**Wildcard DNS-01** recommended).

> See the step-by-step **[Tailscale Private Access, Custom Domains & Selective Public Apps Guide](../guides/tailscale-and-domain-access.md)** for phone setup, ACME DNS-01 + Caddy configuration, and exposing individual apps publicly while keeping HomeOps tailnet-only.

---

## Flow 3: Deploying an App from the Catalog
**Goal:** Go from picking an app to opening a healthy HTTPS service in one flow.

1. User opens **App Catalog** and chooses an app (e.g., `Vaultwarden`, `Immich`, or `Jellyfin`), or clicks **Import Compose YAML**.
2. User completes a simple 3-field **Deploy Form** (with an optional *Advanced* drawer):
   * **Subdomain:** `vault` → previews `https://vault.home.example.com` (or local `.local` / port URL if no domain is configured).
   * **Access Mode:**
     * `LAN Only` — reachable on home network only
     * `Private (Tailscale)` — reachable on tailnet devices only
     * `Public` — reachable externally (via edge tunnel / public DNS + optional Auth guard)
   * **Storage Path:** defaults to `<workload-data-root>/apps/<app-id>/data`.
3. User clicks **Deploy**.
4. UI displays a live step-by-step progress timeline streamed over WebSocket:
   `Preparing directories` → `Pulling images` → `Starting containers` → `Configuring Ingress & TLS` → `Updating DNS` → `Healthy`.
5. Card transitions to **Running** with an **Open App** button.

---

## Flow 4: Day-to-Day Operations & Troubleshooting
**Goal:** Monitor, debug, update, and reconfigure apps without SSH.

1. User checks **Dashboard** for CPU/RAM/disk/temperature, active providers, and stack health badges.
2. Clicks a service to open **Service Detail**:
   * **Live Logs:** Real-time container log stream with search and container selector.
   * **Actions:** `Restart`, `Stop`, `Update Image` (with automatic rollback on failed health check), or `Backup Now`.
   * **Config Editor:** Change subdomain, switch `Access Mode` (`LAN` ↔ `Tailscale` ↔ `Public`), or update environment variables → triggers automatic reconciliation.
   * **AI Assistant (Optional):** User clicks *"Diagnose Error"* → `AIProvider` inspects recent logs and config to explain failures and suggest fixes (never executes changes without confirmation).

---

## Flow 5: Mobile Pairing & Remote Management (iOS / Android)
**Goal:** Manage the homelab securely from a phone anywhere.

```mermaid
sequenceDiagram
    participant Desktop as Flutter Desktop (PC)
    participant Daemon as homeopsd (Node)
    participant Phone as Flutter Mobile (over Tailscale)

    Desktop->>Daemon: POST /api/v1/auth/pairing-tokens
    Daemon-->>Desktop: Short-lived QR payload (tailnet URL + bootstrap token)
    Desktop->>Phone: User scans QR code
    Phone->>Daemon: POST /api/v1/auth/pair (over Tailscale)
    Daemon-->>Phone: Persistent device-scoped token
    Phone->>Daemon: GET /api/v1/nodes/status & WS /api/v1/events
```

1. On Desktop, user opens **Devices → Pair Mobile** to display a 2-minute QR code.
2. On Mobile (connected to Tailscale), user scans the QR code in the `homeops` Flutter app.
3. Phone stores the node URL and device-scoped token in iOS Keychain / Android Keystore.
4. User can now check health, receive `ntfy`/`Discord` alerts, tail logs, restart stacks, or pause public routes from anywhere.

---

## Flow 6: Multi-Node Expansion
**Goal:** Manage multiple machines (e.g., an always-on Raspberry Pi/Mini PC + a GPU desktop for AI/Media) from one UI.

1. Install `homeopsd` on the second machine and join the same Tailscale network.
2. In the primary Flutter app, go to **Nodes → Add Node** and pair using its Tailscale hostname + pairing token.
3. Switch nodes from the top **Node Selector** or view a unified **All Apps** overview.
4. During **Flow 3 (Deploy)**, pick the target **Node** (e.g., deploy `Home Assistant` to `rpi-node`, `Ollama` to `gpu-box`).

---

## Flow 7: Backup & Disaster Recovery
**Goal:** Protect personal data and recover fast on hardware replacement.

1. **Setup:** In **Backups → Add Target**, user configures `Local Drive`, `NAS (SMB/SFTP)`, or `S3/B2` (`BackupProvider`: `restic` v1) and sets per-app schedules.
2. **Pre-Backup Hooks:** Apps with databases (e.g., Postgres/SQLite) run consistent export hooks before snapshotting.
3. **Restore:** On a fresh machine, user connects `homeopsd` to the backup target + enters vault passphrase → restores app config, `.env`, and volume data → `homeopsd` recreates stacks and re-syncs proxy/DNS routes.
