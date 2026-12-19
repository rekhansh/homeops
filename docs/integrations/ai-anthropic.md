# Anthropic Claude (`anthropic`)

* **Category:** `ai`
* **Provider ID:** `anthropic`
* **Capabilities:** `cloud`, `diagnostics_chat`
* **OS Support:** All platforms (pure HTTPS)

---

## Overview

`anthropic` connects HomeOps's AI Diagnostics Assistant to Anthropic's Claude Messages API for log-backed troubleshooting.

---

## Configuration Fields

| Field | Type | Required | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `model` | `string` | No | `claude-3-5-sonnet-latest` | — | Claude model ID. |
| `apiKey` | `secret` | Yes | — | `providers.ai.anthropic.apiKey` | Anthropic API key. |
