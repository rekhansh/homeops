# Screens & Navigation

The Flutter UI adapts between a **Sidebar + Multi-Pane Workspace** on Desktop (Windows/macOS/Linux) and a **Bottom Navigation + Sheet Flow** on Mobile (iOS/Android).

---

## 1. Navigation Architecture

| Section | Desktop Nav | Mobile Nav | Primary Purpose |
| :--- | :--- | :--- | :--- |
| **Dashboard** | Top-level sidebar | Tab 1 (`Home`) | Node health, customizable widgets, quick status |
| **Apps** | Top-level sidebar | Tab 2 (`Apps`) | Running stacks, logs, config, updates |
| **Catalog** | Top-level sidebar | Tab 3 (`Catalog`) | Browse/search templates, Compose import, deploy wizard |
| **Network & Domains** | Top-level sidebar | Inside `More` / Settings | Tailscale peers, Ingress routes, TLS certs, Cloudflare/Route53 DNS |
| **Backups** | Top-level sidebar | Inside `More` / Alerts | Backup targets, schedules, snapshot restore |
| **Nodes & Devices** | Header Node Switcher + Sidebar | Header Switcher | Switch nodes, add remote nodes, pair mobile QR |
| **Settings & Themes** | Bottom sidebar | Tab 4 (`Settings`) | Provider registry, Secret vault lock, Theme editor |
| **AI Assistant** | Collapsible right drawer | Floating modal sheet | Diagnostics, log explanation, natural-language queries |

---

## 2. Core Screen Specifications

### A. Onboarding Wizard (First Launch)
* Step 1: **Connection / Preflight** — Auto-detects `localhost` daemon (or lets user enter remote node URL / scan QR). Displays OS, Arch, Docker, and Tailscale readiness badges.
* Step 2: **Storage & Security** — Node name, Workload Data Root picker, Admin password / Vault initialization.
* Step 3: **Optional Providers** — Quick-link to connect Tailscale or Cloudflare/Route53 (skippable for immediate LAN-only use).

### B. Node Dashboard
* **Header Bar:** Active Node Switcher (`desk-lab • linux/amd64 • Healthy`), global search (`Cmd/Ctrl+K`), AI Drawer toggle, Notification bell.
* **Widget Grid:** Customizable cards (CPU/RAM/Disk/Temp, Tailscale status, Pinned Apps, Custom App Widgets).

### C. App Catalog & Deploy Sheet
* Filter by category (`Media`, `Productivity`, `Home Automation`, `Networking`, `AI`, `Monitoring`) and host architecture compatibility badge (`ARM64 Ready` / `AMD64 Only`).
* **Deploy Modal (Clean 3-Field Default):**
  1. Subdomain / Hostname + live URL preview
  2. Access Mode selector (`LAN Only` / `Private Tailscale` / `Public`)
  3. Data path selector
  * Collapsible **Advanced** section for ports, env vars, GPU passthrough, and raw generated `compose.yaml` preview.

### D. Service Detail View
* **Overview Tab:** Status badge, container list, resource usage sparklines, open HTTPS URL button.
* **Logs Tab:** Real-time WebSocket terminal log viewer (container dropdown, text filter, pause/resume, download log).
* **Configuration Tab:** Edit env vars, access mode, subdomain, or raw Compose override → previews diff before applying.
* **Backups Tab:** App-specific snapshots and 1-click restore.

### E. Providers & Infrastructure View
* Grouped by category (`Remote Access`, `DNS`, `Ingress`, `Certs`, `Backup`, `Notifiers`, `AI`).
* Each configured provider shows live `HealthCheck` status, capabilities tags, and an **Edit** button rendering its schema-driven form.

### F. Mobile-Specific Ergonomics
* **Quick-Action Cards:** One-tap `Restart`, `Stop`, or `View Logs` directly from the Apps list.
* **QR Scanner:** Built-in camera pairing for Flow 5 (Mobile Onboarding) and Flow 6 (Adding Nodes).
* **Low-Bandwidth Mode:** Throttles live metric polling intervals when on cellular connections.
