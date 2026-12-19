# Apps, Compose YAML & Lifecycle Guide

HomeOps manages every workload as an isolated Docker/Podman Compose project stored under `<dataRoot>/apps/<app-id>/`, giving you visual control alongside direct Compose YAML editing.

---

## 1. Built-In Starter Catalog

HomeOps embeds tested starter manifests (multi-arch `linux/amd64` + `linux/arm64`) under the **Catalog** tab:
* **`uptime-kuma`** — Self-hosted status monitoring and alerts.
* **`vaultwarden`** — Lightweight Bitwarden-compatible password manager.
* **`filebrowser`** — Web-based file explorer for homelab storage.

Each catalog card shows architecture compatibility against your node OS/arch (`windows/*` and `darwin/*` automatically map to `linux/*` containers via Docker Desktop / Podman / WSL2). Use **Show Unsupported** to inspect apps built for another CPU architecture.

---

## 2. Importing Your Own Docker Compose Stack

In **Catalog → Import Compose YAML** (or via CLI `homeops import-compose`):
1. Provide an **App ID** (lowercase letters, numbers, hyphens), optional subdomain, and **Access Mode**.
2. Paste your `docker-compose.yml` / `compose.yaml`.
3. Use `${APP_DATA_DIR}` (or relative `./data`) for persistent volume paths—HomeOps provisions `<dataRoot>/apps/<app-id>/data` automatically and translates container host paths cleanly when running inside `HOMEOPS_IN_CONTAINER=true`.

See [App Catalog Spec](../specs/app-catalog-spec.md) for manifest validation rules and secret injection conventions.

---

## 3. Updating Compose YAML, Versions & Environment Variables

Open any deployed app (**Apps → Inspect** or click a Dashboard tile without a published URL):

* **Env & Compose tab:**
  * **Environment Variables:** Add, edit, or remove custom env vars and click **Apply Environment**.
  * **Compose YAML & Image Version:**
    * Edit image tags (for example upgrading `:1` → `:2`), add ports/volumes, or adjust environment mappings directly in the editor.
    * Clicking **Apply Compose YAML** automatically saves the prior YAML into `previousCompose` (marking the app `Customized`), pulls updated images, reconciles routing, and restarts the stack.
    * **Reset to Catalog:** Reverts a customized app back to its original catalog template when applicable.

---

## 4. Lifecycle Actions, Live Logs & Automatic Status Sync

* **Actions:** `Start`, `Stop`, `Restart`, `Update`, `Rollback` (restores `previousCompose`), and `Remove` (optional **Purge data directory** checkbox).
* **Live Logs tab:** Streams container output over WebSocket (`/api/v1/apps/{id}/logs/stream`) with container selection and pause/resume controls.
* **Status & Errors:**
  * HomeOps synchronizes persisted app status with live runtime state (`running`, `stopped`, `error`) so stale deployment warnings clear once containers recover cleanly.
  * When an app hits an error, copyable error banners include one-click **Copy error** and **Clear error** actions.
