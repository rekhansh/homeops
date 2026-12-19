# Ollama — Local AI (`ollama`)

* **Category:** `ai`
* **Provider ID:** `ollama`
* **Capabilities:** `local`, `diagnostics_chat`
* **OS Support:** All platforms (connects to local or LAN Ollama HTTP API)

---

## Overview

`ollama` powers HomeOps's read-only AI Diagnostics Assistant using a private, self-hosted LLM running locally or on your LAN—zero cloud data sharing required.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `baseUrl` | `string` | `http://127.0.0.1:11434` | Ollama server base URL. |
| `model` | `string` | `llama3.2` | Model tag pulled in Ollama (e.g., `llama3.2`, `qwen2.5-coder`). |

---

## Notes

* In Docker Container Mode, use `http://host.docker.internal:11434` or your host LAN IP if Ollama runs on the host.
