# Developer Extensibility Guide

`homeops` is designed so developers and the open-source community can extend **both infrastructure integrations and user-facing features** cleanly. Extensions are organized into **three tiers**.

---

## Tier 1: Go Provider Plugins (Core Infrastructure)

Use Tier 1 to add a new `DNSProvider` (e.g., Porkbun), `RemoteAccessProvider` (e.g., WireGuard/Netbird), `RuntimeProvider` (e.g., Podman), `BackupProvider`, `NotifierProvider`, or `AIProvider`.

### Step-by-Step Pattern
1. **Create a package** under `backend/internal/providers/<category>/<provider_id>/`.
2. **Implement the category Go interface** (see [Providers & Interfaces](../architecture/providers-and-interfaces.md)).
3. **Define a JSON Schema** for `Meta().ConfigSchema`:
   ```json
   {
     "type": "object",
     "required": ["api_token"],
     "properties": {
       "api_token": {
         "type": "string",
         "title": "API Token",
         "format": "secret"
       },
       "proxied": {
         "type": "boolean",
         "title": "Enable Proxy (Orange Cloud)",
         "default": false
       }
     }
   }
   ```
   *Because Flutter builds forms from this schema automatically, you do **not** need to write Dart UI code for your provider.*
4. **Register in `init()` or central wiring:**
   ```go
   func init() {
       registry.RegisterDNS("porkbun", NewPorkbunProvider)
   }
   ```
5. **Write contract tests:** Every provider category includes a shared conformance test suite (mocked + optional integration flag) verifying `HealthCheck()`, error handling, and secret masking.

---

## Tier 2: Zero-Code Declarative Extensions (YAML / JSON)

Community contributors and users can extend `homeops` without touching Go or Flutter code:

1. **Custom App Catalogs (`CatalogSource`):**
   * Host a Git repository containing `apps/<app-id>/manifest.yaml` + `compose.template.yaml` (following [App Catalog Spec](../specs/app-catalog-spec.md)).
   * Users add the Git URL in **Settings → Catalog Sources** to unlock new 1-click apps.
2. **Custom Dashboard Widgets (`WidgetSpec`):**
   * Drop a `widget.yaml` into a catalog app or `~/.config/homeops/widgets/` using `http_json`, `prometheus`, or `system_metric` sources (see [Theming & Widgets](../ui/theming-and-widgets.md)).
3. **Custom UI Theme Packs (`theme.json`):**
   * Export, edit, and share JSON token files to completely reskin the Flutter UI.

---

## Tier 3: Out-of-Process Plugins (Future Ecosystem)

Once Tier 1 interfaces stabilize across releases, `homeopsd` will support **external binary / sidecar plugins**:
* **gRPC / `go-plugin` Bridge:** External executables register as a provider in any language (Go, Rust, Python) over localhost gRPC/stdio without recompiling `homeopsd`.
* **Webhook Event Subscriptions:** Allow external scripts or automation tools to subscribe to `EventBus` lifecycle events (`app.deployed`, `backup.failed`, `node.high_cpu`).

---

## Coding Guardrails for Contributors

* **No provider-to-provider imports:** Only Layer 3 (`core/orchestrator`) coordinates across providers.
* **Pure Go by default:** Keep `CGO_ENABLED=0` working across `linux`, `darwin`, `windows`, and `arm64`/`amd64`.
* **Never log raw secrets:** Always read credentials through `SecretReader` and mark schema fields with `"format": "secret"`.
