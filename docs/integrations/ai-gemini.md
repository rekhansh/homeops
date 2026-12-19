# Google Gemini (`gemini`)

* **Category:** `ai`
* **Provider ID:** `gemini`
* **Capabilities:** `cloud`, `diagnostics_chat`
* **OS Support:** All platforms (pure HTTPS)

---

## Overview

`gemini` connects HomeOps's AI Diagnostics Assistant to Google's Gemini API for log-backed troubleshooting and configuration diagnostics.

---

## Configuration Fields

| Field | Type | Required | Default | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `model` | `string` | No | `gemini-2.5-flash` | — | Gemini model ID. |
| `apiKey` | `secret` | Yes | — | `providers.ai.gemini.apiKey` | Gemini API key from Google AI Studio. |
