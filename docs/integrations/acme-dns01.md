# ACME DNS-01 Certificates (`acme_dns01`)

* **Category:** `cert`
* **Provider ID:** `acme_dns01`
* **Capabilities:** `public_tls`, `wildcard_tls`, `dns01`
* **OS Support:** All platforms (requires a configured DNS provider such as `cloudflare` or `route53`)

---

## Overview

`acme_dns01` obtains and renews trusted TLS certificates (including wildcard `*.domain` certificates) from Let's Encrypt or any ACME v2 server using DNS-01 TXT record challenges—meaning no inbound port `80` or `443` is required for certificate issuance.

---

## Configuration Fields

| Field | Type | Default | Required | Description |
| :--- | :--- | :--- | :--- | :--- |
| `email` | `string` | — | Yes | Account registration & certificate expiry notification email. |
| `directoryUrl` | `string` | `https://acme-v02.api.letsencrypt.org/directory` | No | ACME directory URL (override for Let's Encrypt staging or custom ACME CAs). |

---

## Related Docs

* [Local Internal CA](local-ca.md)
* [Cloudflare DNS](cloudflare-dns.md)
* [AWS Route 53](aws-route53.md)
