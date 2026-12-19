# AWS Route 53 (`route53`)

* **Category:** `dns`
* **Provider ID:** `route53`
* **Capabilities:** `dns_records`, `dns01`, `wildcard_tls`
* **OS Support:** All platforms (pure HTTPS API with SigV4)

---

## Overview

The `route53` DNS provider manages hosted zone records (`A`, `AAAA`, `CNAME`, and `TXT` for ACME DNS-01 challenges) in Amazon Route 53 using AWS SigV4 signed requests.

---

## Configuration Fields

| Field | Type | Required | Secret Key | Description |
| :--- | :--- | :--- | :--- | :--- |
| `accessKeyId` | `secret` | Yes | `providers.dns.route53.accessKeyId` | IAM Access Key ID. |
| `secretAccessKey` | `secret` | Yes | `providers.dns.route53.secretAccessKey` | IAM Secret Access Key. |
| `sessionToken` | `secret` | No | `providers.dns.route53.sessionToken` | Temporary STS session token for assumed roles. |
| `baseDomain` | `string` | No | — | Default hosted zone domain. |

---

## Required IAM Permissions

Attach an IAM policy allowing:
* `route53:ListHostedZones`
* `route53:ListResourceRecordSets`
* `route53:ChangeResourceRecordSets`

---

## Related Docs

* [ACME DNS-01 Certificates](acme-dns01.md)
* [Cloudflare DNS](cloudflare-dns.md)
