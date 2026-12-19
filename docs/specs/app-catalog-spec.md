# App Catalog Specification

Every 1-click app in `homeops` is defined by a declarative **App Manifest** (`manifest.yaml`) paired with a standard `compose.template.yaml` (or generated Compose definition). Users can also import any standard `docker-compose.yml` directly.

---

## 1. Directory Structure of a Catalog App

```text
catalog/apps/vaultwarden/
├── manifest.yaml            # Metadata, arch support, config schema, health & backup hooks
├── compose.template.yaml    # Standard Docker Compose template with {{var}} placeholders
├── icon.svg                 # App icon
└── widgets/                 # Optional declarative WidgetSpec files
    └── summary.yaml
```

---

## 2. `manifest.yaml` Schema

```yaml
apiVersion: homeops/v1
id: vaultwarden
name: Vaultwarden
version: "1.32.0"
tagline: Lightweight Bitwarden-compatible password manager
category: security           # security | media | home_automation | networking | ai | productivity | monitoring
architectures:
  - linux/amd64
  - linux/arm64
  - linux/armv7

requirements:
  min_ram_mb: 128
  gpu: optional              # none | optional | required (nvidia | intel_quicksync | amd)

networking:
  default_port: 80
  default_subdomain: vault
  supportsPathRouting: true  # false for root-only apps (shown as "Subdomain Only" in Catalog & disabled in Route UI)
  supports_access_modes: [lan_only, tailscale_private, public]
  recommends_tls: true

healthcheck:
  type: http
  path: /alive
  interval_sec: 15
  timeout_sec: 5

storage:
  volumes:
    - id: data
      label: Vault Data
      container_path: /data
      default_subpath: data
      backup_critical: true

backup_hooks:
  pre_snapshot:
    - service: vaultwarden
      command: ["sqlite3", "/data/db.sqlite3", ".backup '/data/db.sqlite3.bak'"]

config_schema:
  - key: SIGNUPS_ALLOWED
    label: Allow New Registrations
    type: boolean
    default: false
    advanced: false
  - key: ADMIN_TOKEN
    label: Admin Panel Token
    type: secret
    auto_generate: random_hex_32
    advanced: true
```

---

## 3. Multi-OS & Architecture Behavior

1. **Architecture Filtering:** Before rendering an app as 1-click installable, `homeopsd` compares `manifest.architectures` against `OSPlatform.Arch()`. Incompatible apps are clearly flagged (e.g., *"Requires amd64; this Raspberry Pi is arm64"*).
2. **GPU Presets:** Apps declaring `gpu: optional|required` (e.g., `Jellyfin`, `Ollama`) inspect host GPU capabilities and inject standard device mappings only when supported.
3. **Host Path Portability:** Storage definitions use logical subpaths (`data/`), resolved cleanly through `OSPlatform` for Linux, macOS, Windows, and Container-Mode (`HOMEOPS_HOST_DATA_DIR`).

---

## 4. Custom `docker-compose.yml` Import

For apps not in any catalog, `CatalogSource` (`compose-importer`) accepts any raw `docker-compose.yml`:
1. Parses services, exposed ports, volumes, and `${VAR}` placeholders.
2. Prompts the user to pick **Primary Service + Port** for Ingress/Domain routing and maps relative volume paths into `<workload-data-root>/apps/<name>/`.
3. Saves the imported app under full `homeops` lifecycle, backup, and log management without rewriting the user's stack logic.
