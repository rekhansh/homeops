# ntfy Push Notifications (`ntfy`)

* **Category:** `notifier`
* **Provider ID:** `ntfy`
* **Capabilities:** `push`, `priority_levels`, `action_urls`
* **OS Support:** All platforms (pure HTTPS)

---

## Overview

`ntfy` sends instant mobile and desktop push alerts for unhealthy apps, failed rollbacks, backup results, and disk threshold warnings via `ntfy.sh` or a self-hosted `ntfy` server.

---

## Configuration Fields

| Field | Type | Required | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `serverUrl` | `string` | No | `https://ntfy.sh` | — | Base URL of your ntfy server. |
| `topic` | `string` | Yes | — | — | Notification topic name. |
| `accessToken` | `secret` | No | — | `providers.notifier.ntfy.accessToken` | Optional Bearer token for protected topics. |
