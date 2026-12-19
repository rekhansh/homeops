# Local Internal CA (`local_ca`)

* **Category:** `cert`
* **Provider ID:** `local_ca`
* **Capabilities:** `lan_tls`, `trust_root_export`
* **OS Support:** All platforms (pure Go crypto)

---

## Overview

`local_ca` generates an offline **ECDSA P-256 Root CA** and issues leaf TLS certificates for internal `.home.arpa` and LAN hostnames without needing a public domain or internet access. You can export the Root CA certificate from HomeOps and trust it on your desktop or mobile devices.

---

## Configuration Fields

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `certsDir` | `string` | `<dataRoot>/ingress/certs` | Directory for the generated Root CA and leaf certificates. |

---

## Related Docs

* [Local CA & TLS Certificates Guide](../guides/local-ca-and-tls.md)
* [ACME DNS-01 Certificates](acme-dns01.md)
