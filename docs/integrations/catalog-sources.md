# Catalog Sources (`builtin`, `compose_import`, `git_catalog`)

* **Category:** `catalog`
* **Provider ID:** `builtin` (composite with `compose_import` & `git_catalog`)
* **Capabilities:** `multi_arch`, `compose_templates`, `git_sync`
* **OS Support:** All platforms

---

## Overview

HomeOps merges three catalog sources into a unified app store with architecture compatibility checks (`amd64`, `arm64`, `armv7`):

1. **Built-in Embedded Catalog (`builtin`):** Curated starter stacks bundled directly inside `homeopsd` (`adguard-home`, `caddy`, `cloudflared`, `filebrowser`, `gitea`, `grafana`, `home-assistant`, `immich`, `jellyfin`, `n8n`, `nextcloud`, `ollama-webui`, `paperless-ngx`, `portainer`, `syncthing`, `uptime-kuma`, `vaultwarden`).
2. **Compose Importer (`compose_import`):** Import any existing `docker-compose.yml` / `compose.yaml` directly into HomeOps management.
3. **External Git Catalogs (`git_catalog`):** Sync third-party community Git repositories containing `manifest.yaml` / `manifest.json` + Compose templates.

---

## Configuration Fields

`builtin` requires no manual configuration. External Git catalogs are added via the **Catalog → Sources** UI or `/api/v1/catalog/sources`.

---

## Related Docs

* [Apps, Compose YAML & Lifecycle](../guides/apps-and-compose.md)
* [App Catalog Spec](../specs/app-catalog-spec.md)
