# OpenAI / Compatible API (`openai_compatible`)

* **Category:** `ai`
* **Provider ID:** `openai_compatible`
* **Capabilities:** `cloud_or_lan`, `diagnostics_chat`
* **OS Support:** All platforms (pure HTTP/HTTPS)

---

## Overview

`openai_compatible` connects HomeOps's AI Diagnostics Assistant to OpenAI or any OpenAI-compatible `/v1/chat/completions` endpoint, including **OpenRouter**, **LiteLLM**, **vLLM**, and **LM Studio**.

---

## Configuration Fields

| Field | Type | Required | Default | Description |
| :--- | :--- | :--- | :--- | :--- |
| `baseUrl` | `string` | Yes | `https://api.openai.com/v1` | OpenAI-compatible API base URL. |
| `model` | `string` | Yes | `gpt-4o-mini` | Model identifier. |
| `apiKey` | `secret` | No* | — | API key (*optional for local LM Studio/vLLM servers). |
