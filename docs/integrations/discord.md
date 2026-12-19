# Discord Webhook Alerts (`discord`)

* **Category:** `notifier`
* **Provider ID:** `discord`
* **Capabilities:** `webhooks`, `embeds`
* **OS Support:** All platforms (pure HTTPS)

---

## Overview

The `discord` notifier posts severity-colored operational embeds to a Discord channel webhook whenever alerts fire (e.g., unhealthy containers, backup failures, or node warnings).

---

## Configuration Fields

| Field | Type | Required | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `webhookUrl` | `secret` | Yes | — | `providers.notifier.discord.webhookUrl` | Discord channel webhook URL. |
| `username` | `string` | No | `HomeOps` | — | Bot display name shown in Discord messages. |
