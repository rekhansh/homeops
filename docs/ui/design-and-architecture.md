# UI Design & Architecture

The `homeops` UI is a **single strictly decoupled client** built in **Flutter** (targeting Windows, macOS, Linux, iOS, Android, and Web—embedded directly inside `homeopsd` via `flutter build web`).

---

## 1. Architectural Separation Rules

1. **Zero orchestration logic in the UI:** Flutter never generates `compose.yaml`, parses Docker sockets, or calls Cloudflare/Tailscale APIs directly. Everything flows through the versioned `homeopsd` API.
2. **Multi-node client model:** The UI stores a list of **Node Profiles** (`{id, name, baseUrl, authToken, isLocal}`). Switching nodes simply swaps the active API client target.
3. **Server-Driven Provider Forms:** Instead of hardcoding settings screens for every DNS/Backup/Notifier/AI provider, the UI fetches `ConfigSchema` (JSON Schema) from `/api/v1/providers` and renders validated inputs (text, password/secret, select, toggle, array) automatically.
4. **Swappable Look & Feel:** Visual design tokens, layout density, and dashboard widgets are isolated from API/state layers so the entire UI theme can be customized or replaced without touching data logic.

---

## 2. Flutter Client Internal Layers

```text
ui/lib/
├── core/
│   ├── api/            # Typed REST + WebSocket client (generated/aligned with OpenAPI)
│   ├── auth/           # Secure token storage (Keychain / Keystore / libsecret / CredMan)
│   └── nodes/          # Multi-node registry & connection health monitor
├── theme/              # Design tokens, ThemeEngine, JSON theme loader
├── widgets_engine/     # Dashboard grid + WidgetRegistry + declarative WidgetSpec renderer
├── schema_forms/       # Dynamic JSON-Schema → Flutter form builder (for providers & apps)
└── features/           # Feature modules (onboarding, dashboard, catalog, apps, network, backups, ai)
```

---

## 3. Real-Time Updates & Offline Resilience

* **WebSocket Event Stream (`/api/v1/events`):**
  * Streams host CPU/RAM/temp ticks, app deployment step progress, container state changes, and alert notifications.
  * Automatically reconnects with exponential backoff when mobile switches between Wi-Fi, LTE, and Tailscale.
* **Live Log Viewer:** Opens a dedicated WebSocket stream (`/api/v1/apps/{id}/logs/stream`) with ring-buffer windowing so long logs never freeze desktop or mobile memory.
* **Graceful Node Offline State:** When a remote node is unreachable (e.g., Tailscale disconnected on mobile), UI surfaces cached last-known state clearly marked as `Offline` alongside a one-tap retry.

---

## 4. Embedded Browser UI (Single Flutter Codebase)

To avoid maintaining a second UI, `homeopsd` embeds the compiled **Flutter Web** bundle (`flutter build web`) and serves it directly at `/` on `:8080`. When running in a browser, `NodeManager` automatically targets the serving origin (`Uri.base.origin`), giving NAS, Raspberry Pi, and Docker Compose users the exact same Flutter UI without installing a separate client.
