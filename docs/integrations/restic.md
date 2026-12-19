# Restic Backup Engine (`restic`)

* **Category:** `backup`
* **Provider ID:** `restic`
* **Capabilities:** `local-disk`, `s3`, `b2`, `sftp`, `pre_hooks`, `restore`
* **OS Support:** Linux, Raspberry Pi, macOS, Windows, Docker Container Mode (requires `restic` binary in `PATH`)

---

## Overview

The `restic` backup provider creates encrypted, deduplicated snapshots of your HomeOps app stacks (`<dataRoot>/apps/<id>`) and supports scheduled backups, pre-snapshot hooks, and point-in-time restores to local disks, S3-compatible storage (AWS S3, MinIO, Cloudflare R2), Backblaze B2, or SFTP.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `targetKind` | `string` | `local-disk` | Target backend: `local-disk`, `s3`, `b2`, or `sftp`. |
| `repository` | `string` | — | Repository path, S3 bucket URI (`s3:https://...`), B2 bucket, or SFTP URI (`sftp:user@host:/path`). |
| `resticPassword` | `secret` | — | Restic repository encryption password. |
| `accessKeyId` | `secret` | — | S3 Access Key ID or Backblaze B2 Key ID (for `s3`/`b2`). |
| `secretAccessKey` | `secret` | — | S3 Secret Access Key or Backblaze B2 Application Key (for `s3`/`b2`). |

---

## Prerequisites

* Install `restic` on the host (or inside the HomeOps container image) and verify `restic version` works on `PATH`.
* Store your `resticPassword` safely outside the server as well—without it, encrypted snapshots cannot be restored.
