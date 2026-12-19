# Theming & Widgets

Both the visual appearance and the dashboard layout of `homeops` are user-customizable without editing application code.

---

## 1. Tokenized Theme Engine

All UI components consume semantic **Design Tokens** rather than hardcoded colors or spacing. Themes can be switched live and exported/imported as JSON files.

### Theme Pack Structure (`theme.json`)
```json
{
  "id": "midnight-slate",
  "name": "Midnight Slate",
  "mode": "dark",
  "tokens": {
    "bgCanvas": "#0B0F17",
    "bgSurface": "#131926",
    "bgElevated": "#1C2436",
    "textPrimary": "#F1F5F9",
    "textMuted": "#94A3B8",
    "accentPrimary": "#38BDF8",
    "statusHealthy": "#22C55E",
    "statusWarning": "#F59E0B",
    "statusError": "#EF4444",
    "borderSubtle": "#263147",
    "radiusCard": 14,
    "radiusControl": 10,
    "density": "comfortable"
  },
  "typography": {
    "uiFont": "Inter",
    "monoFont": "JetBrains Mono"
  }
}
```

### Capabilities
* **Built-in Presets:** Light, Dark, High-Contrast, and Compact Ops mode.
* **Per-User Customization:** Accent color, surface blur/elevation, corner radius, font family, and layout density (`compact` / `comfortable`).
* **Wallpaper / Glass Support:** Optional subtle background image or gradient with configurable card opacity on Desktop.

---

## 2. Customizable Dashboard Grid

The Home Dashboard uses a responsive **Grid Layout**:
* **Desktop:** 12-column drag-and-drop / resizable widget grid (`1×1`, `2×1`, `2×2`, `4×1` spans).
* **Mobile:** Stacked single/two-column responsive cards ordered by priority.
* Layout preferences persist per client (or optionally sync via `homeopsd` user profile).

---

## 3. Declarative Widget System (`WidgetSpec`)

Widgets are powered by a **Widget Registry** in Flutter and a generic telemetry/polling feed in `homeopsd`. Developers and app authors can define new widgets declaratively in YAML/JSON without compiling Dart or Go.

### Supported Built-in Widget Types
1. **`stat_card`:** Single KPI + delta/status badge (e.g., CPU %, Pi Temp, Blocked DNS Queries).
2. **`gauge_row`:** Multiple utilization bars (RAM, Disk partitions, Swap).
3. **`sparkline_chart`:** Time-series chart (Network throughput, CPU history).
4. **`service_list`:** Quick-status list of pinned apps with Start/Restart shortcuts.
5. **`peer_list`:** Tailscale / RemoteAccess peers and online status.
6. **`action_bar`:** Quick actions (Run Backup, Sync DNS, Check Updates).

### Example Declarative App Widget (`widget.yaml`)
```yaml
id: adguard-summary
title: AdGuard Home
type: stat_card
refresh_interval: 15s
source:
  kind: http_json          # http_json | prometheus | system_metric | app_runtime
  url: "http://{{app.host}}:{{app.port}}/control/stats"
  auth_secret_ref: adguard_creds
fields:
  - label: Queries Today
    json_path: "$.num_dns_queries"
    format: number
  - label: Blocked
    json_path: "$.num_blocked_filtering"
    format: number
  - label: Block Rate
    json_path: "$.blocked_processing_ratio"
    format: percent
```

Because `homeopsd` performs the polling server-side (using internal Docker network URLs + encrypted credentials) and forwards normalized JSON to the UI, **widgets work identically on Mobile over Tailscale without exposing internal app APIs**.
